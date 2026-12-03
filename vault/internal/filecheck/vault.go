//go:build darwin || linux

package filecheck

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// EnsureVaultDir creates private parents durably. Canceling setup leaves
// those directories available for reuse.
func EnsureVaultDir(dir string) error {
	if info, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		if err == nil && !info.IsDir() {
			return fmt.Errorf("%q is not a directory", dir)
		}
		return err
	}
	parent := filepath.Dir(dir)
	if err := EnsureVaultDir(parent); err != nil {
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

// WritableDir reports whether this process can create and rename files in dir.
func WritableDir(dir string) error {
	if err := unix.Faccessat(unix.AT_FDCWD, dir, unix.W_OK|unix.X_OK, unix.AT_EACCESS); err != nil {
		return fmt.Errorf("cannot write in %q: %w", dir, err)
	}
	return nil
}
