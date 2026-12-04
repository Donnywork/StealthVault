package keystore

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rsa"
	"errors"
	"fmt"
	"slices"

	"github.com/Donnywork/localvault/internal/stealth"
	"github.com/ethereum/go-ethereum/common"
)

func profileAAD(addr common.Address) []byte {
	return append([]byte("localvault/profile/v3/"), addr.Bytes()...)
}

func (f *file) profileAt(master []byte, i int) (*stealth.Profile, error) {
	addr := f.addrs[i]
	if f.Keys[i].Profile == nil {
		return nil, fmt.Errorf("account %s has no stealth profile", addr.Hex())
	}
	plain, err := open(master, *f.Keys[i].Profile, profileAAD(addr))
	if err != nil {
		return nil, fmt.Errorf("cannot authenticate the stealth profile of %s", addr.Hex())
	}
	defer clear(plain)
	return stealth.Decode(plain)
}

// setProfile edits a staged file. Bind the presence of the profile into the
// account seal as well, so deleting the profile cannot silently reset it.
func (f *file) setProfile(master []byte, i int, p *stealth.Profile) error {
	if f.Keys[i].Profile != nil {
		return errors.New("account already has a stealth profile")
	}
	meta := p.MetaAddress()
	for _, e := range f.Keys {
		if bytes.Equal(e.meta, meta) {
			return errors.New("another account already owns this stealth meta-address")
		}
	}
	addr := f.addrs[i]
	plain := p.Encode()
	defer clear(plain)
	profile, err := seal(master, plain, profileAAD(addr))
	if err != nil {
		return err
	}
	account, err := seal(master, addr.Bytes(), []byte(profileAccountAAD))
	if err != nil {
		return err
	}
	f.Keys[i].Account, f.Keys[i].Profile, f.Keys[i].meta = account, &profile, meta
	return nil
}

func (v *Vault) InitStealth(addr common.Address) ([]byte, error) {
	i := v.file.find(addr)
	if i < 0 {
		return nil, ErrNotFound
	}
	if v.file.Keys[i].Profile != nil {
		return nil, errors.New("account already has a stealth profile")
	}
	p, err := stealth.Generate()
	if err != nil {
		return nil, err
	}
	defer p.Close()
	next := *v.file
	next.Keys = slices.Clone(next.Keys)
	if err := next.setProfile(v.master, i, p); err != nil {
		return nil, err
	}
	if err := v.replace(&next); err != nil {
		return nil, err
	}
	return slices.Clone(next.Keys[i].meta), nil
}

func (v *Vault) StealthAccounts() []common.Address {
	var accounts []common.Address
	if v.master != nil {
		for i, e := range v.file.Keys {
			if e.Profile != nil {
				accounts = append(accounts, v.file.addrs[i])
			}
		}
	}
	return accounts
}

func (v *Vault) StealthMetaAddress(account common.Address) ([]byte, error) {
	if v.master == nil {
		return nil, errors.New("vault is locked")
	}
	i := v.file.find(account)
	if i < 0 {
		return nil, ErrNotFound
	}
	if v.file.Keys[i].Profile == nil {
		return nil, fmt.Errorf("account %s has no stealth profile", account.Hex())
	}
	return slices.Clone(v.file.Keys[i].meta), nil
}

func (v *Vault) profile(account common.Address) (*stealth.Profile, error) {
	i := v.file.find(account)
	if i < 0 {
		return nil, ErrNotFound
	}
	return v.file.profileAt(v.master, i)
}

func (v *Vault) WrapStealthViewingKey(account common.Address, recipient *rsa.PublicKey, label []byte) ([]byte, error) {
	if v.master == nil {
		return nil, errors.New("vault is locked")
	}
	p, err := v.profile(account)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	return p.WrapViewingKey(recipient, label)
}

func (v *Vault) StealthKey(account common.Address, ephemeral []byte, expected common.Address) (*ecdsa.PrivateKey, error) {
	p, err := v.profile(account)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	return p.Key(ephemeral, expected)
}

func (v *Vault) MatchStealth(account common.Address, ephemeral []byte, viewTag byte, expected common.Address) (bool, error) {
	p, err := v.profile(account)
	if err != nil {
		return false, err
	}
	defer p.Close()
	return p.Match(ephemeral, viewTag, expected)
}
