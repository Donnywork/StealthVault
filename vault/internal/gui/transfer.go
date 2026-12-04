package gui

import (
	"fmt"
	"strings"

	"github.com/Donnywork/localvault/internal/signer"
)

// All inputs are unsigned decimal integers from the signer.
func groupNumber(s string) string {
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func desktopTransfer(r signer.Review) *Transfer {
	t := &Transfer{Amount: r.Summary(), From: r.From.Hex(), To: r.To.Hex(), Contract: r.DataLen != 0,
		Fee: signer.FormatUnits(r.MaxNetworkFee, 18) + " ETH", Total: signer.FormatUnits(r.MaxTotalCost, 18) + " ETH"}
	r.OperationFields(func(label, value string) {
		t.Operation = append(t.Operation, ReviewDetail{Label: strings.TrimSuffix(label, ":"), Value: value})
	})
	if r.OwnedDestination {
		t.Warnings = append(t.Warnings, "Sending to your own vault account publicly links this private payment to it.")
	}
	for _, w := range r.Warnings {
		if strings.HasPrefix(w, "gas limit ") {
			w = "This transfer requests more gas than usual. Check the recipient and the maximum fee. A first payment to an address can need more gas."
		}
		t.Warnings = append(t.Warnings, w)
	}
	amount := signer.FormatUnits(r.Value, 18) + " ETH"
	gas := groupNumber(fmt.Sprint(r.GasLimit))
	price := signer.FormatUnits(r.MaxFeePerGas, 9) + " gwei"
	t.Money = []ReviewDetail{
		{"ETH amount", amount, groupNumber(r.Value.String()) + " wei"},
		{"Maximum network fee", t.Fee, gas + " gas × " + price + " per gas. You pay for gas used."},
		{"Maximum tip per gas", signer.FormatUnits(r.MaxPriorityFeePerGas, 9) + " gwei", "Included in the maximum network fee."},
		{"Maximum ETH total", t.Total, "ETH amount plus the maximum network fee."},
	}
	kind := "ETH transfer"
	if t.Contract {
		kind = fmt.Sprintf("Contract call (%d data bytes)", r.DataLen)
	}
	t.Technical = []ReviewDetail{
		{"Network", r.Network, fmt.Sprintf("Chain ID %d", r.ChainID)},
		{"Transaction type", kind, "EIP-1559"},
		{"Transaction number", fmt.Sprint(r.Nonce), "The sender’s transaction sequence number (nonce)."},
		{"Your fee safety limits", groupNumber(fmt.Sprint(r.Limits.MaxGas)) + " gas", signer.FormatUnits(r.Limits.MaxFeePerGas, 9) + " gwei per gas"},
		{"Signing hash", r.SigningHash.Hex(), "Identifies the exact transaction you are approving."},
	}
	if r.SpecialGasCeiling != 0 {
		t.Technical = append(t.Technical, ReviewDetail{"Operation gas limit", groupNumber(fmt.Sprint(r.SpecialGasCeiling)) + " gas", "Additional limit for this operation."})
	}
	return t
}
