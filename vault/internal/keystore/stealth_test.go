package keystore

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/snapshot"
	"github.com/Donnywork/localvault/internal/stealth"
	"github.com/Donnywork/localvault/internal/vaultlock"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestStealthProfileRecovery(t *testing.T) {
	s, addrs := newVault(t, 2)
	account := addrs[0]
	v, err := s.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.StealthMetaAddress(account); err == nil {
		t.Fatal("unexpected profile")
	}
	meta, err := v.InitStealth(account)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.InitStealth(account); err == nil {
		t.Fatal("replaced existing profile")
	}
	if _, err := v.InitStealth(common.Address{}); err == nil {
		t.Fatal("profile without an owning account")
	}
	other, err := v.InitStealth(addrs[1])
	if err != nil || bytes.Equal(meta, other) {
		t.Fatal("profiles must differ", err)
	}
	v.Close()

	check := func(st *Store) {
		t.Helper()
		opened, err := st.Open(pw)
		if err != nil {
			t.Fatal(err)
		}
		defer opened.Close()
		if !slices.Equal(opened.StealthAccounts(), addrs) {
			t.Fatal("missing profile owners")
		}
		for i, want := range [][]byte{meta, other} {
			got, err := opened.StealthMetaAddress(addrs[i])
			if err != nil || !bytes.Equal(want, got) {
				t.Fatal("profile lost or changed", err)
			}
		}
	}
	check(s)
	v, err = s.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	appendRecords(t, v, testSigningRecord(t, v, account), 1)
	check(copyStore(t, s))
	for _, format := range []string{FormatV3, FormatLocalVault} {
		accountExport, err := v.Export(account, format, pw)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "account.json")
		if _, err := vaultlock.WriteOutput(path, accountExport); err != nil {
			t.Fatal(err)
		}
		key, err := readKey(path, pw)
		if err != nil {
			t.Fatal(err)
		}
		defer Wipe(key)
		dest := testStore(t)
		single, err := dest.Init(pw)
		if err != nil {
			t.Fatal(err)
		}
		if err := single.Import(key); err != nil {
			t.Fatal(err)
		}
		if len(single.StealthAccounts()) != 0 || single.HistoryCount() != 0 || !single.Has(account) {
			t.Fatal("single-key scope")
		}
		single.Close()
	}
}

func TestRejectMovedRemovedOrDamagedProfile(t *testing.T) {
	for _, change := range []func(*file){
		func(f *file) { f.Keys[0].Profile, f.Keys[1].Profile = f.Keys[1].Profile, f.Keys[0].Profile },
		func(f *file) { f.Keys[0].Profile = nil },
		func(f *file) { f.Keys[0].Profile.Ciphertext[0] ^= 1 },
	} {
		st, addrs := newVault(t, 2)
		v, err := st.Open(pw)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range addrs {
			if _, err := v.InitStealth(a); err != nil {
				t.Fatal(err)
			}
		}
		change(v.file)
		if err := v.replace(v.file); err != nil {
			t.Fatal(err)
		}
		v.Close()
		if _, err := st.Open(pw); err == nil {
			t.Fatal("unauthenticated stealth profile accepted")
		}

	}
}

func TestSDKProfileImportAndRecoveryOfStealthSigningKey(t *testing.T) {
	// Import a deterministic public test vector so this test exercises the
	// exact on-disk profile recovered by the scanner and signing APIs.
	var fixture struct {
		Vectors []struct {
			SpendingPrivateKey, ViewingPrivateKey, EphemeralPublicKey, StealthAddress, StealthPrivateKey, ViewTag string
		}
	}
	b, err := os.ReadFile("../stealth/testdata/sdk_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &fixture); err != nil || len(fixture.Vectors) == 0 {
		t.Fatal("invalid SDK vectors", err)
	}
	vec := fixture.Vectors[0]
	p, err := stealth.Decode(append(hexutil.MustDecode(vec.SpendingPrivateKey), hexutil.MustDecode(vec.ViewingPrivateKey)...))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ownerKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	defer Wipe(ownerKey)
	owner := crypto.PubkeyToAddress(ownerKey.PublicKey)
	s := testStore(t)
	v, err := s.Init(pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Import(ownerKey); err != nil {
		t.Fatal(err)
	}
	if err := v.file.setProfile(v.master, 0, p); err != nil {
		t.Fatal(err)
	}
	other, err := v.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.file.setProfile(v.master, v.file.find(other), p); err == nil {
		t.Fatal("duplicate profile accepted")
	}
	copy := copyStore(t, s)
	v.Close()
	v, err = copy.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	addr := common.HexToAddress(vec.StealthAddress)
	ephemeral := hexutil.MustDecode(vec.EphemeralPublicKey)
	tag := hexutil.MustDecode(vec.ViewTag)[0]
	if ok, err := v.MatchStealth(owner, ephemeral, tag, addr); err != nil || !ok {
		t.Fatal("failed to match SDK transfer after reopen", err)
	}
	if ok, err := v.MatchStealth(owner, ephemeral, tag^1, addr); err != nil || ok {
		t.Fatal("mismatched tag recognized", err)
	}
	key, err := v.StealthKey(owner, ephemeral, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer Wipe(key)
	if hexutil.Encode(crypto.FromECDSA(key)) != vec.StealthPrivateKey {
		t.Fatal("unexpected key after reopen")
	}
}

func TestVerifyRejectsDifferentProfileForHistoricalSignatures(t *testing.T) {
	b, err := os.ReadFile("testdata/recorded-ceilings.hex")
	if err != nil {
		t.Fatal(err)
	}
	data, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	const password = "format vector"
	src := Store{File: filepath.Join(t.TempDir(), "profile vault")}
	if _, err := vaultlock.WriteOutput(src.File, data); err != nil {
		t.Fatal(err)
	}
	v, err := src.Open(password)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.Verify(); err != nil {
		t.Fatal(err)
	}
	replacement, err := stealth.Generate()
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	for _, record := range v.file.Records {
		next := *v.file
		next.Keys = slices.Clone(next.Keys)
		next.Keys[0].Profile = nil
		if err := next.setProfile(v.master, 0, replacement); err != nil {
			t.Fatal(err)
		}
		next.Records = []history.Entry{record}
		plain, err := next.encode(snapshot.MaxSize)
		if err != nil {
			t.Fatal(err)
		}
		data, err := v.header.Seal(v.master, plain, snapshot.MaxSize)
		clear(plain)
		if err != nil {
			t.Fatal(err)
		}
		dest := Store{File: filepath.Join(t.TempDir(), "changed profile")}
		if _, err := vaultlock.WriteOutput(dest.File, data); err != nil {
			t.Fatal(err)
		}
		changed, err := dest.Open(password)
		if err != nil {
			t.Fatal("fixture must pass structural and signature checks", err)
		}
		if page, err := changed.Page(0); err == nil || len(page) != 0 {
			t.Fatalf("displayed entry %d under a different profile", record.ID)
		}
		err = changed.Verify()
		changed.Close()
		if err == nil {
			t.Fatalf("accepted a different profile for entry %d", record.ID)
		}
	}
}
