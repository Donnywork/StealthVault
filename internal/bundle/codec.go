// Package bundle packs a vault snapshot as a ZIP inside an authenticated
// AES-256-GCM envelope. Version 1 fixes the scrypt cost, so a file cannot
// select arbitrarily expensive KDF parameters. No plaintext ZIP goes to disk.
package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/scrypt"
)

const Magic = "LVBACKUP\x01"
const saltSize = 32
const MaxArchive = 68 << 20
const MaxHistory = 64 << 20

var members = map[string]int64{"vault.json": 2 << 20, "history.sqlite": MaxHistory, "config.json": 4096}

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("backup data exceeds %d bytes", limit)
	}
	return b, err
}

func aead(password string, salt []byte) (cipher.AEAD, error) {
	key, err := scrypt.Key([]byte(password), salt, 1<<18, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func Encode(files map[string][]byte, password string) ([]byte, error) {
	if len(files["vault.json"]) == 0 {
		return nil, errors.New("backup needs a saved vault")
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		limit, ok := members[name]
		if !ok || int64(len(data)) > limit {
			return nil, fmt.Errorf("unsupported backup member or size: %q", name)
		}
		f, err := w.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	header := make([]byte, len(Magic)+saltSize)
	copy(header, Magic)
	rand.Read(header[len(Magic):])
	gcm, err := aead(password, header[len(Magic):])
	if err != nil {
		return nil, err
	}
	return gcm.Seal(header, nil, buf.Bytes(), header), nil
}

// CheckHeader distinguishes archives from JSON files and checks the public
// version and length without deriving a key.
func CheckHeader(r io.Reader, size int64) (bool, error) {
	var prefix [len(Magic)]byte
	n, err := io.ReadFull(r, prefix[:])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false, err
	}
	if n < len(Magic)-1 || string(prefix[:len(Magic)-1]) != Magic[:len(Magic)-1] {
		return false, nil
	}
	return true, checkArchive(prefix[:n], size)
}

func checkArchive(prefix []byte, size int64) error {
	if string(prefix) != Magic {
		return errors.New("expected a version 1 LocalVault backup archive")
	}
	// AES-GCM stores its 12-byte nonce and 16-byte tag with the ciphertext.
	if size <= int64(len(Magic)+saltSize+12+16) || size > MaxArchive {
		return fmt.Errorf("invalid backup archive size: %d bytes", size)
	}
	return nil
}

func Decode(r io.Reader, password string) (map[string][]byte, error) {
	var header [len(Magic) + saltSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || string(header[:len(Magic)]) != Magic {
		return nil, errors.New("expected a version 1 LocalVault backup archive")
	}
	encrypted, err := readBounded(r, MaxArchive-int64(len(header)))
	if err != nil {
		return nil, err
	}
	if err := checkArchive(header[:len(Magic)], int64(len(header)+len(encrypted))); err != nil {
		return nil, err
	}
	gcm, err := aead(password, header[len(Magic):])
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(encrypted[:0], nil, encrypted, header[:])
	if err != nil {
		return nil, errors.New("incorrect vault password or damaged backup archive")
	}
	z, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte)
	for _, f := range z.File {
		limit, allowed := members[f.Name]
		_, duplicate := files[f.Name]
		if !allowed || duplicate || !f.Mode().IsRegular() || f.UncompressedSize64 > uint64(limit) {
			return nil, fmt.Errorf("invalid backup member %q", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := readBounded(r, limit)
		r.Close()
		if err != nil {
			return nil, err
		}
		files[f.Name] = data
	}
	if len(files["vault.json"]) == 0 {
		return nil, errors.New("backup is missing vault.json")
	}
	return files, nil
}
