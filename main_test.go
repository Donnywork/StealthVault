package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/tty"
)

// TestNoNetworkingPackages guards the "no network access" property: the
// vault binary must not link HTTP, TLS, RPC or process-spawning packages.
// (The base "net" package is linked only because github.com/google/uuid,
// used for keystore v3 export IDs, imports it for MAC-address lookup; no
// sockets are opened.)
func TestNoNetworkingPackages(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	forbidden := map[string]bool{
		"net/http": true, "crypto/tls": true, "net/rpc": true, "net/smtp": true,
		"os/exec": true, "github.com/ethereum/go-ethereum/rpc": true,
		"github.com/ethereum/go-ethereum/ethclient": true, "github.com/ethereum/go-ethereum/p2p": true,
	}
	for _, pkg := range strings.Fields(string(out)) {
		if forbidden[pkg] {
			t.Errorf("vault binary depends on %s", pkg)
		}
	}
}

func TestSaveResponse(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	st := &keystore.Store{Dir: filepath.Join(cwd, "vault")}
	response := []byte(`{"result":{"signedTx":"0x01"}}`)
	for _, path := range []string{"relative response.json", filepath.Join(t.TempDir(), "absolute response.json")} {
		dest := path
		if !filepath.IsAbs(path) {
			dest = filepath.Join(cwd, path)
		}
		parent, err := filepath.EvalSymlinks(filepath.Dir(dest))
		if err != nil {
			t.Fatal(err)
		}
		dest = filepath.Join(parent, filepath.Base(dest))
		if got, err := st.WriteOutput(path, response); err != nil || got != dest {
			t.Fatalf("save returned %q, %v; want %q", got, err, dest)
		}
		if got, err := st.WriteOutput(path, []byte("replacement")); !errors.Is(err, os.ErrExist) || got != "" {
			t.Fatalf("second save: path=%q, error=%v", got, err)
		}
		if got, err := os.ReadFile(dest); err != nil || string(got) != string(response) {
			t.Fatalf("saved bytes=%q, error=%v", got, err)
		}
	}
}

func TestHomePathExpansionPreservesTraversal(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"/link/../response.json", "/newdir/"} {
		got, err := parsePath("~" + suffix)
		if want := strings.TrimSuffix(home, "/") + suffix; err != nil || got != want {
			t.Fatalf("parsePath(%q) = %q, %v; want %q", "~"+suffix, got, err, want)
		}
	}
}

func TestRestoreVaultSelectsRestoredDirectoryAfterSuccess(t *testing.T) {
	dir := t.TempDir()
	const password = "test vault password"
	store := &keystore.Store{Dir: filepath.Join(dir, "original")}
	v, err := store.Init(password)
	if err != nil {
		t.Fatal(err)
	}
	s := vaultSession{store: store, vault: v, response: []byte("last response")}
	defer s.lock()
	if _, err := v.NewKey(); err != nil {
		t.Fatal(err)
	}
	savedAccounts := v.Accounts()
	archive := filepath.Join(dir, "backup.lvbackup")
	if err := checkRestoreSource(archive); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing backup: %v", err)
	}
	if err := checkRestoreSource(store.Path()); err == nil {
		t.Fatal("accepted a raw vault file as a restore archive")
	}
	if _, err := v.Backup(archive, password); err != nil {
		t.Fatal(err)
	}
	if err := checkRestoreSource(archive); err != nil {
		t.Fatal(err)
	}
	if _, err := v.NewKey(); err != nil {
		t.Fatal(err)
	}
	originalAccounts := v.Accounts()
	dest := &keystore.Store{Dir: filepath.Join(dir, "nested", "restored")}

	if _, err := s.restoreVault(archive, dest, "wrong password"); err == nil {
		t.Fatal("restored with the wrong password")
	}
	if _, err := os.Stat(dest.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed restore changed the destination: %v", err)
	}
	if s.store != store || s.vault != v || string(s.response) != "last response" {
		t.Fatal("failed restore changed the active session")
	}

	summary, err := s.restoreVault(archive, dest, password)
	if err != nil || summary.Accounts != len(savedAccounts) {
		t.Fatalf("restore summary %v, error %v", summary, err)
	}
	if s.store != dest || s.vault != nil || s.response != nil {
		t.Fatal("restored vault should be selected and locked")
	}
	if menu := s.menu(); !strings.HasPrefix(menu, fmt.Sprintf("Active vault: %q\n[Locked]", dest.Dir)) {
		t.Fatalf("restored vault is missing from menu: %q", menu)
	}
	for _, want := range []struct {
		store *keystore.Store
		count int
	}{
		{store, len(originalAccounts)},
		{dest, len(savedAccounts)},
	} {
		opened, err := want.store.Open(password)
		if err != nil {
			t.Fatalf("open %s: %v", want.store.Dir, err)
		}
		addresses := opened.Accounts()
		opened.Close()
		if !slices.Equal(addresses, originalAccounts[:want.count]) {
			t.Fatalf("unexpected accounts in %s: %v", want.store.Dir, addresses)
		}
	}
}

