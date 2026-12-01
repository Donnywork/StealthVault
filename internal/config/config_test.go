package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/signer"
)

// write creates <new temp dir>/config.json and returns the directory.
func write(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil { // WriteFile's mode is subject to umask
		t.Fatal(err)
	}
	return dir
}

func TestLoadDefaults(t *testing.T) {
	lim, err := Load(t.TempDir())
	if err != nil || lim.MaxGas != 100_000 || lim.MaxFeePerGas.Cmp(signer.DefaultLimits().MaxFeePerGas) != 0 {
		t.Fatalf("missing file: %+v, %v", lim, err)
	}
	lim, err = Load(write(t, `{}`, 0o600))
	if err != nil || lim.MaxGas != 100_000 {
		t.Fatalf("empty object: %+v, %v", lim, err)
	}
}

func TestLoadValues(t *testing.T) {
	lim, err := Load(write(t, `{"maxGas": 200000, "maxFeePerGasGwei": 50}`+"\n", 0o644))
	if err != nil {
		t.Fatal(err)
	}
	if lim.MaxGas != 200_000 || lim.MaxFeePerGas.String() != "50000000000" {
		t.Fatalf("got %+v", lim)
	}
	// Only one key set: the other keeps its default.
	lim, err = Load(write(t, `{"maxFeePerGasGwei": 5}`, 0o600))
	if err != nil || lim.MaxGas != 100_000 || lim.MaxFeePerGas.String() != "5000000000" {
		t.Fatalf("got %+v, %v", lim, err)
	}
	// A trailing slash on the keystore path finds the same file.
	dir := write(t, `{"maxGas": 30000}`, 0o600)
	if lim, err := Load(dir + "/"); err != nil || lim.MaxGas != 30_000 {
		t.Fatalf("trailing slash: %+v, %v", lim, err)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]string{
		"unknown key":    `{"maxgas": 200000}`,
		"maxGas too low": `{"maxGas": 20999}`,
		"zero fee":       `{"maxFeePerGasGwei": 0}`,
		"negative":       `{"maxGas": -1}`,
		"decimal":        `{"maxFeePerGasGwei": 1.5}`,
		"string":         `{"maxGas": "200000"}`,
		"not json":       `maxGas=200000`,
		"trailing data":  `{} {}`,
		"trailing brace": `{"maxGas": 30000} }`,
		"null":           `null`,
		"array":          `[]`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if lim, err := Load(write(t, content, 0o600)); err == nil {
				t.Fatalf("accepted %q: %+v", content, lim)
			}
		})
	}
}

func TestLoadRejectsWritableByOthers(t *testing.T) {
	for _, mode := range []os.FileMode{0o620, 0o602, 0o666} {
		if _, err := Load(write(t, `{}`, mode)); err == nil {
			t.Fatalf("accepted mode %v", mode)
		}
	}
}

func TestSet(t *testing.T) {
	dir := write(t, `{"maxFeePerGasGwei": 20}`, 0o600)
	cur, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Set(dir, cur, "maxGas", 150_000); err != nil {
		t.Fatal(err)
	}
	lim, err := Load(dir)
	if err != nil || lim.MaxGas != 150_000 || lim.MaxFeePerGas.String() != "20000000000" {
		t.Fatalf("after set: %+v, %v", lim, err)
	}
	fi, err := os.Stat(Path(dir))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", fi.Mode(), err)
	}
	// A missing file is created with only the changed setting.
	empty := t.TempDir()
	if err := Set(empty, signer.DefaultLimits(), "maxFeePerGasGwei", 80); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(Path(empty)); string(data) != "{\"maxFeePerGasGwei\":80}\n" {
		t.Fatalf("new file %q", data)
	}
}

func TestSetRejects(t *testing.T) {
	dir := write(t, `{"maxGas": 30000}`, 0o600)
	for key, v := range map[string]uint64{"maxGas": 20_999, "maxFeePerGasGwei": 0, "maxgas": 50_000} {
		if err := Set(dir, signer.DefaultLimits(), key, v); err == nil {
			t.Errorf("accepted %s=%d", key, v)
		}
	}
	if lim, err := Load(dir); err != nil || lim.MaxGas != 30_000 {
		t.Fatalf("file changed: %+v, %v", lim, err)
	}
	if err := Set(write(t, `{}`, 0o666), signer.DefaultLimits(), "maxGas", 50_000); err == nil {
		t.Fatal("edited a file writable by others")
	}
}

func TestConcurrentApprovals(t *testing.T) {
	dir := t.TempDir()
	reviewed := signer.DefaultLimits()
	start := make(chan struct{})
	results := make(chan error, 2)
	for key, value := range map[string]uint64{"maxGas": 200_000, "maxFeePerGasGwei": 100} {
		go func() {
			<-start
			results <- Set(dir, reviewed, key, value)
		}()
	}
	close(start)
	saved := 0
	for range 2 {
		err := <-results
		if err == nil {
			saved++
		} else if !strings.Contains(err.Error(), "limits changed during approval") {
			t.Fatal(err)
		}
	}
	lim, err := Load(dir)
	if saved != 1 || err != nil || lim.MaxGas*lim.MaxFeePerGas.Uint64() != 10_000_000_000_000_000 {
		t.Fatalf("expected exactly one approved 0.01 ETH ceiling, got %d saves, limits %+v, error %v", saved, lim, err)
	}
}
