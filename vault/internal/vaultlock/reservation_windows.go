package vaultlock

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

type nameReservation windows.Handle

func (r nameReservation) Close() error { return windows.CloseHandle(windows.Handle(r)) }

// The named object's lifetime is the reservation. Windows removes it when
// the last handle closes, including when its process exits during setup.
func reserveName(path string) (*Handle, error) {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	h, err := hold(path, dir)
	if err != nil {
		return nil, err
	}
	reservation, err := lockName(dir, filepath.Base(path))
	if err != nil {
		h.Close()
		return nil, err
	}
	h.pending = reservation
	return h, nil
}

func lockName(dir *os.File, leaf string) (nameReservation, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(dir.Fd()), &info); err != nil {
		return 0, err
	}
	key := fmt.Sprintf("%x/%x/%x/%s", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow, foldedName(strings.ToUpper(leaf)))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Global\localvault-name-v1-%x`, sha256.Sum256([]byte(key))))
	if err != nil {
		return 0, err
	}
	m, err := windows.CreateMutexEx(nil, name, 0, windows.SYNCHRONIZE)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(m)
		return 0, ErrBusy
	}
	return nameReservation(m), err
}

func reserveMissing(path string, create bool) (*Handle, error) {
	h, err := reserveName(path)
	if err != nil {
		return nil, err
	}
	_, err = os.Lstat(path)
	if !errors.Is(err, os.ErrNotExist) || !create {
		h.Close()
		return nil, err // nil retries the existing vault
	}
	if err := writableDir(h.file.Name()); err != nil {
		h.Close()
		return nil, err
	}
	return h, nil
}
