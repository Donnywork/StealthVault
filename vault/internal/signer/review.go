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
	Payment              *paymentReview
	Swap                 *swapReview
	Operation            string
	Owner                *common.Address
	MetaAddress          []byte
	Token                *TokenTransfer
	SpecialGasCeiling    uint64
	ownerVerified        bool
	OwnedDestination     bool
	Network              string
	ChainID              uint64
	From                 common.Address
	To                   *common.Address // nil for contract creation
	Value                *big.Int        // wei
	DataLen              int
	Nonce                uint64
	GasLimit             uint64
	MaxFeePerGas         *big.Int // wei
	MaxPriorityFeePerGas *big.Int // wei
	MaxNetworkFee        *big.Int // gasLimit * maxFeePerGas, wei
	MaxTotalCost         *big.Int // value + MaxNetworkFee, wei
	SigningHash          common.Hash
	Limits               Limits   // the user's limits this request was checked against
	Warnings             []string // worth a closer look; signing is still allowed
	Refusals             []error  // reasons the vault will not sign
}

func buildReview(from common.Address, tx *types.Transaction, lim Limits) Review {
	chainID := tx.ChainId().Uint64()
	maxFee := new(big.Int).Mul(new(big.Int).SetUint64(tx.Gas()), tx.GasFeeCap())
	network, ok := allowedChains[chainID]
	if !ok {
		network = "not an allowed network"
	}
	r := Review{
		Network:              network,
		ChainID:              chainID,
		From:                 from,
		To:                   tx.To(),
		Value:                tx.Value(),
		DataLen:              len(tx.Data()),
		Nonce:                tx.Nonce(),
		GasLimit:             tx.Gas(),
		MaxFeePerGas:         tx.GasFeeCap(),
		MaxPriorityFeePerGas: tx.GasTipCap(),
		MaxNetworkFee:        maxFee,
		MaxTotalCost:         new(big.Int).Add(tx.Value(), maxFee),
		SigningHash:          types.NewLondonSigner(tx.ChainId()).Hash(tx),
		Limits:               lim,
		Refusals:             checkPolicy(tx, lim),
	}
	if r.To != nil && *r.To == from {
		r.Warnings = append(r.Warnings, "recipient is the sending account itself")
	}
	if r.To != nil && *r.To == (common.Address{}) {
		r.Warnings = append(r.Warnings, "recipient is the zero address; funds sent there are unrecoverable")
	}
	if r.Value.Sign() == 0 && r.DataLen == 0 {
		r.Warnings = append(r.Warnings, "value is zero")
	}
	if r.To != nil && r.DataLen == 0 && r.GasLimit > BufferedTransferGas {
		r.Warnings = append(r.Warnings, fmt.Sprintf(
			"gas limit %d is above the %d typical for a transfer to an already-funded address without code. Sending ETH to a new Sepolia address can cost extra gas to create the account. Recipient code or a custom gas limit can also raise the request. Check the recipient and maximum network fee.",
			r.GasLimit, BufferedTransferGas))
	}
	return r
}

// Summary describes the actual action for the short signing-history listing.
func (r Review) Summary() string {
	if r.Payment != nil {
		return r.Payment.action() + " · " + r.Payment.amountText()
	}
	if r.Swap != nil {
		return r.Swap.summary()
	}
	if r.Operation == registerOperation {
		return "Register stealth meta-address"
	}
	if t := r.Token; t != nil {
		if t.Known {
			return FormatUnits(t.Amount, 6) + " USDC"
		}
		return "UNKNOWN TOKEN " + t.Amount.String() + " raw units (" + r.To.Hex() + ")"
	}
	return FormatUnits(r.Value, 18) + " ETH"
}

// Recipient returns the token beneficiary for ERC-20 transfers and the EVM
// destination for every other supported operation.
func (r Review) Recipient() *common.Address {
	if r.Payment != nil {
		return &r.Payment.Recipient
	}
	if r.Token != nil {
		return &r.Token.Recipient
	}
	return r.To
}

// ApprovalAction names the contract in the confirmation code prompt when the
// vault cannot verify the token's identity or behavior.
func (r Review) ApprovalAction() string {
	if r.Payment != nil {
		return r.Payment.action() + " for " + r.Payment.amountText()
	}
	if r.Token != nil && !r.Token.Known {
		return "sign UNKNOWN TOKEN transfer on " + r.To.Hex()
	}
	return "sign this transaction"
}

