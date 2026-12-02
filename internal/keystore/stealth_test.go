package keystore

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Donnywork/localvault/internal/stealth"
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
	archive := filepath.Join(t.TempDir(), "profiles.lvbackup")
	if _, err := v.Backup(archive, pw); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadArchive(archive, pw, ""); err != nil {
		t.Fatal(err)
	}
	restore := testStore(t)
	if _, err := ReadArchive(archive, pw, restore.Dir); err != nil {
		t.Fatal(err)
	}
	check(restore)

	source, err := InspectBackup(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := source.Decrypt(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer accounts.Close()
	destination := testStore(t)
	d, err := destination.Init(pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.ImportBackup(accounts); err != nil {
		t.Fatal(err)
	}
	d.Close()
	check(destination)
	for _, format := range []string{FormatV3, FormatLocalVault} {
		key, err := v.Export(account, format, pw)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "account.json")
		if err := WriteNewFile(path, key); err != nil {
			t.Fatal(err)
		}
		source, err := InspectBackup(path)
		if err != nil {
			t.Fatal(err)
		}
		export, err := source.Decrypt(pw)
		if err != nil {
			t.Fatal(err)
		}
		export.Close()
		if len(export.profiles) != 0 {
			t.Fatal("single-key export exposed a stealth profile")
		}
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
		if err := st.save(v.file, os.Rename); err != nil {
			t.Fatal(err)
		}
		v.Close()
		if _, err := st.Open(pw); err == nil {
			t.Fatal("unauthenticated stealth profile accepted")
		}
		source, err := InspectBackup(st.Path())
		if err == nil {
			if _, err := source.Decrypt(pw); err == nil {
				t.Fatal("import accepted unauthenticated profile")
			}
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
	if err := v.ImportBackup(&ImportData{Keys: []*ecdsa.PrivateKey{ownerKey}, profiles: map[common.Address]*stealth.Profile{owner: p}}); err != nil {
		t.Fatal(err)
	}
	otherKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	defer Wipe(otherKey)
	other := crypto.PubkeyToAddress(otherKey.PublicKey)
	if err := v.ImportBackup(&ImportData{Keys: []*ecdsa.PrivateKey{otherKey}, profiles: map[common.Address]*stealth.Profile{other: p}}); err == nil || v.Has(other) {
		t.Fatal("duplicate profile was imported or changed existing state")
	}
	v.Close()
	v, err = s.Open(pw)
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
