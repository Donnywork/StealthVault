// Package signer decodes signing requests, enforces the supported-transaction
// policy, builds the human-readable review and signs.
//
// Everything shown to the user is derived from the transaction bytes in the
// request, never from labels or summaries supplied by the caller. This
// package performs no I/O and holds no keys; callers pass a key to Sign only
// after the user has approved the review.
package signer

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rlp"

	"github.com/Donnywork/localvault/internal/envelope"
)

// SepoliaChainID is Ethereum Sepolia.
const SepoliaChainID = 11155111

// allowedChains lists the networks the vault will sign for, by chain ID.
var allowedChains = map[uint64]string{
	SepoliaChainID: "Ethereum Sepolia (testnet)",
}

// TransferGas is the minimum gas of a plain ETH transfer.
const TransferGas = 21000

// Limits are the user's ceilings on gas and fees (see package config).
// WalletChan picks the actual values (its Slow/Normal/Fast tiers); the vault
// only refuses requests above these limits.
type Limits struct {
	MaxGas       uint64   // highest accepted gas limit
	MaxFeePerGas *big.Int // highest accepted maxFeePerGas, in wei
}

// DefaultLimits allow WalletChan's normal transfers (21000 gas plus its 20%
// estimation buffer) with plenty of room, and refuse absurd values.
func DefaultLimits() Limits {
	return Limits{MaxGas: 100_000, MaxFeePerGas: big.NewInt(1000_000_000_000)} // 1000 gwei
}

// Errors returned by Prepare. They are wrapped with details.
var (
	ErrUnsupported = errors.New("unsupported request")
	ErrInvalid     = errors.New("invalid request")
)

// unsignedDynamicFeeTx is the RLP payload of an unsigned EIP-1559
// transaction: 0x02 || rlp([chainId, nonce, maxPriorityFeePerGas,
// maxFeePerGas, gasLimit, to, value, data, accessList]). Its Keccak-256
// hash is the signing hash. Field order must not change.
type unsignedDynamicFeeTx struct {
	ChainID    *big.Int
	Nonce      uint64
	GasTipCap  *big.Int
	GasFeeCap  *big.Int
	Gas        uint64
	To         *common.Address `rlp:"nil"`
	Value      *big.Int
	Data       []byte
	AccessList types.AccessList
}

// Prepared is a request that passed decoding and policy checks and is ready
// to be shown to the user.
type Prepared struct {
	ID       string
	From     common.Address
	Unsigned []byte             // exact bytes from the request
	Tx       *types.Transaction // unsigned transaction decoded from Unsigned
	Review   Review
}

// Prepare decodes and validates a signTransaction request. It does not
// touch the keystore; the caller must still check that From is a vault
// account.
func Prepare(req *envelope.Request, lim Limits) (*Prepared, error) {
	if req == nil || req.Method != envelope.MethodSignTransaction || req.Params == nil {
		return nil, fmt.Errorf("%w: not a signTransaction request", ErrInvalid)
	}
	p := req.Params

	from, err := parseAddress(p.From)
	if err != nil {
		return nil, err
	}
	if _, ok := allowedChains[p.ChainID]; !ok {
		return nil, fmt.Errorf("%w: chain ID %d is not allowed (allowed: Sepolia %d)", ErrUnsupported, p.ChainID, SepoliaChainID)
	}

	tx, err := decodeUnsigned(p.Tx)
	if err != nil {
		return nil, err
	}
	if !tx.ChainId().IsUint64() || tx.ChainId().Uint64() != p.ChainID {
		return nil, fmt.Errorf("%w: transaction chain ID %s does not match params.chainId %d", ErrInvalid, tx.ChainId(), p.ChainID)
	}
	if err := checkPolicy(tx, lim); err != nil {
		return nil, err
	}

	return &Prepared{
		ID:       req.ID,
		From:     from,
		Unsigned: bytes.Clone(p.Tx),
		Tx:       tx,
		Review:   buildReview(from, tx, lim),
	}, nil
}

