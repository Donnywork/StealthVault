package keystore

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"unicode/utf8"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/snapshot"
)

var be = binary.BigEndian

// Marshal one bounded item at a time so an oversized candidate cannot cause
// an unbounded temporary allocation before the capacity check.
func (f *file) encode(limit int) ([]byte, error) {
	if limit < 32 || uint64(len(f.Keys)) > math.MaxUint32 || uint64(len(f.Records)) > math.MaxUint32 {
		return nil, snapshot.ErrCapacity
	}
	out := be.AppendUint64(nil, f.Settings.MaxGas)
	out = be.AppendUint64(out, f.Settings.MaxFeePerGasGwei)
	out = be.AppendUint64(out, uint64(f.HighWater))
	out = be.AppendUint32(out, uint32(len(f.Keys)))
	out = be.AppendUint32(out, uint32(len(f.Records)))
	add := func(value any) error {
		b, err := json.Marshal(value)
		if err != nil {
			return err
		}
		defer clear(b)
		if len(b) > limit-len(out)-4 {
			return snapshot.ErrCapacity
		}
		out = be.AppendUint32(out, uint32(len(b)))
		out = append(out, b...)
		return nil
	}
	for _, e := range f.Keys {
		if err := add(e); err != nil {
			clear(out)
			return nil, err
		}
	}
	for i := range f.Records {
		r := &f.Records[i]
		if len(r.Request) > envelope.MaxSize || len(r.Response) > envelope.MaxSize {
			clear(out)
			return nil, errors.New("oversized history envelope")
		}
		if err := add(r); err != nil {
			clear(out)
			return nil, err
		}
	}
	return out, nil
}

func decodeFile(data []byte) (*file, error) {
	if len(data) < 32 {
		return nil, errors.New("missing snapshot settings or counts")
	}
	f := &file{}
	f.Settings.MaxGas = be.Uint64(data)
	f.Settings.MaxFeePerGasGwei = be.Uint64(data[8:])
	if _, err := f.Settings.Limits(); err != nil {
		return nil, err
	}
	f.HighWater = int64(be.Uint64(data[16:]))
	keys, records := be.Uint32(data[24:]), be.Uint32(data[28:])
	if (keys == 0 && f.HighWater != 0) || int64(records) > f.HighWater {
		return nil, errors.New("invalid account count or history high-water ID")
	}
	data = data[32:]
	read := func(value any) error {
		if len(data) < 4 {
			return errors.New("missing snapshot frame")
		}
		n := uint64(be.Uint32(data))
		data = data[4:]
		if n > uint64(len(data)) {
			return errors.New("truncated snapshot frame")
		}
		frame := data[:n]
		if !utf8.Valid(frame) {
			return errors.New("invalid UTF-8 in snapshot frame")
		}
		data = data[n:]
		dec := json.NewDecoder(bytes.NewReader(frame))
		dec.DisallowUnknownFields()
		if err := dec.Decode(value); err != nil {
			return err
		}
		if len(bytes.Trim(frame[dec.InputOffset():], " \t\n\r")) != 0 {
			return errors.New("extra value in snapshot frame")
		}
		return nil
	}
	for range keys {
		var e entry
		if err := read(&e); err != nil {
			return nil, err
		}
		f.Keys = append(f.Keys, e)
	}
	var last int64
	for range records {
		var e history.Entry
		if err := read(&e); err != nil {
			return nil, err
		}
		if e.ID <= last || e.ID > f.HighWater {
			return nil, errors.New("invalid history record ID")
		}
		if err := e.Decode(); err != nil {
			return nil, fmt.Errorf("history entry %d: %w", e.ID, err)
		}
		last = e.ID
		f.Records = append(f.Records, e)
	}
	if len(data) != 0 {
		return nil, errors.New("unexpected bytes after snapshot payload")
	}
	return f, nil
}

// decrypt reads the payload after a checked header and unlocks its accounts.
func decrypt(src io.Reader, h snapshot.Header, password string) (*file, []byte, error) {
	master, err := h.Unwrap(password)
	if err != nil {
		return nil, nil, err
	}
	plain, err := h.ReadPayload(src, master)
	if err != nil {
		clear(master)
		return nil, nil, err
	}
	defer clear(plain)
	f, err := decodeFile(plain)
	if err == nil {
		err = f.unlockAccounts(master)
	}
	if err != nil {
		clear(master)
		return nil, nil, err
	}
	return f, master, nil
}
