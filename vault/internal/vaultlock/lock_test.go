package vaultlock

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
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
	old, err := h.Read()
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

func TestSnapshotDigestCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup")
	if err := os.WriteFile(path, []byte("copy"), 0600); err != nil {
		t.Fatal(err)
	}
	var d SnapshotDigest
	want := fmt.Sprintf("%x", sha256.Sum256([]byte("copy")))
	check := func() {
		t.Helper()
		if got, err := d.Read(path); err != nil || got != want {
			t.Fatal("backup digest", got, err)
		}
	}
	check()
	first := d.checked
	check()
	if d.checked != first {
		t.Fatal("unchanged status poll rehashed the file")
	}
	d.checked = first.Add(-time.Minute)
	check()
	if d.checked.Before(first) {
		t.Fatal("an expired digest was reused")
	}
	// Simulate a change stamp update with identical size and mtime.
	d.changed++
	d.digest = "stale"
	check()
}

func TestMoveToNeverReplacesAConcurrentFile(t *testing.T) {
	old := filepath.Join(t.TempDir(), "vault")
	path := filepath.Join(t.TempDir(), "vault")
	if err := os.WriteFile(old, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := Acquire(old, false)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	before := BeforeRename
	defer func() { BeforeRename = before }()
	BeforeRename = func() error { return os.WriteFile(path, []byte("concurrent"), 0600) }
	if err := h.MoveTo(path); err == nil {
		t.Fatal("replaced a concurrent file")
	}
	for name, want := range map[string]string{old: "original", path: "concurrent"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != want {
			t.Fatal("unexpected contents", name, err)
		}
	}
}
