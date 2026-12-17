//go:build unix

package vaultlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/Donnywork/localvault/internal/filecheck"
	"golang.org/x/sys/unix"
)

func ensureVaultDir(dir string) error            { return filecheck.EnsureVaultDir(dir) }
func statNamed(path string) (os.FileInfo, error) { return os.Lstat(path) }

// Resolve returns the physical absolute path of a vault file without
// following a link in its final component.
func Resolve(path string) (string, error) {
	parent, name := filepath.Split(path)
	if name == "" || name == "." || name == ".." {
		return "", errors.New("expected a vault filename")
	}
	dir, err := filecheck.ResolveDir(parent)
	if err != nil {
		return "", err
	}
	if isReservationPath(dir, name) {
		return "", errors.New("choose a filename outside LocalVault’s temporary lock files")
	}
	return filepath.Join(dir, name), nil
}

// A nil handle and nil error mean the file appeared during lookup.
func reserveMissing(path string, create bool) (result *Handle, err error) {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	h, err := hold(path, dir)
	if err != nil {
		return nil, err
	}
	defer func() {
		if result == nil {
			h.Close()
		}
	}()
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX); err != nil {
		return nil, err
	}
	_, lookupErr := os.Lstat(path)
	if !errors.Is(lookupErr, os.ErrNotExist) {
		return nil, lookupErr
	}
	if create {
		if err := filecheck.WritableDir(dir.Name()); err != nil {
			return nil, err
		}
	}
	pending, err := lockName(dir, path, create)
	if err != nil {
		return nil, err
	}
	if pending != nil {
		h.pending = pending
	}
	if !create {
		return nil, lookupErr
	}
	// Only the per-name lock spans password entry and the first save.
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_UN); err != nil {
		return nil, err
	}
	return h, nil
}

func tryLock(f *os.File) error {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrBusy
	}
	return err
}

func openVault(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, unix.ELOOP) {
		return nil, fmt.Errorf("%q is a symbolic link. Open the vault file itself", path)
	}
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%q is not a regular file", path)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Writable reports what would stop Save from replacing the vault: an
// unwritable directory, a read-only vault file, or a file in a shared sticky
// directory that this user may not replace.
func (h *Handle) Writable() error {
	if h.file == nil {
		return os.ErrClosed
	}
	if err := h.check(); err != nil {
		return err
	}
	dir := filepath.Dir(h.path)
	if err := filecheck.WritableDir(dir); err != nil {
		return err
	}
	if !h.Exists() {
		return nil
	}
	if err := unix.Faccessat(unix.AT_FDCWD, h.path, unix.W_OK, unix.AT_EACCESS); err != nil {
		return fmt.Errorf("%q is read-only. Make it writable to save changes: %w", h.path, err)
	}
	file, err := h.file.Stat()
	if err != nil {
		return err
	}
	parent, err := os.Stat(dir)
	if err != nil {
		return err
	}
	uid := uint32(os.Geteuid())
	if parent.Mode()&os.ModeSticky != 0 && uid != 0 &&
		file.Sys().(*syscall.Stat_t).Uid != uid && parent.Sys().(*syscall.Stat_t).Uid != uid {
		return fmt.Errorf("cannot replace %q: another user owns it in a shared directory", h.path)
	}
	return nil
}

// An in-place restore may preserve size and mtime.
func changeStamp(f *os.File) int64 {
	var st unix.Stat_t
	if unix.Fstat(int(f.Fd()), &st) != nil {
		return 0
	}
	return st.Ctim.Nano()
}

func checkLinks(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return errors.New("vault must be a singly linked regular file")
	}
	return nil
}

func createStage(dir *os.File, name string) (*os.File, error) {
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_CREAT|unix.O_EXCL|unix.O_RDWR|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func removeStage(dir, tmp *os.File) {
	_ = unix.Unlinkat(int(dir.Fd()), tmp.Name(), 0)
}

func publish(dir, tmp *os.File, name string, replace bool) error {
	fd := int(dir.Fd())
	if replace {
		return unix.Renameat(fd, tmp.Name(), fd, name)
	}
	return renameNew(fd, tmp.Name(), fd, name)
}

func moveNew(src, dst *Handle) error {
	parent, err := os.Open(filepath.Dir(src.path))
	if err != nil {
		return err
	}
	defer parent.Close()
	if err := renameNew(int(parent.Fd()), filepath.Base(src.path), int(dst.file.Fd()), filepath.Base(dst.path)); err != nil {
		return err
	}
	if err := errors.Join(SyncDir(dst.file), SyncDir(parent)); err != nil {
		return errors.Join(ErrUncertain, err)
	}
	return nil
}

func syncPublished(dir, _ *os.File) error { return SyncDir(dir) }

// CheckOutput checks the new filename and its availability before the caller
// prompts. WriteOutput takes the same reservation again for publication.
func CheckOutput(path string) (string, error) {
	if err := filecheck.NewFile(path); err != nil {
		return "", err
	}
	dest, err := Resolve(path)
	if err != nil {
		return "", err
	}
	dir, err := openOutputParent(dest)
	if err != nil {
		return "", err
	}
	return dest, dir.Close()
}

func openOutputParent(path string) (*os.File, error) {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_SH); err != nil {
		dir.Close()
		return nil, err
	}
	reservation, err := lockName(dir, path, false)
	if err != nil {
		dir.Close()
		return nil, err
	}
	if reservation != nil {
		reservation.Close()
	}
	return dir, nil
}

// WriteOutput durably publishes a new file at path. A shared directory lock
// keeps the output out of a pending vault's destination during publication.
func WriteOutput(path string, data []byte) (string, error) {
	path, err := Resolve(path)
	if err != nil {
		return "", err
	}
	dir, err := openOutputParent(path)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	tmp, err := stage(dir, ".localvault-out-", data)
	if err != nil {
		return "", err
	}
	fd := int(dir.Fd())
	if err := tmp.Close(); err != nil {
		unix.Unlinkat(fd, tmp.Name(), 0)
		return "", err
	}
	if err := renameNew(fd, tmp.Name(), fd, filepath.Base(path)); err != nil {
		unix.Unlinkat(fd, tmp.Name(), 0)
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("%q: %w; choose a new path", path, os.ErrExist)
		}
		return "", fmt.Errorf("%q: %w", path, err)
	}
	if err := SyncDir(dir); err != nil {
		return "", fmt.Errorf("%q was created, but its directory could not be synced: %w", path, err)
	}
	return path, nil
}
