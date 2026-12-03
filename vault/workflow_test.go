package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/snapshot"
	"github.com/Donnywork/localvault/internal/tty"
	"github.com/Donnywork/localvault/internal/vaultlock"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// The format vector is independent of the Go writer and uses only public test keys.
const vectorPassword = "format vector"

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func openCopy(t *testing.T, data []byte) *keystore.Vault {
	t.Helper()
	st := keystore.Store{File: filepath.Join(t.TempDir(), "renamed copy.lvault")}
	if _, err := vaultlock.WriteOutput(st.File, data); err != nil {
		t.Fatal(err)
	}
	l, err := st.Acquire(false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	v, err := l.Unlock(vectorPassword)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(v.Close)
	if err := v.Verify(); err != nil {
		t.Fatal(err)
	}
	return v
}
func vectorVault(t *testing.T) *keystore.Vault {
	t.Helper()
	b, err := hex.DecodeString(strings.TrimSpace(string(readBytes(t, "internal/keystore/testdata/snapshot-v1.hex"))))
	if err != nil {
		t.Fatal(err)
	}
	return openCopy(t, b)
}
func fixtureRequest(t *testing.T, from common.Address, to common.Address, data []byte, stealth *envelope.StealthSender) *envelope.Request {
	t.Helper()
	raw, err := signer.EncodeUnsigned(types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(signer.SepoliaChainID), Gas: 30000, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(100), To: &to, Value: big.NewInt(0), Data: data}))
	if err != nil {
		t.Fatal(err)
	}
	return &envelope.Request{V: 1, ID: "shared-wallet-request-id", Method: envelope.MethodSignTransaction, Params: &envelope.SignTransactionParams{ChainID: signer.SepoliaChainID, From: from.Hex(), Tx: raw, Stealth: stealth}}
}

type signedStep struct {
	in, out []byte
	review  string
	id      int64
}

func approveStep(t *testing.T, v *keystore.Vault, req *envelope.Request) signedStep {
	t.Helper()
	in, err := envelope.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	validated, err := envelope.ParseRequest(in)
	if err != nil {
		t.Fatal(err)
	}
	p, err := signer.Prepare(validated, v.Limits())
	if err != nil {
		t.Fatal(err)
	}
	term := &messageApprovalFixture{approved: true}
	if err := reviewForSigning(term, v, p); err != nil {
		t.Fatal(err)
	}
	resp, err := signApproved(v, p)
	if err != nil {
		t.Fatal(err)
	}
	out, id, err := recordSigned(v, validated, p.Review, resp)
	if err != nil {
		t.Fatal(err)
	}
	return signedStep{in, out, p.Review.Format(), id}
}
func (step signedStep) check(t *testing.T, v *keystore.Vault) {
	t.Helper()
	page, err := v.Page(step.id + 1)
	if err != nil || len(page) == 0 {
		t.Fatal("missing transaction", step.id, err)
	}
	e := page[0]
	if e.ID != step.id || !bytes.Equal(e.Request, step.in) || !bytes.Equal(e.Response, step.out) || e.Review.Format() != step.review {
		t.Fatalf("changed recovered envelope or review for #%d", step.id)
	}
}

// The format vector contains one account frame. Valid JSON whitespace can
// fill it to the production limit without changing the account or its keys.
func TestSignFromVaultAtInclusiveLimit(t *testing.T) {
	source := vectorVault(t)
	raw := readBytes(t, source.Path())
	r := bytes.NewReader(raw)
	header, err := snapshot.ReadHeader(r, snapshot.Magic, int64(len(raw)), snapshot.MaxSize)
	if err != nil {
		t.Fatal(err)
	}
	master, err := header.Unwrap(vectorPassword)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(master)
	plain, err := header.ReadPayload(r, master)
	if err != nil {
		t.Fatal(err)
	}
	n := snapshot.MaxSize - snapshot.HeaderSize - snapshot.TagSize
	padded := bytes.Repeat([]byte{' '}, n+1)
	copy(padded, plain)
	binary.BigEndian.PutUint32(padded[32:36], uint32(n-36))
	if _, err := header.Seal(master, padded, snapshot.MaxSize); !errors.Is(err, snapshot.ErrCapacity) {
		t.Fatalf("oversized candidate: %v", err)
	}
	data, err := header.Seal(master, padded[:n], snapshot.MaxSize)
	if err != nil || len(data) != snapshot.MaxSize {
		t.Fatalf("at-limit candidate: %v", err)
	}
	v := openCopy(t, data)
	from := v.Accounts()[0]
	step := approveStep(t, v, fixtureRequest(t, from, from, nil, nil))
	step.check(t, openCopy(t, readBytes(t, v.Path())))
	v.Close()

	if err := os.Truncate(v.Path(), snapshot.MaxSize+1); err != nil {
		t.Fatal(err)
	}
	st := keystore.Store{File: v.Path()}
	if _, err := st.Acquire(false); !errors.Is(err, snapshot.ErrTooLarge) {
		t.Fatalf("oversized file: %v", err)
	}
}

