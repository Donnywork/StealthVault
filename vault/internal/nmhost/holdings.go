package nmhost

import (
	"regexp"
	"strings"
)

type AccountHoldings struct {
	Tokens           []HoldingToken    `json:"tokens"`
	PrivateAddresses *[]PrivateHolding `json:"privateAddresses,omitempty"`
	ScanBlock        *uint64           `json:"scanBlock,omitempty"`
	PortfolioAt      *uint64           `json:"portfolioAt,omitempty"`
	Partial          bool              `json:"partial,omitempty"`
}

type HoldingToken struct {
	Asset    string `json:"asset"`
	Symbol   string `json:"symbol,omitempty"`
	Decimals *uint8 `json:"decimals,omitempty"`
	Ready    string `json:"ready,omitempty"`
}

type PrivateHolding struct {
	BalanceAt *uint64         `json:"balanceAt,omitempty"`
	Address   string          `json:"address"`
	Block     uint64          `json:"block"`
	Balances  []HoldingAmount `json:"balances"`
}

type HoldingAmount struct {
	Asset string `json:"asset"`
	Units string `json:"units"`
}

var symbol = regexp.MustCompile("^[a-zA-Z0-9._-]{1,20}$")

func uniqueAddress(seen map[string]bool, address string) bool {
	key := strings.ToLower(address)
	if seen[key] || !validAddress.MatchString(address) {
		return false
	}
	seen[key] = true
	return true
}

func (h AccountHoldings) valid() bool {
	if h.Tokens == nil || (h.PortfolioAt != nil && *h.PortfolioAt > 8640000000000000) || (h.ScanBlock != nil && *h.ScanBlock > 1<<53-1) {
		return false
	}
	seen := map[string]bool{"0x1c7d4b196cb0c7b01d743fbc6116a902379c7238": true}
	for _, t := range h.Tokens {
		if !uniqueAddress(seen, t.Asset) || (t.Symbol != "" && !symbol.MatchString(t.Symbol)) || (t.Ready != "" && !uint256Text(t.Ready)) {
			return false
		}
	}
	if h.PrivateAddresses == nil {
		return true
	}
	seen = map[string]bool{}
	for _, p := range *h.PrivateAddresses {
		if (p.BalanceAt != nil && *p.BalanceAt > 8640000000000000) || !uniqueAddress(seen, p.Address) || p.Balances == nil || p.Block > 1<<53-1 {
			return false
		}
		assets := map[string]bool{}
		for _, b := range p.Balances {
			key := strings.ToLower(b.Asset)
			if (b.Asset != "eth" && !validAddress.MatchString(b.Asset)) || assets[key] || !uint256Text(b.Units) {
				return false
			}
			assets[key] = true
		}
	}
	return true
}
