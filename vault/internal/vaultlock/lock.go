// Package vaultlock gives one process at a time a vault file. A new vault
// reserves its name until the first save. Each replacement is locked before
// publication so ownership continues across an atomic save.
package vaultlock

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/Donnywork/localvault/internal/snapshot"
)

var ErrBusy = errors.New("Vault is in use")
var ErrUncertain = errors.New("vault was published with uncertain durability. Close and reopen the vault")
var ErrChanged = errors.New("vault changed outside this session. Reopen it before saving")

// Storage tests replace these to inject faults around publication.
var (
	BeforeRename = func() error { return nil }
	SyncDir      = func(d *os.File) error { return d.Sync() }
)

// Handle holds the lock on one vault file.
type Handle struct {
	path     string
	file     *os.File    // saved vault, or its physical parent during setup
	identity os.FileInfo // file ID captured before publication can change its name
	pending  io.Closer   // name reservation held until the first save
}

func hold(path string, f *os.File) (*Handle, error) {
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &Handle{path: path, file: f, identity: info}, nil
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
		if err := ensureVaultDir(filepath.Dir(path)); err != nil {
			return nil, err
		}
	}
	return acquire(path, create)
}

// AcquireInExistingDir reserves a backup name without recreating a disconnected destination.
func AcquireInExistingDir(path string) (*Handle, error) {
	path, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	return acquire(path, true)
}

func acquire(path string, create bool) (*Handle, error) {
	// An existing file may be replaced between open and lock. A missing file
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
		if err := tryLock(f); err != nil {
			f.Close()
			return nil, err
		}
		h, err := hold(path, f)
		if err != nil {
			return nil, err
		}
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

// check confirms that the path still names the locked vault or setup directory.
func (h *Handle) check() error {
	path := h.path
	if h.pending != nil {
		path = filepath.Dir(path)
	}
	named, err := statNamed(path)
	if err != nil {
		return err
	}
	if !os.SameFile(h.identity, named) {
		return ErrChanged
	}
	if h.pending == nil {
		return checkLinks(h.file)
	}
	return nil
}

// MoveTo renames a locked vault into a new, reserved location. Never follow
// a redirected destination directory, replace another file or copy the vault.
func (h *Handle) MoveTo(path string) error {
	if !h.Exists() {
		return os.ErrNotExist
	}
	dir := filepath.Dir(path)
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return &os.PathError{Op: "mkdir", Path: dir, Err: os.ErrExist}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dst, err := Acquire(path, true)
	if err != nil {
		return err
	}
	defer dst.Close()
	if dst.Exists() {
		return os.ErrExist
	}
	if err := BeforeRename(); err != nil {
		return err
	}
	if err := h.check(); err != nil {
		return err
	}
	if err := dst.check(); err != nil {
		return err
	}
	err = moveNew(h, dst)
	if err != nil && !errors.Is(err, ErrUncertain) {
		return &os.LinkError{Op: "rename", Old: h.path, New: dst.path, Err: err}
	}
	h.path = dst.path
	return err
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
	named, err := statNamed(path)
	return err == nil && named.Mode().IsRegular() && os.SameFile(h.identity, named)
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
	opened, err := f.Stat()
	if err != nil || !os.SameFile(h.identity, opened) {
		f.Close()
		return nil, ErrChanged
	}
	return f, nil
}

// Stage and flush the complete snapshot in its destination directory.
func stage(dir *os.File, prefix string, data []byte) (*os.File, error) {
	name := prefix + rand.Text() + ".tmp"
	tmp, err := createStage(dir, name)
	if err != nil {
		return nil, err
	}
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if err != nil {
		tmp.Close()
		removeStage(dir, tmp)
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
	published := false
	defer func() {
		if !published {
			tmp.Close()
			removeStage(dir, tmp)
		}
	}()
	if err := tryLock(tmp); err != nil {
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
	identity, err := tmp.Stat()
	if err != nil {
		return err
	}
	err = publish(dir, tmp, name, h.Exists())
	if err != nil {
		return &os.LinkError{Op: "rename", Old: tmp.Name(), New: h.path, Err: err}
	}
	published = true
	syncErr := syncPublished(dir, tmp)
	h.Close()
	h.file = tmp
	h.identity = identity
	if syncErr != nil {
		return errors.Join(ErrUncertain, syncErr)
	}
	return nil
}
