package vaultlock

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// The system temp directory is shared across credentials and independent of
// TMPDIR. Its lock files contain no vault data and stay at stable names.
const lockPrefix = ".localvault-name-v1-"

func foldedName(s string) string {
	return norm.NFD.String(cases.Fold().String(norm.NFD.String(s)))
}

func isReservationPath(dir, name string) bool {
	digest, ok := strings.CutPrefix(foldedName(name), lockPrefix)
	if !ok || len(digest) != hex.EncodedLen(sha256.Size) {
		return false
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return false
	}
	parent, err := os.Stat(dir)
	temp, e := os.Stat("/tmp")
	return err == nil && e == nil && os.SameFile(parent, temp)
}

// The caller holds the parent directory guard. Only first-time setup creates
// a lock file; missing-file reads and ordinary output preflights just probe it.
func lockName(dir *os.File, path string, create bool) (*os.File, error) {
	info, err := dir.Stat()
	if err != nil {
		return nil, err
	}
	st := info.Sys().(*syscall.Stat_t)
	key := fmt.Sprintf("%d/%d/%s", st.Dev, st.Ino, foldedName(filepath.Base(path)))
	name := fmt.Sprintf("/tmp/%s%x", lockPrefix, sha256.Sum256([]byte(key)))
	flags := os.O_RDONLY | unix.O_NOFOLLOW | unix.O_NONBLOCK
	f, err := os.OpenFile(name, flags, 0)
	if errors.Is(err, os.ErrNotExist) {
		if !create {
			return nil, nil
		}
		f, err = os.OpenFile(name, flags|os.O_CREATE|os.O_EXCL, 0444)
		if err == nil {
			err = f.Chmod(0444) // a private umask must not exclude other readers
			if err != nil {
				f.Close()
				return nil, err
			}
		}
	}
	if err != nil {
		return nil, err
	}
	info, err = f.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Size() != 0 || info.Sys().(*syscall.Stat_t).Nlink != 1 || info.Mode().Perm() != 0444) {
		err = fmt.Errorf("invalid LocalVault name lock %q", name)
	}
	if err == nil {
		err = tryLock(f, unix.LOCK_EX)
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot use %q during setup: %w", path, err)
	}
	return f, nil
}
