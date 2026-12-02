// Package snapshot authenticates a portable LocalVault file. The fixed header
// is documented in docs/VAULT_FORMAT.md.
package snapshot

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/scrypt"
)

const (
	Magic      = "LVVAULT\x00"
	KeyMagic   = "LVKEYEX\x00"
	HeaderSize = 134
	MaxSize    = 134217728
	TagSize    = 16
)

var ErrCapacity = errors.New("vault size limit exceeded. Clear Transaction history and retry")
var ErrTooLarge = errors.New("file exceeds the 128 MiB vault size limit")
var ErrPassword = errors.New("wrong password or damaged master-key wrap")

type Header [HeaderSize]byte

var be = binary.BigEndian

// The creation cost is also the maximum, so an unauthenticated file cannot
// demand more scrypt memory than LocalVault itself uses.
func supportedN(n uint64) bool { return n >= 2 && n <= 1<<18 && n&(n-1) == 0 }

func (h *Header) validate(magic string, size, limit int64) error {
	if string(h[:8]) != magic || be.Uint16(h[8:10]) != 1 {
		return errors.New("unrecognized file format or version")
	}
	if size > limit || size > MaxSize {
		return ErrTooLarge
	}
	n := be.Uint32(h[10:14])
	if !supportedN(uint64(n)) || be.Uint32(h[14:18]) != 8 || be.Uint32(h[18:22]) != 1 {
		return errors.New("unsupported scrypt parameters")
	}
	if size < HeaderSize+TagSize || be.Uint64(h[114:122]) != uint64(size-HeaderSize) {
		return errors.New("invalid snapshot length")
	}
	return nil
}

func gcm(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func (h *Header) wrapping(password string) (cipher.AEAD, error) {
	key, err := scrypt.Key([]byte(password), h[22:54], int(be.Uint32(h[10:14])), 8, 1, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	return gcm(key)
}
func New(magic, password string, n int) (Header, []byte, error) {
	var h Header
	if (magic != Magic && magic != KeyMagic) || !supportedN(uint64(n)) {
		return h, nil, errors.New("unsupported format or scrypt parameters")
	}
	copy(h[:8], magic)
	be.PutUint16(h[8:10], 1)
	be.PutUint32(h[10:14], uint32(n))
	be.PutUint32(h[14:18], 8)
	be.PutUint32(h[18:22], 1)
	rand.Read(h[22:66])
	a, err := h.wrapping(password)
	if err != nil {
		return h, nil, err
	}
	master := make([]byte, 32)
	rand.Read(master)
	a.Seal(h[66:66], h[54:66], master, h[:54])
	return h, master, nil
}

func (h *Header) Unwrap(password string) ([]byte, error) {
	a, err := h.wrapping(password)
	if err != nil {
		return nil, err
	}
	master, err := a.Open(nil, h[54:66], h[66:114], h[:54])
	if err != nil {
		return nil, ErrPassword
	}
	return master, nil
}

func (h *Header) payloadCipher(master []byte) (cipher.AEAD, error) {
	label := "localvault/snapshot/v1"
	if string(h[:8]) == KeyMagic {
		label = "localvault/single-key/v1"
	}
	key, err := hkdf.Key(sha256.New, master, nil, label, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	return gcm(key)
}

// Seal allocates only after checking the complete encoded size.
func (h Header) Seal(master, plain []byte, limit int) ([]byte, error) {
	if len(plain) > min(limit, MaxSize)-HeaderSize-TagSize {
		return nil, ErrCapacity
	}
	size := HeaderSize + len(plain) + TagSize
	be.PutUint64(h[114:122], uint64(size-HeaderSize))
	rand.Read(h[122:])
	a, err := h.payloadCipher(master)
	if err != nil {
		return nil, err
	}
	out := make([]byte, HeaderSize, size)
	copy(out, h[:])
	return a.Seal(out, h[122:], plain, h[:]), nil
}

// ReadHeader checks public fields against the open descriptor's size before
// deriving a key or allocating ciphertext.
func ReadHeader(r io.Reader, magic string, size, limit int64) (Header, error) {
	var h Header
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return h, fmt.Errorf("reading vault header: %w", err)
	}
	return h, h.validate(magic, size, limit)
}

func (h *Header) ReadPayload(r io.Reader, master []byte) ([]byte, error) {
	a, err := h.payloadCipher(master)
	if err != nil {
		return nil, err
	}
	n := be.Uint64(h[114:122])
	if n < TagSize || n > MaxSize-HeaderSize {
		return nil, errors.New("invalid snapshot length")
	}
	buf := make([]byte, int(n))
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	var extra [1]byte
	if _, err := io.ReadFull(r, extra[:]); err != io.EOF {
		return nil, errors.New("unexpected data after snapshot")
	}
	plain, err := a.Open(buf[:0], h[122:], buf, h[:])
	if err != nil {
		clear(buf)
		return nil, errors.New("snapshot authentication failed")
	}
	return plain, nil
}
