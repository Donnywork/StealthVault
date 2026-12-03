package config

import (
	"math/big"
	"testing"

	"github.com/Donnywork/localvault/internal/signer"
)

func TestEffectiveSettings(t *testing.T) {
	for _, s := range []Settings{{21000, 1}, {200000, 100}, {^uint64(0), ^uint64(0)}} {
		lim, err := s.Limits()
		if err != nil {
			t.Fatal(err)
		}
		if round, err := FromLimits(lim); err != nil || round != s {
			t.Fatal(round, err)
		}
	}
	for _, s := range []Settings{{0, 10}, {20999, 10}, {21000, 0}} {
		if _, err := s.Limits(); err == nil {
			t.Fatal("accepted", s)
		}
	}
	lim := signer.DefaultLimits()
	if _, err := Apply(lim, "maxgas", 100000); err == nil {
		t.Fatal("accepted unknown key")
	}
	for _, fee := range []*big.Int{nil, big.NewInt(1), big.NewInt(-1), new(big.Int).Lsh(big.NewInt(1), 200)} {
		lim.MaxFeePerGas = fee
		if _, err := FromLimits(lim); err == nil {
			t.Fatal("accepted fee", fee)
		}
	}
}
