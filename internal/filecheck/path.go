// Package filecheck checks user-selected destinations before an interactive
// prompt. Writers still enforce exclusive creation when publishing a file.
package filecheck

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// WritableDir accepts missing ancestors only for operations that create them.
func WritableDir(dir string, createParents bool) error {
	if createParents {
		var err error
		dir, err = VaultPath(dir, "")
		if err != nil {
			return err
		}
	}
	for {
		fi, err := os.Stat(dir)
		if err == nil {
			if !fi.IsDir() {
				return fmt.Errorf("%q is not a directory", dir)
			}
			if err := unix.Faccessat(unix.AT_FDCWD, dir, unix.W_OK|unix.X_OK, unix.AT_EACCESS); err != nil {
				return fmt.Errorf("cannot write in %q: %w", dir, err)
			}
			return nil
		}
		if !createParents || !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// A dangling symlink occupies the name Mkdir would need.
		if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return err
			}
			return fmt.Errorf("directory %q is a dangling symlink", dir)
		}
		dir = filepath.Dir(dir)
	}
}

func unused(path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("%q: %w; choose a new path", path, os.ErrExist)
	}
	return nil
}

func NewFile(path string) error {
	dir, name := filepath.Split(path)
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("expected a new filename, got %q", path)
	}
	if err := unused(path); err != nil {
		return err
	}
	if dir == "" {
		dir = "."
	}
	// Preserve link/.. in user-selected file paths.
	return WritableDir(dir, false)
}

// ResolveDir returns a physical absolute path, including for directories whose
// final components will be created by restore. Resolve links before processing
// ".." so the displayed destination is also the one the filesystem will use.
func ResolveDir(path string) (string, error) {
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = cwd + "/" + path
	}
	return resolveDir(path)
}

func resolveDir(path string) (string, error) {
	path = strings.TrimRight(path, "/")
	if path == "" {
		return "/", nil
	}
	real, err := filepath.EvalSymlinks(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return real, err
	}
	dir, name := filepath.Split(path)
	// A dangling link cannot be created as a directory. Traversing ".." out
	// of a missing directory also has no current filesystem destination.
	if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) || name == ".." {
		return "", err
	}
	parent, err := resolveDir(dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, name), nil
}

func NewDir(path, activeDir string) (string, error) {
	if path == "" {
		return "", errors.New("enter a new vault directory")
	}
	if err := unused(path); err != nil {
		return "", err
	}
	dest, err := VaultPath(path, activeDir)
	if err != nil {
		return "", err
	}
	return dest, WritableDir(filepath.Dir(dest), true)
}

// OpenLockFile opens a regular lock file without following symlinks or waiting
// for a FIFO. Pass os.O_CREATE only when committing to the operation.
func OpenLockFile(path string, flags int) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK|flags, 0o600)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("expected a regular lock file at %q", path)
	}
	return f, nil
}
