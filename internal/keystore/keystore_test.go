package keystore

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gethkeystore "github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const pw = "correct horse battery"

func init() { scryptN = 1 << 10 } // fast tests

func testStore(t *testing.T) *Store {
	t.Helper()
	return &Store{Dir: filepath.Join(t.TempDir(), "LocalVault", "keystore")}
}

func TestWriteNewFileThroughSymlinkParent(t *testing.T) {
	dir := t.TempDir()
	target := t.TempDir()
	child := filepath.Join(target, "child")
	receipts := filepath.Join(target, "receipts")
	for _, subdir := range []string{child, receipts} {
		if err := os.Mkdir(subdir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(child, link); err != nil {
		t.Fatal(err)
	}
	data := []byte("signed response")
	if err := WriteNewFile(link+"/../receipts/response.json", data); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(receipts, "response.json")); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("saved bytes = %q, error = %v", got, err)
	}
}

// newVault creates a vault with n keys and returns the store and addresses.
func newVault(t *testing.T, n int) (*Store, []common.Address) {
	t.Helper()
	s := testStore(t)
	v, err := s.Init(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	var addrs []common.Address
	for range n {
		a, err := v.NewKey()
		if err != nil {
			t.Fatal(err)
		}
		addrs = append(addrs, a)
	}
	return s, addrs
}

// savedAccounts decrypts the addresses in the vault file on disk, without
// taking the vault lock that an open Vault in the test may hold.
func savedAccounts(t *testing.T, s *Store) []common.Address {
	t.Helper()
	f, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	master, err := f.unlock(pw)
	if err != nil {
		t.Fatal(err)
	}
	clear(master)
	return f.addrs
}

func TestCreateListUnlock(t *testing.T) {
	s, addrs := newVault(t, 2)

	for path, want := range map[string]os.FileMode{s.Dir: 0o700, s.Path(): 0o600} {
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != want {
			t.Fatalf("%s: mode %v, %v", path, fi.Mode().Perm(), err)
		}
	}
	if s.PermissionWarning() != "" {
		t.Fatal(s.PermissionWarning())
	}
	if accts := savedAccounts(t, s); len(accts) != 2 || accts[0] != addrs[0] || accts[1] != addrs[1] {
		t.Fatalf("accounts %v", accts)
	}

	v, err := (&Store{Dir: s.Dir}).Open(pw) // a fresh Store reads the saved file
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if accts := v.Accounts(); len(accts) != 2 || accts[0] != addrs[0] || accts[1] != addrs[1] {
		t.Fatalf("unlocked accounts %v", accts)
	}
	data, _ := os.ReadFile(s.Path())
	for _, a := range addrs {
		if bytes.Contains(bytes.ToLower(data), []byte(strings.ToLower(a.Hex()[2:]))) {
			t.Fatal("vault file contains a plaintext address")
		}
		k, err := v.Key(a)
		if err != nil || crypto.PubkeyToAddress(k.PublicKey) != a {
			t.Fatalf("key %s: %v", a.Hex(), err)
		}
		if bytes.Contains(data, []byte(strings.TrimLeft(k.D.Text(16), "0"))) {
			t.Fatal("vault file contains a plaintext private key")
		}
		Wipe(k)
		for _, w := range k.D.Bits() {
			if w != 0 {
				t.Fatal("Wipe did not clear the key")
			}
		}
	}
	if _, err := v.Key(common.HexToAddress("0x2222222222222222222222222222222222222222")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestOpenAndInitErrors(t *testing.T) {
	s, _ := newVault(t, 1)
	if _, err := s.Open("wrong password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("want ErrWrongPassword, got %v", err)
	}
	if _, err := s.Init(pw); err == nil {
		t.Fatal("Init overwrote an existing vault")
	}
	if _, err := testStore(t).Init("short"); err == nil {
		t.Fatal("accepted a short password")
	}
	if _, err := testStore(t).Open(pw); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing vault: %v", err)
	}
}

func TestSwappedEntriesAreDetected(t *testing.T) {
	s, addrs := newVault(t, 2)
	var f file
	data, _ := os.ReadFile(s.Path())
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	f.Keys[0].Key, f.Keys[1].Key = f.Keys[1].Key, f.Keys[0].Key
	data, _ = json.Marshal(f)
	if err := os.WriteFile(s.Path(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := s.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if _, err := v.Key(addrs[0]); err == nil {
		t.Fatal("accepted an entry moved to another address")
	}
}

func TestParseFileRejects(t *testing.T) {
	s, _ := newVault(t, 1)
	good, _ := os.ReadFile(s.Path())
	for name, change := range map[string][2]string{
		"format":        {`"localvault-vault"`, `"other"`},
		"version":       {`"version": 2`, `"version": 3`},
		"version 0":     {`"version": 2`, `"version": 0`},
		"v1":            {`"version": 2`, `"version": 1`},
		"clear address": {`"account":`, `"address":"0x0000000000000000000000000000000000000000", "account":`},
		"huge N":        {`"n": 1024`, `"n": 1073741824`},
		"N not pow2":    {`"n": 1024`, `"n": 1000`},
		"r":             {`"r": 8`, `"r": 1`},
		"unknown key":   {`"version": 2`, `"version": 2, "extra": 1`},
		"not an entry":  {`"keys": [`, `"keys": [1,`},
	} {
		bad := strings.Replace(string(good), change[0], change[1], 1)
		if bad == string(good) {
			t.Fatalf("%s: replacement did not apply", name)
		}
		if _, err := parseFile([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestExportAndReadBackup(t *testing.T) {
	s, addrs := newVault(t, 2)
	v, err := s.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	const exportPW = "export password"

	for _, format := range []string{FormatLocalVault, FormatV3} {
		data, err := v.Export(addrs[1], format, exportPW)
		if err != nil {
			t.Fatal(format, err)
		}
		path := filepath.Join(t.TempDir(), "export.json")
		if err := WriteNewFile(path, data); err != nil {
			t.Fatal(err)
		}
		keys, err := ReadBackup(path, exportPW)
		if err != nil || len(keys) != 1 || crypto.PubkeyToAddress(keys[0].PublicKey) != addrs[1] {
			t.Fatalf("%s: read back %v, %v", format, keys, err)
		}
		if _, err := ReadBackup(path, pw); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("%s: wrong password gave %v", format, err)
		}
		if WriteNewFile(path, data) == nil {
			t.Fatal("WriteNewFile overwrote an existing file")
		}
	}

	// The v3 export is a real geth keystore file.
	data, _ := v.Export(addrs[0], FormatV3, exportPW)
	if k, err := gethkeystore.DecryptKey(data, exportPW); err != nil || k.Address != addrs[0] {
		t.Fatalf("geth cannot read the v3 export: %v", err)
	}
	if _, err := v.Export(addrs[0], "pem", exportPW); err == nil {
		t.Fatal("accepted an unknown format")
	}
	if _, err := v.Export(addrs[0], FormatV3, "short"); err == nil {
		t.Fatal("accepted a short export password")
	}

	// A copy of the whole vault file is a backup of every key.
	keys, err := ReadBackup(s.Path(), pw)
	if err != nil || len(keys) != 2 {
		t.Fatalf("whole-vault backup: %v, %v", keys, err)
	}
}

func TestImport(t *testing.T) {
	src, addrs := newVault(t, 2)
	keys, err := ReadBackup(src.Path(), pw)
	if err != nil {
		t.Fatal(err)
	}

	dst := testStore(t)
	v, err := dst.Init(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.Import(keys[0]); err != nil {
		t.Fatal(err)
	}
	// One duplicate refuses the whole import: nothing new is saved, and the
	// open vault is unchanged too.
	if err := v.Import(keys[1], keys[0]); err == nil {
		t.Fatal("imported a duplicate")
	}
	if accts := savedAccounts(t, dst); len(accts) != 1 || accts[0] != addrs[0] {
		t.Fatalf("after refused import: %v", accts)
	}
	if _, err := v.Key(addrs[1]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("refused key is still in the open vault: %v", err)
	}
}

func TestFailedSaveLeavesUnlockedVaultUnchanged(t *testing.T) {
	s, addrs := newVault(t, 1)
	v, err := s.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	unblock := blockVaultReplacement(t, s)
	failed, err := v.NewKey()
	if err == nil {
		t.Fatal("unexpected successful save")
	}
	if _, err := v.Key(failed); !errors.Is(err, ErrNotFound) {
		t.Fatalf("could access unsaved key: %v", err)
	}
	unblock()
	added, err := v.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if got := savedAccounts(t, s); len(got) != 2 || got[0] != addrs[0] || got[1] != added {
		t.Fatalf("accounts after retry: %v", got)
	}
}

func TestSaveRefusesUnreadableSize(t *testing.T) {
	s, addrs := newVault(t, 1)
	f, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	// Valid encrypted entries throughout, but too many to fit a single vault.
	for len(f.Keys) < 16384 { // exceeds the cap even with compact JSON
		f.Keys = append(f.Keys, f.Keys...)
	}
	if err := s.save(f, os.Rename); err == nil {
		t.Fatal("saved a file larger than the read limit")
	}
	if got := savedAccounts(t, s); len(got) != 1 || got[0] != addrs[0] {
		t.Fatalf("original vault lost after oversized write: %v", got)
	}
}

func TestInitWritesNothingUntilFirstKey(t *testing.T) {
	s := testStore(t)
	v, err := s.Init(pw)
	if err != nil {
		t.Fatal(err)
	}
	v.Close()
	if s.Exists() {
		t.Fatal("an empty vault was written")
	}
}

func TestLock(t *testing.T) {
	s, _ := newVault(t, 1)
	v, err := s.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(pw); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("second Open while locked: %v", err)
	}
	v.Close()
	v, err = s.Open(pw) // released by Close
	if err != nil {
		t.Fatal(err)
	}
	v.Close()
}

func TestDefaultDirEnv(t *testing.T) {
	t.Setenv(EnvDir, "/x/y")
	if d, err := DefaultDir(); err != nil || d != "/x/y" {
		t.Fatalf("%q, %v", d, err)
	}
}

func TestSwappedAccountsAreDetected(t *testing.T) {
	s, addrs := newVault(t, 2)
	f, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	f.Keys[0].Account, f.Keys[1].Account = f.Keys[1].Account, f.Keys[0].Account
	if err := s.save(f, os.Rename); err != nil {
		t.Fatal(err)
	}
	v, err := s.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if _, err := v.Key(addrs[0]); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("accepted a key under another entry's address: %v", err)
	}
}

func TestUnsupportedAndTrailingFilesArePreserved(t *testing.T) {
	s, _ := newVault(t, 1)
	good, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"v1":            []byte(`{"format":"localvault-vault","version":1,"keys":[{"address":"0x0000000000000000000000000000000000000000"}]}`),
		"two vaults":    append(bytes.Clone(good), good...),
		"trailing text": append(bytes.Clone(good), 'x'),
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(s.Path(), data, 0o600); err != nil {
				t.Fatal(err)
			}
			if v, err := s.Open(pw); err == nil {
				v.Close()
				t.Fatal("opened unsupported vault")
			} else if name == "v1" && !strings.Contains(err.Error(), "unsupported LocalVault file version 1") {
				t.Fatal(err)
			}
			if _, err := ReadBackup(s.Path(), pw); err == nil {
				t.Fatal("accepted unsupported backup")
			}
			if got, err := os.ReadFile(s.Path()); err != nil || !bytes.Equal(got, data) {
				t.Fatal("vault file changed", err)
			}
		})
	}
}

func TestBackupRejectsDuplicateAccount(t *testing.T) {
	s, _ := newVault(t, 2)
	f, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	f.Keys[1].Account = f.Keys[0].Account
	if err := s.save(f, os.Rename); err != nil {
		t.Fatal(err)
	}
	if keys, err := ReadBackup(s.Path(), pw); err == nil || keys != nil || !strings.Contains(err.Error(), "duplicate account") {
		t.Fatalf("expected duplicate-account refusal, got %d keys and %v", len(keys), err)
	}
}

// Keep the unlocked vault accessible in memory while forcing its next rename to fail.
func blockVaultReplacement(t *testing.T, st *Store) func() {
	t.Helper()
	path := st.Path()
	original := path + ".original"
	if err := os.Rename(path, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(original, path); err != nil {
			t.Fatal(err)
		}
	}
}
