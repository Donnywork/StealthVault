// Package stealth implements the recipient side of ERC-5564 scheme 1.
package stealth

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const ProfileSize = 64 // two private scalars, spending first

type Profile struct {
	spending, viewing *ecdsa.PrivateKey
}

func Generate() (*Profile, error) {
	spend, err := crypto.GenerateKey()
	if err != nil {
		return nil, err
	}
	view, err := crypto.GenerateKey()
	if err != nil {
		wipe(spend)
		return nil, err
	}
	return distinct(spend, view)
}

func Decode(data []byte) (*Profile, error) {
	if len(data) != ProfileSize {
		return nil, errors.New("invalid stealth profile size")
	}
	spend, err := crypto.ToECDSA(data[:32])
	if err != nil {
		return nil, err
	}
	view, err := crypto.ToECDSA(data[32:])
	if err != nil {
		wipe(spend)
		return nil, err
	}
	return distinct(spend, view)
}

func distinct(spend, view *ecdsa.PrivateKey) (*Profile, error) {
	p := &Profile{spend, view}
	if spend.D.Cmp(view.D) == 0 {
		p.Close()
		return nil, errors.New("stealth spending and viewing keys must differ")
	}
	return p, nil
}

func wipe(key *ecdsa.PrivateKey) {
	clear(key.D.Bits())
}

func (p *Profile) Close() {
	wipe(p.spending)
	wipe(p.viewing)
}

// Encode returns secret material for sealing. The caller must clear it.
func (p *Profile) Encode() []byte {
	out := make([]byte, ProfileSize)
	p.spending.D.FillBytes(out[:32])
	p.viewing.D.FillBytes(out[32:])
	return out
}

// WrapViewingKey encrypts only the viewing scalar for the locally approved recipient.
func (p *Profile) WrapViewingKey(recipient *rsa.PublicKey, label []byte) ([]byte, error) {
	view := crypto.FromECDSA(p.viewing)
	defer clear(view)
	return rsa.EncryptOAEP(sha256.New(), rand.Reader, recipient, view, label)
}

func (p *Profile) MetaAddress() []byte {
	return append(crypto.CompressPubkey(&p.spending.PublicKey), crypto.CompressPubkey(&p.viewing.PublicKey)...)
}

func (p *Profile) sharedHash(ephemeral []byte) ([]byte, error) {
	r, err := crypto.DecompressPubkey(ephemeral)
	if err != nil {
		return nil, errors.New("invalid compressed ephemeral public key")
	}
	view := crypto.FromECDSA(p.viewing)
	defer clear(view)
	curve := crypto.S256()
	x, y := curve.ScalarMult(r.X, r.Y, view)
	point := crypto.CompressPubkey(&ecdsa.PublicKey{Curve: curve, X: x, Y: y})
	clear(x.Bits())
	clear(y.Bits())
	defer clear(point)
	hash := crypto.Keccak256(point)
	if !validTweak(hash) {
		clear(hash)
		return nil, errors.New("invalid stealth shared-secret scalar")
	}
	return hash, nil
}

func validTweak(hash []byte) bool {
	return len(hash) == 32 && !bytes.Equal(hash, make([]byte, 32)) &&
		bytes.Compare(hash, crypto.S256().Params().N.Bytes()) < 0
}

// Match uses only the viewing scalar and the public spending key. A mismatched
// one-byte tag skips the remaining public-key computation.
func (p *Profile) Match(ephemeral []byte, tag byte, expected common.Address) (bool, error) {
	hash, err := p.sharedHash(ephemeral)
	if err != nil {
		return false, err
	}
	defer clear(hash)
	if hash[0] != tag {
		return false, nil
	}
	curve := crypto.S256()
	x, y := curve.ScalarBaseMult(hash)
	x, y = curve.Add(x, y, p.spending.X, p.spending.Y)
	if x == nil || y == nil || !curve.IsOnCurve(x, y) {
		return false, errors.New("invalid derived stealth public key")
	}
	addr := crypto.PubkeyToAddress(ecdsa.PublicKey{Curve: curve, X: x, Y: y})
	return addr == expected, nil
}

// Key verifies the result against the requested address before returning the
// ephemeral signing key. The caller must wipe it after use.
func (p *Profile) Key(ephemeral []byte, expected common.Address) (*ecdsa.PrivateKey, error) {
	hash, err := p.sharedHash(ephemeral)
	if err != nil {
		return nil, err
	}
	defer clear(hash)
	secret := new(big.Int).SetBytes(hash)
	defer func() { clear(secret.Bits()) }()
	secret.Add(secret, p.spending.D)
	secret.Mod(secret, crypto.S256().Params().N)
	var encoded [32]byte
	defer clear(encoded[:])
	key, err := crypto.ToECDSA(secret.FillBytes(encoded[:]))
	if err != nil {
		return nil, errors.New("invalid derived stealth private key")
	}
	if crypto.PubkeyToAddress(key.PublicKey) != expected {
		wipe(key)
		return nil, errors.New("derived stealth address differs from the requested sender")
	}
	return key, nil
}