func TestCopiedPaymentSteps(t *testing.T) {
	var fixtures map[string]json.RawMessage
	if err := json.Unmarshal(readBytes(t, "internal/signer/testdata/walletchan_payments.json"), &fixtures); err != nil {
		t.Fatal(err)
	}
	for name, fixture := range fixtures {
		t.Run(name, func(t *testing.T) {
			v := vectorVault(t)
			req, err := envelope.ParseRequest(fixture)
			if err != nil {
				t.Fatal(err)
			}
			if name == "ETH" {
				p, err := signer.Prepare(req, v.Limits())
				if err != nil {
					t.Fatal(err)
				}
				tx := p.Tx
				changed := types.NewTx(&types.DynamicFeeTx{ChainID: tx.ChainId(), Nonce: tx.Nonce(), GasTipCap: tx.GasTipCap(), GasFeeCap: tx.GasFeeCap(), Gas: tx.Gas(), To: tx.To(), Value: tx.Value(), Data: []byte{0xca, 0xfe}})
				req.Params.Payment[0], err = signer.EncodeUnsigned(changed)
				if err != nil {
					t.Fatal(err)
				}
				senderKey, err := v.StealthKey(v.Accounts()[0], common.FromHex("0x02f9308a019258c31049344f85f89d5229b531c845836f99b08601f113bce036f9"), *tx.To())
				if err != nil {
					t.Fatal(err)
				}
				defer keystore.Wipe(senderKey)
				req.Params.RecipientPublicKey = crypto.CompressPubkey(&senderKey.PublicKey)
			}
			var steps []signedStep
			for i, tx := range req.Params.Payment {
				req.Params.Tx = tx
				if i == 1 && name == "ETH" {
					before := readBytes(t, v.Path())
					p, err := signer.Prepare(req, v.Limits())
					if err != nil {
						t.Fatal(err)
					}
					if err := reviewForSigning(&messageApprovalFixture{}, v, p); !errors.Is(err, errRejected) {
						t.Fatal(err)
					}
					if !bytes.Equal(before, readBytes(t, v.Path())) {
						t.Fatal("cancellation saved")
					}
					steps[0].check(t, openCopy(t, before))
				}
				steps = append(steps, approveStep(t, v, req))
				steps[i].check(t, openCopy(t, readBytes(t, v.Path())))
			}
			if err := v.SetLimit("maxGas", 21000); err != nil {
				t.Fatal(err)
			}
			copy := openCopy(t, readBytes(t, v.Path()))
			for _, step := range steps {
				step.check(t, copy)
			}
		})
	}
}

