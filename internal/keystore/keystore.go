// Package keystore keeps all LocalVault private keys in one encrypted vault
// file, <dir>/vault.json:
//
//	password   --scrypt------> wrapping key
//	wrapping key --AES-256-GCM--> master key (32 random bytes)
//	master key --AES-256-GCM--> each account address and private key
//
// The file reveals the account count and which entries have stealth profiles.
// Each encrypted private key is bound to its address (GCM additional data),
// so entries cannot be swapped. Single keys can be exported as a one-key
// vault file or as a standard keystore v3 file (see backup.go).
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
	"slices"

	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/stealth"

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
	fileFormat        = filecheck.VaultFormat
	fileVersion       = 3
	fileName          = filecheck.VaultFile
	lockName          = filecheck.VaultLock
	maxFileSize       = 2 << 20
	masterKeyAAD      = "localvault/master-key/with-history-checkpoint/v3"
	entryAADPrefix    = "localvault/key/v1/"
	accountAAD        = "localvault/account/v3"
	profileAccountAAD = "localvault/account/with-profile/v3"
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
	Dir             string
	syncAfterRename func(string) error // defaults to syncDir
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

// CheckAvailable checks the public file and the lock before asking for a
// password. Init and Open acquire the exclusive lock again for actual use.
func (s *Store) CheckAvailable(allowNew bool) error {
	_, err := s.load()
	if err != nil && !(allowNew && errors.Is(err, os.ErrNotExist)) {
		return err
	}
	lock, err := s.openLock(0)
	if errors.Is(err, os.ErrNotExist) {
		return filecheck.WritableDir(filepath.Clean(s.Dir), allowNew)
	}
	if err != nil {
		return err
	}
	return lock.Close()
}

// PermissionWarning reports if the directory is accessible to other users.
// It returns "" when permissions are fine or the directory does not exist.
func (s *Store) PermissionWarning() string {
	fi, err := os.Stat(s.Dir)
	if err != nil {
		return ""
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Sprintf("vault directory %q has permissions %v; set its permissions to 700", s.Dir, fi.Mode().Perm())
	}
	return ""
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
	return &Vault{store: s, file: f, master: master, lock: lock, unsaved: true}, nil
}

// Open unlocks the vault with password. Call Close when done.
func (s *Store) Open(password string) (*Vault, error) {
	lock, err := s.lock()
	if err != nil {
		return nil, err
	}
	f, err := s.load()
	if err != nil {
		lock.Close()
		return nil, err
	}
	master, err := f.unlock(password)
	if err != nil {
		lock.Close()
		return nil, err
	}
	return &Vault{store: s, file: f, master: master, lock: lock}, nil
}

// lock takes the vault's exclusive lock until the returned file is closed,
// so two LocalVault commands cannot both change the vault and lose a key.
func (s *Store) lock() (*os.File, error) {
	if err := filecheck.EnsureVaultDir(s.Dir); err != nil {
		return nil, err
	}
	return s.openLock(os.O_CREATE)
}

func (s *Store) openLock(flags int) (*os.File, error) {
	f, err := filecheck.OpenLockFile(filepath.Join(s.Dir, lockName), flags)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, errors.New("the vault is in use by another localvault command; try again when it finishes")
		}
		return nil, err
	}
	return f, nil
}

func (s *Store) load() (*file, error) {
	data, err := memberBytes(s.Path(), maxFileSize)
	if err != nil {
		return nil, err
	}
	return parseFile(data)
}

// save replaces the vault file atomically, so a crash leaves either the old
// or the new vault, never a partial one.
func (s *Store) save(f *file, publish func(string, string) error) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > maxFileSize {
		// Try compact JSON before refusing a file at the size limit.
		compact, err := json.Marshal(f)
		if err != nil {
			return err
		}
		if len(compact)+1 > maxFileSize {
			return fmt.Errorf("vault would exceed its %d-byte size limit", maxFileSize)
		}
		data = append(compact, '\n')
	}
	if err := filecheck.EnsureVaultDir(s.Dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.Path()), ".vault-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := writeAndSync(tmp, data); err != nil {
		return err
	}
	if err := publish(tmp.Name(), s.Path()); err != nil {
		return err
	}
	sync := s.syncAfterRename
	if sync == nil {
		sync = syncDir
	}
	if err := sync(s.Dir); err != nil {
		return &publishedError{err}
	}
	return nil
}

type publishedError struct{ error }

func (e *publishedError) Error() string {
	return "vault.json was replaced, but its directory could not be synced: " + e.error.Error()
}
func (e *publishedError) Unwrap() error { return e.error }

// Vault is an unlocked vault. It holds the master key in memory and the
// vault lock.
type Vault struct {
	store   *Store
	file    *file
	master  []byte
	lock    *os.File
	unsaved bool // first publication must never replace an existing file
}

// Close wipes the master key from memory and releases the lock.
func (v *Vault) Close() {
	clear(v.master)
	v.master = nil
	v.lock.Close()
}

// CheckPassword asks for fresh proof of the vault password before exporting
// a key from an already unlocked signing session.
func (v *Vault) CheckPassword(password string) error {
	master, err := v.file.unwrapMaster(password)
	clear(master)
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
	return v.ImportBackup(&ImportData{Keys: keys})
}

// ImportBackup publishes all account keys and their optional profiles in a
// single update. Re-encrypt each entry under the destination master key.
func (v *Vault) ImportBackup(data *ImportData) error {
	// Stage the append. A session may keep using this Vault after a failed
	// save, so publish new entries only after their atomic write succeeds.
	next := *v.file
	next.Keys = slices.Clip(v.file.Keys)
	next.addrs = slices.Clip(v.file.addrs)
	for _, k := range data.Keys {
		if err := next.add(v.master, k); err != nil {
			return err
		}
		i := len(next.Keys) - 1
		if p := data.profiles[next.addrs[i]]; p != nil {
			if err := next.setProfile(v.master, i, p); err != nil {
				return err
			}
		}
	}
	return v.replace(&next)
}

