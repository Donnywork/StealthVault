package tty

import (
	"bytes"
	"context"
	"debug/pe"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

var releaseDir = flag.String("windows-release", "", "directory containing the P5 release binaries")

func TestWindowsRelease(t *testing.T) {
	if *releaseDir == "" {
		t.Skip("pass -windows-release to exercise the packaged binaries")
	}
	if os.Args[len(os.Args)-1] == "launcher-console" {
		exerciseLauncherConsole(t, *releaseDir)
		return
	}
	dir := t.TempDir()
	desktop := filepath.Join(dir, "portable vault.exe")
	data, err := os.ReadFile(filepath.Join(*releaseDir, "svault.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, data, 0600); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(dir, "portable vault.com")
	terminal := filepath.Join(*releaseDir, "svault-nogui.exe")
	checkSubsystem(t, desktop, pe.IMAGE_SUBSYSTEM_WINDOWS_GUI)
	checkSubsystem(t, terminal, pe.IMAGE_SUBSYSTEM_WINDOWS_CUI)
	for _, bin := range []string{desktop, launcher, terminal} {
		if out, err := exec.Command(bin, "version").CombinedOutput(); err != nil || string(out) != "svault windows-ci\n" {
			t.Fatalf("version via %s: %q, %v", bin, out, err)
		}
	}
	checkSubsystem(t, launcher, pe.IMAGE_SUBSYSTEM_WINDOWS_CUI)
	const badCommand = "unknown command with spaces"
	cmd := exec.Command(launcher, badCommand)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || len(out) != 0 || !strings.Contains(stderr.String(), badCommand) {
		t.Fatalf("usage via launcher: stdout %q, stderr %q, %v", out, stderr.String(), err)
	}
	cmd = exec.Command(launcher, "inspect", "-")
	cmd.Stdin = strings.NewReader("{")
	if out, err := cmd.CombinedOutput(); !errors.As(err, &exit) || !strings.Contains(string(out), "unexpected") {
		t.Fatalf("inspect redirected stdin: %q, %v", out, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd = exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsRelease$", "-windows-release", dir, "--", "launcher-console")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("launcher in a private console: %s, %v", out, err)
	}
}

func checkSubsystem(t *testing.T, path string, want uint16) {
	t.Helper()
	image, err := pe.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	var got uint16
	switch h := image.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		got = h.Subsystem
	case *pe.OptionalHeader64:
		got = h.Subsystem
	default:
		t.Fatalf("%s has no PE optional header", path)
	}
	if got != want {
		t.Errorf("%s: subsystem %d, want %d", path, got, want)
	}
}

func exerciseLauncherConsole(t *testing.T, dir string) {
	input := openTestDevice(t, "CONIN$")
	output := openTestDevice(t, "CONOUT$")
	mode := consoleMode(t, input)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "portable vault.com"), "tui", "-vault", filepath.Join(dir, "temporary test vault"))
	cmd.Stdin = strings.NewReader("quit\r\n")
	var redirected bytes.Buffer
	cmd.Stdout, cmd.Stderr = &redirected, &redirected
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for !strings.Contains(consoleText(t, output), "[Locked]") {
		select {
		case err := <-done:
			t.Fatalf("TUI exited before the console prompt: %q, %v", redirected.String(), err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	sendText(t, input, "q\r")
	if err := <-done; err != nil || redirected.Len() != 0 {
		t.Fatalf("quit via console: %q, %v", redirected.String(), err)
	}
	if consoleMode(t, input) != mode {
		t.Fatal("TUI left the console input mode changed")
	}
}
