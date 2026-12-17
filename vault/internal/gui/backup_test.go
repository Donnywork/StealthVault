package gui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/snapshot"
)

func TestBackupPlacesAndRecovery(t *testing.T) {
	c := newClient(t)
	addr := c.unlocked()
	folder := filepath.Join(t.TempDir(), "USB")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	chosen := ""
	c.api.chooseBackupFolder = func() (string, error) { return chosen, nil }
	empty := struct{}{}
	status := func() BackupStatus {
		var s Status
		c.call("GET", "/api/status", nil, 200, &s)
		return *s.Backup
	}
	read := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	c.call("POST", "/api/backup/folder", empty, 200, nil)
	if status().Folder != "" {
		t.Fatal("cancelling chose a place")
	}
	chosen = folder
	c.call("POST", "/api/backup/folder", empty, 200, nil)
	b := status()
	if b.File == "" || !b.Automatic || b.Outdated || b.Saved == "" || !bytes.Equal(read(b.File), read(c.api.session.Store.File)) {
		t.Fatal(b)
	}
	c.call("POST", "/api/profiles", NewAccount{Address: addr.Hex()}, 200, nil)
	if !bytes.Equal(read(b.File), read(c.api.session.Store.File)) {
		t.Fatal("profile not backed up")
	}
	store := keystore.Store{File: b.File}
	copyLock, err := store.Acquire(false)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := copyLock.Unlock(password)
	if err != nil {
		copyLock.Close()
		t.Fatal(err)
	}
	_, err = restored.StealthMetaAddress(addr)
	restored.Close()
	if err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/backup/automatic", map[string]bool{"enabled": false}, 200, nil)
	old := read(b.File)
	c.call("POST", "/api/accounts", empty, 200, nil)
	if !status().Outdated || !bytes.Equal(old, read(b.File)) {
		t.Fatal("manual backup changed")
	}
	c.call("POST", "/api/lock", empty, 200, nil)
	c.call("POST", "/api/unlock", Unlock{Password: password}, 200, nil)
	if s := status(); s.File != b.File || s.Saved == "" || s.Automatic || !s.Outdated || s.Error != "" || !bytes.Equal(old, read(b.File)) {
		t.Fatal("manual edit lost the previous backup on unlock", s)
	}
	c.call("POST", "/api/backup/save", empty, 200, nil)
	if status().Outdated || !bytes.Equal(read(b.File), read(c.api.session.Store.File)) {
		t.Fatal("manual backup failed")
	}
	c.call("POST", "/api/backup/automatic", map[string]bool{"enabled": true}, 200, nil)
	c.call("POST", "/api/lock", empty, 200, nil)
	var locked Status
	c.call("GET", "/api/status", nil, 200, &locked)
	if locked.Backup != nil {
		t.Fatal("backup path disclosed while locked")
	}
	c.call("POST", "/api/unlock", Unlock{Password: password}, 200, nil)
	if status().File != b.File || !status().Automatic {
		t.Fatal("forgot backup choice")
	}
	detached := filepath.Join(filepath.Dir(folder), "detached")
	if err := os.Rename(folder, detached); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/accounts", empty, 200, nil)
	if s := status(); s.Error == "" || !s.Outdated || s.Saved == "" {
		t.Fatal(s)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatal("recreated missing destination", err)
	}
	c.call("POST", "/api/lock", empty, 200, nil)
	c.call("POST", "/api/unlock", Unlock{Password: password}, 200, nil)
	if s := status(); s.File != b.File || s.Saved == "" || !s.Outdated || s.Error == "" {
		t.Fatal("failed automatic backup lost its destination on unlock", s)
	}
	if err := os.Rename(detached, folder); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/backup/save", empty, 200, nil)
	if !bytes.Equal(read(b.File), read(c.api.session.Store.File)) {
		t.Fatal("retry failed")
	}
	changed := []byte("independently changed file")
	if err := os.WriteFile(b.File, changed, 0600); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/backup/save", empty, 500, nil)
	if !bytes.Equal(read(b.File), changed) || !strings.Contains(status().Error, "changed elsewhere") {
		t.Fatal("overwrote external change", status())
	}
	chosen = t.TempDir()
	c.call("POST", "/api/backup/folder", empty, 200, nil)
	if status().File == b.File || status().Error != "" || !bytes.Equal(read(status().File), read(c.api.session.Store.File)) {
		t.Fatal("change folder failed", status())
	}
	current := status().File
	chosen = filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(chosen, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/backup/folder", empty, 500, nil)
	if status().File != current {
		t.Fatal("lost previous destination on failed switch")
	}
	chosen = folder
	c.call("POST", "/api/backup/folder", empty, 200, nil)
	if status().File == b.File || !bytes.Equal(read(b.File), changed) {
		t.Fatal("reselecting a place replaced its independent copy")
	}
	// Restoring an earlier snapshot at the original path must preserve the newer backup.
	latest := status().File
	latestBytes := read(latest)
	c.call("POST", "/api/lock", empty, 200, nil)
	if err := os.WriteFile(c.api.session.Store.File, old, 0600); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/unlock", Unlock{Password: password}, 200, nil)
	if status().File == latest || !bytes.Equal(read(latest), latestBytes) || !bytes.Equal(read(status().File), old) {
		t.Fatal("restored source rolled back existing backup")
	}

}

func TestBackupDetectsChangedDestination(t *testing.T) {
	c := newClient(t)
	c.unlocked()
	if _, err := os.Stat(c.api.backupPreferencesPath()); !os.IsNotExist(err) {
		t.Fatal("wrote preferences before a backup was configured", err)
	}
	folder := t.TempDir()
	c.api.chooseBackupFolder = func() (string, error) { return folder, nil }
	empty := struct{}{}
	var original BackupStatus
	c.call("POST", "/api/backup/folder", empty, 200, &original)
	c.call("POST", "/api/backup/automatic", map[string]bool{"enabled": false}, 200, nil)
	check := func(wantError bool) {
		t.Helper()
		var s Status
		c.call("GET", "/api/status", nil, 200, &s)
		if s.Backup.File != original.File || s.Backup.Saved != original.Saved || (s.Backup.Error != "") != wantError {
			t.Fatalf("unexpected backup status %+v, want error %t", *s.Backup, wantError)
		}
	}
	check(false)
	data, err := os.ReadFile(original.File)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(original.File)
	if err != nil {
		t.Fatal(err)
	}
	// A synced replacement may have the same size and timestamp.
	other := filepath.Join(folder, "other")
	damaged := bytes.Clone(data)
	damaged[len(damaged)-1] ^= 1
	if err := os.WriteFile(other, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(other, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, original.File); err != nil {
		t.Fatal(err)
	}
	check(true)
	c.call("POST", "/api/lock", empty, 200, nil)
	c.call("POST", "/api/unlock", Unlock{Password: password}, 200, nil)
	check(true)
	if err := os.WriteFile(original.File, data, 0600); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err := os.Truncate(original.File, 0); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := os.Truncate(original.File, snapshot.MaxSize+1); err != nil {
		t.Fatal(err)
	}
	check(true)
}

func TestBackupPlaceFollowsDefaultVault(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "AppData", "XDG_CONFIG_HOME"} {
		t.Setenv(name, home)
	}
	for _, name := range []string{keystore.EnvFile, "LOCALVAULT_FILE", "LOCALVAULT_KEYSTORE"} {
		t.Setenv(name, "")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(t)
	c.api.appearanceFile = computerAppearanceFile()
	c.api.session.Store.File = filepath.Join(base, "LocalVault", "personal.lvault")
	c.unlocked()
	folder := t.TempDir()
	c.api.chooseBackupFolder = func() (string, error) { return folder, nil }
	var original BackupStatus
	c.call("POST", "/api/backup/folder", struct{}{}, 200, &original)
	c.call("POST", "/api/lock", struct{}{}, 200, nil)

	path, err := keystore.DefaultFile()
	if err != nil {
		t.Fatal(err)
	}
	c.api.session.Store.File = path
	c.call("POST", "/api/unlock", Unlock{Password: password}, 200, nil)
	if got := c.api.backupStatus(); got.File != original.File || !got.Automatic || got.Outdated || got.Error != "" {
		t.Fatalf("lost backup after migration: %+v", got)
	}
	if _, err := os.Stat(c.api.backupPreferencesPath()); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/backup/automatic", map[string]bool{"enabled": false}, 200, nil)
	c.call("POST", "/api/lock", struct{}{}, 200, nil)
	c.call("POST", "/api/unlock", Unlock{Password: password}, 200, nil)
	if got := c.api.backupStatus(); got.Automatic || got.File != original.File {
		t.Fatalf("old preferences superseded the new choice: %+v", got)
	}
}
