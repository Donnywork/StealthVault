package keystore

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Donnywork/localvault/internal/snapshot"
	gethkeystore "github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"
	"golang.org/x/sys/unix"
)

// Export formats for a single key.
const (
	// FormatLocalVault identifies a tagged native single-key export.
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
		if len(password) < MinPasswordLength {
			return nil, fmt.Errorf("password must be at least %d characters", MinPasswordLength)
		}
		h, master, err := snapshot.New(snapshot.KeyMagic, password, scryptN)
		if err != nil {
			return nil, err
		}
		defer clear(master)
		priv := crypto.FromECDSA(k)
		defer clear(priv)
		plain := append(addr.Bytes(), priv...)
		defer clear(plain)
		return h.Seal(master, plain, maxExportSize)
	}
	return nil, fmt.Errorf("unknown export format %q (use %s or %s)", format, FormatLocalVault, FormatV3)
}

const maxExportSize = 1 << 20

type KeyFile struct {
	header  *snapshot.Header
	keyJSON []byte
	address *common.Address
}

func InspectKey(path string) (*KeyFile, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file at %q", path)
	}
	var prefix [8]byte
	_, err = io.ReadFull(f, prefix[:])
	if err != nil {
		return nil, err
	}
	if string(prefix[:]) == snapshot.Magic {
		return nil, fmt.Errorf("%q is a complete vault. Open it with -vault FILE", path)
	}
	reader := io.MultiReader(bytes.NewReader(prefix[:]), f)
	if string(prefix[:]) == snapshot.KeyMagic {
		if info.Size() != snapshot.HeaderSize+52+snapshot.TagSize {
			return nil, errors.New("invalid single-key export length")
		}
		h, err := snapshot.ReadHeader(reader, snapshot.KeyMagic, info.Size(), maxExportSize)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(reader, 69))
		if err != nil || len(data) != 68 {
			return nil, errors.New("invalid single-key ciphertext")
		}
		return &KeyFile{header: &h, keyJSON: data}, nil
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxExportSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxExportSize {
		return nil, fmt.Errorf("%s is too large for a single key", path)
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
	if meta.Format == "localvault-vault" {
		return nil, errors.New("ambiguous legacy native file. Use a single-key Web3 v3 export")
	}
	// DecryptKey also supports the original string-versioned Ethereum file.
	legacy := string(meta.Version) == `"1"`
	if (!legacy && string(meta.Version) != "3") || uuid.Validate(meta.ID) != nil {
		return nil, fmt.Errorf("%q is neither a LocalVault file nor a supported Ethereum keystore", path)
	}
	if err := checkKeyCrypto(meta.Crypto, legacy); err != nil {
		return nil, fmt.Errorf("invalid Ethereum keystore %q: %w", path, err)
	}
	b := &KeyFile{keyJSON: data}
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

func (b *KeyFile) Decrypt(password string) (*ecdsa.PrivateKey, error) {
	if b.header != nil {
		master, err := b.header.Unwrap(password)
		if err != nil {
			return nil, err
		}
		defer clear(master)
		plain, err := b.header.ReadPayload(bytes.NewReader(b.keyJSON), master)
		if err != nil {
			return nil, err
		}
		defer clear(plain)
		if len(plain) != 52 {
			return nil, errors.New("invalid key payload")
		}
		key, err := crypto.ToECDSA(plain[20:])
		if err != nil {
			return nil, err
		}
		if crypto.PubkeyToAddress(key.PublicKey) != common.BytesToAddress(plain[:20]) {
			Wipe(key)
			return nil, errors.New("exported key differs from declared address")
		}
		return key, nil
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
	return key.PrivateKey, nil
}
