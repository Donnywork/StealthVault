package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The static terminal binary must never acquire a webview, network client or
// process launcher. The desktop webview uses an in-process HTTP handler.
func TestNoNetworkingPackages(t *testing.T) {
	forbidden := map[string]bool{
		"net/http": true, "crypto/tls": true, "net/rpc": true, "net/smtp": true,
		"os/exec": true, "github.com/ethereum/go-ethereum/rpc": true,
		"github.com/ethereum/go-ethereum/ethclient": true, "github.com/ethereum/go-ethereum/p2p": true,
	}
	t.Setenv("CGO_ENABLED", "0")
	out, err := exec.Command("go", "list", "-deps", "-tags", "nogui", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if forbidden[pkg] {
			t.Errorf("terminal binary depends on %s", pkg)
		}
	}
}

func TestBuildModes(t *testing.T) {
	for _, tc := range []struct {
		name, tags string
		noArgsCode int
		noArgsText string
	}{
		{"desktop", "production,gtk3", 1, "external Wails development servers are disabled"},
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
			cmd := exec.Command(bin)
			if tc.name == "desktop" {
				// Exercise no-argument desktop dispatch without opening a window on CI.
				cmd.Env = append(cmd.Environ(), "FRONTEND_DEVSERVER_URL=disabled")
			}
			out, err := cmd.CombinedOutput()
			var status *exec.ExitError
			if !errors.As(err, &status) || status.ExitCode() != tc.noArgsCode || !strings.Contains(string(out), tc.noArgsText) {
				t.Fatalf("no arguments: %q, %v", out, err)
			}
		})
	}
}
