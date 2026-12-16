package vaultlock

import (
	"encoding/hex"
	"os"
	"time"
)

// SnapshotDigest caches one backup's digest for status polls only. Never use
// the cache to authorize a write. Save always hashes the destination anew.
type SnapshotDigest struct {
	info    os.FileInfo
	changed int64
	checked time.Time
	digest  string
}

func sameVersion(a, b os.FileInfo) bool {
	return a != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (d *SnapshotDigest) Read(path string) (string, error) {
	f, err := openVault(path)
	if err != nil {
		*d = SnapshotDigest{}
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	// Bound reuse even on filesystems with coarse change timestamps.
	changed := changeStamp(f)
	if sameVersion(d.info, info) && d.changed == changed && time.Since(d.checked) < time.Minute {
		return d.digest, nil
	}
	sum, err := fingerprint(f)
	if err != nil {
		return "", err
	}
	current, err := statNamed(path)
	if err != nil {
		return "", err
	}
	if !sameVersion(info, current) || changed != changeStamp(f) {
		return "", ErrChanged
	}
	*d = SnapshotDigest{info: info, changed: changed, checked: time.Now(), digest: hex.EncodeToString(sum[:])}
	return d.digest, nil
}
