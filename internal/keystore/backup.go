package keystore

import (
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Donnywork/localvault/internal/stealth"
	gethkeystore "github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"
)

// Export formats for a single key.
const (
	// FormatLocalVault is a one-key vault file: scrypt + AES-256-GCM.
	FormatLocalVault = "localvault"
	// FormatV3 is a standard keystore v3 file (scrypt + AES-128-CTR) that
	// geth, Foundry and most wallets can import.
	FormatV3 = "v3"
)

// Export encrypts the key for addr with its own password, as a standalone
// file in the given format.
func (v *Vault) Export(addr common.Address, format, password string) ([]byte, error) {
	k, err := v.Key(addr)
	if err != nil {
		return nil, err
	}
	defer Wipe(k)
	switch format {
	case FormatV3:
		if len(password) < MinPasswordLength {
			return nil, fmt.Errorf("password must be at least %d characters", MinPasswordLength)
		}
		return gethkeystore.EncryptKey(&gethkeystore.Key{Id: uuid.New(), Address: addr, PrivateKey: k}, password, scryptN, 1)
	case FormatLocalVault:
		f, master, err := newFile(password, scryptN) // checks the password length
		if err != nil {
			return nil, err
		}
		defer clear(master)
		if err := f.add(master, k); err != nil {
			return nil, err
		}
		return json.MarshalIndent(f, "", "  ")
	}
	return nil, fmt.Errorf("unknown export format %q (use %s or %s)", format, FormatLocalVault, FormatV3)
}

// BackupFile holds the public format information needed to choose between
// archive restore and key import. JSON exports are read once before prompting.
type BackupFile struct {
	Archive bool
	vault   *file
	keyJSON []byte
	address *common.Address
}

func InspectBackup(path string) (*BackupFile, error) {
	archive, err := IsArchive(path)
	if err != nil {
		return nil, err
	}
	if archive {
		return &BackupFile{Archive: true}, nil
	}
	data, err := readLimited(path)
	if err != nil {
		return nil, err
	}
	var meta struct {
		Format  string                  `json:"format"`
		Version json.RawMessage         `json:"version"`
		ID      string                  `json:"id"`
		Address json.RawMessage         `json:"address"`
		Crypto  gethkeystore.CryptoJSON `json:"crypto"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("%q is not a JSON keystore: %w", path, err)
	}
	if meta.Format == fileFormat {
		f, err := parseFile(data)
		if err != nil {
			return nil, err
		}
		return &BackupFile{vault: f}, nil
	}
	const maxV3Size = 1 << 20
	if len(data) > maxV3Size {
		return nil, fmt.Errorf("%s is too large", path)
	}
	// DecryptKey also supports the original string-versioned Ethereum file.
	legacy := string(meta.Version) == `"1"`
	if (!legacy && string(meta.Version) != "3") || uuid.Validate(meta.ID) != nil {
		return nil, fmt.Errorf("%q is neither a LocalVault file nor a supported Ethereum keystore", path)
	}
	if err := checkKeyCrypto(meta.Crypto, legacy); err != nil {
		return nil, fmt.Errorf("invalid Ethereum keystore %q: %w", path, err)
	}
	b := &BackupFile{keyJSON: data}
	if meta.Address != nil {
		var text string
		if json.Unmarshal(meta.Address, &text) != nil || !common.IsHexAddress(text) {
			return nil, errors.New("invalid declared keystore address")
		}
		addr := common.HexToAddress(text)
		b.address = &addr
	}
	return b, nil
}

// The geth decryptor assumes IV lengths and KDF parameter types are valid.
// Check the public fields before handing it a password.
func checkKeyCrypto(c gethkeystore.CryptoJSON, legacy bool) error {
	iv, err := hex.DecodeString(c.CipherParams.IV)
	if err != nil || len(iv) != 16 || (!legacy && c.Cipher != "aes-128-ctr") {
		return errors.New("invalid cipher or IV")
	}
	mac, err := hex.DecodeString(c.MAC)
	if err != nil || len(mac) != 32 {
		return errors.New("invalid MAC")
	}
	ciphertext, err := hex.DecodeString(c.CipherText)
	if err != nil || len(ciphertext) == 0 || (legacy && len(ciphertext)%16 != 0) {
		return errors.New("invalid ciphertext")
	}
	params := c.KDFParams
	salt, ok := params["salt"].(string)
	if _, err := hex.DecodeString(salt); !ok || err != nil {
		return errors.New("invalid KDF salt")
	}
	integer := func(name string) int {
		v, ok := params[name].(float64)
		if !ok || v <= 0 || float64(int(v)) != v {
			return 0
		}
		return int(v)
	}
	if integer("dklen") < 32 {
		return errors.New("invalid KDF key length")
	}
	switch c.KDF {
	case "scrypt":
		n := integer("n")
		if n > 1 && n&(n-1) == 0 && integer("r") > 0 && integer("p") > 0 {
			return nil
		}
	case "pbkdf2":
		if integer("c") > 0 && params["prf"] == "hmac-sha256" {
			return nil
		}
	}
	return errors.New("unsupported or incomplete KDF parameters")
}

// ImportData holds decrypted backup material until it can be sealed with
// the destination master key. Close wipes the account keys and profiles.
type ImportData struct {
	Keys     []*ecdsa.PrivateKey
	profiles map[common.Address]*stealth.Profile
}

func (d *ImportData) Close() {
	for _, k := range d.Keys {
		Wipe(k)
	}
	for _, p := range d.profiles {
		p.Close()
	}
}

func (b *BackupFile) Decrypt(password string) (*ImportData, error) {
	if b.Archive {
		return nil, errors.New("use restore to open a .lvbackup archive")
	}
	if b.vault != nil {
		return b.vault.decryptAccounts(password)
	}
	key, err := gethkeystore.DecryptKey(b.keyJSON, password)
	if errors.Is(err, gethkeystore.ErrDecrypt) {
		return nil, ErrWrongPassword
	}
	if err != nil {
		return nil, err
	}
	if b.address != nil && *b.address != key.Address {
		Wipe(key.PrivateKey)
		return nil, errors.New("keystore declares an address that does not match its decrypted key")
	}
	return &ImportData{Keys: []*ecdsa.PrivateKey{key.PrivateKey}}, nil
}

func (f *file) decryptAccounts(password string) (*ImportData, error) {
	master, err := f.unlock(password)
	if err != nil {
		return nil, err
	}
	defer clear(master)
	data := &ImportData{profiles: make(map[common.Address]*stealth.Profile)}
	for i, e := range f.Keys {
		k, err := f.keyAt(master, i)
		if err != nil {
			data.Close()
			return nil, err
		}
		data.Keys = append(data.Keys, k)
		if e.Profile != nil {
			p, err := f.profileAt(master, i)
			if err != nil {
				data.Close()
				return nil, err
			}
			data.profiles[f.addrs[i]] = p
		}
	}
	return data, nil
}

// Keys verifies a backup and extracts only the account keys for callers
// inspecting its addresses. Importers must use Decrypt and ImportBackup.
func (b *BackupFile) Keys(password string) ([]*ecdsa.PrivateKey, error) {
	data, err := b.Decrypt(password)
	if err != nil {
		return nil, err
	}
	keys := data.Keys
	data.Keys = nil
	data.Close()
	return keys, nil
}

// ReadBackup decrypts a trusted key export or vault.json copy.
func ReadBackup(path, password string) ([]*ecdsa.PrivateKey, error) {
	b, err := InspectBackup(path)
	if err != nil {
		return nil, err
	}
	return b.Keys(password)
}
