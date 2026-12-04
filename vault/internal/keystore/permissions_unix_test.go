//go:build darwin || linux

package keystore

import (
	"os"
	"path/filepath"
	"testing"
)

func checkPrivateVault(t *testing.T, file string) {
	t.Helper()
	for path, want := range map[string]os.FileMode{filepath.Dir(file): 0o700, file: 0o600} {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != want {
			t.Fatalf("%s: mode %v, want %v", path, fi.Mode().Perm(), want)
		}
	}
}