func TestSessionChecksBeforeFirstPrompt(t *testing.T) {
	dir := t.TempDir()
	st := &keystore.Store{Dir: dir}
	s := vaultSession{store: st}
	// No terminal is attached: these actions must return before printing a prompt.
	if err := os.Mkdir(st.Path(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.action("unlock"); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("unlock with a directory in place of vault.json: %v", err)
	}
	if err := os.Remove(st.Path()); err != nil {
		t.Fatal(err)
	}
	v, err := st.Init("throwaway test password")
	if err != nil {
		t.Fatal(err)
	}
	s.vault = v
	defer s.lock()
	for _, command := range []string{"backup", "sign"} {
		if err := s.action(command); err == nil || !strings.Contains(err.Error(), "import") {
			t.Errorf("%s before adding the first account: %v", command, err)
		}
	}
}

func TestDisplayedPathCanBePastedBack(t *testing.T) {
	for _, name := range []string{"backup file.lvbackup", "café.lvbackup", "a\"b\\c", "space at the end ", "\tfile\n", "~/literal"} {
		for _, format := range []string{"%q", "%+q"} {
			quoted := fmt.Sprintf(format, name)
			path, err := parsePath(quoted)
			if err != nil || path != name {
				t.Errorf("parsePath(%s) = %q, %v; want %q", quoted, path, err, name)
			}
		}
	}
}

func TestFollowUpCommandPreservesSelectedVault(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "café's $vault")
	cmd := vaultCommand("tui", dir)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// Read back the shell arguments without executing the proposed command.
	out, err := exec.Command("sh", "-c", "set -- "+cmd+`; printf '%s\n' "$@"`).Output()
	if want := strings.Join([]string{exe, "tui", "-keystore", dir, ""}, "\n"); err != nil || string(out) != want {
		t.Fatalf("command %q produced arguments %q, %v; want %q", cmd, out, err, want)
	}
}

func TestShellStylePathInput(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  nightly\\ ", "nightly "},
		{"nightly\\  ", "nightly "},
		{" '/Volumes/My Drive/backup.lvbackup' ", "/Volumes/My Drive/backup.lvbackup"},
		{"'Sydney'\\''s backups/'", "Sydney's backups/"},
		{"  today's\\ file  ", "today's file"},
		{"'~/literal'", "~/literal"},
	} {
		if got, err := parsePath(tc.input); err != nil || got != tc.want {
			t.Errorf("parsePath(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
	for _, partial := range []string{"'unterminated", "dangling\\"} {
		if _, err := parsePath(partial); err == nil {
			t.Errorf("accepted incomplete input %q", partial)
		}
	}
}

func TestRecordedResponseSurvivesTerminalFailure(t *testing.T) {
	// A zero-value terminal has no output file. Both delivery and reporting fail.
	s := &vaultSession{t: &tty.TTY{}, response: []byte("saved response")}
	resp := &envelope.Response{ID: "recorded-request", Result: &envelope.SignTransactionResult{Hash: envelope.HexBytes{0xab, 0xcd}}}
	err := s.reportActionError(s.deliverSignedResponse(resp))
	if err == nil || !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("lost terminal failure: %v", err)
	}
	for _, want := range []string{resp.ID, "0xabcd", "history"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("lost %q from recovery instructions: %v", want, err)
		}
	}
}
