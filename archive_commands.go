package main

import (
	"fmt"
	"os"

	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/tty"
)

func cmdBackup(args []string) error {
	st, paths, err := commonFlags("backup", args, nil)
	if err != nil {
		return err
	}
	if len(paths) > 1 {
		return usageErr("backup accepts at most one archive filename")
	}
	var path string
	if len(paths) == 1 {
		path = paths[0]
		if path == "" {
			return usageErr("backup filename cannot be empty")
		}
		path, err = st.OutputPath(path)
		if err != nil {
			return err
		}
	}
	if err := st.CheckBackupFiles(nil); err != nil {
		return err
	}
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	path, err = backupPath(t, st, path)
	if err != nil || path == "" {
		return err
	}
	pw, err := t.ReadPassword("Vault password: ")
	if err != nil {
		return err
	}
	v, err := st.Open(pw)
	if err != nil {
		return err
	}
	defer v.Close()
	return writeArchive(t, v, path, pw)
}

func cmdRestore(args []string) error {
	st, paths, err := commonFlags("restore", args, nil)
	if err != nil {
		return err
	}
	if len(paths) != 1 {
		return usageErr("restore takes one archive filename")
	}
	path := paths[0]
	if err := checkRestoreSource(path); err != nil {
		return err
	}
	dest, err := filecheck.NewDir(st.Dir, "")
	if err != nil {
		return err
	}
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	pw, err := restorePassword(t, dest)
	if err != nil {
		return err
	}
	summary, err := keystore.ReadArchive(path, pw, dest)
	if err != nil {
		return err
	}
	return t.Printf("Restored %s to %q.\nReopen this vault with %s\n", summary, dest, vaultCommand("tui", dest))
}

func restorePassword(t *tty.TTY, dest string) (string, error) {
	if err := t.Printf("Restore destination: %q\n", dest); err != nil {
		return "", err
	}
	return t.ReadPassword("Backup password: ")
}

func showCurrentDirectory(t *tty.TTY) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("cannot determine the current directory: %w", err)
	}
	return t.Printf("Current directory: %q\n", cwd)
}

func backupPath(t *tty.TTY, st *keystore.Store, path string) (string, error) {
	if err := showCurrentDirectory(t); err != nil {
		return "", err
	}
	if path != "" {
		return path, nil
	}
	path, err := readPath(t, "Backup path (relative or absolute, Enter to cancel): ")
	if err != nil || path == "" {
		return "", err
	}
	return st.OutputPath(path)
}

func writeArchive(t *tty.TTY, v *keystore.Vault, path, password string) error {
	summary, err := v.Backup(path, password)
	if err != nil {
		return err
	}
	return t.Printf("Encrypted backup saved to %q (%s).\n", path, summary)
}

func (s *vaultSession) backup() error {
	if err := s.store.CheckBackupFiles(s.vault); err != nil {
		return err
	}
	path, err := backupPath(s.t, s.store, "")
	if err != nil || path == "" {
		return err
	}
	pw, err := s.t.ReadPassword("Vault password: ")
	if err != nil {
		return err
	}
	return writeArchive(s.t, s.vault, path, pw)
}

func checkRestoreSource(path string) error {
	ok, err := keystore.IsArchive(path)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%q is not a .lvbackup archive", path)
	}
	return nil
}

func (s *vaultSession) restore() error {
	if err := showCurrentDirectory(s.t); err != nil {
		return err
	}
	if err := s.t.Printf("Enter paths relative to this directory or use full paths.\n"); err != nil {
		return err
	}
	archive, err := readPath(s.t, "Backup file (.lvbackup, Enter to cancel): ")
	if err != nil || archive == "" {
		return err
	}
	if err := checkRestoreSource(archive); err != nil {
		return err
	}
	dir, err := readPath(s.t, "New vault directory (Enter to cancel): ")
	if err != nil || dir == "" {
		return err
	}
	fullPath, err := filecheck.NewDir(dir, s.store.Dir)
	if err != nil {
		return err
	}
	dest := &keystore.Store{Dir: fullPath}
	pw, err := restorePassword(s.t, dest.Dir)
	if err != nil {
		return err
	}
	summary, err := s.restoreVault(archive, dest, pw)
	if err != nil {
		return err
	}
	return s.t.Printf("Restored %s to %q.\nType unlock to use the restored vault.\nReopen it later with %s\n", summary, dest.Dir, vaultCommand("tui", dest.Dir))
}

func (s *vaultSession) restoreVault(archive string, dest *keystore.Store, pw string) (keystore.ArchiveSummary, error) {
	summary, err := keystore.ReadArchive(archive, pw, dest.Dir)
	if err != nil {
		return summary, err
	}
	s.lock()
	s.store = dest
	return summary, nil
}

func openImportSource(path string) (*keystore.BackupFile, error) {
	source, err := keystore.InspectBackup(path)
	if err != nil {
		return nil, err
	}
	if source.Archive {
		return nil, fmt.Errorf("use restore to open the .lvbackup archive %q", path)
	}
	return source, nil
}
