//go:build !nogui && !server

package gui

import (
	"context"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Donnywork/localvault/internal/chromereg"
	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/keystore"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed testdata/window.js
var windowProbe string

// A system webview needs the initial OS thread. Re-exec the test binary with
// its own test-only asset handler, disposable vault and single-instance ID.
func TestMain(m *testing.M) {
	if dir := os.Getenv("SVAULT_WINDOW_TEST_CHILD"); dir != "" {
		runtime.LockOSThread()
		if err := runProbe(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestNativeWindow(t *testing.T) {
	if os.Getenv("SVAULT_TEST_WINDOW") != "1" {
		t.Skip("needs a desktop session")
	}
	dir := t.TempDir()
	if runtime.GOOS != "windows" {
		runDir, err := os.MkdirTemp("/tmp", "sv-window-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(runDir) })
		t.Setenv("XDG_RUNTIME_DIR", runDir)
	}
	fixture, err := os.ReadFile("../keystore/testdata/snapshot-v1.hex")
	if err != nil {
		t.Fatal(err)
	}
	vault, err := hex.DecodeString(strings.TrimSpace(string(fixture)))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "test.lvault"), vault, 0600); err != nil {
		t.Fatal(err)
	}
	c, owner := fixtureClient(t)
	c.api.Close()
	if err := os.WriteFile(filepath.Join(dir, "request.json"), txRequest(t, "window-review", owner, 21000), 0600); err != nil {
		t.Fatal(err)
	}
	_, payment := paymentRequest(t, paymentRequests(t)["USDC"], owner.Hex())
	if err := os.WriteFile(filepath.Join(dir, "payment.json"), payment, 0600); err != nil {
		t.Fatal(err)
	}
	// Each process starts and shuts down its own webview. Time spent in the
	// full review must not consume the deadline for reopening the vault.
	runWindowPhase(t, dir, "full")
	runWindowPhase(t, dir, "reopen")
}

func runWindowPhase(t *testing.T, dir, phase string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(cmd.Environ(), "SVAULT_WINDOW_TEST_CHILD="+dir, "SVAULT_WINDOW_TEST_PHASE="+phase)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	t.Logf("native window %s took %s", phase, time.Since(start).Round(time.Millisecond))
	if err != nil || !strings.Contains(string(out), "window checks passed") {
		t.Fatalf("native window %s: %v (%v)\n%s", phase, err, ctx.Err(), out)
	}
}

func runProbe(dir string) error {
	file := "test.lvault"
	if os.Getenv("SVAULT_WINDOW_TEST_PHASE") == "reopen" {
		file = "new.lvault"
	}
	api := New(&core.Session{Store: &keystore.Store{File: filepath.Join(dir, file)}})
	defer api.Close()
	api.appearanceFile = filepath.Join(dir, "appearance")
	api.registerChrome = testRegistration(filepath.Join(dir, chromereg.HostName+".json"))
	local := desktopHandler(api)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := time.Now()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(os.Stderr, time.Since(started).Round(time.Millisecond), r.Method, r.URL.Path)
		switch r.URL.Path {
		case "/app.js":
			local.ServeHTTP(w, r)
			io.WriteString(w, "\n"+windowProbe)
		case "/test-phase":
			io.WriteString(w, os.Getenv("SVAULT_WINDOW_TEST_PHASE"))
		case "/test-request":
			http.ServeFile(w, r, filepath.Join(dir, "request.json"))
		case "/test-payment":
			body, err := os.ReadFile(filepath.Join(dir, "payment.json"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			go api.browserRequest(ctx, body)
			w.WriteHeader(http.StatusNoContent)
		case "/test-result":
			body, _ := io.ReadAll(io.LimitReader(r.Body, 1024))
			if string(body) == "ok" {
				fmt.Println("window checks passed")
			} else {
				fmt.Fprintln(os.Stderr, "window check failed:", string(body))
			}
			// Let the webview finish the result request without synchronously
			// waiting for the UI thread to tear down that same webview.
			w.WriteHeader(http.StatusNoContent)
			application.InvokeAsync(application.Get().Quit)
		default:
			local.ServeHTTP(w, r)
		}
	})
	return runWindow(api, handler, fmt.Sprintf("com.donnywork.stealthvault.test%d", os.Getpid()))
}
