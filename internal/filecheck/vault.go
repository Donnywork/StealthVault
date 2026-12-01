// Vault paths are shared by key storage, history and settings. Check every
// component so creating a missing parent cannot occupy a managed filename.
package filecheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	VaultFile   = "vault.json"
	VaultLock   = "vault.lock"
	ConfigFile  = "config.json"
	ConfigLock  = ConfigFile + ".lock"
	HistoryFile = "history.sqlite"
	VaultFormat = "localvault-vault"
)

func VaultPath(path, activeDir string) (string, error) {
	dest, err := ResolveDir(path)
	if err != nil {
		return "", err
	}
	for child := dest; child != "/"; child = filepath.Dir(child) {
		if err := checkName(filepath.Dir(child), filepath.Base(child), activeDir); err != nil {
			return "", err
		}
	}
	return dest, nil
}

func checkName(parent, name, activeDir string) error {
	switch strings.ToLower(name) {
	case VaultFile, VaultFile + ".tmp", VaultLock, ConfigFile, ConfigLock,
		HistoryFile, HistoryFile + "-journal", HistoryFile + "-wal", HistoryFile + "-shm":
	default:
		return nil
	}
	if activeDir != "" {
		active, err := os.Stat(activeDir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		dir, err := os.Stat(parent)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if os.SameFile(active, dir) {
			return fmt.Errorf("%q is reserved by the active vault; choose a different name", name)
		}
	}
	managed, err := isVaultDirectory(parent)
	if managed {
		return fmt.Errorf("%q is reserved by the vault in %q; choose a different name", name, parent)
	}
	return err
}

func isVaultDirectory(dir string) (bool, error) {
	// These stable lock files also identify a vault before its first account.
	for _, marker := range []string{VaultLock, ConfigLock} {
		if _, err := os.Lstat(filepath.Join(dir, marker)); !errors.Is(err, os.ErrNotExist) {
			return err == nil, err
		}
	}
	// A copied or legacy vault may only have vault.json. Recognize the
	// format independently of version without following a link or FIFO.
	path := filepath.Join(dir, VaultFile)
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false, err
	}
	var header struct{ Format string }
	if err := json.NewDecoder(io.LimitReader(f, 2<<20)).Decode(&header); err != nil {
		return false, nil
	}
	return header.Format == VaultFormat, nil
}

// EnsureVaultDir rechecks the path at creation and durably publishes each
// missing directory before creating its children.
func EnsureVaultDir(path string) error {
	dest, err := VaultPath(path, "")
	if err != nil {
		return err
	}
	return ensureDir(dest)
}

func ensureDir(dir string) error {
	if info, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		if err == nil && !info.IsDir() {
			return fmt.Errorf("%q is not a directory", dir)
		}
		return err
	}
	parent := filepath.Dir(dir)
	if err := ensureDir(parent); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	d, err := os.Open(parent)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
