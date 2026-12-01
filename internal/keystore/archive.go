package keystore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Donnywork/localvault/internal/bundle"
	"github.com/Donnywork/localvault/internal/config"
	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/history"
	"golang.org/x/sys/unix"
)

type ArchiveSummary struct{ Accounts, Signatures int }

func (s ArchiveSummary) String() string {
	return fmt.Sprintf("%d account(s), %d signed transaction record(s)", s.Accounts, s.Signatures)
}

func regularFile(path string, flags int) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK|flags, 0)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("expected a regular file at %q", path)
	}
	return f, nil
}

func memberBytes(path string, max int64) ([]byte, error) {
	f, err := regularFile(path, unix.O_NOFOLLOW)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if filepath.Base(path) == "config.json" {
		fi, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if fi.Mode().Perm()&0022 != 0 {
			return nil, fmt.Errorf("%q is writable by other users; fix its permissions before backup", path)
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%q exceeds the %d-byte backup limit", path, max)
	}
	return b, err
}

// IsArchive distinguishes the versioned binary archive family from JSON key exports.
func IsArchive(path string) (bool, error) {
	f, err := regularFile(path, 0) // a user-selected backup may be a symlink
	if err != nil {
		return false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false, err
	}
	return bundle.CheckHeader(f, fi.Size())
}

// Inspect the actual staged files. Authenticate every key and history record
// before a backup is published or a restored directory becomes visible.
func inspectArchiveDir(dir, password string) (ArchiveSummary, error) {
	var summary ArchiveSummary
	st := Store{Dir: dir}
	v, err := st.Open(password)
	if err != nil {
		return summary, err
	}
	defer v.Close()
	for i := range v.file.Keys {
		k, err := v.file.keyAt(v.master, i)
		if err != nil {
			return summary, err
		}
		Wipe(k)
		summary.Accounts++
	}
	if _, err := config.Load(dir); err != nil {
		return summary, err
	}
	h, err := v.History(false)
	if err != nil || h == nil {
		return summary, err
	}
	defer h.Close()
	summary.Signatures, err = h.Verify(v.Has)
	return summary, err
}

// CheckBackupFiles checks the snapshot inputs before requesting a password.
// An unlocked session already owns the lock and can check its history checkpoint.
func (s *Store) CheckBackupFiles(v *Vault) error {
	if v == nil {
		if err := s.CheckAvailable(false); err != nil {
			return err
		}
	} else if _, err := s.load(); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("no saved vault at %q; add or import an account first", s.Path())
		}
		return err
	}
	if _, err := os.Readlink(config.Path(s.Dir)); err == nil {
		return fmt.Errorf("cannot back up a symbolic link at %q", config.Path(s.Dir))
	}
	if _, err := config.Load(s.Dir); err != nil {
		return err
	}
	return s.checkHistoryFile(v)
}

// Backup snapshots under the unlocked vault's exclusive lock. The same
// password unlocks the original vault and the independently salted archive.
func (v *Vault) Backup(dest, password string) (ArchiveSummary, error) {
	var summary ArchiveSummary
	if v.master == nil {
		return summary, errors.New("unlock the vault first")
	}
	dest, err := v.store.OutputPath(dest)
	if err != nil {
		return summary, err
	}
	tmp, err := os.MkdirTemp("", "localvault-snapshot-*")
	if err != nil {
		return summary, err
	}
	defer os.RemoveAll(tmp)
	// Opening history may durably finish an interrupted checkpoint. Capture
	// vault.json after that reconciliation, under the same vault lock.
	h, err := v.History(false)
	if err != nil {
		return summary, err
	}
	if h != nil {
		defer h.Close()
	}
	files := make(map[string][]byte)
	for name, limit := range map[string]int64{fileName: maxFileSize, "config.json": 4096} {
		b, err := memberBytes(filepath.Join(v.store.Dir, name), limit)
		if name == "config.json" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return summary, err
		}
		if err := WriteNewFile(filepath.Join(tmp, name), b); err != nil {
			return summary, err
		}
		files[name] = b
	}
	if h != nil {
		path := filepath.Join(tmp, history.FileName)
		// Create the target privately before SQLite writes its snapshot.
		err = WriteNewFile(path, nil)
		if err == nil {
			err = h.Snapshot(path)
		}
		if err != nil {
			return summary, err
		}
		files[history.FileName], err = memberBytes(path, bundle.MaxHistory)
		if err != nil {
			return summary, err
		}
	}
	summary, err = inspectArchiveDir(tmp, password)
	if err != nil {
		return summary, err
	}
	data, err := bundle.Encode(files, password)
	if err != nil {
		return summary, err
	}
	f, err := os.CreateTemp(outputParent(dest), ".localvault-archive-*")
	if err != nil {
		return summary, err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return summary, err
	}
	return summary, publish(f.Name(), dest)
}

// ReadArchive verifies into a private staging directory. An empty destination
// means verify only. Restore publishes the whole directory without replacement.
func ReadArchive(src, password, dest string) (ArchiveSummary, error) {
	var summary ArchiveSummary
	f, err := regularFile(src, 0)
	if err != nil {
		return summary, err
	}
	defer f.Close()
	files, err := bundle.Decode(f, password)
	if err != nil {
		return summary, err
	}
	parent := ""
	if dest != "" {
		dest, err = filecheck.NewDir(dest, "")
		if err != nil {
			return summary, err
		}
		parent = filepath.Dir(dest)
		if err := filecheck.EnsureVaultDir(parent); err != nil {
			return summary, err
		}
	}
	tmp, err := os.MkdirTemp(parent, ".localvault-restore-*")
	if err != nil {
		return summary, err
	}
	defer os.RemoveAll(tmp)
	for name, b := range files {
		if err := WriteNewFile(filepath.Join(tmp, name), b); err != nil {
			return summary, err
		}
	}
	summary, err = inspectArchiveDir(tmp, password)
	if err != nil || dest == "" {
		return summary, err
	}
	if err := syncDir(tmp); err != nil {
		return summary, err
	}
	return summary, publish(tmp, dest)
}

func publish(from, to string) error {
	// Staging and verification take time. Another vault may have been
	// initialized in the destination directory since the path prompt.
	if _, err := filecheck.VaultPath(to, ""); err != nil {
		return err
	}
	if err := renameNew(from, to); err != nil {
		return fmt.Errorf("cannot publish to %q (needs a new path): %w", to, err)
	}
	if err := syncDir(outputParent(to)); err != nil {
		return fmt.Errorf("%q was published, but its directory could not be synced: %w", to, err)
	}
	return nil
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
