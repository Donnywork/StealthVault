package keystore

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Donnywork/localvault/internal/config"
	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/signer"
)

func TestArchiveFailureLeavesDestinationUntouched(t *testing.T) {
	st, _ := newVault(t, 1)
	v, err := st.Open(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	dir := t.TempDir()
	archive := filepath.Join(dir, "backup.lvbackup")
	if _, err := v.Backup(archive, pw); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("vault.json")) {
		t.Fatal("archive exposes member names")
	}
	if _, err := v.Backup(archive, pw); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwrite: %v", err)
	}
	after, err := os.ReadFile(archive)
	if err != nil || !bytes.Equal(data, after) {
		t.Fatal("existing archive changed", err)
	}
	fresh := filepath.Join(dir, "restore")
	if _, err := ReadArchive(archive, "incorrect", fresh); err == nil {
		t.Fatal("accepted wrong password")
	}
	if _, err := os.Stat(fresh); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("published invalid restore", err)
	}
	if err := os.Mkdir(fresh, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadArchive(archive, pw, fresh); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwrote existing directory: %v", err)
	}
	if entries, err := os.ReadDir(fresh); err != nil || len(entries) != 0 {
		t.Fatal("existing directory changed", err)
	}
	data[len(data)-1] ^= 1
	damaged := filepath.Join(dir, "damaged")
	if err := WriteNewFile(damaged, data); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadArchive(damaged, pw, ""); err == nil {
		t.Fatal("verified damaged archive")
	}
}

func TestOutputCannotOccupyVaultFiles(t *testing.T) {
	st, v := openTestVault(t)
	alias := filepath.Join(t.TempDir(), "vault-link")
	if err := os.Symlink(st.Dir, alias); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vault.json.tmp", "config.json", "Config.JSON", "config.json.lock", "history.sqlite", "history.sqlite-journal", "history.sqlite-wal", "history.sqlite-shm"} {
		path := filepath.Join(alias, name)
		if _, err := st.WriteOutput(path, []byte("response")); err == nil {
			t.Errorf("allowed output to %s", path)
		}
		if _, err := v.Backup(path, pw); err == nil {
			t.Errorf("allowed backup to %s", path)
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected output at %s: %v", path, err)
		}
	}
	for _, dest := range []string{filepath.Join(alias, "config.json"), filepath.Join(alias, "history.sqlite", "restored")} {
		if _, err := filecheck.NewDir(dest, ""); err == nil {
			t.Fatalf("CLI restore allowed a directory to occupy a vault file: %s", dest)
		}
	}
	outside := filepath.Join(t.TempDir(), "config.json")
	if _, err := st.WriteOutput(outside, []byte("user file")); err != nil {
		t.Fatal(err)
	}
	// A previous release allowed successful backups under this name.
	backup := filepath.Join(st.Dir, "saved.lvbackup")
	if _, err := v.Backup(backup, pw); err != nil {
		t.Fatal(err)
	}
	old := st.Path() + ".tmp"
	if err := os.Rename(backup, old); err != nil {
		t.Fatal(err)
	}
	if _, err := v.NewKey(); err != nil {
		t.Fatal(err)
	}
	if summary, err := ReadArchive(old, pw, ""); err != nil || summary.Accounts != 1 {
		t.Fatalf("could not recover the original backup after a key write: %v, %v", summary, err)
	}
}

func TestRestoreThroughParentSymlink(t *testing.T) {
	_, v := openTestVault(t)
	root := t.TempDir()
	drive := t.TempDir()
	child := filepath.Join(drive, "nested")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "usb")
	if err := os.Symlink(child, link); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "backup.lvbackup")
	if _, err := v.Backup(archive, pw); err != nil {
		t.Fatal(err)
	}
	requested := link + "/../new/restored"
	if _, err := ReadArchive(archive, pw, requested); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{requested, filepath.Join(drive, "new", "restored")} {
		if _, err := os.Stat(path + "/vault.json"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "new")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("restore touched the directory beside the link: %v", err)
	}
}

func TestBackupPreservesOtherVaultAtFirstSave(t *testing.T) {
	_, source := openTestVault(t)
	dst := testStore(t)
	fresh, err := dst.Init(pw)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if _, err := source.Backup(dst.Path(), pw); err == nil {
		t.Fatal("backup accepted an unsaved vault's key path")
	}
	// Simulate a file arriving there after setup, independently of LocalVault.
	archive := filepath.Join(t.TempDir(), "valid.lvbackup")
	if _, err := source.Backup(archive, pw); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(archive, dst.Path()); err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.NewKey(); !errors.Is(err, os.ErrExist) || len(fresh.Accounts()) != 0 {
		t.Fatalf("first save failed to preserve the collision: %v", err)
	}
	if summary, err := ReadArchive(dst.Path(), pw, ""); err != nil || summary.Accounts != 1 {
		t.Fatalf("original backup is no longer recoverable: %v, %v", summary, err)
	}
	if err := os.Rename(dst.Path(), archive); err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.NewKey(); err != nil {
		t.Fatal("retry after moving the backup:", err)
	}
}

func TestLegacyAndNewVaultDirectoryGuards(t *testing.T) {
	current, _ := openTestVault(t)
	legacy := &Store{Dir: t.TempDir()}
	if err := WriteNewFile(legacy.Path(), []byte(`{"format":"localvault-vault","version":1}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := current.WriteOutput(legacy.Path()+".tmp", []byte("response")); err == nil {
		t.Fatal("accepted a legacy vault's staging filename")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(current.Dir, alias); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(alias, "history.sqlite"), filepath.Join(alias, "config.json", "nested")} {
		child := Store{Dir: dir}
		if err := child.CheckAvailable(true); err == nil {
			t.Fatalf("accepted keystore %q before the password prompt", dir)
		}
		if v, err := child.Init(pw); err == nil {
			v.Close()
			t.Fatalf("created keystore %q", dir)
		}
		if err := config.CheckWritable(dir); err == nil {
			t.Fatalf("accepted settings directory %q before approval", dir)
		}
		if err := config.Set(dir, signer.DefaultLimits(), "maxGas", 30000); err == nil {
			t.Fatalf("created settings directory %q", dir)
		}
	}
	if _, err := os.Lstat(filepath.Join(current.Dir, "history.sqlite")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("occupied the first vault's history path: %v", err)
	}
}
