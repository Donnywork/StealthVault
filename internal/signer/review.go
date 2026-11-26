package signer

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// Review holds the security-relevant fields of a prepared transaction, all
// decoded from the transaction bytes.
type Review struct {
	Network              string
	ChainID              uint64
	From                 common.Address
	To                   common.Address
	Value                *big.Int // wei
	Nonce                uint64
	GasLimit             uint64
	MaxFeePerGas         *big.Int // wei
	MaxPriorityFeePerGas *big.Int // wei
	MaxNetworkFee        *big.Int // gasLimit * maxFeePerGas, wei
	MaxTotalCost         *big.Int // value + MaxNetworkFee, wei
	SigningHash          common.Hash
	Limits               Limits // the user's limits this request was checked against
	Warnings             []string
}

func buildReview(from common.Address, tx *types.Transaction, lim Limits) Review {
	chainID := tx.ChainId().Uint64()
	maxFee := new(big.Int).Mul(new(big.Int).SetUint64(tx.Gas()), tx.GasFeeCap())
	r := Review{
		Network:              allowedChains[chainID],
		ChainID:              chainID,
		From:                 from,
		To:                   *tx.To(),
		Value:                tx.Value(),
		Nonce:                tx.Nonce(),
		GasLimit:             tx.Gas(),
		MaxFeePerGas:         tx.GasFeeCap(),
		MaxPriorityFeePerGas: tx.GasTipCap(),
		MaxNetworkFee:        maxFee,
		MaxTotalCost:         new(big.Int).Add(tx.Value(), maxFee),
		SigningHash:          types.NewLondonSigner(tx.ChainId()).Hash(tx),
		Limits:               lim,
	}
	if r.To == from {
		r.Warnings = append(r.Warnings, "recipient is the sending account itself")
	}
	if r.To == (common.Address{}) {
		r.Warnings = append(r.Warnings, "recipient is the zero address; funds sent there are unrecoverable")
	}
	if r.Value.Sign() == 0 {
		r.Warnings = append(r.Warnings, "value is zero")
	}
	return r
}

// Format renders the review for a terminal. It contains only values decoded
// by the vault, so no caller-supplied text can reach the screen.
func (r Review) Format() string {
	var b strings.Builder
	row := func(k, v string) { fmt.Fprintf(&b, "  %-24s %s\n", k, v) }
	b.WriteString("Transaction to sign (decoded by LocalVault from the request bytes)\n")
	row("Network:", fmt.Sprintf("%s, chain ID %d", r.Network, r.ChainID))
	row("Type:", "EIP-1559 ETH transfer")
	row("From:", r.From.Hex())
	row("To:", r.To.Hex())
	row("Amount:", fmt.Sprintf("%s ETH  (%s wei)", FormatUnits(r.Value, 18), r.Value))
	row("Nonce:", fmt.Sprint(r.Nonce))
	row("Gas limit:", fmt.Sprint(r.GasLimit))
	row("Max fee per gas:", FormatUnits(r.MaxFeePerGas, 9)+" gwei")
	row("Max priority fee:", FormatUnits(r.MaxPriorityFeePerGas, 9)+" gwei")
	row("Max network fee:", FormatUnits(r.MaxNetworkFee, 18)+" ETH")
	row("Max total cost:", FormatUnits(r.MaxTotalCost, 18)+" ETH")
	row("Signing hash:", r.SigningHash.Hex())
	row("Your limits:", fmt.Sprintf("gas ≤ %d, max fee per gas ≤ %s gwei", r.Limits.MaxGas, FormatUnits(r.Limits.MaxFeePerGas, 9)))
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "  WARNING: %s\n", w)
	}
	return b.String()
}
