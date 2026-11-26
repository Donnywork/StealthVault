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

func TestCreateListUnlock(t *testing.T) {
	s := testStore(t)
	if accts, err := s.Accounts(); err != nil || len(accts) != 0 {
		t.Fatalf("empty store: %v, %v", accts, err)
	}
	s, addrs := newVault(t, 2)

	for path, want := range map[string]os.FileMode{s.Dir: 0o700, s.Path(): 0o600} {
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != want {
			t.Fatalf("%s: mode %v, %v", path, fi.Mode().Perm(), err)
		}
	}
	if s.PermissionWarning() != "" {
		t.Fatal(s.PermissionWarning())
	}
	if accts, err := s.Accounts(); err != nil || len(accts) != 2 || accts[0] != addrs[0] || accts[1] != addrs[1] {
		t.Fatalf("accounts %v, %v", accts, err)
	}

	v, err := (&Store{Dir: s.Dir}).Open(pw) // a fresh Store reads the saved file
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	data, _ := os.ReadFile(s.Path())
	for _, a := range addrs {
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
		"format":       {`"localvault-vault"`, `"other"`},
		"version":      {`"version": 1`, `"version": 2`},
		"huge N":       {`"n": 1024`, `"n": 1073741824`},
		"N not pow2":   {`"n": 1024`, `"n": 1000`},
		"r":            {`"r": 8`, `"r": 1`},
		"unknown key":  {`"version": 1`, `"version": 1, "extra": 1`},
		"not an entry": {`"keys": [`, `"keys": [1,`},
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
	if accts, _ := dst.Accounts(); len(accts) != 1 || accts[0] != addrs[0] {
		t.Fatalf("after refused import: %v", accts)
	}
	if _, err := v.Key(addrs[1]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("refused key is still in the open vault: %v", err)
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
