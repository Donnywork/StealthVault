// Package vaultlock gives one process at a time a vault file. It flocks the
// vault file itself, so the lock follows the file through any path alias,
// works on read-only copies and leaves no extra files next to the vault. A new
// vault reserves its filename until its first save. A save locks its
// replacement before renaming it into place, so the vault stays locked across
// atomic replacement.
package vaultlock

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/snapshot"
	"golang.org/x/sys/unix"
)

var ErrBusy = errors.New("Vault is in use")
var ErrUncertain = errors.New("vault was published with uncertain durability. Close and reopen the vault")
var ErrChanged = errors.New("vault changed outside this session. Reopen it before saving")

// Storage tests replace these to inject faults around publication.
var (
	BeforeRename = func() error { return nil }
	SyncDir      = func(d *os.File) error { return d.Sync() }
)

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

// Handle holds the lock on one vault file.
type Handle struct {
	path    string
	file    *os.File // saved vault, or its physical parent during setup
	pending *os.File // name reservation held until the first save
}

func (h *Handle) Path() string { return h.path }
func (h *Handle) Exists() bool { return h.file != nil && h.pending == nil }

func (h *Handle) Close() {
	if h.pending != nil {
		h.pending.Close()
		h.pending = nil
	}
	if h.file != nil {
		h.file.Close()
		h.file = nil
	}
}

func Acquire(path string, create bool) (*Handle, error) {
	path, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	if create {
		if err := filecheck.EnsureVaultDir(filepath.Dir(path)); err != nil {
			return nil, err
		}
	}
	return acquire(path, create)
}

func acquire(path string, create bool) (*Handle, error) {
	// An existing file may be replaced between open and flock. A missing file
	// may appear between lookup and acquisition of the name reservation.
	for range 4 {
		f, err := openVault(path)
		if errors.Is(err, os.ErrNotExist) {
			pending, err := reserveMissing(path, create)
			if pending != nil || err != nil {
				return pending, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := tryLock(f, unix.LOCK_EX); err != nil {
			f.Close()
			return nil, err
		}
		h := &Handle{path: path, file: f}
		err = h.check()
		if err == nil {
			return h, nil
		}
		f.Close()
		if !errors.Is(err, ErrChanged) && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return nil, errors.New("vault changed during lookup")
}

// A nil handle and nil error mean the file appeared during lookup.
func reserveMissing(path string, create bool) (result *Handle, err error) {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	h := &Handle{path: path, file: dir}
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
	h.pending, err = lockName(dir, path, create)
	if err != nil {
		return nil, err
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

func tryLock(f *os.File, mode int) error {
	err := unix.Flock(int(f.Fd()), mode|unix.LOCK_NB)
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

// check confirms that the path still names the locked vault or setup directory.
func (h *Handle) check() error {
	held, err := h.file.Stat()
	if err != nil {
		return err
	}
	path := h.path
	if h.pending != nil {
		path = filepath.Dir(path)
	}
	named, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(held, named) {
		return ErrChanged
	}
	if h.pending == nil && held.Sys().(*syscall.Stat_t).Nlink != 1 {
		return errors.New("vault must be a singly linked regular file")
	}
	return nil
}

// A file restored in place keeps its inode and can keep its size and mtime.
func fingerprint(f *os.File) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	info, err := f.Stat()
	if err != nil {
		return sum, err
	}
	if info.Size() > snapshot.MaxSize {
		return sum, ErrChanged
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, io.NewSectionReader(f, 0, info.Size())); err != nil {
		return sum, err
	}
	hash.Sum(sum[:0])
	return sum, nil
}

// Matches reports whether path names the locked, saved vault file.
func (h *Handle) Matches(path string) bool {
	if !h.Exists() {
		return false
	}
	held, err := h.file.Stat()
	named, e := os.Lstat(path)
	return err == nil && e == nil && named.Mode().IsRegular() && os.SameFile(held, named)
}

// Read opens the locked vault for reading.
func (h *Handle) Read() (*os.File, error) {
	if !h.Exists() {
		return nil, os.ErrNotExist
	}
	if err := h.check(); err != nil {
		return nil, err
	}
	f, err := openVault(h.path)
	if err != nil {
		return nil, err
	}
	a, err := h.file.Stat()
	b, e := f.Stat()
	if err != nil || e != nil || !os.SameFile(a, b) {
		f.Close()
		return nil, ErrChanged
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

// Stage and publish relative to one directory descriptor. It stays valid even
// if the directory is renamed while the snapshot is being prepared.
func stage(dir *os.File, prefix string, data []byte) (*os.File, error) {
	name := prefix + rand.Text() + ".tmp"
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_CREAT|unix.O_EXCL|unix.O_RDWR|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	tmp := os.NewFile(uintptr(fd), name)
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if err != nil {
		tmp.Close()
		unix.Unlinkat(int(dir.Fd()), name, 0)
		return nil, err
	}
	return tmp, nil
}

// Save publishes a first snapshot exclusively and replaces a saved vault
// atomically after checking the digest of the snapshot the caller unlocked.
// The staged inode is already locked when it becomes visible.
func (h *Handle) Save(data []byte, previous [sha256.Size]byte) error {
	if err := h.Writable(); err != nil {
		return err
	}
	dir := h.file
	if h.Exists() {
		var err error
		dir, err = os.Open(filepath.Dir(h.path))
		if err != nil {
			return err
		}
		defer dir.Close()
	}
	tmp, err := stage(dir, ".lvsave-", data)
	if err != nil {
		return err
	}
	fd := int(dir.Fd())
	published := false
	defer func() {
		if !published {
			tmp.Close()
			unix.Unlinkat(fd, tmp.Name(), 0)
		}
	}()
	if err := tryLock(tmp, unix.LOCK_EX); err != nil {
		return err
	}
	if err := BeforeRename(); err != nil {
		return err
	}
	name := filepath.Base(h.path)
	if h.Exists() {
		current, readErr := fingerprint(h.file)
		if readErr != nil {
			return readErr
		}
		if current != previous {
			return ErrChanged
		}
	}
	if err := h.check(); err != nil {
		return err
	}
	if h.Exists() {
		err = unix.Renameat(fd, tmp.Name(), fd, name)
	} else {
		err = renameNew(fd, tmp.Name(), name)
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: tmp.Name(), New: h.path, Err: err}
	}
	published = true
	syncErr := SyncDir(dir)
	h.Close()
	h.file = tmp
	if syncErr != nil {
		return errors.Join(ErrUncertain, syncErr)
	}
	return nil
}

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
	if err := renameNew(fd, tmp.Name(), filepath.Base(path)); err != nil {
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
