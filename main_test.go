package main

import (
	"os/exec"
	"strings"
	"testing"
)

// TestNoNetworkingPackages guards the "no network access" property: the
// vault binary must not link HTTP, TLS, RPC or process-spawning packages.
// (The base "net" package is linked only because github.com/google/uuid,
// used for keystore v3 export IDs, imports it for MAC-address lookup; no
// sockets are opened.)
func TestNoNetworkingPackages(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Skipf("go list unavailable: %v", err)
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
