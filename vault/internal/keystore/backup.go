package keystore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"

	"github.com/Donnywork/localvault/internal/vaultlock"
)

func (v *Vault) SnapshotID() string { return hex.EncodeToString(v.digest[:]) }

// BackUp copies the committed encrypted snapshot. An existing copy is only
// replaced when its bytes match the last backup recorded on this computer.
func (v *Vault) BackUp(path, lastID string) error {
	src, err := v.lock.Read()
	if err != nil {
		return err
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, int64(v.store.limit())+1))
	if err != nil {
		return err
	}
	if len(data) > v.store.limit() || sha256.Sum256(data) != v.digest {
		return vaultlock.ErrChanged
	}
	if v.Matches(path) {
		return errors.New("choose a place separate from the open vault file")
	}
	dst, err := vaultlock.AcquireInExistingDir(path)
	if err != nil {
		return err
	}
	defer dst.Close()
	var previous [sha256.Size]byte
	if dst.Exists() {
		f, err := dst.Read()
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(f, int64(v.store.limit())+1))
		f.Close()
		if err != nil {
			return err
		}
		copy(previous[:], hash.Sum(nil))
		if n <= int64(v.store.limit()) && previous == v.digest {
			return nil
		}
		if n > int64(v.store.limit()) || hex.EncodeToString(previous[:]) != lastID {
			return errors.New("the backup file was changed elsewhere; choose another folder to keep both copies")
		}
	}
	return dst.Save(data, previous)
}