func TestStealthSigningFromRenamedCopy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := vectorVault(t)
		owner := v.Accounts()[0]
		sender := common.HexToAddress("0x7f7d3Bae345AE700dCdA65D1b1f98F43835a17c4")
		ephemeral := common.FromHex("0x02f9308a019258c31049344f85f89d5229b531c845836f99b08601f113bce036f9")
		ctx := &envelope.StealthSender{Account: owner.Hex(), EphemeralPubKey: ephemeral}
		meta, err := v.StealthMetaAddress(owner)
		if err != nil {
			t.Fatal(err)
		}
		data, err := signer.RegisterCall(meta)
		if err != nil {
			t.Fatal(err)
		}
		reg := approveStep(t, v, fixtureRequest(t, owner, common.HexToAddress("0x6538E6bf4B0eBd30A8Ea093027Ac2422ce5d6538"), data, nil))
		renamed := openCopy(t, readBytes(t, v.Path()))
		reg.check(t, renamed)
		before := readBytes(t, renamed.Path())
		matches, err := matchScanRequest(renamed, &envelope.ScanRequest{Announcements: []envelope.Announcement{{StealthAddress: sender.Hex(), EphemeralPubKey: ephemeral, ViewTag: 0xcd}}})
		if err != nil || len(matches) != 1 || matches[0].Account != owner.Hex() {
			t.Fatal(matches, err)
		}
		msg := &envelope.PersonalMessage{ID: "message", From: sender.Hex(), Owner: owner.Hex(), Ephemeral: ephemeral, Text: []byte("offline review")}
		if _, err := approvePersonalMessage(&messageApprovalFixture{approved: true}, renamed, msg); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, readBytes(t, renamed.Path())) {
			t.Fatal("scan or personal message changed vault")
		}
		laterKey, err := crypto.GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
		defer keystore.Wipe(laterKey)
		later := crypto.PubkeyToAddress(laterKey.PublicKey)
		withdrawal := approveStep(t, renamed, fixtureRequest(t, sender, later, nil, ctx))
		var swaps map[string]struct {
			To   common.Address
			Data hexutil.Bytes
		}
		if err := json.Unmarshal(readBytes(t, "internal/signer/testdata/walletchan_swaps.json"), &swaps); err != nil {
			t.Fatal(err)
		}
		sell := swaps["sell"]
		// Router02's recipient and deadline words in the five-argument sell call.
		copyWord := func(index int, b []byte) {
			copyBytes := sell.Data[4+32*index : 4+32*(index+1)]
			clear(copyBytes)
			copy(copyBytes[len(copyBytes)-len(b):], b)
		}
		copyWord(3, sender.Bytes())
		copyWord(4, big.NewInt(time.Now().Add(time.Minute).Unix()).Bytes())
		req := fixtureRequest(t, sender, sell.To, sell.Data, ctx)
		swap := approveStep(t, renamed, req)
		time.Sleep(2 * time.Minute)
		p, err := signer.Prepare(req, renamed.Limits())
		if err != nil {
			t.Fatal(err)
		}
		if err := reviewForSigning(&messageApprovalFixture{approved: true}, renamed, p); err == nil || !strings.Contains(err.Error(), "expired") {
			t.Fatal(err)
		}
		if err := renamed.Import(laterKey); err != nil {
			t.Fatal(err)
		}
		if err := renamed.SetLimit("maxFeePerGasGwei", 1); err != nil {
			t.Fatal(err)
		}
		latest := openCopy(t, readBytes(t, renamed.Path()))
		for _, step := range []signedStep{reg, withdrawal, swap} {
			step.check(t, latest)
		}
		if latest.HistoryCount() != 3 || v.HistoryCount() != 1 {
			t.Fatal("copies shared state")
		}
	})
}

type clearFixture struct {
	messageApprovalFixture
	calls     int
	onConfirm func()
}

func (f *clearFixture) ConfirmCode(string) (bool, error) {
	f.calls++
	if f.onConfirm != nil {
		f.onConfirm()
	}
	return f.approved, nil
}

