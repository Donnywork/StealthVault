package history

import (
	"bytes"
	"math/big"
	"testing"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestVerifyStealthRecordFromOwnerAndRecoveredSignature(t *testing.T) {
	// Sign directly in this fixture. Production signatures require an unlocked
	// profile and independently measured ceilings. History must be readable offline.
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	owner := common.HexToAddress("0x1111111111111111111111111111111111111111")
	sender := crypto.PubkeyToAddress(key.PublicKey)
	chain := big.NewInt(signer.SepoliaChainID)
	tx := types.NewTx(&types.DynamicFeeTx{ChainID: chain, GasFeeCap: big.NewInt(100), GasTipCap: big.NewInt(1), Gas: 21000, To: &owner, Value: big.NewInt(1)})
	raw, err := signer.EncodeUnsigned(tx)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := types.SignTx(tx, types.NewLondonSigner(chain), key)
	if err != nil {
		t.Fatal(err)
	}
	signedRaw, err := signed.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	req := &envelope.Request{V: 1, ID: "withdrawal", Method: envelope.MethodSignTransaction, Params: &envelope.SignTransactionParams{ChainID: signer.SepoliaChainID, From: sender.Hex(), Tx: raw, Stealth: &envelope.StealthSender{Account: owner.Hex(), EphemeralPubKey: crypto.CompressPubkey(&key.PublicKey)}}}
	in, err := envelope.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := envelope.Encode(&envelope.Response{V: 1, ID: req.ID, Result: &envelope.SignTransactionResult{SignedTx: signedRaw, Hash: signed.Hash().Bytes()}})
	if err != nil {
		t.Fatal(err)
	}
	e := Entry{SignedAt: time.Now().UTC(), Request: in, Response: out, Kind: "stealth", Owner: &owner, SpecialGasCeiling: 25000, Limits: signer.DefaultLimits()}
	owns := func(a common.Address) bool { return a == owner }
	store, err := Open(t.TempDir(), bytes.Repeat([]byte{1}, 32), true, Binding{Expected: &Head{}, Owns: owns, Save: func(Head) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.Append(e); err != nil {
		t.Fatal(err)
	}
	if n, err := store.Verify(owns); err != nil || n != 1 {
		t.Fatalf("verify recovered stealth: %d, %v", n, err)
	}
	if _, err := store.Verify(func(a common.Address) bool { return a == sender }); err == nil {
		t.Fatal("accepted stealth address in place of owner")
	}
	bad := e
	bad.Owner = &sender
	if err := bad.decode(); err == nil {
		t.Fatal("inconsistent owner accepted")
	}
	bad = e
	bad.Kind = ""
	if err := bad.decode(); err == nil {
		t.Fatal("missing kind accepted")
	}
	req.Params.From = owner.Hex()
	bad = e
	bad.Request, err = envelope.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := bad.decode(); err == nil {
		t.Fatal("mismatched recovered signer accepted")
	}
}
