//go:build darwin || linux

package ipc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

func runtimeDir() (string, error) {
	if base := os.Getenv("XDG_RUNTIME_DIR"); base != "" {
		if !filepath.IsAbs(base) {
			return "", errors.New("XDG_RUNTIME_DIR must be absolute")
		}
		if err := checkDirectory(base); err != nil {
			return "", err
		}
		return filepath.Join(base, "svault"), nil
	}
	return fmt.Sprintf("/tmp/svault-%d", os.Geteuid()), nil
}

func makeDirectory(dir string) error { return os.Mkdir(dir, 0700) }

func checkDirectory(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("%q must be a private directory owned by the current user", dir)
	}
	return nil
}

func lockOwner(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}

func lockOffMarker(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB) }

func isLockBusy(err error) bool { return errors.Is(err, unix.EWOULDBLOCK) }

func protectSocket(path string) error { return os.Chmod(path, 0600) }
