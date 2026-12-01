package filecheck

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDestinationChecks(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	if err := NewFile(out); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(dir, "new", "nested", "out")
	if err := NewFile(nested); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file with missing parent: %v", err)
	}
	if _, err := NewDir(nested, ""); err != nil {
		t.Fatalf("restore with missing parents: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("checking paths created entries: %v, %v", entries, err)
	}

	// A regular file and a dangling symlink both prevent directory creation.
	if err := os.WriteFile(out, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "absent"), link); err != nil {
		t.Fatal(err)
	}
	for _, occupied := range []string{out, link} {
		for _, path := range []string{occupied, filepath.Join(occupied, "vault")} {
			if err := NewFile(path); err == nil {
				t.Errorf("accepted file destination %q", path)
			}
			if _, err := NewDir(path, ""); err == nil {
				t.Errorf("accepted restore destination %q", path)
			}
		}
	}
}

func TestOutputParentPermissions(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write despite directory permission bits")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := NewFile(filepath.Join(dir, "out")); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("output in read-only directory: %v", err)
	}
	if _, err := NewDir(filepath.Join(dir, "nested", "vault"), ""); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("restore under read-only ancestor: %v", err)
	}
}
