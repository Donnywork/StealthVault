package signer

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

// Fixture ceilings exercise the policy independently of the measured limits.
var testCeilings = stealthCeilings{72_000, 63_000}

type profileFixture struct {
	meta, ephemeral             []byte
	owner, derived, destination common.Address
}

func (f profileFixture) StealthMetaAddress(owner common.Address) ([]byte, error) {
	if owner != f.owner {
		return nil, errors.New("unknown owner")
	}
	return f.meta, nil
}
func (f profileFixture) VerifyStealthSender(owner common.Address, ephemeral []byte, expected common.Address) error {
	if owner != f.owner || !bytes.Equal(ephemeral, f.ephemeral) || expected != f.derived {
		return errors.New("derived address mismatch")
	}
	return nil
}
func (f profileFixture) Has(a common.Address) bool { return a == f.destination || a == f.owner }

func publicKey(t *testing.T) []byte {
	t.Helper()
	k, _ := newKey(t)
	return crypto.CompressPubkey(&k.PublicKey)
}

// Frozen viem.encodeFunctionData result for registerKeys(1, metaAddress), using SDK vector 0.
func TestStealthCallEncoding(t *testing.T) {
	data, err := os.ReadFile("testdata/viem_register_keys.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		MetaAddress hexutil.Bytes `json:"metaAddress"`
		Calldata    hexutil.Bytes `json:"calldata"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	got, err := RegisterCall(fixture.MetaAddress)
	if err != nil || !bytes.Equal(fixture.Calldata, got) {
		t.Fatalf("registration ABI disagrees with viem: %v", err)
	}
	if !bytes.Equal(transferSelector, crypto.Keccak256([]byte("transfer(address,uint256)"))[:4]) {
		t.Fatal("incorrect transfer selector")
	}
}

func TestRegistrationPolicy(t *testing.T) {
	key, from := newKey(t)
	meta := append(publicKey(t), publicKey(t)...)
	reg := common.HexToAddress("0x6538E6bf4B0eBd30A8Ea093027Ac2422ce5d6538")
	if registry != reg {
		t.Fatal("incorrect Sepolia registry pin")
	}
	data, err := RegisterCall(meta)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RegisterCall(append(publicKey(t), make([]byte, 33)...)); err == nil {
		t.Fatal("invalid point accepted")
	}
	if _, err := RegisterCall(append(bytes.Clone(meta[:33]), meta[:33]...)); err == nil {
		t.Fatal("equal keys accepted")
	}
	tx := transferTx()
	tx.Data = data
	tx.To = &reg
	tx.Value = big.NewInt(0)
	tx.Gas = testCeilings.registration
	makePrepared := func() *Prepared {
		t.Helper()
		p, err := prepare(request(from, tx.ChainID.Uint64(), unsignedBytes(t, tx)), DefaultLimits(), testCeilings)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := profileFixture{meta: meta, owner: from}
	p := makePrepared()
	if err := p.Refused(); err != nil {
		t.Fatal(err)
	}
	if _, err := Sign(p, key); err == nil {
		t.Fatal("authorised registration without checking owner's profile")
	}
	foreign := good
	foreign.meta = append(publicKey(t), publicKey(t)...)
	if err := p.CheckProfile(foreign); err == nil {
		t.Fatal("foreign registration accepted")
	}
	if err := p.CheckProfile(good); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Review.Format(), "Register stealth meta-address") || !strings.Contains(p.Review.Format(), "st:eth:0x") {
		t.Fatalf("registration review %s", p.Review.Format())
	}
	if _, err := Sign(p, key); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"contract", "nonzero", "padding", "selector", "wrong scheme", "chain", "too much gas", "extra bytes"} {
		original := *tx
		tx.Data = bytes.Clone(data)
		switch change {
		case "contract":
			tx.To = &from
		case "nonzero":
			tx.Value = big.NewInt(3)
		case "padding":
			tx.Data[len(data)-1] = 1
		case "selector":
			tx.Data[1] ^= 255
		case "wrong scheme":
			tx.Data[35] = 2
		case "chain":
			tx.ChainID = big.NewInt(1)
		case "too much gas":
			tx.Gas++
		case "extra bytes":
			tx.Data = append(tx.Data, 0)
		}
		if p := makePrepared(); p.Refused() == nil {
			t.Errorf("accepted %s", change)
		}
		*tx = original
	}
}

func TestStealthWithdrawals(t *testing.T) {
	key, from := newKey(t)
	_, owner := newKey(t)
	_, dest := newKey(t)
	s := &envelope.StealthSender{Account: owner.Hex(), EphemeralPubKey: publicKey(t)}
	f := profileFixture{ephemeral: s.EphemeralPubKey, owner: owner, derived: from, destination: dest}
	tx := transferTx()
	tx.Gas = testCeilings.withdrawal
	tx.To = &dest
	prepareTx := func() *Prepared {
		t.Helper()
		req := request(from, SepoliaChainID, unsignedBytes(t, tx))
		req.Params.Stealth = s
		p, err := prepare(req, DefaultLimits(), testCeilings)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := prepareTx()
	bad := f
	bad.ephemeral = publicKey(t)
	if err := p.CheckProfile(bad); err == nil {
		t.Fatal("wrong ephemeral key accepted")
	}
	bad = f
	bad.derived = owner
	if err := p.CheckProfile(bad); err == nil {
		t.Fatal("wrong derived address accepted")
	}
	if err := p.CheckProfile(f); err != nil {
		t.Fatal(err)
	}
	if _, err := Sign(p, key); err != nil {
		t.Fatal(err)
	}
	for _, str := range []string{"From a stealth address of account " + owner.Hex(), "publicly links this stealth payment"} {
		if !strings.Contains(p.Review.Format(), str) {
			t.Error(str)
		}
	}
	tx.Gas++
	if prepareTx().Refused() == nil {
		t.Fatal("accepted excess withdrawal gas")
	}
	tx.Gas--
	usdc := common.HexToAddress("0x1c7D4B196Cb0C7B01d743Fbc6116a902379C7238")
	tx.To = &usdc
	tx.Data = make([]byte, 68)
	copy(tx.Data, transferSelector)
	copy(tx.Data[16:36], dest[:])
	big.NewInt(100_000_001).FillBytes(tx.Data[36:])
	tx.Value = big.NewInt(0)
	p = prepareTx()
	if err := p.CheckProfile(f); err != nil {
		t.Fatal(err)
	}
	if err := p.Refused(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Review.Format(), "100.000001 USDC") || !strings.Contains(p.Review.Format(), dest.Hex()) || !strings.Contains(p.Review.Format(), "publicly links") {
		t.Fatalf("token review %s", p.Review.Format())
	}
	tx.To = &owner
	p = prepareTx()
	if p.Refused() != nil || p.Review.Token.Known || !strings.Contains(p.Review.Format(), "UNKNOWN TOKEN") || !strings.Contains(p.Review.Format(), "100000001 raw units") || !strings.Contains(p.Review.Format(), owner.Hex()) {
		t.Fatalf("unknown token review %s", p.Review.Format())
	}
	if want := "sign UNKNOWN TOKEN transfer on " + owner.Hex(); p.Review.ApprovalAction() != want {
		t.Fatalf("missing named unknown-token approval: %q", p.Review.ApprovalAction())
	}
	tx.Value = big.NewInt(1)
	if prepareTx().Refused() == nil {
		t.Fatal("accepted ETH with transfer")
	}
	tx.Value = big.NewInt(0)
	tx.Data[4] = 2
	if prepareTx().Refused() == nil {
		t.Fatal("accepted noncanonical padding")
	}
	tx.Data[4] = 0
	tx.Data[0] ^= 1
	if prepareTx().Refused() == nil {
		t.Fatal("accepted other method")
	}
	tx.Data[0] ^= 1
	tx.Data = append(tx.Data, 0)
	if prepareTx().Refused() == nil {
		t.Fatal("accepted extra data")
	}
	tx.Data = tx.Data[:68]
	req := request(from, SepoliaChainID, unsignedBytes(t, tx))
	if ordinary, err := Prepare(req, DefaultLimits()); err != nil || ordinary.Refused() == nil {
		t.Fatal("ordinary account could transfer tokens", err)
	}
}
