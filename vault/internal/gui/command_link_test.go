//go:build darwin && !nogui && !server

package gui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallCommandLink(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "StealthVault.app", "Contents", "MacOS", "svault")
	link := filepath.Join(dir, ".local", "bin", "svault")
	for i := 0; i < 2; i++ {
		if err := installCommandLink(link, exe); err != nil {
			t.Fatal(err)
		}
	}
	if dest, err := os.Readlink(link); err != nil || dest != exe {
		t.Fatal(dest, err)
	}
	if err := installCommandLink(link, filepath.Join(dir, "other")); err == nil {
		t.Fatal("replaced an existing link")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(link, []byte("existing program"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := installCommandLink(link, exe); err == nil {
		t.Fatal("overwrote an existing command")
	}
}
