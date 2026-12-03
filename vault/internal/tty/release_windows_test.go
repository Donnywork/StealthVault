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
	if mode := os.Args[len(os.Args)-1]; mode == "quit" || mode == "interrupt" {
		exerciseLauncherConsole(t, *releaseDir, mode)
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
	// A valid envelope with an unknown method distinguishes these pipe bytes
	// from an empty input or interactive paste.
	cmd.Stdin = strings.NewReader(`{"v":1,"id":"pipe","method":"unknown","params":{}}`)
	if out, err := cmd.CombinedOutput(); !errors.As(err, &exit) || exit.ExitCode() != 3 || !strings.Contains(string(out), "unknown or unsupported method") {
		t.Fatalf("inspect redirected stdin: %q, %v", out, err)
	}

	for _, how := range []string{"quit", "interrupt"} {
		t.Run(how, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsRelease$", "-windows-release", dir, "--", how)
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("launcher in a private console: %s, %v", out, err)
			}
		})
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

func exerciseLauncherConsole(t *testing.T, dir, how string) {
	input := openTestDevice(t, "CONIN$")
	output := openTestDevice(t, "CONOUT$")
	mode := consoleMode(t, input)
	launcher := filepath.Join(dir, "portable vault.com")
	if how == "quit" {
		// Exercise real console stdout as well as the redirected handles below.
		screen, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer screen.Close()
		cmd := exec.Command(launcher, "version")
		cmd.Stdout, cmd.Stderr = screen, screen
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(consoleText(t, output), "svault windows-ci") {
			t.Fatal("version did not reach console stdout")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, launcher, "tui", "-vault", filepath.Join(dir, "temporary test vault"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	cmd.WaitDelay = time.Second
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
	if how == "interrupt" {
		// Target the launcher's process group in this private test console.
		if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid)); err != nil {
			t.Fatal(err)
		}
		err := <-done
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 130 || !strings.Contains(redirected.String(), "Vault session closed") {
			t.Fatalf("Ctrl+Break: %q, %v", redirected.String(), err)
		}
	} else {
		sendText(t, input, "q\r")
		if err := <-done; err != nil || redirected.Len() != 0 {
			t.Fatalf("quit via console: %q, %v", redirected.String(), err)
		}
	}
	if consoleMode(t, input) != mode {
		t.Fatal("TUI left the console input mode changed")
	}
}
