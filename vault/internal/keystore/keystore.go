// Package keystore manages portable, encrypted LocalVault files.
package keystore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/Donnywork/localvault/internal/config"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/snapshot"
	"github.com/Donnywork/localvault/internal/vaultlock"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const EnvFile = "SVAULT_FILE"

// legacyEnvFile was renamed to EnvFile; a leftover setting is an error, not ignored.
const legacyEnvFile = "LOCALVAULT_FILE"
const MinPasswordLength = 8

const (
	entryAADPrefix    = "localvault/key/v1/"
	accountAAD        = "localvault/account/v3"
	profileAccountAAD = "localvault/account/with-profile/v3"
)

var scryptN = 1 << 18
var ErrNotFound = errors.New("account not found in vault")
var ErrWrongPassword = snapshot.ErrPassword

type Store struct {
	File      string
	sizeLimit int
}

// ValidPasswordLength counts Unicode code points when choosing a new password.
func ValidPasswordLength(password string) bool {
	return utf8.RuneCountInString(password) >= MinPasswordLength
}

func DefaultFile() (string, error) {
	if f := os.Getenv(EnvFile); f != "" {
		return f, nil
	}
	if os.Getenv(legacyEnvFile) != "" {
		return "", fmt.Errorf("%s was renamed to %s; rename it in your shell settings, or select a vault with -vault FILE", legacyEnvFile, EnvFile)
	}
	if legacy := os.Getenv("LOCALVAULT_KEYSTORE"); legacy != "" {
		return "", legacyVaultError(filepath.Join(legacy, "vault.json"))
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "LocalVault")
	path := filepath.Join(dir, "personal.lvault")
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		oldVault := filepath.Join(dir, "keystore", "vault.json")
		if info, err := os.Stat(oldVault); err == nil && info.Mode().IsRegular() {
			return "", legacyVaultError(oldVault)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("cannot check the previous vault at %q: %w. Select a vault with -vault FILE", oldVault, err)
		}
	}
	return path, nil
}

func legacyVaultError(path string) error {
	return fmt.Errorf("previous LocalVault directory format (%q). Use the previous executable for history and stealth profiles. To transfer an ordinary account, export it there with -format v3, then run svault import -vault FILE EXPORT. To choose a new vault, use -vault FILE or SVAULT_FILE", path)
}

func (s *Store) limit() int {
	if s.sizeLimit > 0 {
		return min(s.sizeLimit, snapshot.MaxSize)
	}
	return snapshot.MaxSize
}

// Locked holds the vault lock, or a new vault's reservation, across all
// prompts. For a saved vault it keeps the file open just past its checked
// header, so a damaged file is reported before the password prompt.
type Locked struct {
	*vaultlock.Handle
	store  *Store
	src    *os.File
	header snapshot.Header
}

func (s *Store) Acquire(create bool) (*Locked, error) {
	h, err := vaultlock.Acquire(s.File, create)
	if err != nil {
		return nil, err
	}
	l := &Locked{Handle: h, store: s}
	if h.Exists() {
		l.src, l.header, err = s.openSnapshot(h)
		if err != nil {
			h.Close()
			return nil, err
		}
	}
	return l, nil
}

// openSnapshot opens the locked vault and checks its public header before any
// key is derived. The returned file is positioned at the payload.
func (s *Store) openSnapshot(h *vaultlock.Handle) (*os.File, snapshot.Header, error) {
	var header snapshot.Header
	src, err := h.Read()
	if err != nil {
		return nil, header, err
	}
	info, err := src.Stat()
	if err == nil {
		header, err = snapshot.ReadHeader(src, snapshot.Magic, info.Size(), int64(s.limit()))
	}
	if err != nil {
		src.Close()
		return nil, header, err
	}
	return src, header, nil
}

// Unlock transfers the handle to the session on success. Caller can always defer Close.
func (l *Locked) Unlock(password string) (*Vault, error) {
	if l.Handle == nil {
		return nil, errors.New("closed vault lock")
	}
	v := &Vault{lock: l.Handle, store: l.store}
	var err error
	if l.Exists() {
		v.header = l.header
		hash := sha256.New()
		hash.Write(l.header[:])
		v.file, v.master, err = decrypt(io.TeeReader(l.src, hash), l.header, password)
		hash.Sum(v.digest[:0])
	} else {
		if !ValidPasswordLength(password) {
			err = fmt.Errorf("password must be at least %d characters", MinPasswordLength)
		} else {
			v.file = &file{}
			v.file.Settings, err = config.FromLimits(signer.DefaultLimits())
			if err == nil {
				v.header, v.master, err = snapshot.New(snapshot.Magic, password, scryptN)
			}
		}
	}
	if err != nil {
		l.Close()
		return nil, err
	}
	l.Handle = nil
	l.Close()
	return v, nil
}
func (l *Locked) Close() {
	if l.src != nil {
		l.src.Close()
		l.src = nil
	}
	if l.Handle != nil {
		l.Handle.Close()
		l.Handle = nil
	}
}

type file struct {
	Settings  config.Settings
	Keys      []entry
	addrs     []common.Address
	HighWater int64
	Records   []history.Entry
}
type Vault struct {
	store  *Store
	lock   *vaultlock.Handle
	header snapshot.Header
	file   *file
	master []byte
	digest [sha256.Size]byte // complete snapshot used to build the session
}

