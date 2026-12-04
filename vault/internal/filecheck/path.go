//go:build darwin || linux

// Package filecheck checks user-selected destinations before an interactive
// prompt. Writers still enforce exclusive creation when publishing a file.
package filecheck

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%q is not a directory", dir)
	}
	return WritableDir(dir)
}

// ResolveDir returns a physical absolute path, including for directories whose
// final components will be created for a new vault. Resolve links before processing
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
