package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/tty"
	"github.com/Donnywork/localvault/internal/vaultlock"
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
		if got, err := vaultlock.WriteOutput(path, response); err != nil || got != dest {
			t.Fatalf("save returned %q, %v; want %q", got, err, dest)
		}
		if _, err := vaultlock.WriteOutput(dest, []byte("replacement")); !errors.Is(err, os.ErrExist) {
			t.Fatalf("second save: %v", err)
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

func TestInvalidVaultLeavesSelectedFileAndBackupAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vault")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(filepath.Base(path)))
	backup := filepath.Join(dir, fmt.Sprintf(".lvsave-%x-backup", sum[:8]))
	if err := os.WriteFile(backup, []byte("saved copy"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, run := range []func() error{
		func() error { return cmdNew([]string{"-vault", path}) },
		func() error { return cmdVerify([]string{path}) },
	} {
		if err := run(); err == nil || !strings.Contains(err.Error(), "reading vault header") {
			t.Fatalf("expected invalid header before password prompt, got %v", err)
		}
		after, err := os.Stat(path)
		if err != nil || !os.SameFile(before, after) || after.Size() != 0 {
			t.Fatalf("changed the existing empty file: %v", err)
		}
		if got := string(readBytes(t, backup)); got != "saved copy" {
			t.Fatalf("changed backup to %q", got)
		}
	}
}

func TestSessionChecksBeforeFirstPrompt(t *testing.T) {
	dir := t.TempDir()
	st := &keystore.Store{File: filepath.Join(dir, "selected file")}
	s := vaultSession{Session: core.Session{Store: st}}
	// No terminal is attached: these actions must return before printing a prompt.
	if err := os.Mkdir(st.File, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.action("unlock"); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("unlock with a directory in place of vault.json: %v", err)
	}
	if err := os.Remove(st.File); err != nil {
		t.Fatal(err)
	}
	l, err := st.Acquire(true)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	v, err := l.Unlock("throwaway test password")
	if err != nil {
		t.Fatal(err)
	}
	s.Vault = v
	defer s.lock()
	for _, command := range []string{"config", "sign"} {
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

// An empty shell variable passed as -vault must never select another vault.
func TestExplicitEmptyVault(t *testing.T) {
	t.Setenv(keystore.EnvFile, filepath.Join(t.TempDir(), "personal.lvault"))
	for _, name := range []string{"inspect", "new", "sign"} {
		if st, _, err := commonFlags(name, []string{"-vault="}, nil); st != nil || !errors.Is(err, errUsage) {
			t.Errorf("%s -vault=: store %v, err %v", name, st, err)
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
	if want := strings.Join([]string{exe, "tui", "-vault", dir, ""}, "\n"); err != nil || string(out) != want {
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
