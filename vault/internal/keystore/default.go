package keystore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func defaultPath(base string) string  { return filepath.Join(base, "StealthVault", "personal.lvault") }
func previousPath(base string) string { return filepath.Join(base, "LocalVault", "personal.lvault") }

// DefaultFile upgrades only the implicit default. Explicit paths always stay put.
func DefaultFile() (string, error) {
	if f := os.Getenv(EnvFile); f != "" {
		return f, nil
	}
	if os.Getenv(legacyEnvFile) != "" {
		return "", fmt.Errorf("%s was renamed to %s; rename it in your shell settings, or select a vault with -vault FILE", legacyEnvFile, EnvFile)
	}
	if legacy := os.Getenv("LOCALVAULT_KEYSTORE"); legacy != "" {
		return "", legacyVaultError(filepath.Join(legacy, "vault.json"))
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	path, old := defaultPath(base), previousPath(base)
	// Fresh installs never need to create or reserve a name in LocalVault.
	if info, err := os.Lstat(filepath.Dir(old)); errors.Is(err, os.ErrNotExist) {
		return path, nil
	} else if err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", fmt.Errorf("expected a directory at %q. Select a vault with -vault FILE or SVAULT_FILE", filepath.Dir(old))
	}
	if _, err := os.Lstat(path); err == nil {
		if _, err := os.Lstat(old); errors.Is(err, os.ErrNotExist) {
			return path, nil
		} else if err != nil {
			return "", err
		}
		return "", fmt.Errorf("both %q and %q exist. Select a vault with -vault FILE or SVAULT_FILE", path, old)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	// A missing file may still have a setup reservation in an older app.
	// For a saved file, Acquire checks the header and holds its exclusive lock.
	src, err := (&Store{File: old}).Acquire(false)
	if err == nil {
		defer src.Close()
		if err := src.MoveTo(path); err != nil {
			return "", fmt.Errorf("cannot move %q to %q: %w. Check both locations before retrying", old, path, err)
		}
		return path, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("cannot open the previous default at %q: %w. Close any older app or select a vault with -vault FILE", old, err)
	}
	oldVault := filepath.Join(filepath.Dir(old), "keystore", "vault.json")
	if info, err := os.Stat(oldVault); err == nil && info.Mode().IsRegular() {
		return "", legacyVaultError(oldVault)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("cannot check the previous vault at %q: %w. Select a vault with -vault FILE", oldVault, err)
	}
	return path, nil
}

// PreviousDefault returns the former physical path for path-bound preferences.
// A separate vault still at the old location keeps its own preferences.
func (v *Vault) PreviousDefault() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil || v.Path() != defaultPath(base) {
		return ""
	}
	old := previousPath(base)
	if _, err := os.Lstat(old); !errors.Is(err, os.ErrNotExist) {
		return ""
	}
	return old
}

func legacyVaultError(path string) error {
	return fmt.Errorf("previous LocalVault directory format (%q). Use the previous executable for history and stealth profiles. To transfer an ordinary account, export it there with -format v3, then run svault import -vault FILE EXPORT. To choose a new vault, use -vault FILE or SVAULT_FILE", path)
}
