// Package keystore keeps all LocalVault private keys in one encrypted vault
// file, <dir>/vault.json:
//
//	password   --scrypt------> wrapping key
//	wrapping key --AES-256-GCM--> master key (32 random bytes)
//	master key --AES-256-GCM--> each private key
//
// Addresses are stored in clear so accounts can be listed without the
// password. Each encrypted entry is bound to its address (GCM additional
// data), so entries cannot be swapped. Single keys can be exported as a
// one-key vault file or as a standard keystore v3 file (see backup.go).
package keystore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/crypto/scrypt"
	"golang.org/x/sys/unix"
)

// EnvDir overrides the default vault directory.
const EnvDir = "LOCALVAULT_KEYSTORE"

// MinPasswordLength is enforced for new vault and export passwords.
// Imported backups keep whatever password they were made with.
const MinPasswordLength = 8

const (
	fileFormat     = "localvault-vault"
	fileVersion    = 1
	fileName       = "vault.json"
	lockName       = "vault.lock"
	maxFileSize    = 1 << 20
	masterKeyAAD   = "localvault/master-key/v1"
	entryAADPrefix = "localvault/key/v1/"
)

// scryptN is the scrypt cost for new files. With r=8 it needs 256 MB and
// about 1 s per unlock. Tests lower it.
var scryptN = 1 << 18

var (
	ErrNotFound      = errors.New("account not found in vault")
	ErrWrongPassword = errors.New("wrong password")
)

// Store is the vault directory.
type Store struct {
	Dir string
}

// DefaultDir returns $LOCALVAULT_KEYSTORE, or
// <user config dir>/LocalVault/keystore
// (~/Library/Application Support/LocalVault/keystore on macOS).
func DefaultDir() (string, error) {
	if d := os.Getenv(EnvDir); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "LocalVault", "keystore"), nil
}

// Path returns the vault file's location.
func (s *Store) Path() string { return filepath.Join(s.Dir, fileName) }

// Exists reports whether a vault file is present (or cannot be checked, in
// which case opening it reports the error).
func (s *Store) Exists() bool {
	_, err := os.Lstat(s.Path())
	return !errors.Is(err, os.ErrNotExist)
}

// PermissionWarning reports if the directory is accessible to other users.
// It returns "" when permissions are fine or the directory does not exist.
func (s *Store) PermissionWarning() string {
	fi, err := os.Stat(s.Dir)
	if err != nil {
		return ""
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Sprintf("vault directory %s has permissions %v; run: chmod 700 %q", s.Dir, fi.Mode().Perm(), s.Dir)
	}
	return ""
}

// Accounts lists the vault's addresses without needing the password. A
// missing vault has no accounts.
func (s *Store) Accounts() ([]common.Address, error) {
	f, err := s.load()
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	addrs := make([]common.Address, len(f.Keys))
	for i, e := range f.Keys {
		addrs[i] = e.Address
	}
	return addrs, nil
}

// Init starts a new, empty vault protected by password. It is written to
// disk with the first key added. Call Close when done.
func (s *Store) Init(password string) (*Vault, error) {
	lock, err := s.lock()
	if err != nil {
		return nil, err
	}
	if s.Exists() {
		lock.Close()
		return nil, fmt.Errorf("a vault already exists at %s", s.Path())
	}
	f, master, err := newFile(password, scryptN)
	if err != nil {
		lock.Close()
		return nil, err
	}
	return &Vault{store: s, file: f, master: master, lock: lock}, nil
}

// Open unlocks the vault with password. Call Close when done.
func (s *Store) Open(password string) (*Vault, error) {
	lock, err := s.lock()
	if err != nil {
		return nil, err
	}
	f, err := s.load()
	if err == nil {
		var master []byte
		if master, err = f.unlock(password); err == nil {
			return &Vault{store: s, file: f, master: master, lock: lock}, nil
		}
	}
	lock.Close()
	return nil, err
}

// lock takes the vault's exclusive lock until the returned file is closed,
// so two LocalVault commands cannot both change the vault and lose a key.
func (s *Store) lock() (*os.File, error) {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(s.Dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("the vault is in use by another localvault command; try again when it finishes")
	}
	return f, nil
}

func (s *Store) load() (*file, error) {
	data, err := readLimited(s.Path())
	if err != nil {
		return nil, err
	}
	return parseFile(data)
}

// save replaces the vault file atomically, so a crash leaves either the old
// or the new vault, never a partial one.
func (s *Store) save(f *file) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	tmp := s.Path() + ".tmp"
	_ = os.Remove(tmp)
	if err := WriteNewFile(tmp, append(data, '\n')); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path())
}

// Vault is an unlocked vault. It holds the master key in memory and the
// vault lock.
type Vault struct {
	store  *Store
	file   *file
	master []byte
	lock   *os.File
}

// Close wipes the master key from memory and releases the lock.
func (v *Vault) Close() {
	clear(v.master)
	v.lock.Close()
}

// NewKey generates a key from OS randomness and adds it to the vault.
func (v *Vault) NewKey() (common.Address, error) {
	k, err := crypto.GenerateKey()
	if err != nil {
		return common.Address{}, err
	}
	defer Wipe(k)
	return crypto.PubkeyToAddress(k.PublicKey), v.Import(k)
}

// Import adds keys to the vault and saves it. If any key is already in the
// vault, the vault is left unchanged.
func (v *Vault) Import(keys ...*ecdsa.PrivateKey) error {
	n := len(v.file.Keys)
	for _, k := range keys {
		if err := v.file.add(v.master, k); err != nil {
			v.file.Keys = v.file.Keys[:n]
			return err
		}
	}
	return v.store.save(v.file)
}

