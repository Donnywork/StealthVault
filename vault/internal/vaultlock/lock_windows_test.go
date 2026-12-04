package vaultlock

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsProcessExitReleasesOwnership(t *testing.T) {
	for _, publish := range []bool{false, true} {
		t.Run(fmt.Sprintf("published=%t", publish), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "MiXeD")
			alias := filepath.Join(dir, "mixed")
			cmd := exec.Command(os.Args[0], "-test.run=^TestLockHolder$")
			cmd.Env = append(os.Environ(), "LV_TEST_HOLD="+path)
			cmd.Stderr = os.Stderr
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					cmd.Process.Kill()
					cmd.Wait()
				}
			}()
			reader := bufio.NewScanner(out)
			expect := func(want string) {
				t.Helper()
				if !reader.Scan() || reader.Text() != want {
					t.Fatalf("waiting for %q: %q, %v", want, reader.Text(), reader.Err())
				}
			}
			expect("ready")
			if publish {
				if _, err := fmt.Fprintln(in, "save"); err != nil {
					t.Fatal(err)
				}
				expect("saved")
			}
			if h, err := Acquire(alias, true); !errors.Is(err, ErrBusy) {
				if h != nil {
					h.Close()
				}
				t.Fatalf("competing session: %v", err)
			}
			if !publish {
				if _, err := WriteOutput(alias, []byte("response")); !errors.Is(err, ErrBusy) {
					t.Fatalf("competing output: %v", err)
				}
			}
			if err := cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err == nil {
				t.Fatal("holder unexpectedly exited normally")
			}
			h, err := Acquire(path, true)
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			if h.Exists() != publish {
				t.Fatalf("saved vault after exit: %t", h.Exists())
			}
		})
	}
}

func TestWindowsRefusesSpecialPathsAndHardLinks(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"", "NUL", "CONIN$", "vault:stream", "vault. ", `\\.\pipe\vault`, `\\server\share\vault`} {
		if _, err := Resolve(path); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
	path := filepath.Join(dir, "vault")
	if err := os.WriteFile(path, []byte("saved"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, path+" alias"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, path + " alias"} {
		if h, err := Acquire(p, false); err == nil {
			h.Close()
			t.Fatalf("accepted hard link %q", p)
		}
	}
	t.Run("leaf symlink", func(t *testing.T) {
		if err := os.Remove(path + " alias"); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "symlink")
		if err := os.Symlink(path, link); err != nil {
			if errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
				t.Skip(err)
			}
			t.Fatal(err)
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("symlink fixture: %v, %v", info, err)
		}
		if h, err := Acquire(link, false); err == nil {
			h.Close()
			t.Fatal("accepted final symlink")
		}
	})
}

func TestWindowsChangedSnapshotAndOutputCollision(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new", "nested", "vault")
	h, err := Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.Save([]byte("first"), [32]byte{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.Save([]byte("stale"), sha256.Sum256([]byte("first"))); !errors.Is(err, ErrChanged) {
		t.Fatalf("stale save: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "other" {
		t.Fatalf("external snapshot: %q, %v", data, err)
	}
	dest := filepath.Join(dir, "response")
	if _, err := CheckOutput(dest); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteOutput(dest, []byte("winner")); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteOutput(dest, []byte("loser")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("output collision: %v", err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != "winner" {
		t.Fatalf("output: %q, %v", data, err)
	}
}

func TestWindowsSaveFailureBoundaries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault")
	h, err := Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	rename, sync := BeforeRename, SyncDir
	t.Cleanup(func() { BeforeRename, SyncDir = rename, sync })
	failure := errors.New("injected write failure")
	BeforeRename = func() error { return failure }
	if err := h.Save([]byte("data"), [32]byte{}); !errors.Is(err, failure) || h.Exists() {
		t.Fatalf("prepublication: %v, exists=%t", err, h.Exists())
	}
	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 0 {
		t.Fatalf("abandoned stage: %v, %v", entries, err)
	}
	BeforeRename = rename
	SyncDir = func(*os.File) error { return failure }
	if err := h.Save([]byte("data"), [32]byte{}); !errors.Is(err, ErrUncertain) || !h.Exists() {
		t.Fatalf("postpublication: %v, exists=%t", err, h.Exists())
	}
	if other, err := Acquire(path, false); !errors.Is(err, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("lost ownership after publication: %v", err)
	}
	h.Close()
	if data, err := os.ReadFile(path); err != nil || string(data) != "data" {
		t.Fatalf("published data: %q, %v", data, err)
	}
}

func TestWindowsPublishRelativeToDirectory(t *testing.T) {
	dir, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	const name = "réplacement.lvault"
	path := filepath.Join(dir.Name(), name)
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	staged, err := stage(dir, ".lvsave-", []byte("replacement"))
	if err != nil {
		t.Fatal(err)
	}
	defer staged.Close()
	if err := publish(dir, staged, name, true); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "replacement" {
		t.Fatalf("replacement: %q, %v", data, err)
	}
}

// A backup tool that denies delete sharing can briefly block a save.
func TestWindowsRetryAfterBackupReaderCloses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault")
	h, err := Acquire(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.Save([]byte("first"), [32]byte{}); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	digest := sha256.Sum256([]byte("first"))
	if err := h.Save([]byte("second"), digest); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("save with incompatible reader: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.Save([]byte("second"), digest); err != nil {
		t.Fatal(err)
	}
}