func TestCutoffAcrossAccountsAndPages(t *testing.T) {
	v := vectorVault(t)
	a := v.Accounts()[0]
	b, err := v.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	oldLocal := time.Local
	time.Local = zone
	defer func() { time.Local = oldLocal }()
	now := time.Date(2026, 3, 8, 12, 0, 0, 123456789, zone)
	cutoff := now.UTC().Add(-24 * time.Hour)
	for i := 0; i < history.PageSize+3; i++ {
		req := fixtureRequest(t, []common.Address{a, b}[i%2], a, nil, nil)
		p, err := signer.Prepare(req, v.Limits())
		if err != nil {
			t.Fatal(err)
		}
		resp, err := signApproved(v, p)
		if err != nil {
			t.Fatal(err)
		}
		in, err := envelope.Encode(req)
		if err != nil {
			t.Fatal(err)
		}
		out, err := envelope.Encode(resp)
		if err != nil {
			t.Fatal(err)
		}
		when := cutoff.Add(time.Duration(i - 2))
		if _, err := v.Append(history.Entry{SignedAt: when, Request: in, Response: out, Limits: v.Limits()}); err != nil {
			t.Fatal(err)
		}
	}
	before := readBytes(t, v.Path())
	early := openCopy(t, before)
	f := &clearFixture{}
	if _, err := confirmClear(f, v, 24*time.Hour, now); err != nil || f.calls != 1 || !bytes.Equal(before, readBytes(t, v.Path())) {
		t.Fatal("cancel saved", err)
	}
	if !strings.Contains(f.review.String(), "2026-03-07 11:00:00.123456789 -05:00") {
		t.Fatal(f.review.String())
	}
	f.approved = true
	f.onConfirm = func() { now = now.Add(time.Hour) }
	session := vaultSession{vault: v, responseID: 3, response: []byte("surviving transaction")}
	err = session.confirmCleanup(f, 24*time.Hour, now)
	if err != nil || v.HistoryCount() != early.HistoryCount()-2 || string(session.response) != "surviving transaction" {
		t.Fatal(err)
	}
	newer := openCopy(t, readBytes(t, v.Path()))
	page, err := newer.Page(4)
	if err != nil || len(page) != 1 || page[0].ID != 3 {
		t.Fatal("boundary entry removed", err)
	}
	before = readBytes(t, v.Path())
	calls := f.calls
	_, err = confirmClear(f, v, 365*24*time.Hour, now)
	if err != nil || calls != f.calls || !bytes.Equal(before, readBytes(t, v.Path())) {
		t.Fatal("zero-match confirmation/save", err)
	}
	if err := session.confirmCleanup(f, 0, now); err != nil || session.response != nil {
		t.Fatal(err)
	}
	empty := openCopy(t, readBytes(t, v.Path()))
	meta, err := empty.StealthMetaAddress(a)
	if err != nil || len(meta) != 66 || len(empty.Accounts()) != 2 || empty.Limits().MaxFeePerGas.Cmp(early.Limits().MaxFeePerGas) != 0 || empty.Limits().MaxGas != early.Limits().MaxGas {
		t.Fatal("lost state", err)
	}
	step := approveStep(t, empty, fixtureRequest(t, a, b, nil, nil))
	if step.id != int64(early.HistoryCount()+1) {
		t.Fatal(step.id)
	}
}

func TestCleanupCacheOnPublicationErrors(t *testing.T) {
	v := vectorVault(t)
	owner := v.Accounts()[0]
	step := approveStep(t, v, fixtureRequest(t, owner, owner, nil, nil))
	s := vaultSession{vault: v, t: &tty.TTY{}, responseID: step.id, response: bytes.Clone(step.out)}
	path := v.Path()
	prior := readBytes(t, path)
	f := &clearFixture{messageApprovalFixture: messageApprovalFixture{approved: true}}
	f.onConfirm = func() {
		if err := os.Rename(path, path+".original"); err != nil {
			t.Fatal(err)
		}
	}
	err := s.confirmCleanup(f, 0, time.Now())
	if !errors.Is(err, os.ErrNotExist) || s.responseID != step.id || !bytes.Equal(s.response, step.out) || v.HistoryCount() != 1 {
		t.Fatalf("failed clear changed the cache or history: %v", err)
	}
	if err := os.Rename(path+".original", path); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readBytes(t, path), prior) {
		t.Fatal("failed clear changed the saved bytes")
	}

	// Storage separately injects the real post-rename sync error. Exercise
	// the session's handling of that outcome even if printing the error fails.
	cached := s.response
	err = s.reportActionError(fmt.Errorf("clearing history: %w", vaultlock.ErrUncertain))
	if !errors.Is(err, vaultlock.ErrUncertain) || s.vault != nil || s.response != nil || s.responseID != 0 || !bytes.Equal(cached, make([]byte, len(cached))) {
		t.Fatalf("uncertain publication left the session usable: %v", err)
	}
	store := keystore.Store{File: path}
	locked, err := store.Acquire(false)
	if err != nil {
		t.Fatal("session retained its lock", err)
	}
	locked.Close()
}

func TestCleanupSelectors(t *testing.T) {
	// Selector errors must not depend on the developer's vault variables.
	t.Setenv(keystore.EnvFile, filepath.Join(t.TempDir(), "personal.lvault"))
	t.Setenv("LOCALVAULT_FILE", "")
	for _, args := range [][]string{{}, {"-all", "-all"}, {"-all", "-older-than", "1d"}, {"-older-than", "0d"}, {"-older-than", "1.1d"}, {"-older-than", "-1d"}, {"-older-than", "999999999999d"}, {"-all", "extra"}, {"-older-than", "1d", "-older-than", "2d"}} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			if err := cmdHistory(append([]string{"clear"}, args...)); !errors.Is(err, errUsage) {
				t.Fatal(err)
			}
		})
	}
}

