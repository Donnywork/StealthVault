//go:build windows && bundledlauncher && !nogui

package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// The release builder supplies the console executable for the target GOARCH.
//
//go:embed svault.com
var launcher []byte

func init() {
	if len(os.Args) > 1 {
		attachParentConsole()
	}
	if err := installLauncher(); err != nil {
		fmt.Fprintln(os.Stderr, "Could not install the svault console launcher:", err)
	}
}

func attachParentConsole() {
	attach := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")
	const attachParentProcess = 0xffffffff
	if ok, _, _ := attach.Call(attachParentProcess); ok == 0 {
		return
	}
	// Go initialized its standard files before the GUI process had a console.
	// Reopen console streams while keeping inherited pipes and files intact.
	for _, stream := range []struct {
		file   **os.File
		device string
		mode   int
	}{{&os.Stdin, "CONIN$", os.O_RDONLY}, {&os.Stdout, "CONOUT$", os.O_WRONLY}, {&os.Stderr, "CONOUT$", os.O_WRONLY}} {
		h := windows.Handle((*stream.file).Fd())
		typ, err := windows.GetFileType(h)
		var mode uint32
		if err == nil && (typ != windows.FILE_TYPE_CHAR || windows.GetConsoleMode(h, &mode) != nil) {
			continue
		}
		if f, err := os.OpenFile(stream.device, stream.mode, 0); err == nil {
			*stream.file = f
		}
	}
}

func installLauncher() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	path := strings.TrimSuffix(exe, filepath.Ext(exe)) + ".com"
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%q must be a regular file", path)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// Publish complete bytes on the same volume. Concurrent launches may both
	// stage a copy, but only the first can claim the destination.
	f, err := os.CreateTemp(filepath.Dir(exe), ".svault-launcher-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(launcher)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	src, err := windows.UTF16PtrFromString(f.Name())
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	err = windows.MoveFileEx(src, dst, windows.MOVEFILE_WRITE_THROUGH)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}
