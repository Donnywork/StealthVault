package core

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/vaultlock"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

const testPassword = "throwaway test password"

func unlockedSession(t *testing.T) *Session {
	t.Helper()
	s := &Session{Store: &keystore.Store{File: filepath.Join(t.TempDir(), "test.lvault")}}
	if err := s.Unlock(func(l *keystore.Locked) (*keystore.Vault, error) { return l.Unlock(testPassword) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Lock)
	return s
}

func request(t *testing.T, from common.Address) *envelope.Request {
	t.Helper()
	raw, err := signer.EncodeUnsigned(types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(signer.SepoliaChainID), Gas: 21000, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(100), To: &from, Value: big.NewInt(1)}))
	if err != nil {
		t.Fatal(err)
	}
	return &envelope.Request{V: 1, ID: "core-test", Method: envelope.MethodSignTransaction, Params: &envelope.SignTransactionParams{ChainID: signer.SepoliaChainID, From: from.Hex(), Tx: raw}}
}

func TestUnlockCreatesVaultAndLockCloses(t *testing.T) {
	t.Parallel()
	s := unlockedSession(t)
	if _, err := os.Stat(s.Store.File); err != nil {
		t.Fatal("new vault was not saved", err)
	}
	opened := s.Vault
	if err := s.Unlock(func(*keystore.Locked) (*keystore.Vault, error) { return nil, errors.New("asked twice") }); err != nil || s.Vault != opened {
		t.Fatal("second unlock replaced the vault", err)
	}
	s.Lock()
	if s.Vault != nil {
		t.Fatal("vault still open after Lock")
	}
}

func TestForcesLock(t *testing.T) {
	for _, err := range []error{vaultlock.ErrUncertain, fmt.Errorf("save: %w", vaultlock.ErrChanged)} {
		if !ForcesLock(err) {
			t.Errorf("%v does not lock", err)
		}
	}
	if ForcesLock(errors.New("wrong password")) || ForcesLock(nil) {
		t.Error("ordinary error locks")
	}
}

func TestSignRequiresApprovalOfShownReview(t *testing.T) {
	t.Parallel()
	s := unlockedSession(t)
	from, err := s.Vault.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Prepare(s.Vault, request(t, from))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Ready(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Sign(); !errors.Is(err, ErrNotApproved) {
		t.Fatal("signed without approval", err)
	}
	for _, bad := range []struct {
		id     string
		review string
	}{{"other-request", p.Review()}, {p.ID(), p.Review() + "changed"}} {
		if err := p.Approve(bad.id, Digest(bad.review)); !errors.Is(err, ErrNotApproved) {
			t.Fatalf("approved %q with another review: %v", bad.id, err)
		}
	}
	if _, err := p.Sign(); !errors.Is(err, ErrNotApproved) {
		t.Fatal("mismatched approval enabled signing", err)
	}
	if err := p.Approve(p.ID(), p.Digest()); err != nil {
		t.Fatal(err)
	}
	resp, err := p.Sign()
	if err != nil {
		t.Fatal(err)
	}
	out, id, err := p.Record(resp)
	if err != nil || id != 1 || len(out) == 0 || s.Vault.HistoryCount() != 1 {
		t.Fatal("record", id, err)
	}
}

func TestPrepareRejectsForeignSender(t *testing.T) {
	t.Parallel()
	s := unlockedSession(t)
	_, err := Prepare(s.Vault, request(t, common.HexToAddress("0x1111111111111111111111111111111111111111")))
	if !errors.Is(err, ErrRejected) || !errors.Is(err, keystore.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestMessageSignRequiresApproval(t *testing.T) {
	t.Parallel()
	s := unlockedSession(t)
	owner, err := s.Vault.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	m := &envelope.PersonalMessage{ID: "core-message", From: owner.Hex(), Owner: owner.Hex(), Text: []byte("hello")}
	if _, err := PrepareMessage(s.Vault, m); err == nil {
		t.Fatal("prepared a message for an account without a stealth profile")
	}
	p, err := PrepareMessage(fixedKeys{}, &envelope.PersonalMessage{ID: "core-message", From: fixedAddress.Hex(), Owner: owner.Hex(), Text: []byte("hello")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Sign(); !errors.Is(err, ErrNotApproved) {
		t.Fatal("signed without approval", err)
	}
	if err := p.Approve(p.ID(), Digest("another review")); !errors.Is(err, ErrNotApproved) {
		t.Fatal(err)
	}
	if err := p.Approve(p.ID(), p.Digest()); err != nil {
		t.Fatal(err)
	}
	if out, err := p.Sign(); err != nil || len(out) == 0 {
		t.Fatal(err)
	}
}

// fixedKeys returns a fresh copy of a public test key, because callers wipe it.
type fixedKeys struct{}

var fixedAddress = common.HexToAddress("0x7f7d3Bae345AE700dCdA65D1b1f98F43835a17c4")

func (fixedKeys) StealthKey(_ common.Address, _ []byte, from common.Address) (*ecdsa.PrivateKey, error) {
	if from != fixedAddress {
		return nil, errors.New("wrong signing address")
	}
	return crypto.HexToECDSA("cd36b55d26196fc0b96312b01dd978fc5e380c8afeab49aae283f0ca6a814ff5")
}
