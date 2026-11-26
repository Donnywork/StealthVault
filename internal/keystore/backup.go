package keystore

import (
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"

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

// ReadBackup decrypts a backup: a LocalVault file (a copy of vault.json or
// an exported key) or a standard keystore v3 file. The caller should Wipe
// the returned keys. go-ethereum does not bound the cost parameters of v3
// files, so only read files you created or trust.
func ReadBackup(path, password string) ([]*ecdsa.PrivateKey, error) {
	data, err := readLimited(path)
	if err != nil {
		return nil, err
	}
	var meta struct {
		Format string `json:"format"`
	}
	if json.Unmarshal(data, &meta) == nil && meta.Format == fileFormat {
		return readVaultBackup(data, password)
	}
	key, err := gethkeystore.DecryptKey(data, password)
	if errors.Is(err, gethkeystore.ErrDecrypt) {
		return nil, ErrWrongPassword
	}
	if err != nil {
		return nil, fmt.Errorf("%s is neither a LocalVault file nor a keystore v3 file: %w", path, err)
	}
	return []*ecdsa.PrivateKey{key.PrivateKey}, nil
}

func readVaultBackup(data []byte, password string) ([]*ecdsa.PrivateKey, error) {
	f, err := parseFile(data)
	if err != nil {
		return nil, err
	}
	master, err := f.unlock(password)
	if err != nil {
		return nil, err
	}
	defer clear(master)
	keys := make([]*ecdsa.PrivateKey, 0, len(f.Keys))
	for _, e := range f.Keys {
		k, err := f.key(master, e.Address)
		if err != nil {
			for _, k := range keys {
				Wipe(k)
			}
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, nil
}