func (v *Vault) HasAccounts() bool        { return len(v.file.Keys) > 0 }
func (v *Vault) Path() string             { return v.lock.Path() }
func (v *Vault) Matches(path string) bool { return v.lock.Matches(path) }
func (v *Vault) Close() {
	clear(v.master)
	v.master = nil
	if v.file != nil {
		for i := range v.file.Records {
			clear(v.file.Records[i].Request)
			clear(v.file.Records[i].Response)
		}
	}
	v.lock.Close()
}
func (v *Vault) CheckPassword(password string) error {
	key, err := v.header.Unwrap(password)
	clear(key)
	return err
}
func (v *Vault) Limits() signer.Limits { lim, _ := v.file.Settings.Limits(); return lim }
func (v *Vault) SetLimit(key string, value uint64) error {
	lim, err := config.Apply(v.Limits(), key, value)
	if err != nil {
		return err
	}
	next := *v.file
	next.Settings, err = config.FromLimits(lim)
	if err != nil {
		return err
	}
	return v.replace(&next)
}

// SaveIfNew publishes a newly initialized vault, even before its first account.
func (v *Vault) SaveIfNew() error {
	if v.lock.Exists() {
		return nil
	}
	return v.replace(v.file)
}

func (v *Vault) replace(next *file) error {
	if len(v.master) == 0 {
		return errors.New("vault is locked. Reopen it before saving")
	}
	plain, err := next.encode(v.store.limit() - snapshot.HeaderSize - snapshot.TagSize)
	if err != nil {
		return err
	}
	defer clear(plain)
	data, err := v.header.Seal(v.master, plain, v.store.limit())
	if err != nil {
		return err
	}
	err = v.lock.Save(data, v.digest)
	if errors.Is(err, vaultlock.ErrUncertain) || errors.Is(err, vaultlock.ErrChanged) {
		v.Close()
	}
	if err == nil {
		v.file = next
		v.digest = sha256.Sum256(data)
	}
	return err
}

// CheckSave checks write access before approval. Append enforces the size
// limit on the encoded candidate once the exact response is available.
func (v *Vault) CheckSave() error {
	err := v.lock.Writable()
	if errors.Is(err, vaultlock.ErrChanged) {
		v.Close()
	}
	return err
}

// Accounts lists the vault's addresses.
func (v *Vault) Accounts() []common.Address {
	return slices.Clone(v.file.addrs)
}

// Has reports whether addr is one of the vault's accounts.
func (v *Vault) Has(addr common.Address) bool {
	return v.file.find(addr) >= 0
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
	if len(keys) == 0 {
		return errors.New("no account to import")
	}
	next := *v.file
	next.Keys = slices.Clip(next.Keys)
	next.addrs = slices.Clip(next.addrs)
	for _, k := range keys {
		if err := next.add(v.master, k); err != nil {
			return err
		}
	}
	return v.replace(&next)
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

type sealed struct {
	Nonce      []byte `json:"nonce"`
	Ciphertext []byte `json:"ciphertext"`
}

type entry struct {
	Account sealed  `json:"account"`
	Key     sealed  `json:"key"`
	Profile *sealed `json:"profile,omitempty"`
	meta    []byte  // public meta-address, set on unlock
}

func (f *file) unlockAccounts(master []byte) error {
	f.addrs = make([]common.Address, len(f.Keys))
	seen := make(map[common.Address]struct{}, len(f.Keys))
	profiles := make(map[string]bool)
	for i, e := range f.Keys {
		if len(e.Key.Nonce) != 12 || len(e.Key.Ciphertext) != 48 {
			return fmt.Errorf("invalid encrypted key in entry %d", i+1)
		}
		aad := accountAAD
		if e.Profile != nil {
			aad = profileAccountAAD
		}
		b, err := open(master, e.Account, []byte(aad))
		if err != nil || len(b) != common.AddressLength {
			return fmt.Errorf("vault entry %d is corrupt or was tampered with", i+1)
		}
		addr := common.BytesToAddress(b)
		clear(b)
		if _, exists := seen[addr]; exists {
			return fmt.Errorf("vault entry %d contains a duplicate account address", i+1)
		}
		seen[addr] = struct{}{}
		f.addrs[i] = addr
		if e.Profile != nil {
			profile, err := f.profileAt(master, i)
			if err != nil {
				return err
			}
			meta := profile.MetaAddress()
			profile.Close()
			if profiles[string(meta)] {
				return errors.New("duplicate stealth meta-address in vault")
			}
			profiles[string(meta)] = true
			f.Keys[i].meta = meta
		}
	}
	return nil
}

func (f *file) add(master []byte, k *ecdsa.PrivateKey) error {
	addr := crypto.PubkeyToAddress(k.PublicKey)
	if f.find(addr) >= 0 {
		return fmt.Errorf("account %s is already in the vault", addr.Hex())
	}
	priv := crypto.FromECDSA(k)
	defer clear(priv)
	account, err := seal(master, addr.Bytes(), []byte(accountAAD))
	if err != nil {
		return err
	}
	s, err := seal(master, priv, entryAAD(addr))
	if err != nil {
		return err
	}
	f.Keys = append(f.Keys, entry{Account: account, Key: s})
	f.addrs = append(f.addrs, addr)
	return nil
}

func (f *file) key(master []byte, addr common.Address) (*ecdsa.PrivateKey, error) {
	i := f.find(addr)
	if i < 0 {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, addr.Hex())
	}
	return f.keyAt(master, i)
}

func (f *file) keyAt(master []byte, i int) (*ecdsa.PrivateKey, error) {
	addr := f.addrs[i]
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
	return slices.Index(f.addrs, addr)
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