// OperationFields visits all operation-specific values shown before approving
// a contract or private transaction, in the same order as the signing review.
func (r Review) OperationFields(row func(string, string)) {
	if r.Operation == registerOperation {
		row("Action:", "Register stealth meta-address")
		if len(r.MetaAddress) != 0 {
			row("Meta-address:", fmt.Sprintf("st:eth:0x%x", r.MetaAddress))
		}
	}
	if p := r.Payment; p != nil {
		row("Signing this step:", fmt.Sprintf("%d of %d · %s", p.Step+1, p.Count, p.action()))
		row("One-time recipient:", p.Recipient.Hex())
		row("Private payment:", p.amountText())
		if len(p.TransferData) != 0 {
			row("Public ETH transfer data:", fmt.Sprintf("0x%x (%d bytes)", p.TransferData, len(p.TransferData)))
		}
		if p.Token != nil {
			row("Token contract:", p.Token.Hex())
			row("Recipient gas funding:", FormatUnits(p.Funding, 18)+" ETH")
		}
		row("Announcer:", announcer.Hex())
		row("Max fees for all steps:", FormatUnits(p.Fees, 18)+" ETH")
	}
	if s := r.Swap; s != nil {
		row("Action:", s.Action)
		row("Router:", swapRouter.Hex())
		row("USDC contract:", sepoliaUSDC.Hex())
		row("Amount authorized:", s.Input)
		if s.Minimum != "" {
			row("Minimum received:", s.Minimum)
			row("Beneficiary:", r.From.Hex())
			row("Deadline (UTC):", s.expiry())
		}
	}
	if r.Owner != nil {
		if r.ownerVerified {
			row("Ownership:", "From a stealth address of account "+r.Owner.Hex())
		} else {
			row("Claimed owner:", r.Owner.Hex()+" (requires verification in the unlocked vault)")
		}
	}
	if t := r.Token; t != nil {
		row("Token contract:", r.To.Hex())
		row("Token recipient:", t.Recipient.Hex())
		if t.Known {
			row("Token transfer:", FormatUnits(t.Amount, 6)+" USDC")
		} else {
			row("UNKNOWN TOKEN:", t.Amount.String()+" raw units")
		}
	}
}

// Format renders the review for a terminal. It contains only values decoded
// by the vault, so no caller-supplied text can reach the screen.
func (r Review) Format() string {
	var b strings.Builder
	row := func(k, v string) { fmt.Fprintf(&b, "  %-24s %s\n", k, v) }
	b.WriteString("Transaction request (decoded by StealthVault from the request bytes)\n")
	row("Network:", fmt.Sprintf("%s, chain ID %d", r.Network, r.ChainID))
	switch {
	case r.To == nil:
		row("Type:", "EIP-1559 contract creation")
	case r.DataLen > 0:
		row("Type:", fmt.Sprintf("EIP-1559 contract call (%d bytes of data)", r.DataLen))
	default:
		row("Type:", "EIP-1559 ETH transfer")
	}
	row("From:", r.From.Hex())
	if r.To == nil {
		row("To:", "none (creates a contract)")
	} else {
		row("To:", r.To.Hex())
	}
	row("Amount:", fmt.Sprintf("%s ETH  (%s wei)", FormatUnits(r.Value, 18), r.Value))
	r.OperationFields(row)
	if r.OwnedDestination {
		dest := r.Recipient()
		fmt.Fprintf(&b, "  WARNING: This sends to your vault account %s, which publicly links this stealth payment to it.\n", dest.Hex())
	}
	if r.SpecialGasCeiling != 0 {
		row("Operation gas ceiling:", fmt.Sprint(r.SpecialGasCeiling))
	}
	row("Nonce:", fmt.Sprint(r.Nonce))
	row("Gas limit:", fmt.Sprint(r.GasLimit))
	row("Max fee per gas:", FormatUnits(r.MaxFeePerGas, 9)+" gwei  (base fee + tip, at most)")
	row("Max priority fee:", FormatUnits(r.MaxPriorityFeePerGas, 9)+" gwei  (tip, part of the max fee)")
	row("Max network fee:", FormatUnits(r.MaxNetworkFee, 18)+" ETH  (gas limit × max fee per gas)")
	row("Max total cost:", FormatUnits(r.MaxTotalCost, 18)+" ETH  (amount + max network fee)")
	b.WriteString("  The network fee charged is gas used × (base fee + tip), usually less than the maximum.\n")
	row("Signing hash:", r.SigningHash.Hex())
	row("Your limits:", fmt.Sprintf("gas ≤ %d, max fee per gas ≤ %s gwei", r.Limits.MaxGas, FormatUnits(r.Limits.MaxFeePerGas, 9)))
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "  WARNING: %s\n", w)
	}
	for _, err := range r.Refusals {
		fmt.Fprintf(&b, "  REFUSED: %v\n", err)
	}
	return b.String()
}