// Key decrypts the private key for addr. The caller should Wipe it.
func (v *Vault) Key(addr common.Address) (*ecdsa.PrivateKey, error) {
	return v.file.key(v.master, addr)
}

// Wipe overwrites the private scalar in memory. This is best effort: the Go
// runtime may already have copied it elsewhere.
func Wipe(k *ecdsa.PrivateKey) {
	if k == nil || k.D == nil {
		return
	}
	clear(k.D.Bits())
}

// WriteNewFile creates path with mode 0600, failing if it already exists,
// and writes data durably.
func WriteNewFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

// file is the JSON vault format. Byte fields are base64.
type file struct {
	Format    string  `json:"format"`
	Version   int     `json:"version"`
	KDF       kdf     `json:"kdf"`
	MasterKey sealed  `json:"masterKey"`
	Keys      []entry `json:"keys"`
}

type kdf struct {
	Name string `json:"name"`
	N    int    `json:"n"`
	R    int    `json:"r"`
	P    int    `json:"p"`
	Salt []byte `json:"salt"`
}

type sealed struct {
	Nonce      []byte `json:"nonce"`
	Ciphertext []byte `json:"ciphertext"`
}

type entry struct {
	Address common.Address `json:"address"`
	Key     sealed         `json:"key"`
}

// newFile creates an empty vault file with a fresh master key, wrapped
// with a key derived from password.
func newFile(password string, n int) (*file, []byte, error) {
	if len(password) < MinPasswordLength {
		return nil, nil, fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	}
	f := &file{Format: fileFormat, Version: fileVersion, KDF: kdf{Name: "scrypt", N: n, R: 8, P: 1, Salt: make([]byte, 32)}}
	rand.Read(f.KDF.Salt)
	master := make([]byte, 32)
	rand.Read(master)
	wrap, err := f.KDF.derive(password)
	if err != nil {
		return nil, nil, err
	}
	defer clear(wrap)
	if f.MasterKey, err = seal(wrap, master, []byte(masterKeyAAD)); err != nil {
		return nil, nil, err
	}
	return f, master, nil
}

func parseFile(data []byte) (*file, error) {
	var f file
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("not a LocalVault file: %w", err)
	}
	if f.Format != fileFormat || f.Version != fileVersion {
		return nil, fmt.Errorf("not a LocalVault file (format %q, version %d)", f.Format, f.Version)
	}
	// Bound the cost so a planted file cannot exhaust memory.
	k := f.KDF
	if k.Name != "scrypt" || k.R != 8 || k.P != 1 || k.N < 2 || k.N > 1<<20 || k.N&(k.N-1) != 0 || len(k.Salt) < 16 {
		return nil, errors.New("unsupported key derivation parameters in vault file")
	}
	return &f, nil
}

func (k kdf) derive(password string) ([]byte, error) {
	return scrypt.Key([]byte(password), k.Salt, k.N, k.R, k.P, 32)
}

func (f *file) unlock(password string) ([]byte, error) {
	wrap, err := f.KDF.derive(password)
	if err != nil {
		return nil, err
	}
	defer clear(wrap)
	master, err := open(wrap, f.MasterKey, []byte(masterKeyAAD))
	if err != nil || len(master) != 32 {
		return nil, ErrWrongPassword
	}
	return master, nil
}

func (f *file) add(master []byte, k *ecdsa.PrivateKey) error {
	addr := crypto.PubkeyToAddress(k.PublicKey)
	if f.find(addr) >= 0 {
		return fmt.Errorf("account %s is already in the vault", addr.Hex())
	}
	priv := crypto.FromECDSA(k)
	defer clear(priv)
	s, err := seal(master, priv, entryAAD(addr))
	if err != nil {
		return err
	}
	f.Keys = append(f.Keys, entry{Address: addr, Key: s})
	return nil
}

func (f *file) key(master []byte, addr common.Address) (*ecdsa.PrivateKey, error) {
	i := f.find(addr)
	if i < 0 {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, addr.Hex())
	}
	priv, err := open(master, f.Keys[i].Key, entryAAD(addr))
	if err != nil {
		return nil, fmt.Errorf("vault entry for %s is corrupt or was tampered with", addr.Hex())
	}
	defer clear(priv)
	k, err := crypto.ToECDSA(priv)
	if err != nil || crypto.PubkeyToAddress(k.PublicKey) != addr {
		Wipe(k)
		return nil, fmt.Errorf("vault entry for %s does not hold its key", addr.Hex())
	}
	return k, nil
}

func (f *file) find(addr common.Address) int {
	for i, e := range f.Keys {
		if e.Address == addr {
			return i
		}
	}
	return -1
}

func entryAAD(addr common.Address) []byte {
	return append([]byte(entryAADPrefix), addr.Bytes()...)
}

// seal encrypts with AES-256-GCM (key must be 32 bytes) and a random nonce.
func seal(key, plaintext, aad []byte) (sealed, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return sealed{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	return sealed{Nonce: nonce, Ciphertext: gcm.Seal(nil, nonce, plaintext, aad)}, nil
}

func open(key []byte, s sealed, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(s.Nonce) != gcm.NonceSize() {
		return nil, errors.New("bad nonce")
	}
	return gcm.Open(nil, s.Nonce, s.Ciphertext, aad)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("AES-256 needs a 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// readLimited reads a regular file of at most maxFileSize bytes.
func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s is too large", path)
	}
	return data, nil
}
