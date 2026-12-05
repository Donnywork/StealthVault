package keystore

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"sort"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
)

// verifyEntry checks the immutable profile facts without recomputing the
// destination warning against accounts imported after signing.
func (v *Vault) verifyEntry(e *history.Entry) error {
	r := e.Review
	if r.Owner != nil {
		req, err := envelope.ParseRequest(e.Request)
		if err != nil {
			return err
		}
		key, err := v.StealthKey(*r.Owner, req.Params.Stealth.EphemeralPubKey, r.From)
		if err != nil {
			return err
		}
		Wipe(key)
		if r.OwnedDestination && (r.Recipient() == nil || !v.Has(*r.Recipient())) {
			return errors.New("recorded destination is missing from vault")
		}
	} else if !v.Has(r.From) {
		return errors.New("recorded sender is missing from vault")
	}
	if r.MetaAddress != nil {
		meta, err := v.StealthMetaAddress(r.From)
		if err != nil || !bytes.Equal(r.MetaAddress, meta) {
			return errors.New("registration differs from vault profile")
		}
	}
	return nil
}

// Verify checks every account's private key and each historic transaction,
// including records outside the first page. Read/decode already checked the
// effective settings, profile seals, record order, signatures and reviews.
func (v *Vault) Verify() error {
	for i := range v.file.Keys {
		k, err := v.file.keyAt(v.master, i)
		if err != nil {
			return err
		}
		Wipe(k)
	}
	for i := range v.file.Records {
		e := &v.file.Records[i]
		if err := v.verifyEntry(e); err != nil {
			return fmt.Errorf("history entry %d: %w", e.ID, err)
		}
	}
	return nil
}

func (v *Vault) VerifySaved(password string) error {
	src, h, err := v.store.openSnapshot(v.lock)
	if err != nil {
		return err
	}
	defer src.Close()
	f, master, err := decrypt(src, h, password)
	if err != nil {
		return err
	}
	defer clear(master)
	saved := Vault{file: f, master: master}
	return saved.Verify()
}

func cloneRecord(e history.Entry) history.Entry {
	e.Request = bytes.Clone(e.Request)
	e.Response = bytes.Clone(e.Response)
	if e.Limits.MaxFeePerGas != nil {
		e.Limits.MaxFeePerGas = new(big.Int).Set(e.Limits.MaxFeePerGas)
	}
	if e.Owner != nil {
		owner := *e.Owner
		e.Owner = &owner
	}
	return e
}

func (v *Vault) Append(e history.Entry) (int64, error) {
	return v.AppendRecords([]history.Entry{e})
}

// AppendRecords validates every entry and commits all of them in one encrypted save.
func (v *Vault) AppendRecords(entries []history.Entry) (int64, error) {
	if len(entries) == 0 || int64(len(entries)) > math.MaxInt64-v.file.HighWater {
		return 0, errors.New("invalid transaction history batch size")
	}
	next := *v.file
	next.Records = slices.Clip(next.Records)
	for _, entry := range entries {
		entry = cloneRecord(entry)
		next.HighWater++
		entry.ID = next.HighWater
		if err := entry.Decode(); err != nil {
			return 0, err
		}
		if err := v.verifyEntry(&entry); err != nil {
			return 0, err
		}
		next.Records = append(next.Records, entry)
	}
	if err := v.replace(&next); err != nil {
		return 0, err
	}
	return next.HighWater, nil
}

func (v *Vault) Page(before int64) ([]history.Entry, error) {
	records := v.file.Records
	end := len(records)
	if before != 0 {
		end = sort.Search(end, func(i int) bool { return records[i].ID >= before })
	}
	// Unlock already decoded each record and checked its signature. Recheck
	// only the profile facts, so no record is shown under a different profile.
	var out []history.Entry
	for i := end - 1; i >= 0 && len(out) <= history.PageSize; i-- {
		e := cloneRecord(records[i])
		if err := v.verifyEntry(&e); err != nil {
			return nil, fmt.Errorf("history entry %d: %w", e.ID, err)
		}
		out = append(out, e)
	}
	return out, nil
}

func (v *Vault) HistoryCount() int { return len(v.file.Records) }

// A nil cutoff means all records. The caller retains these IDs through confirmation.
func (v *Vault) Matching(cutoff *time.Time) map[int64]bool {
	ids := make(map[int64]bool)
	for _, e := range v.file.Records {
		if cutoff == nil || e.SignedAt.Before(*cutoff) {
			ids[e.ID] = true
		}
	}
	return ids
}
func (v *Vault) Clear(ids map[int64]bool) error {
	if len(ids) == 0 {
		return nil
	}
	next := *v.file
	next.Records = nil
	var removed []history.Entry
	for _, e := range v.file.Records {
		if ids[e.ID] {
			removed = append(removed, e)
		} else {
			next.Records = append(next.Records, e)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	if err := v.replace(&next); err != nil {
		return err
	}
	for _, e := range removed {
		clear(e.Request)
		clear(e.Response)
	}
	return nil
}
