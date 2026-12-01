package keystore

import (
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"path/filepath"

	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/history"
)

const historyHeadAAD = "localvault/history-checkpoint/v2"

var zeroHistoryHead history.Head

func (f *file) setHistoryHead(master []byte, h history.Head) error {
	data := binary.BigEndian.AppendUint64(nil, uint64(h.Count))
	s, err := seal(master, append(data, h.Digest[:]...), []byte(historyHeadAAD))
	if err == nil {
		f.HistoryCheckpoint = &s
	}
	return err
}

func (v *Vault) historyHead() (*history.Head, error) {
	if v.file.HistoryCheckpoint == nil {
		return nil, nil // legacy v2
	}
	b, err := open(v.master, *v.file.HistoryCheckpoint, []byte(historyHeadAAD))
	if err != nil || len(b) != 8+sha256.Size {
		return nil, errors.New("cannot authenticate the vault's history checkpoint")
	}
	h := history.Head{Count: int64(binary.BigEndian.Uint64(b)), Digest: [sha256.Size]byte(b[8:])}
	if h.Count < 0 || h.Count == 0 && h != zeroHistoryHead {
		return nil, errors.New("invalid vault history checkpoint")
	}
	return &h, nil
}

func (v *Vault) saveHistoryHead(h history.Head) error {
	next := *v.file
	if next.HistoryCheckpoint == nil {
		next.MasterKey = next.trackedMaster
		next.trackedMaster = sealed{}
	}
	if err := next.setHistoryHead(v.master, h); err != nil {
		return err
	}
	return v.replace(&next)
}

// Use the checkpoint when this session already has the vault unlocked.
func (s *Store) checkHistoryFile(v *Vault) error {
	if v == nil {
		return history.CheckPublic(s.Dir)
	}
	h, err := v.History(false)
	if err != nil || h == nil {
		return err
	}
	return h.Close()
}

// CheckSigningStorage checks the files needed to record a signed response.
func (s *Store) CheckSigningStorage(v *Vault) error {
	if err := filecheck.WritableDir(filepath.Clean(s.Dir), false); err != nil {
		return err
	}
	return s.checkHistoryFile(v)
}

// History opens the sidecar for the duration of an operation under the vault
// lock. Only the domain-separated history key reaches the storage layer.
func (v *Vault) History(create bool) (*history.Store, error) {
	if len(v.master) == 0 {
		return nil, errors.New("vault is locked")
	}
	key, err := hkdf.Key(sha256.New, v.master, nil, "localvault/history/v1", 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	head, err := v.historyHead()
	if err != nil {
		return nil, err
	}
	// A previous rename may be visible even if syncing its directory failed.
	// Confirm the baseline before allowing another SQLite commit, so recovery
	// can never have more than one uncheckpointed append.
	if create {
		if err := syncDir(v.store.Dir); err != nil {
			return nil, err
		}
	}
	return history.Open(v.store.Dir, key, create, history.Binding{Expected: head, Owns: v.Has, Save: v.saveHistoryHead})
}