func (v *Vault) replace(next *file) error {
	publish := os.Rename
	if v.unsaved {
		publish = renameNew
	}
	err := v.store.save(next, publish)
	var published *publishedError
	if err == nil || errors.As(err, &published) {
		v.unsaved = false
		v.file = next // a retry must start from the file visible after rename
	}
	return err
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
	if err := writeNewFileData(path, data); err != nil {
		return err
	}
	if err := syncDir(outputParent(path)); err != nil {
		return fmt.Errorf("%q was created, but its directory could not be synced: %w", path, err)
	}
	return nil
}

// Keep link/.. intact so staging and syncing use the directory the kernel
// resolves when creating the output file.
func outputParent(path string) string {
	dir, _ := filepath.Split(path)
	if dir == "" {
		return "."
	}
	return dir
}

func writeNewFileData(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := writeAndSync(f, data); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

func writeAndSync(f *os.File, data []byte) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// file is the JSON vault format. Byte fields are base64.
type file struct {
	Format            string  `json:"format"`
	Version           int     `json:"version"`
	KDF               kdf     `json:"kdf"`
	MasterKey         sealed  `json:"masterKey"`
	Keys              []entry `json:"keys"`
	HistoryCheckpoint *sealed `json:"historyCheckpoint"`

	addrs []common.Address // decrypted addresses of Keys, set by unlock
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
	Account sealed  `json:"account"`
	Key     sealed  `json:"key"`
	Profile *sealed `json:"profile,omitempty"`
	meta    []byte  // public meta-address, set on unlock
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
	if err = f.setHistoryHead(master, zeroHistoryHead); err != nil {
		return nil, nil, err
	}
	return f, master, nil
}

func parseFile(data []byte) (*file, error) {
	var f file
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	err := dec.Decode(&f)
	// Older formats also have unknown entry fields. Report the version first.
	if f.Format == fileFormat && f.Version != fileVersion {
		return nil, fmt.Errorf("unsupported LocalVault file version %d (expected %d)", f.Version, fileVersion)
	}
	if err != nil {
		return nil, fmt.Errorf("not a LocalVault file: %w", err)
	}
	if f.Format != fileFormat {
		return nil, fmt.Errorf("not a LocalVault file (format %q)", f.Format)
	}
	if len(bytes.Trim(data[dec.InputOffset():], " \t\r\n")) != 0 {
		return nil, errors.New("unexpected data after LocalVault file")
	}
	// Bound the cost so a planted file cannot exhaust memory.
	k := f.KDF
	if k.Name != "scrypt" || k.R != 8 || k.P != 1 || k.N < 2 || k.N > 1<<20 || k.N&(k.N-1) != 0 || len(k.Salt) < 16 {
		return nil, errors.New("unsupported key derivation parameters in vault file")
	}
	if !f.MasterKey.hasSize(32) {
		return nil, errors.New("invalid encrypted master key in vault file")
	}
	for i, e := range f.Keys {
		if !e.Account.hasSize(common.AddressLength) || !e.Key.hasSize(32) || (e.Profile != nil && !e.Profile.hasSize(stealth.ProfileSize)) {
			return nil, fmt.Errorf("invalid encrypted account or key in vault entry %d", i+1)
		}
	}
	if f.HistoryCheckpoint == nil || !f.HistoryCheckpoint.hasSize(8+32) {
		return nil, errors.New("invalid encrypted history checkpoint in vault file")
	}
	return &f, nil
}

// Native vault seals use 12-byte AES-GCM nonces and 16-byte tags.
func (s sealed) hasSize(plaintextSize int) bool {
	return len(s.Nonce) == 12 && len(s.Ciphertext) == plaintextSize+16
}

func (k kdf) derive(password string) ([]byte, error) {
	return scrypt.Key([]byte(password), k.Salt, k.N, k.R, k.P, 32)
}

// unlock returns the master key and decrypts the account addresses.
func (f *file) unlock(password string) ([]byte, error) {
	master, err := f.unwrapMaster(password)
	if err != nil {
		return nil, err
	}
	f.addrs = make([]common.Address, len(f.Keys))
	seen := make(map[common.Address]struct{}, len(f.Keys))
	profiles := make(map[string]bool)
	for i, e := range f.Keys {
		aad := accountAAD
		if e.Profile != nil {
			aad = profileAccountAAD
		}
		b, err := open(master, e.Account, []byte(aad))
		if err != nil || len(b) != common.AddressLength {
			clear(master)
			return nil, fmt.Errorf("vault entry %d is corrupt or was tampered with", i+1)
		}
		addr := common.BytesToAddress(b)
		if _, exists := seen[addr]; exists {
			clear(master)
			return nil, fmt.Errorf("vault entry %d contains a duplicate account address", i+1)
		}
		seen[addr] = struct{}{}
		f.addrs[i] = addr
		if e.Profile != nil {
			profile, err := f.profileAt(master, i)
			if err != nil {
				clear(master)
				return nil, err
			}
			meta := profile.MetaAddress()
			profile.Close()
			if profiles[string(meta)] {
				clear(master)
				return nil, errors.New("duplicate stealth meta-address in vault")
			}
			profiles[string(meta)] = true
			f.Keys[i].meta = meta
		}
	}
	return master, nil
}

func (f *file) unwrapMaster(password string) ([]byte, error) {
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

// readLimited reads a regular file of at most maxFileSize bytes.
func readLimited(path string) ([]byte, error) {
	f, err := regularFile(path, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s is too large", path)
	}
	return data, nil
}
