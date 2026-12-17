package keystore

import (
	"bytes"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/vaultlock"
	gethkeystore "github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const pw = "correct horse battery"

func init() { scryptN = 1 << 10 } // fast tests

func testStore(t *testing.T) *Store {
	t.Helper()
	return &Store{File: defaultPath(t.TempDir())}
}

func TestWriteOutputThroughSymlinkParent(t *testing.T) {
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
	// Win32 normalizes ".." before following directory links.
	output := link + "/../receipts/response.json"
	if runtime.GOOS == "windows" {
		output = filepath.Join(link, "response.json")
		receipts = child
	}
	if _, err := vaultlock.WriteOutput(output, data); err != nil {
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

func (s *Store) Init(password string) (*Vault, error) {
	l, err := s.Acquire(true)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	if l.Exists() {
		return nil, errors.New("vault exists")
	}
	return l.Unlock(password)
}
func (s *Store) Open(password string) (*Vault, error) {
	l, err := s.Acquire(false)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	return l.Unlock(password)
}
func readKey(path, password string) (*ecdsa.PrivateKey, error) {
	source, err := InspectKey(path)
	if err != nil {
		return nil, err
	}
	return source.Decrypt(password)
}

func copyStore(t *testing.T, s *Store) *Store {
	t.Helper()
	dest := &Store{File: filepath.Join(t.TempDir(), "renamed copy.lvault")}
	b, err := os.ReadFile(s.File)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vaultlock.WriteOutput(dest.File, b); err != nil {
		t.Fatal(err)
	}
	return dest
}
func savedAccounts(t *testing.T, s *Store) []common.Address {
	t.Helper()
	v, err := copyStore(t, s).Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	return v.Accounts()
}
func TestCreateListUnlock(t *testing.T) {
	s, addrs := newVault(t, 2)

	checkPrivateVault(t, s.File)
	if accts := savedAccounts(t, s); len(accts) != 2 || accts[0] != addrs[0] || accts[1] != addrs[1] {
		t.Fatalf("accounts %v", accts)
	}

	v, err := (&Store{File: s.File}).Open(pw) // a fresh Store reads the saved file
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if accts := v.Accounts(); len(accts) != 2 || accts[0] != addrs[0] || accts[1] != addrs[1] {
		t.Fatalf("unlocked accounts %v", accts)
	}
	data, _ := os.ReadFile(s.File)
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

func TestExportAndReadSingleKey(t *testing.T) {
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
		if _, err := vaultlock.WriteOutput(path, data); err != nil {
			t.Fatal(err)
		}
		key, err := readKey(path, exportPW)
		if err != nil || key == nil || crypto.PubkeyToAddress(key.PublicKey) != addrs[1] {
			t.Fatalf("%s: read back %v, %v", format, key, err)
		}
		if _, err := readKey(path, pw); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("%s: wrong password gave %v", format, err)
		}
		if _, err := vaultlock.WriteOutput(path, data); err == nil {
			t.Fatal("WriteOutput overwrote an existing file")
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

	if _, err := InspectKey(s.File); err == nil || !strings.Contains(err.Error(), "-vault FILE") {
		t.Fatal(err)
	}
}
func TestImport(t *testing.T) {
	src, addrs := newVault(t, 2)
	original, err := src.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer original.Close()
	var keys []*ecdsa.PrivateKey
	for _, addr := range addrs {
		k, err := original.Key(addr)
		if err != nil {
			t.Fatal(err)
		}
		defer Wipe(k)
		keys = append(keys, k)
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
	original := vaultlock.BeforeRename
	t.Cleanup(func() { vaultlock.BeforeRename = original })
	vaultlock.BeforeRename = func() error { return errors.New("temporary storage failure") }
	failed, err := v.NewKey()
	if err == nil {
		t.Fatal("unexpected successful save")
	}
	if _, err := v.Key(failed); !errors.Is(err, ErrNotFound) {
		t.Fatalf("could access unsaved key: %v", err)
	}
	vaultlock.BeforeRename = original
	added, err := v.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if got := savedAccounts(t, s); len(got) != 2 || got[0] != addrs[0] || got[1] != added {
		t.Fatalf("accounts after retry: %v", got)
	}
}

func TestInitWritesNothingUntilFirstKey(t *testing.T) {
	s := testStore(t)
	v, err := s.Init(pw)
	if err != nil {
		t.Fatal(err)
	}
	v.Close()
	if _, err := os.Stat(s.File); !errors.Is(err, os.ErrNotExist) {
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

func TestDefaultFileEnv(t *testing.T) {
	t.Setenv(EnvFile, "/x/y")
	t.Setenv(legacyEnvFile, "/old")
	if d, err := DefaultFile(); err != nil || d != "/x/y" {
		t.Fatalf("%q, %v", d, err)
	}
}

func TestDefaultFileRejectsRenamedEnv(t *testing.T) {
	t.Setenv(EnvFile, "")
	t.Setenv(legacyEnvFile, "/old/personal.lvault")
	if d, err := DefaultFile(); err == nil || d != "" || !strings.Contains(err.Error(), "renamed to "+EnvFile) {
		t.Fatalf("%q, %v", d, err)
	}
}

func testConfigDir(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AppData", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv(EnvFile, "")
	t.Setenv(legacyEnvFile, "")
	t.Setenv("LOCALVAULT_KEYSTORE", "")
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return base
}

func TestDefaultFileAfterUpgrade(t *testing.T) {
	base := testConfigDir(t)
	oldDir := filepath.Join(base, "LocalVault", "keystore")
	if err := os.MkdirAll(oldDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "vault.json"), []byte("old vault"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := DefaultFile(); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q", filepath.Join(oldDir, "vault.json"))) || !strings.Contains(err.Error(), "-format v3") {
		t.Fatalf("missing upgrade guidance: %v", err)
	}
	newPath := filepath.Join(base, "StealthVault", "personal.lvault")
	if err := os.MkdirAll(filepath.Dir(newPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("chosen vault"), 0600); err != nil {
		t.Fatal(err)
	}
	if path, err := DefaultFile(); err != nil || path != newPath {
		t.Fatalf("existing default: %q %v", path, err)
	}
	t.Setenv("LOCALVAULT_KEYSTORE", filepath.Join(base, "other"))
	if _, err := DefaultFile(); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q", filepath.Join(base, "other", "vault.json"))) {
		t.Fatalf("ignored previous override: %v", err)
	}
	t.Setenv(EnvFile, "selected.lvault")
	if path, err := DefaultFile(); err != nil || path != "selected.lvault" {
		t.Fatalf("explicit selection: %q %v", path, err)
	}
}

func TestAmbiguousNativeExportIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "renamed.json")
	if err := os.WriteFile(path, []byte(`{"format":"localvault-vault","version":3,"keys":[{}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if key, err := InspectKey(path); key != nil || err == nil || !strings.Contains(err.Error(), "Web3 v3") {
		t.Fatal(key, err)
	}
}

func TestDefaultFileMovesOnlyTheSavedVault(t *testing.T) {
	base := testConfigDir(t)
	old := filepath.Join(base, "LocalVault", "personal.lvault")
	path := filepath.Join(base, "StealthVault", "personal.lvault")
	requireDefault := func(want string, cause error) {
		t.Helper()
		if got, err := DefaultFile(); got != want || !errors.Is(err, cause) {
			t.Fatalf("default = %q, %v, want %q, %v", got, err, want, cause)
		}
	}
	requireDefault(path, nil)
	v, err := (&Store{File: old}).Init(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	requireDefault("", vaultlock.ErrBusy) // older app still in setup
	addr, err := v.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	requireDefault("", vaultlock.ErrBusy)
	v.Close()
	unrelated := filepath.Join(filepath.Dir(old), "other.lvault")
	if err := os.WriteFile(unrelated, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvFile, old)
	requireDefault(old, nil)
	t.Setenv(EnvFile, "")
	// A handle-based Stat captures the file ID before the rename on Windows.
	f, err := os.Open(old)
	if err != nil {
		t.Fatal(err)
	}
	original, err := f.Stat()
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	reserved, err := vaultlock.Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer reserved.Close()
	requireDefault("", vaultlock.ErrBusy)
	reserved.Close()
	requireDefault(path, nil)
	requireDefault(path, nil)
	if moved, err := os.Stat(path); err != nil || !os.SameFile(original, moved) {
		t.Fatal("vault was not renamed in place", err)
	}
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		t.Fatal("old default left behind", err)
	}
	if data, err := os.ReadFile(unrelated); err != nil || string(data) != "other" {
		t.Fatal("changed unrelated file", err)
	}
	if got := savedAccounts(t, &Store{File: path}); len(got) != 1 || got[0] != addr {
		t.Fatal("unexpected migrated accounts", got)
	}
}

func TestDefaultFileDoesNotGuessOrOverwrite(t *testing.T) {
	base := testConfigDir(t)
	old, path := previousPath(base), defaultPath(base)
	if err := os.MkdirAll(filepath.Dir(old), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := DefaultFile(); got != "" || err == nil {
		t.Fatal("offered setup over damaged vault", got, err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("moved damaged file", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("chosen"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := DefaultFile(); got != "" || err == nil || !strings.Contains(err.Error(), "-vault FILE") {
		t.Fatal("did not require explicit selection", got, err)
	}
	for name, want := range map[string]string{old: "damaged", path: "chosen"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != want {
			t.Fatal("changed existing file", name, err)
		}
	}
}
