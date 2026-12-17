//go:build unix

package vaultlock

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCancelPreservesReplacementDirectory(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "new")
	path := filepath.Join(parent, "vault")
	h, err := Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := os.Rename(parent, parent+" moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	if err := h.Save([]byte("new"), [32]byte{}); !errors.Is(err, ErrChanged) {
		t.Fatalf("published into replacement directory: %v", err)
	}
	h.Close()
	for _, dir := range []string{parent, parent + " moved"} {
		if contents, err := os.ReadDir(dir); err != nil || len(contents) != 0 {
			t.Fatalf("expected empty directory %q: %v, %v", dir, contents, err)
		}
	}
}

func TestCrossUserReader(t *testing.T) {
	path := os.Getenv("LV_TEST_OTHER_UID")
	if path == "" {
		return
	}
	h, err := Acquire(path, false)
	if os.Getenv("LV_TEST_EXPECT_BUSY") == "yes" {
		if !errors.Is(err, ErrBusy) {
			t.Fatal(err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
}
func TestProcessLockAliasesAndRelease(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "parent alias")
	if err := os.Symlink(child, alias); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "MiXeD")
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockHolder$")
	cmd.Env = append(os.Environ(), "LV_TEST_HOLD="+alias+"/../MiXeD", "TMPDIR="+t.TempDir())
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	lines := bufio.NewScanner(out)
	expect := func(want string) {
		t.Helper()
		if !lines.Scan() || lines.Text() != want {
			t.Fatal(want, lines.Text(), lines.Err())
		}
	}
	expect("ready")
	t.Chdir(dir)
	busy := func(p string) {
		t.Helper()
		if h, err := Acquire(p, false); !errors.Is(err, ErrBusy) {
			if h != nil {
				h.Close()
			}
			t.Fatalf("%s: %v", p, err)
		}
	}
	busy("MiXeD")
	busy(alias + "/../MIXED")
	for range 2 {
		if _, err := fmt.Fprintln(in, "save"); err != nil {
			t.Fatal(err)
		}
		expect("saved")
		busy(path)
		busy(alias + "/../MiXeD")
		if _, err := os.Lstat("MIXED"); err == nil {
			busy("MIXED")
		} else if errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile("MIXED", []byte("separate vault"), 0600); err != nil {
				t.Fatal(err)
			}
			separate, err := Acquire("MIXED", false)
			if err != nil {
				t.Fatal(err)
			}
			separate.Close()
			os.Remove("MIXED")
		} else {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(path, "leaf"); err != nil {
		t.Fatal(err)
	}
	if h, err := Acquire("leaf", false); err == nil {
		h.Close()
		t.Fatal("accepted leaf symlink")
	}
	if err := os.Link(path, "hard"); err != nil {
		t.Fatal(err)
	}
	if h, err := Acquire("hard", false); err == nil {
		h.Close()
		t.Fatal("accepted multiply linked vault")
	}
	if err := os.Remove("hard"); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("holder unexpectedly succeeded")
	}
	h, err := Acquire(path, false)
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
}

func TestReadableAcrossCredentials(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires permission to switch credentials")
	}
	dir, err := os.MkdirTemp("/tmp", "lv-readable-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "readable copy")
	if err := os.WriteFile(path, []byte("readable vault"), 0444); err != nil {
		t.Fatal(err)
	}
	// The Go build directory may be private. Give the second UID an executable copy.
	executable := filepath.Join(dir, "reader.test")
	code, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(executable, code, 0755); err != nil {
		t.Fatal(err)
	}
	h, err := Acquire(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for _, want := range []string{"yes", "no"} {
		if want == "no" {
			h.Close()
		}
		cmd := exec.Command(executable, "-test.run=^TestCrossUserReader$")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "LV_TEST_OTHER_UID="+path, "LV_TEST_EXPECT_BUSY="+want, "TMPDIR=/tmp")
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("reader UID 65534: %s: %v", output, err)
		}
	}
}

func TestMoveToSyncsBothDirectories(t *testing.T) {
	old, path := filepath.Join(t.TempDir(), "vault"), filepath.Join(t.TempDir(), "vault")
	if err := os.WriteFile(old, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := Acquire(old, false)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	sync := SyncDir
	defer func() { SyncDir = sync }()
	var dirs []string
	SyncDir = func(dir *os.File) error {
		dirs = append(dirs, dir.Name())
		return syscall.EIO
	}
	if err := h.MoveTo(path); !errors.Is(err, ErrUncertain) || !h.Matches(path) {
		t.Fatal("expected a moved vault with uncertain durability", err)
	}
	if len(dirs) != 2 || dirs[0] != filepath.Dir(h.Path()) || dirs[0] == dirs[1] {
		t.Fatal("expected to sync destination then source", dirs)
	}
}
