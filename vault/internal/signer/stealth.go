package signer

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

const registerOperation = "registerKeys"
const withdrawOperation = "stealthWithdrawal"

type stealthCeilings struct{ registration, withdrawal uint64 }

var measuredCeilings = stealthCeilings{registerGasCeiling, stealthWithdrawGasCeiling}

var registry = common.HexToAddress("0x6538E6bf4B0eBd30A8Ea093027Ac2422ce5d6538")

// Circle's Ethereum Sepolia USDC (six decimals), https://developers.circle.com/stablecoins/usdc-contract-addresses.md
var sepoliaUSDC = common.HexToAddress("0x1c7D4B196Cb0C7B01d743Fbc6116a902379C7238")
var registerSelector = crypto.Keccak256([]byte("registerKeys(uint256,bytes)"))[:4]
var transferSelector = []byte{0xa9, 0x05, 0x9c, 0xbb}

type TokenTransfer struct {
	Recipient common.Address
	Amount    *big.Int
	Known     bool
}

// RegisterCall reconstructs the one allowed registry method including its exact ABI padding.
func RegisterCall(meta []byte) ([]byte, error) {
	if len(meta) != 66 || bytes.Equal(meta[:33], meta[33:]) {
		return nil, errors.New("meta-address must contain two different compressed public keys")
	}
	for _, b := range [][]byte{meta[:33], meta[33:]} {
		if _, err := crypto.DecompressPubkey(b); err != nil {
			return nil, errors.New("invalid meta-address point")
		}
	}
	data := make([]byte, 4+32*6)
	copy(data, registerSelector)
	data[35] = 1  // scheme
	data[67] = 64 // offset of dynamic bytes
	data[99] = 66 // byte count
	copy(data[100:], meta)
	return data, nil
}

func (r *Review) refuse(reason string) {
	r.Refusals = append(r.Refusals, fmt.Errorf("%w: %s", ErrUnsupported, reason))
}
func (r *Review) applyOperation(sender *envelope.StealthSender, tx *types.Transaction, ceilings stealthCeilings) error {
	data := tx.Data()
	switch {
	case sender != nil:
		owner, err := parseAddress(sender.Account)
		if err != nil {
			return err
		}
		if _, err := crypto.DecompressPubkey(sender.EphemeralPubKey); err != nil {
			return fmt.Errorf("%w: invalid compressed ephemeral key", ErrInvalid)
		}
		r.Owner = &owner
		if r.decodeSwap(tx) {
			return nil
		}
		r.Operation = withdrawOperation
		r.SpecialGasCeiling = ceilings.withdrawal
		if len(data) > 0 {
			if len(data) != 68 || !bytes.Equal(data[:4], transferSelector) || !bytes.Equal(data[4:16], make([]byte, 12)) || tx.Value().Sign() != 0 || tx.To() == nil {
				r.refuse("stealth contract withdrawals require canonical ERC-20 transfer(address,uint256) and zero ETH value")
			} else {
				known := *tx.To() == sepoliaUSDC && r.ChainID == SepoliaChainID
				r.Token = &TokenTransfer{Recipient: common.BytesToAddress(data[16:36]), Amount: new(big.Int).SetBytes(data[36:]), Known: known}
				if !known {
					r.Warnings = append(r.Warnings, "UNKNOWN TOKEN: StealthVault cannot verify what this contract is or does. It can put this stealth address's balance at risk.")
				}
				if r.Token.Recipient == (common.Address{}) {
					r.Warnings = append(r.Warnings, "token recipient is the zero address; funds may be unrecoverable")
				}
			}
		}
	case len(data) > 0 && tx.To() != nil && *tx.To() == registry:
		r.Operation = registerOperation
		r.SpecialGasCeiling = ceilings.registration
		if tx.Value().Sign() != 0 || len(data) != 196 {
			r.refuse("registry call must be the exact registerKeys(1, your meta-address) with zero ETH")
		} else {
			meta := data[100:166]
			encoded, err := RegisterCall(meta)
			if err != nil || !bytes.Equal(encoded, data) {
				r.refuse("invalid or noncanonical registerKeys calldata")
			} else {
				r.MetaAddress = bytes.Clone(meta)
			}
		}
	case len(data) > 0:
		r.refuse(fmt.Sprintf("transaction carries %d bytes of unsupported calldata", len(data)))
		return nil
	default:
		return nil
	}
	if r.SpecialGasCeiling == 0 {
		r.refuse("SA1 operation is disabled pending measured Sepolia gas ceilings")
	} else if r.GasLimit > r.SpecialGasCeiling {
		r.refuse(fmt.Sprintf("gas limit %d exceeds %s ceiling %d", r.GasLimit, r.Operation, r.SpecialGasCeiling))
	}
	return nil
}

// ProfileVerifier reads facts from the unlocked vault. VerifyStealthSender must
// independently derive the key and compare its public address to expected.
type ProfileVerifier interface {
	StealthMetaAddress(common.Address) ([]byte, error)
	VerifyStealthSender(account common.Address, ephemeral []byte, expected common.Address) error
	Has(common.Address) bool
}

func (p *Prepared) RequiresProfile() bool {
	return p.Stealth != nil || p.Review.Operation == registerOperation
}

func (p *Prepared) CheckProfile(v ProfileVerifier) error {
	p.profileVerified = false
	p.Review.ownerVerified = false
	p.Review.OwnedDestination = false
	if err := p.Refused(); err != nil {
		return err
	}
	switch {
	case p.Review.Operation == registerOperation:
		meta, err := v.StealthMetaAddress(p.From)
		if err != nil {
			return err
		}
		data, err := RegisterCall(meta)
		if err != nil || !bytes.Equal(data, p.Tx.Data()) {
			return fmt.Errorf("%w: registration differs from this account's own stealth profile", ErrUnsupported)
		}
	case p.Stealth != nil:
		if err := v.VerifyStealthSender(*p.Review.Owner, p.Stealth.EphemeralPubKey, p.From); err != nil {
			return err
		}
		p.Review.ownerVerified = true
		to := p.Review.Recipient()
		if to != nil && v.Has(*to) {
			p.Review.OwnedDestination = true
		}
	}
	p.profileVerified = true
	return nil
}

// RecordedReview restores the policy in force at signing from an authenticated
// history row. It returns only display fields and cannot authorize a signature.
func RecordedReview(req *envelope.Request, lim Limits, ceiling uint64, ownedDestination bool) (Review, error) {
	p, err := prepare(req, lim, stealthCeilings{ceiling, ceiling})
	if err != nil {
		return Review{}, err
	}
	if err = p.Refused(); err != nil {
		return Review{}, err
	}
	if ceiling != p.Review.SpecialGasCeiling {
		return Review{}, errors.New("unexpected gas ceiling in history record")
	}
	if ownedDestination && p.Review.Owner == nil {
		return Review{}, errors.New("unexpected vault destination in signing history")
	}
	p.Review.OwnedDestination = ownedDestination
	p.Review.ownerVerified = p.Review.Owner != nil
	return p.Review, nil
}
