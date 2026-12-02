// Package config validates the two effective settings stored in each vault.
package config

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/Donnywork/localvault/internal/signer"
)

type Settings struct{ MaxGas, MaxFeePerGasGwei uint64 }

func (s Settings) Limits() (signer.Limits, error) {
	lim, err := Apply(signer.Limits{}, "maxGas", s.MaxGas)
	if err != nil {
		return lim, err
	}
	return Apply(lim, "maxFeePerGasGwei", s.MaxFeePerGasGwei)
}

func FromLimits(lim signer.Limits) (Settings, error) {
	if lim.MaxFeePerGas == nil {
		return Settings{}, errors.New("missing max fee per gas")
	}
	fee, rem := new(big.Int), new(big.Int)
	fee.QuoRem(lim.MaxFeePerGas, big.NewInt(1e9), rem)
	if !fee.IsUint64() || rem.Sign() != 0 {
		return Settings{}, errors.New("expected a whole fee limit in gwei")
	}
	s := Settings{lim.MaxGas, fee.Uint64()}
	_, err := s.Limits()
	return s, err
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
