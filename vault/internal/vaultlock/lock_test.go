package vaultlock

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestReservationAndReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault copy")
	h, err := Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if _, err := Acquire(path, false); !errors.Is(err, ErrBusy) {
		t.Fatalf("pending vault: %v", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unsaved vault path already exists: %v", err)
	}
	if _, err := CheckOutput(path); !errors.Is(err, ErrBusy) {
		t.Fatalf("output preflight accepted a pending vault path: %v", err)
	}
	if _, err := WriteOutput(path, []byte("response")); !errors.Is(err, ErrBusy) {
		t.Fatalf("output used a pending vault path: %v", err)
	}
	otherSetup, err := Acquire(path+" sibling", true)
	if err != nil {
		t.Fatalf("missing sibling during first setup: %v", err)
	}
	defer otherSetup.Close()
	if _, err := WriteOutput(path+" response", []byte("response")); err != nil {
		t.Fatal("unrelated output during setup", err)
	}
	if err := os.WriteFile(path+" saved sibling", []byte("saved"), 0600); err != nil {
		t.Fatal(err)
	}
	sibling, err := Acquire(path+" saved sibling", false)
	if err != nil {
		t.Fatal("could not open an existing sibling during setup", err)
	}
	sibling.Close()
	if err := h.Save([]byte("first"), [32]byte{}); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if err := h.Save([]byte("second"), sha256.Sum256([]byte("first"))); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(path, false); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	got, err := io.ReadAll(old)
	if err != nil || string(got) != "first" {
		t.Fatal(string(got), err)
	}
	newBytes, err := os.ReadFile(path)
	if err != nil || string(newBytes) != "second" {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+" copy", newBytes, 0600); err != nil {
		t.Fatal(err)
	}
	other, err := Acquire(path+" copy", false)
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
	h.Close()
	h, err = Acquire(path, false)
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
}

func TestLookupDuringDirectorySync(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "active")
	sibling := filepath.Join(dir, "sibling")
	if err := os.WriteFile(sibling, []byte("sibling vault"), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	t.Cleanup(func() { SyncDir = func(d *os.File) error { return d.Sync() } })
	SyncDir = func(d *os.File) error {
		other, err := Acquire(sibling, false)
		if err != nil {
			return err
		}
		other.Close()
		if active, err := Acquire(path, false); !errors.Is(err, ErrBusy) {
			if active != nil {
				active.Close()
			}
			return fmt.Errorf("published vault must remain locked, got %v", err)
		}
		return d.Sync()
	}
	var previous [32]byte
	for _, contents := range []string{"first publication", "replacement"} {
		if err := h.Save([]byte(contents), previous); err != nil {
			t.Fatalf("%s: %v", contents, err)
		}
		previous = sha256.Sum256([]byte(contents))
	}
}

func TestExternalReplacementIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "target")
	h, err := Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	winner := []byte("created externally")
	t.Cleanup(func() { BeforeRename = func() error { return nil } })
	BeforeRename = func() error {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(winner)
		return errors.Join(err, f.Close())
	}
	if err := h.Save([]byte("candidate"), [32]byte{}); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	h.Close()
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, winner) {
		t.Fatal(err)
	}
}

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

func TestExistingEmptyFileIsPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, create := range []bool{true, false} {
		h, err := Acquire(path, create)
		if err != nil {
			t.Fatal(err)
		}
		if !h.Exists() {
			t.Error("existing empty file accepted as a new vault")
		}
		h.Close()
		got, err := os.Stat(path)
		if err != nil || !os.SameFile(before, got) || got.Size() != 0 {
			t.Fatalf("existing empty file changed: %v", err)
		}
	}
}

func TestReadOnlyVaultPreservesSiblingFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "copy")
	if err := os.WriteFile(path, []byte("original"), 0400); err != nil {
		t.Fatal(err)
	}
	h, err := Acquire(path, false)
	if err != nil {
		t.Fatal(err)
	}
	// This is the previous implementation's per-vault temporary name.
	sum := sha256.Sum256([]byte(filepath.Base(path)))
	stale := filepath.Join(dir, fmt.Sprintf(".lvsave-%x-123.tmp", sum[:8]))
	if err := os.WriteFile(stale, []byte("old snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		if err := h.Writable(); err == nil {
			t.Fatal("read-only vault reported writable")
		}
		if err := h.Save([]byte("replacement"), [32]byte{}); err == nil {
			t.Fatal("replaced a read-only vault")
		}
	}
	h.Close()
	if b, err := os.ReadFile(path); err != nil || string(b) != "original" {
		t.Fatal("read-only vault changed", err)
	}
	h, err = Acquire(path, false)
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
	if b, err := os.ReadFile(stale); err != nil || string(b) != "old snapshot" {
		t.Fatal("opening the vault changed a sibling backup", err)
	}
}

// Hold the real lock in another process through explicit publication barriers.
func TestLockHolder(t *testing.T) {
	path := os.Getenv("LV_TEST_HOLD")
	if path == "" {
		return
	}
	h, err := Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	fmt.Println("ready")
	reader := bufio.NewScanner(os.Stdin)
	var previous [32]byte
	for reader.Scan() {
		switch reader.Text() {
		case "save":
			if err := h.Save([]byte("complete"), previous); err != nil {
				t.Fatal(err)
			}
			previous = sha256.Sum256([]byte("complete"))
		case "close":
			return
		default:
			t.Fatal("unexpected barrier")
		}
		fmt.Println("saved")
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
