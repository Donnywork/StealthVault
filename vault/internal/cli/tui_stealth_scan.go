package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/common"
)

type scanProfiles interface {
	StealthAccounts() []common.Address
	MatchStealth(account common.Address, ephemeral []byte, tag byte, expected common.Address) (bool, error)
}

func matchScanRequest(v scanProfiles, req *envelope.ScanRequest) ([]envelope.Match, error) {
	owners := v.StealthAccounts()
	if len(req.Announcements) > 0 && len(owners) == 0 {
		return nil, errors.New("this vault has no stealth profiles. Open the vault containing the recipient's stealth profile and scan this request again")
	}
	if req.Account != "" {
		owner := common.HexToAddress(req.Account)
		if !slices.Contains(owners, owner) {
			return nil, errors.New("open the vault containing the selected receiving profile and scan again")
		}
		owners = []common.Address{owner}
	}
	var matches []envelope.Match
	seen := make(map[common.Address]common.Address)
	for _, ann := range req.Announcements {
		addr := common.HexToAddress(ann.StealthAddress)
		for _, owner := range owners {
			matchesOwner, err := v.MatchStealth(owner, ann.EphemeralPubKey, ann.ViewTag, addr)
			if err != nil {
				return nil, err
			}
			if !matchesOwner {
				continue
			}
			if previous, ok := seen[addr]; ok {
				if previous != owner {
					return nil, errors.New("matched more than one owning account")
				}
				continue
			}
			seen[addr] = owner
			matches = append(matches, envelope.Match{Account: owner.Hex(), StealthAddress: addr.Hex()})
		}
	}
	return matches, nil
}

type scanTerminal interface {
	ReadPaste(string, int, bool) ([]byte, error)
	Printf(string, ...any) error
	Copy([]byte) (bool, error)
	ReadLine(string) (string, error)
}

func (s *vaultSession) scanStealth() error {
	return scanToClipboard(s.t, s.Vault)
}

func scanToClipboard(terminal scanTerminal, profiles scanProfiles) error {
	data, err := terminal.ReadPaste("Paste the StealthVault Wallet scan request and press Enter (blank Enter to go back):", envelope.MaxSize, true)
	if err != nil || len(data) == 0 {
		return err
	}
	req, err := envelope.ParseScanRequest(data)
	if err != nil {
		return err
	}
	matches, err := matchScanRequest(profiles, req)
	if err != nil {
		return err
	}
	out, err := envelope.EncodeScanResult(req.ID, matches)
	if err != nil {
		return err
	}
	if err := terminal.Printf("\nScan complete\nAnnouncements checked  %d\nMatching addresses     %d\n", len(req.Announcements), len(matches)); err != nil {
		return err
	}
	if err := terminal.Printf("Request                %s\n", req.ID); err != nil {
		return err
	}
	if req.Account != "" {
		if err := terminal.Printf("Receiving account      %s\n", req.Account); err != nil {
			return err
		}
	}
	if len(req.Announcements) > 0 && len(matches) == 0 {
		notice := "No stealth profile in this vault matched this batch."
		if req.Account != "" {
			notice = "The selected receiving profile did not match this batch."
		}
		if err := terminal.Printf("\n%s Compare the pasted stealthAddress with the one-time address on your payment.\n", notice); err != nil {
			return err
		}
	}
	for _, match := range matches {
		if err := terminal.Printf("\n  Address  %s\n  Account  %s\n", match.StealthAddress, match.Account); err != nil {
			return err
		}
	}
	showResponse := func() error {
		return terminal.Printf("\nStealthVault Wallet scan response (JSON)\n%s\n", out)
	}
	if err := showResponse(); err != nil {
		return err
	}
	copyResponse := func() error {
		confirmed, copyErr := terminal.Copy(out)
		if confirmed && copyErr == nil {
			return terminal.Printf("\nScan response copied. In StealthVault Wallet, open Scan, paste the response, and choose Apply matches.\n")
		}
		return terminal.Printf("\nClipboard delivery unconfirmed. Copy the JSON above into StealthVault Wallet and choose Apply matches.\n")
	}
	if err := copyResponse(); err != nil {
		return err
	}
	for {
		choice, err := terminal.ReadLine("Press Enter to go back, or type copy to copy the response again: ")
		if err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(choice)) {
		case "", "back":
			return nil
		case "copy":
			err = copyResponse()
		case "show", "show json":
			err = showResponse()
		default:
			continue
		}
		if err != nil {
			return fmt.Errorf("scan result: %w", err)
		}
	}
}
