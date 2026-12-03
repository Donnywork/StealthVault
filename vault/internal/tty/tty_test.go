package tty

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyToRemoteTerminal(t *testing.T) {
	t.Setenv("SSH_TTY", "/dev/pts/1")
	path := filepath.Join(t.TempDir(), "terminal-output")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	terminal := TTY{f: f}
	response := []byte(`{"result":{"signedTx":"0x01"}}`)
	confirmed, err := terminal.Copy(response)
	closeErr := f.Close()
	if err != nil || closeErr != nil || confirmed {
		t.Fatalf("OSC 52 delivery: confirmed=%t, write=%v, close=%v", confirmed, err, closeErr)
	}
	got, err := os.ReadFile(path)
	want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString(response) + "\x07"
	if err != nil || string(got) != want {
		t.Fatalf("terminal output = %q, error = %v", got, err)
	}
	if confirmed, err := terminal.Copy(response); confirmed || err == nil {
		t.Fatalf("closed terminal: confirmed=%t, error=%v", confirmed, err)
	}
}

func TestApprovalCode(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		c, err := newApprovalCode()
		if err != nil || len(c) != 4 || strings.Trim(c, codeAlphabet) != "" {
			t.Fatalf("bad code %q, %v", c, err)
		}
		seen[c] = true
	}
	if len(seen) < 40 {
		t.Fatalf("codes are not random: %d distinct of 50", len(seen))
	}
}
