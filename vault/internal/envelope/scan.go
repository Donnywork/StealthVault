package envelope

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"

	"github.com/ethereum/go-ethereum/crypto"
)

const MaxAnnouncements = 150

type StealthSender struct {
	Account         string   `json:"account"`
	EphemeralPubKey HexBytes `json:"ephemeralPubKey"`
}

type Announcement struct {
	StealthAddress  string   `json:"stealthAddress"`
	EphemeralPubKey HexBytes `json:"ephemeralPubKey"`
	ViewTag         byte     `json:"viewTag"`
}

type ScanRequest struct {
	Account       string // Optional checksummed owner. Absent in legacy scans.
	ID            string
	Announcements []Announcement
}

type Match struct {
	Account        string `json:"account"`
	StealthAddress string `json:"stealthAddress"`
}

func requiredAddress(obj map[string]json.RawMessage, key string) (string, error) {
	s, err := requiredString(obj, key)
	if err != nil {
		return "", err
	}
	if !addressPattern.MatchString(s) {
		return "", fmt.Errorf("%s must be a 0x-prefixed 20-byte hex address", key)
	}
	body := s[2:]
	if body != strings.ToLower(body) && body != strings.ToUpper(body) && s != common.HexToAddress(s).Hex() {
		return "", fmt.Errorf("%s has an invalid address checksum", key)
	}
	return s, nil
}

func compressedKey(obj map[string]json.RawMessage) (HexBytes, error) {
	b, err := requiredHex(obj, "ephemeralPubKey", "", 33)
	if err != nil {
		return nil, err
	}
	if _, err := crypto.DecompressPubkey(b); err != nil {
		return nil, errors.New("ephemeralPubKey must be a compressed secp256k1 point")
	}
	return b, nil
}

// ParseScanRequest is a distinct entry point so scan results can never enter the signature path.
func ParseScanRequest(data []byte) (*ScanRequest, error) {
	obj, err := parseObject(data)
	if err != nil {
		return nil, err
	}
	if err = allowKeys(obj, "", "v", "id", "method", "params"); err != nil {
		return nil, err
	}
	if err = checkVersion(obj); err != nil {
		return nil, err
	}
	id, err := parseID(obj)
	if err != nil {
		return nil, err
	}
	method, err := requiredString(obj, "method")
	if err != nil || method != MethodStealthScan {
		return nil, errors.New("expected a stealthScan request")
	}
	params, err := subObject(obj["params"], "params")
	if err != nil {
		return nil, err
	}
	if err = allowKeys(params, "params.", "chainId", "announcements", "account"); err != nil {
		return nil, err
	}
	chain, err := requiredUint(params, "chainId")
	if err != nil || chain != 11155111 {
		return nil, errors.New("stealthScan requires Sepolia chainId 11155111")
	}
	var records []json.RawMessage
	if err = json.Unmarshal(params["announcements"], &records); err != nil || records == nil || len(records) > MaxAnnouncements {
		return nil, fmt.Errorf("announcements must be an array of at most %d entries", MaxAnnouncements)
	}
	req := &ScanRequest{ID: id, Announcements: make([]Announcement, 0, len(records))}
	if _, ok := params["account"]; ok {
		account, err := requiredAddress(params, "account")
		if err != nil {
			return nil, err
		}
		req.Account = common.HexToAddress(account).Hex()
	}
	for i, raw := range records {
		o, err := subObject(raw, "announcement")
		if err != nil {
			return nil, err
		}
		if err = allowKeys(o, "announcement.", "stealthAddress", "ephemeralPubKey", "viewTag"); err != nil {
			return nil, err
		}
		a, err := requiredAddress(o, "stealthAddress")
		if err != nil {
			return nil, err
		}
		ep, err := compressedKey(o)
		if err != nil {
			return nil, fmt.Errorf("announcement %d: %w", i, err)
		}
		tag, err := requiredUint(o, "viewTag")
		if err != nil || tag > 255 {
			return nil, errors.New("viewTag must be an integer from 0 to 255")
		}
		req.Announcements = append(req.Announcements, Announcement{StealthAddress: a, EphemeralPubKey: ep, ViewTag: byte(tag)})
	}
	return req, nil
}

func EncodeScanResult(id string, matches []Match) ([]byte, error) {
	if !idPattern.MatchString(id) || len(matches) > MaxAnnouncements {
		return nil, errors.New("invalid scan result")
	}
	if matches == nil {
		matches = []Match{}
	}
	for _, m := range matches {
		if !addressPattern.MatchString(m.Account) || !addressPattern.MatchString(m.StealthAddress) {
			return nil, errors.New("invalid matched address")
		}
	}
	type result struct {
		Matches []Match `json:"matches"`
	}
	return json.Marshal(struct {
		V      int    `json:"v"`
		ID     string `json:"id"`
		Result result `json:"result"`
	}{Version, id, result{matches}})
}
