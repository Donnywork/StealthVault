package vaultlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const shareAll = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

// Resolve the parent, preserving the final component for a no-follow open.
// Only ordinary drive paths and filenames can name a vault or an output.
func Resolve(path string) (string, error) {
	_, name := filepath.Split(path)
	if !filepath.IsLocal(name) || name == "." || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return "", fmt.Errorf("expected a regular filename, got %q", path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' || !filepath.IsLocal(strings.TrimPrefix(path[len(volume):], `\`)) {
		return "", fmt.Errorf("expected a local drive path, got %q", path)
	}
	dir, err := resolveParent(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// Walk only the uncreated suffix. A dangling reparse point is an error.
func resolveParent(dir string) (string, error) {
	_, err := os.Lstat(dir)
	if err == nil {
		return filepath.EvalSymlinks(dir)
	}
	parent := filepath.Dir(dir)
	if !errors.Is(err, os.ErrNotExist) || parent == dir {
		return "", err
	}
	real, err := resolveParent(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(real, filepath.Base(dir)), nil
}

// A Windows mode of 0600 alone inherits the directory ACL. Restrict new
// files and directories to the current user even in a shared parent.
func privateAccess() (*windows.SecurityAttributes, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	return sa, nil
}

func ensureVaultDir(dir string) error {
	info, err := os.Stat(dir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%q is not a directory", dir)
		}
		return nil
	}
	parent := filepath.Dir(dir)
	if !errors.Is(err, os.ErrNotExist) || parent == dir {
		return err
	}
	if err := ensureVaultDir(parent); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	sa, err := privateAccess()
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(name, sa); err != nil {
		if info, e := os.Stat(dir); errors.Is(err, os.ErrExist) && e == nil && info.IsDir() {
			return nil
		}
		return &os.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	return nil
}

func openFile(path string, access, disposition, flags uint32, sa *windows.SecurityAttributes) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	fd, err := windows.CreateFile(name, access, shareAll, sa, disposition, flags|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), nil
}

func openVault(path string) (*os.File, error) {
	f, err := openFile(path, windows.GENERIC_READ, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, nil)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0) {
		err = fmt.Errorf("%q must be a regular file without a reparse point", path)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func statNamed(path string) (os.FileInfo, error) {
	// Stat the handle so SameFile gets the file ID from this open.
	f, err := openFile(path, windows.FILE_READ_ATTRIBUTES, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, nil)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

// FILE_BASIC_INFO includes ChangeTime even when a sync client restores LastWriteTime.
func changeStamp(f *os.File) int64 {
	var info struct {
		CreationTime, LastAccessTime, LastWriteTime, ChangeTime int64
		FileAttributes                                          uint32
	}
	if windows.GetFileInformationByHandleEx(windows.Handle(f.Fd()), windows.FileBasicInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))) != nil {
		return 0
	}
	return info.ChangeTime
}

func checkLinks(f *os.File) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return err
	}
	if info.NumberOfLinks != 1 {
		return errors.New("vault must be a singly linked regular file")
	}
	return nil
}

func tryLock(f *os.File) error {
	// Windows enforces byte locks even on another handle in this process.
	// Lock at 1 TiB so buffered reads and the EOF probe of a full 128 MiB
	// snapshot stay clear of the locked range.
	offset := windows.Overlapped{OffsetHigh: 1 << 8}
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &offset)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrBusy
	}
	return err
}

func writableDir(path string) error {
	// FILE_WRITE_DATA on a directory is FILE_ADD_FILE.
	dir, err := openFile(path, windows.FILE_WRITE_DATA, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, nil)
	if err != nil {
		return err
	}
	return dir.Close()
}

func (h *Handle) Writable() error {
	if h.file == nil {
		return os.ErrClosed
	}
	if err := h.check(); err != nil {
		return err
	}
	if err := writableDir(filepath.Dir(h.path)); err != nil {
		return err
	}
	if !h.Exists() {
		return nil
	}
	info, err := h.file.Stat()
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0200 == 0 {
		return fmt.Errorf("%q is read-only: %w", h.path, os.ErrPermission)
	}
	f, err := openFile(h.path, windows.GENERIC_WRITE|windows.DELETE, windows.OPEN_EXISTING, 0, nil)
	if err != nil {
		return fmt.Errorf("cannot replace %q: %w", h.path, err)
	}
	return f.Close()
}
