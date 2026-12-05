// Package nmhost implements Chrome's native messaging relay. It needs only
// the public envelope and a local socket. It never opens a vault.
package nmhost

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"regexp"
	"unicode/utf8"

	"github.com/Donnywork/localvault/internal/envelope"
)

type Header struct {
	ID, Method                 string
	ViewAccount, ViewRecipient string
	Accounts                   []string
	Balance                    Balance
}

type Balance struct {
	Holdings *AccountHoldings `json:"holdings,omitempty"`
	Account  string           `json:"account"`
	ETH      string           `json:"ethWei"`
	USDC     string           `json:"usdcUnits"`
}

func uint256Text(s string) bool {
	if len(s) == 0 || len(s) > 78 {
		return false
	}
	n, ok := new(big.Int).SetString(s, 10)
	return ok && n.Sign() >= 0 && n.BitLen() <= 256 && n.String() == s
}

var validAddress = regexp.MustCompile("^0x[0-9a-fA-F]{40}$")
var validID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Inspect extracts an unambiguous, case-sensitive ID even if another field
// is invalid. Method-specific parsers validate params before review.
func Inspect(body []byte) (Header, error) {
	var h Header
	invalid := errors.New("invalid native request envelope")
	if len(body) > envelope.MaxSize || !json.Valid(body) {
		return h, invalid
	}
	d := json.NewDecoder(bytes.NewReader(body))
	if tok, _ := d.Token(); tok != json.Delim('{') {
		return h, invalid
	}
	fields := make(map[string]json.RawMessage)
	var err error
	if !utf8.Valid(body) {
		err = invalid
	}
	for d.More() {
		tok, _ := d.Token()
		name := tok.(string)
		if _, exists := fields[name]; exists {
			if name == "id" {
				return Header{}, invalid
			}
			err = invalid
		}
		var raw json.RawMessage
		if e := d.Decode(&raw); e != nil {
			return Header{}, invalid
		}
		fields[name] = raw
	}
	if json.Unmarshal(fields["id"], &h.ID) != nil || !validID.MatchString(h.ID) {
		return Header{}, errors.New("missing or unreadable request ID")
	}
	if string(fields["v"]) != "1" || json.Unmarshal(fields["method"], &h.Method) != nil {
		return h, invalid
	}
	switch h.Method {
	case "ping", "getAccounts":
		if len(fields) != 3 {
			return h, invalid
		}
	case "pairViewingKey":
		p, e := envelope.ParseObject(fields["params"])
		if len(fields) != 4 || e != nil || len(p) != 2 || json.Unmarshal(p["account"], &h.ViewAccount) != nil || !validAddress.MatchString(h.ViewAccount) || json.Unmarshal(p["recipient"], &h.ViewRecipient) != nil || len(h.ViewRecipient) != 392 {
			return h, invalid
		}
	case "walletBalances":
		p, e := envelope.ParseObject(fields["params"])
		if len(fields) != 4 || e != nil || (len(p) != 4 && !(len(p) == 5 && p["holdings"] != nil)) || string(p["chainId"]) != "11155111" || json.Unmarshal(p["account"], &h.Balance.Account) != nil || !validAddress.MatchString(h.Balance.Account) || json.Unmarshal(p["ethWei"], &h.Balance.ETH) != nil || !uint256Text(h.Balance.ETH) || json.Unmarshal(p["usdcUnits"], &h.Balance.USDC) != nil || !uint256Text(h.Balance.USDC) {
			return h, invalid
		}
		if raw := p["holdings"]; raw != nil {
			h.Balance.Holdings = new(AccountHoldings)
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if d.Decode(h.Balance.Holdings) != nil || !h.Balance.Holdings.valid() {
				return h, invalid
			}
		}
	case "walletAccounts":
		d := json.NewDecoder(bytes.NewReader(fields["params"]))
		open, _ := d.Token()
		key, _ := d.Token()
		if len(fields) != 4 || open != json.Delim('{') || key != "accounts" || d.Decode(&h.Accounts) != nil || h.Accounts == nil || d.More() {
			return h, invalid
		}
		for _, addr := range h.Accounts {
			if !validAddress.MatchString(addr) {
				return h, invalid
			}
		}
	case envelope.MethodSignPayment, envelope.MethodSignTransaction, envelope.MethodPersonalSign, envelope.MethodStealthScan:
		if len(fields) != 4 || fields["params"] == nil {
			return h, invalid
		}
	default:
		return h, errors.New("unsupported native request method")
	}
	return h, err
}

func Error(id, code, message string) []byte {
	runes := []rune(message)
	if len(runes) > 500 {
		message = string(runes[:500])
	}
	body, _ := json.Marshal(envelope.Response{V: envelope.Version, ID: id, Error: &envelope.Error{Code: code, Message: message}})
	return body
}

func Result(id string, value any) []byte {
	body, err := json.Marshal(struct {
		V      int    `json:"v"`
		ID     string `json:"id"`
		Result any    `json:"result"`
	}{envelope.Version, id, value})
	if err != nil || len(body) > envelope.MaxSize {
		return Error(id, "internal", "The result exceeds the native message limit")
	}
	return body
}
