package vaultlock

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func createStage(dir *os.File, name string) (*os.File, error) {
	sa, err := privateAccess()
	if err != nil {
		return nil, err
	}
	return openFile(filepath.Join(dir.Name(), name), windows.GENERIC_READ|windows.GENERIC_WRITE, windows.CREATE_NEW, windows.FILE_FLAG_WRITE_THROUGH, sa)
}

func removeStage(_, tmp *os.File) { _ = os.Remove(tmp.Name()) }

// MoveFileEx publishes a new name exclusively. Replacing an open destination
// needs FileRenameInformationEx with POSIX semantics, even with delete sharing.
// Both the old and staged vault keep their locks throughout the rename.
func publish(dir, tmp *os.File, name string, replace bool) error {
	if !replace {
		src, err := windows.UTF16PtrFromString(tmp.Name())
		if err != nil {
			return err
		}
		dest, err := windows.UTF16PtrFromString(filepath.Join(dir.Name(), name))
		if err != nil {
			return err
		}
		return windows.MoveFileEx(src, dest, windows.MOVEFILE_WRITE_THROUGH)
	}

	// Keep DELETE access on this short-lived handle. Ordinary backup readers
	// can then open the published snapshot without requesting delete sharing.
	f, err := openFile(tmp.Name(), windows.DELETE|windows.GENERIC_WRITE, windows.OPEN_EXISTING, windows.FILE_FLAG_WRITE_THROUGH, nil)
	if err != nil {
		return err
	}
	defer f.Close()
	staged, err := tmp.Stat()
	if err != nil {
		return err
	}
	source, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(staged, source) {
		return ErrChanged
	}

	leaf, err := windows.UTF16FromString(name)
	if err != nil {
		return err
	}
	// FILE_RENAME_INFORMATION_EX contains one relative filename component.
	var rename struct {
		Flags          uint32
		RootDirectory  windows.Handle
		FileNameLength uint32
		FileName       [windows.MAX_PATH]uint16
	}
	if len(leaf) > len(rename.FileName) {
		return windows.ERROR_FILENAME_EXCED_RANGE
	}
	rename.Flags = windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS
	rename.RootDirectory = windows.Handle(dir.Fd())
	rename.FileNameLength = uint32(2 * (len(leaf) - 1))
	copy(rename.FileName[:], leaf)
	const fileRenameInformationEx = 65 // FILE_INFORMATION_CLASS
	return windows.NtSetInformationFile(windows.Handle(f.Fd()), &windows.IO_STATUS_BLOCK{},
		(*byte)(unsafe.Pointer(&rename)), uint32(unsafe.Sizeof(rename)), fileRenameInformationEx)
}

func moveNew(src, dst *Handle) error {
	// MoveFileEx is write-through and all open vault handles share delete access.
	return publish(dst.file, src.file, filepath.Base(dst.path), false)
}

// The rename is write-through. Flush the published file handle as the final
// durability barrier. Directory fsync is a Unix operation.
func syncPublished(_, tmp *os.File) error { return SyncDir(tmp) }

func outputDestination(path string) (*Handle, error) {
	path, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	h, err := reserveMissing(path, true)
	if err != nil {
		return nil, err
	}
	if h == nil {
		return nil, fmt.Errorf("%q: %w; choose a new path", path, os.ErrExist)
	}
	return h, nil
}

func CheckOutput(path string) (string, error) {
	h, err := outputDestination(path)
	if err != nil {
		return "", err
	}
	defer h.Close()
	return h.path, nil
}

func WriteOutput(path string, data []byte) (string, error) {
	h, err := outputDestination(path)
	if err != nil {
		return "", err
	}
	defer h.Close()
	tmp, err := stage(h.file, ".localvault-out-", data)
	if err != nil {
		return "", err
	}
	if err := publish(h.file, tmp, filepath.Base(h.path), false); err != nil {
		tmp.Close()
		removeStage(h.file, tmp)
		return "", fmt.Errorf("%q: %w", h.path, err)
	}
	err = syncPublished(h.file, tmp)
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("%q was created: %w", h.path, err)
	}
	return h.path, nil
}