// This portable fixture was signed from the SDK vector's actual profile using
// a build with registration and withdrawal ceilings of 71999 and 63001.
func TestHistoricalOperationCeilingsAcrossBuilds(t *testing.T) {
	data, err := hex.DecodeString(strings.TrimSpace(string(readBytes(t, "internal/keystore/testdata/recorded-ceilings.hex"))))
	if err != nil {
		t.Fatal(err)
	}
	v := openCopy(t, data)
	if err := v.SetLimit("maxFeePerGasGwei", 2); err != nil {
		t.Fatal(err)
	}
	copy := openCopy(t, readBytes(t, v.Path()))
	entries, err := copy.Page(0)
	if err != nil || len(entries) != 2 {
		t.Fatalf("history count %d: %v", len(entries), err)
	}
	for i, old := range []uint64{63001, 71999} {
		e := entries[i]
		req, err := envelope.ParseRequest(e.Request)
		if err != nil {
			t.Fatal(err)
		}
		p, err := signer.Prepare(req, e.Limits)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.CheckProfile(vaultProfileVerifier{copy}); err != nil {
			t.Fatal(err)
		}
		if p.Review.SpecialGasCeiling == old || e.Review.SpecialGasCeiling != old {
			t.Fatalf("entry %d lost the historical ceiling", e.ID)
		}
		p.Review.SpecialGasCeiling = old
		if e.Review.Format() != p.Review.Format() {
			t.Fatalf("entry %d lost its original review", e.ID)
		}
	}
}

func TestWholeVaultImportPreservesDestinations(t *testing.T) {
	v := vectorVault(t)
	data := readBytes(t, v.Path())
	dir := t.TempDir()
	for _, size := range []int{len(data), (2 << 20) + 1} {
		src := filepath.Join(dir, fmt.Sprint(size))
		contents := make([]byte, size)
		copy(contents, data)
		if err := os.WriteFile(src, contents, 0600); err != nil {
			t.Fatal(err)
		}
		missing := filepath.Join(dir, "absent parent", "vault")
		for _, dest := range []string{src, missing, v.Path()} {
			if err := cmdImport([]string{"-vault", dest, src}); err == nil || !strings.Contains(err.Error(), "-vault FILE") {
				t.Fatal(err)
			}
		}
		if !bytes.Equal(contents, readBytes(t, src)) || !bytes.Equal(data, readBytes(t, v.Path())) {
			t.Fatal("rejected import changed a vault")
		}
		if _, err := os.Stat(filepath.Dir(missing)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("rejected import created a parent", err)
		}
	}
}

func TestFailedAppendWithholdsResponse(t *testing.T) {
	v := vectorVault(t)
	addr := v.Accounts()[0]
	req := fixtureRequest(t, addr, addr, nil, nil)
	p, err := signer.Prepare(req, v.Limits())
	if err != nil {
		t.Fatal(err)
	}
	if err := reviewForSigning(&messageApprovalFixture{approved: true}, v, p); err != nil {
		t.Fatal(err)
	}
	resp, err := signApproved(v, p)
	if err != nil {
		t.Fatal(err)
	}
	path := v.Path()
	prior := readBytes(t, path)
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	s := vaultSession{vault: v}
	s.response, s.responseID, err = recordSigned(v, req, p.Review, resp)
	if err == nil || s.response != nil || s.responseID != 0 || v.HistoryCount() != 0 {
		t.Fatalf("failed append released a response: %v", err)
	}
	if !bytes.Equal(prior, readBytes(t, path+".old")) {
		t.Fatal("changed prior snapshot")
	}
	if err := os.Rename(path+".old", path); err != nil {
		t.Fatal(err)
	}
	out, id, err := recordSigned(v, req, p.Review, resp)
	if err != nil || id != 1 {
		t.Fatal(id, err)
	}
	page, err := openCopy(t, readBytes(t, path)).Page(0)
	if err != nil || len(page) != 1 || !bytes.Equal(page[0].Response, out) {
		t.Fatal("retry lost the response", err)
	}
}
