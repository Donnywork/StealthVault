// Package config reads the user's optional LocalVault settings from
// config.json inside the keystore directory, which only the vault user can
// write (0700). Nothing in a request can change these settings.
//
//	{"maxGas": 100000, "maxFeePerGasGwei": 1000}
//
// Both keys are optional; missing keys keep the defaults.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"

	"github.com/Donnywork/localvault/internal/signer"
)

const maxFileSize = 4096

// Load reads the limits from <keystoreDir>/config.json. A missing file
// yields the defaults.
func Load(keystoreDir string) (signer.Limits, error) {
	path := filepath.Join(keystoreDir, "config.json")
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return signer.DefaultLimits(), nil
	}
	if err != nil {
		return signer.Limits{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return signer.Limits{}, err
	}
	if !fi.Mode().IsRegular() {
		return signer.Limits{}, fmt.Errorf("%s is not a regular file", path)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return signer.Limits{}, fmt.Errorf("%s is writable by other users; run: chmod 600 %q", path, path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return signer.Limits{}, err
	}
	if len(data) > maxFileSize {
		return signer.Limits{}, fmt.Errorf("%s is too large", path)
	}
	lim, err := parse(data)
	if err != nil {
		return signer.Limits{}, fmt.Errorf("%s: %w", path, err)
	}
	return lim, nil
}

func parse(data []byte) (signer.Limits, error) {
	var m map[string]uint64 // exact key names; values must be whole numbers
	if err := json.Unmarshal(data, &m); err != nil {
		return signer.Limits{}, err
	}
	if m == nil {
		return signer.Limits{}, errors.New("must contain a JSON object")
	}
	lim := signer.DefaultLimits()
	for key, v := range m {
		switch key {
		case "maxGas":
			if v < signer.TransferGas {
				return signer.Limits{}, fmt.Errorf("maxGas must be at least %d", signer.TransferGas)
			}
			lim.MaxGas = v
		case "maxFeePerGasGwei":
			if v == 0 {
				return signer.Limits{}, errors.New("maxFeePerGasGwei must be at least 1")
			}
			lim.MaxFeePerGas = new(big.Int).Mul(new(big.Int).SetUint64(v), big.NewInt(1e9))
		default:
			return signer.Limits{}, fmt.Errorf("unknown setting %q (allowed: maxGas, maxFeePerGasGwei)", key)
		}
	}
	return lim, nil
}