// decodeUnsigned decodes an unsigned EIP-1559 transaction and confirms that
// go-ethereum's signing hash of the decoded fields is the Keccak-256 hash of
// exactly the given bytes, so what is displayed and what is signed cannot
// diverge. (rlp.DecodeBytes already rejects non-canonical encodings and
// trailing bytes.)
func decodeUnsigned(raw []byte) (*types.Transaction, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: empty transaction", ErrInvalid)
	}
	switch {
	case raw[0] >= 0xc0:
		return nil, fmt.Errorf("%w: legacy (untyped) transactions are not supported; only EIP-1559 type 0x02", ErrUnsupported)
	case raw[0] != types.DynamicFeeTxType:
		return nil, fmt.Errorf("%w: transaction type 0x%02x is not supported; only EIP-1559 type 0x02", ErrUnsupported, raw[0])
	}
	var u unsignedDynamicFeeTx
	if err := rlp.DecodeBytes(raw[1:], &u); err != nil {
		return nil, fmt.Errorf("%w: cannot decode unsigned EIP-1559 transaction: %v", ErrInvalid, err)
	}
	for name, v := range map[string]*big.Int{"chainId": u.ChainID, "maxPriorityFeePerGas": u.GasTipCap, "maxFeePerGas": u.GasFeeCap, "value": u.Value} {
		if v == nil || v.Sign() < 0 || v.BitLen() > 256 {
			return nil, fmt.Errorf("%w: %s out of range", ErrInvalid, name)
		}
	}
	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID:    u.ChainID,
		Nonce:      u.Nonce,
		GasTipCap:  u.GasTipCap,
		GasFeeCap:  u.GasFeeCap,
		Gas:        u.Gas,
		To:         u.To,
		Value:      u.Value,
		Data:       u.Data,
		AccessList: u.AccessList,
	})
	if types.NewLondonSigner(u.ChainID).Hash(tx) != crypto.Keccak256Hash(raw) {
		return nil, fmt.Errorf("%w: signing hash mismatch", ErrInvalid)
	}
	return tx, nil
}

// EncodeUnsigned returns the unsigned EIP-2718 encoding of an EIP-1559
// transaction (signature fields, if any, are ignored).
func EncodeUnsigned(tx *types.Transaction) ([]byte, error) {
	if tx.Type() != types.DynamicFeeTxType {
		return nil, fmt.Errorf("%w: transaction type 0x%02x is not supported", ErrUnsupported, tx.Type())
	}
	payload, err := rlp.EncodeToBytes(&unsignedDynamicFeeTx{
		ChainID:    tx.ChainId(),
		Nonce:      tx.Nonce(),
		GasTipCap:  tx.GasTipCap(),
		GasFeeCap:  tx.GasFeeCap(),
		Gas:        tx.Gas(),
		To:         tx.To(),
		Value:      tx.Value(),
		Data:       tx.Data(),
		AccessList: tx.AccessList(),
	})
	if err != nil {
		return nil, err
	}
	return append([]byte{types.DynamicFeeTxType}, payload...), nil
}

// checkPolicy enforces the M0 supported-transaction policy: ordinary
// EIP-1559 ETH transfers within the user's limits. It fails closed on
// anything else.
func checkPolicy(tx *types.Transaction, lim Limits) error {
	if tx.To() == nil {
		return fmt.Errorf("%w: contract creation is not supported", ErrUnsupported)
	}
	if len(tx.Data()) != 0 {
		return fmt.Errorf("%w: transaction carries %d bytes of calldata; contract calls (including token transfers) are not supported yet", ErrUnsupported, len(tx.Data()))
	}
	if len(tx.AccessList()) != 0 {
		return fmt.Errorf("%w: access lists are not supported", ErrUnsupported)
	}
	if tx.Gas() < TransferGas {
		return fmt.Errorf("%w: gas limit %d is below the %d required for a transfer", ErrInvalid, tx.Gas(), TransferGas)
	}
	if tx.Gas() > lim.MaxGas {
		return fmt.Errorf("%w: gas limit %d is above your maxGas limit of %d", ErrUnsupported, tx.Gas(), lim.MaxGas)
	}
	if tx.Nonce() == math.MaxUint64 {
		return fmt.Errorf("%w: nonce 2^64-1 is invalid (EIP-2681)", ErrInvalid)
	}
	if tx.GasFeeCap().Sign() == 0 {
		return fmt.Errorf("%w: maxFeePerGas is zero", ErrInvalid)
	}
	if tx.GasFeeCap().Cmp(lim.MaxFeePerGas) > 0 {
		return fmt.Errorf("%w: maxFeePerGas %s gwei is above your maxFeePerGasGwei limit of %s", ErrUnsupported,
			FormatUnits(tx.GasFeeCap(), 9), FormatUnits(lim.MaxFeePerGas, 9))
	}
	if tx.GasTipCap().Cmp(tx.GasFeeCap()) > 0 {
		return fmt.Errorf("%w: maxPriorityFeePerGas exceeds maxFeePerGas", ErrInvalid)
	}
	return nil
}

// parseAddress accepts all-lowercase, all-uppercase or valid EIP-55
// checksummed addresses. Mixed case with a bad checksum is rejected because
// it usually means a mistyped or tampered address.
func parseAddress(s string) (common.Address, error) {
	if !common.IsHexAddress(s) || len(s) != 42 {
		return common.Address{}, fmt.Errorf("%w: from is not a 20-byte hex address", ErrInvalid)
	}
	addr := common.HexToAddress(s)
	body := s[2:]
	lower, upper := true, true
	for _, c := range body {
		if c >= 'a' && c <= 'f' {
			upper = false
		}
		if c >= 'A' && c <= 'F' {
			lower = false
		}
	}
	if !lower && !upper && addr.Hex() != s {
		return common.Address{}, fmt.Errorf("%w: from has an invalid EIP-55 checksum", ErrInvalid)
	}
	return addr, nil
}
