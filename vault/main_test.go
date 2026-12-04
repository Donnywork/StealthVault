package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestNoNetworkingPackages guards the "no network access" property: the
// binary must not link HTTP, TLS, RPC or process-spawning packages.
// (The base "net" package is linked only because github.com/google/uuid,
// used for keystore v3 export IDs, imports it for MAC-address lookup; no
// sockets are opened.)
func TestNoNetworkingPackages(t *testing.T) {
	forbidden := map[string]bool{
		"net/http": true, "crypto/tls": true, "net/rpc": true, "net/smtp": true,
		"os/exec": true, "github.com/ethereum/go-ethereum/rpc": true,
		"github.com/ethereum/go-ethereum/ethclient": true, "github.com/ethereum/go-ethereum/p2p": true,
	}
	// Keep guarding the desktop build too while its window is a stub.
	for _, tags := range []string{"production", "nogui"} {
		t.Run(tags, func(t *testing.T) {
			if tags == "nogui" {
				t.Setenv("CGO_ENABLED", "0")
			}
			out, err := exec.Command("go", "list", "-deps", "-tags", tags, ".").CombinedOutput()
			if err != nil {
				t.Fatalf("go list -deps: %v\n%s", err, out)
			}
			for _, pkg := range strings.Fields(string(out)) {
				if forbidden[pkg] {
					t.Errorf("vault binary depends on %s", pkg)
				}
			}
		})
	}
}

func TestBuildModes(t *testing.T) {
	for _, tc := range []struct {
		name, tags string
		noArgsCode int
		noArgsText string
	}{
		{"desktop", "production", 1, "svault tui"},
		{"terminal", "nogui", 2, "Usage:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "svault")
			if runtime.GOOS == "windows" {
				bin += ".exe"
			}
			build := exec.Command("go", "build", "-tags", tc.tags, "-ldflags", "-X main.version=p2-test", "-o", bin, ".")
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			for _, arg := range []string{"version", "-version", "--version"} {
				if out, err := exec.Command(bin, arg).CombinedOutput(); err != nil || string(out) != "svault p2-test\n" {
					t.Fatalf("%s: %q, %v", arg, out, err)
				}
			}
			out, err := exec.Command(bin).CombinedOutput()
			var status *exec.ExitError
			if !errors.As(err, &status) || status.ExitCode() != tc.noArgsCode || !strings.Contains(string(out), tc.noArgsText) {
				t.Fatalf("no arguments: %q, %v", out, err)
			}
		})
	}
}
