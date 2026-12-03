package snapshot

import (
	"bytes"
	"errors"
	"testing"
)

func TestAuthenticatedHeaderAndSize(t *testing.T) {
	h, master, err := New(Magic, "test password", 16)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(master)
	data := []byte("a sample payload")
	limit := HeaderSize + TagSize + len(data)
	a, err := h.Seal(master, data, limit)
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Seal(master, data, limit)
	if err != nil || bytes.Equal(a, b) {
		t.Fatal("nonce reuse", err)
	}
	if _, err := h.Seal(master, data, limit-1); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	decode := func(encoded []byte, password string) ([]byte, error) {
		r := bytes.NewReader(encoded)
		h, err := ReadHeader(r, Magic, int64(r.Len()), int64(limit))
		if err != nil {
			return nil, err
		}
		key, err := h.Unwrap(password)
		if err != nil {
			return nil, err
		}
		defer clear(key)
		return h.ReadPayload(r, key)
	}
	if got, err := decode(a, "test password"); err != nil || !bytes.Equal(got, data) {
		t.Fatal(err)
	}
	if _, err := decode(a, "other"); !errors.Is(err, ErrPassword) {
		t.Fatal(err)
	}
	for _, idx := range []int{0, 9, 13, 17, 21, 22, 54, 66, 121, 122, len(a) - 1} {
		changed := bytes.Clone(a)
		changed[idx] ^= 1
		if _, err := decode(changed, "test password"); err == nil {
			t.Errorf("accepted change at %d", idx)
		}
	}
	r := bytes.NewReader(a)
	if _, err := ReadHeader(r, Magic, int64(len(a)), int64(len(a)-1)); !errors.Is(err, ErrTooLarge) {
		t.Fatal("oversized vault", err)
	}
	r = bytes.NewReader(a)
	if _, err := ReadHeader(r, KeyMagic, MaxSize+1, MaxSize); err == nil || errors.Is(err, ErrTooLarge) {
		t.Fatal("oversized file of another format must report its format", err)
	}
	if _, _, err := New(Magic, "test password", 1<<19); err == nil {
		t.Fatal("accepted excessive scrypt cost")
	}
	for _, bad := range [][]byte{a[:10], a[:len(a)-1], append(bytes.Clone(a), 0)} {
		if _, err := decode(bad, "test password"); err == nil {
			t.Fatal("accepted invalid length")
		}
	}
}
