// Package config reads the user's optional LocalVault settings from
// config.json inside the keystore directory, which only the vault user can
// write (0700). Nothing in a request can change these settings.
//
//	{"maxGas": 100000, "maxFeePerGasGwei": 50}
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

	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/signer"
	"golang.org/x/sys/unix"
)

const maxFileSize = 4096

// Path returns the settings file inside the keystore directory.
func Path(keystoreDir string) string {
	return filepath.Join(keystoreDir, filecheck.ConfigFile)
}

// Load reads the limits from <keystoreDir>/config.json. A missing file
// yields the defaults.
func Load(keystoreDir string) (signer.Limits, error) {
	_, lim, err := load(keystoreDir)
	return lim, err
}

// Return the explicit settings and the effective limits from the same read.
func load(keystoreDir string) (map[string]uint64, signer.Limits, error) {
	path := Path(keystoreDir)
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]uint64{}, signer.DefaultLimits(), nil
	}
	if err != nil {
		return nil, signer.Limits{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, signer.Limits{}, err
	}
	if !fi.Mode().IsRegular() {
		return nil, signer.Limits{}, fmt.Errorf("%s is not a regular file", path)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return nil, signer.Limits{}, fmt.Errorf("%s is writable by other users; run: chmod 600 %q", path, path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, signer.Limits{}, err
	}
	if len(data) > maxFileSize {
		return nil, signer.Limits{}, fmt.Errorf("%s is too large", path)
	}
	var m map[string]uint64 // exact key names; values must be whole numbers
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, signer.Limits{}, fmt.Errorf("%s: %w", path, err)
	}
	if m == nil {
		return nil, signer.Limits{}, fmt.Errorf("%s must contain a JSON object", path)
	}
	lim := signer.DefaultLimits()
	for key, v := range m {
		if lim, err = Apply(lim, key, v); err != nil {
			return nil, signer.Limits{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	return m, lim, nil
}

// Apply returns lim with one setting changed, after checking it.
func Apply(lim signer.Limits, key string, v uint64) (signer.Limits, error) {
	switch key {
	case "maxGas":
		if v < signer.TransferGas {
			return lim, fmt.Errorf("maxGas must be at least %d", signer.TransferGas)
		}
		lim.MaxGas = v
	case "maxFeePerGasGwei":
		if v == 0 {
			return lim, errors.New("maxFeePerGasGwei must be at least 1")
		}
		lim.MaxFeePerGas = new(big.Int).Mul(new(big.Int).SetUint64(v), big.NewInt(1e9))
	default:
		return lim, fmt.Errorf("unknown setting %q (allowed: maxGas, maxFeePerGasGwei)", key)
	}
	return lim, nil
}

// CheckWritable checks the settings directory and any existing lock file
// before the user reviews a change. Set locks and rechecks the reviewed limits.
func CheckWritable(dir string) error {
	if err := filecheck.WritableDir(filepath.Clean(dir), true); err != nil {
		return err
	}
	lock, err := filecheck.OpenLockFile(Path(dir)+".lock", 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return errors.New("settings are in use by another command; try again when it finishes")
	}
	return err
}

// Set commits an approved change only while both reviewed limits still apply.
func Set(keystoreDir string, reviewed signer.Limits, key string, v uint64) error {
	if _, err := Apply(reviewed, key, v); err != nil {
		return err
	}
	if err := filecheck.EnsureVaultDir(keystoreDir); err != nil {
		return err
	}
	path := Path(keystoreDir)
	// Lock a stable inode: config.json itself is replaced by rename.
	lock, err := filecheck.OpenLockFile(path+".lock", os.O_CREATE)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	m, current, err := load(keystoreDir)
	if err != nil {
		return err
	}
	if current.MaxGas != reviewed.MaxGas || current.MaxFeePerGas.Cmp(reviewed.MaxFeePerGas) != 0 {
		return errors.New("limits changed during approval. Review the current limits and try again")
	}
	m[key] = v
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(keystoreDir, "config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(data, '\n')); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	if err := syncDir(keystoreDir); err != nil {
		return fmt.Errorf("settings replaced, but could not confirm they are durable: %w", err)
	}
	return nil
}

func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
