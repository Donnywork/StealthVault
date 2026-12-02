package main

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/vaultlock"
	"github.com/ethereum/go-ethereum/common"
)

// Both terminal interfaces check the unlocked owner and show the complete
// review before accepting a fresh approval code.
func reviewForSigning(t approvalTerminal, v *keystore.Vault, p *signer.Prepared) error {
	if p.RequiresProfile() && p.Refused() == nil {
		if err := p.CheckProfile(vaultProfileVerifier{v}); err != nil {
			return fmt.Errorf("%w: %w", errRejected, err)
		}
	}
	if p.Stealth == nil && !v.Has(p.From) {
		return fmt.Errorf("%w: %w: %s", errRejected, keystore.ErrNotFound, p.From.Hex())
	}
	if err := t.Printf("\nRequest id: %s\n%s\n", p.ID, p.Review.Format()); err != nil {
		return fmt.Errorf("cannot display transaction review: %w", err)
	}
	// Show the full review first, so the user can see what was refused.
	if err := p.Refused(); err != nil {
		return err
	}
	if err := checkExpiry(p); err != nil {
		return err
	}
	// Check write access before asking the user to approve the transaction.
	if err := v.CheckSave(); err != nil {
		return fmt.Errorf("cannot save Transaction history: %w", err)
	}
	ok, err := t.ConfirmCode(p.Review.ApprovalAction())
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w by user", errRejected)
	}
	return nil
}

func checkExpiry(p *signer.Prepared) error {
	if s := p.Review.Swap; s != nil && s.Deadline != 0 && time.Now().Unix() >= s.Deadline {
		return errors.New("swap quote expired; get a new quote in WalletChan")
	}
	return nil
}

func signApproved(v *keystore.Vault, p *signer.Prepared) (*envelope.Response, error) {
	var key *ecdsa.PrivateKey
	var err error
	if p.Stealth != nil {
		key, err = v.StealthKey(*p.Review.Owner, p.Stealth.EphemeralPubKey, p.From)
	} else {
		key, err = v.Key(p.From)
	}
	if errors.Is(err, keystore.ErrNotFound) {
		return nil, fmt.Errorf("%w: %w", errRejected, err)
	}
	if err != nil {
		return nil, err
	}
	defer keystore.Wipe(key)
	if err := checkExpiry(p); err != nil {
		return nil, err
	}
	return signer.Sign(p, key)
}

type vaultProfileVerifier struct{ *keystore.Vault }

func (v vaultProfileVerifier) VerifyStealthSender(owner common.Address, ephemeral []byte, expected common.Address) error {
	key, err := v.StealthKey(owner, ephemeral, expected)
	if err == nil {
		keystore.Wipe(key)
	}
	return err
}

// Return publishable bytes only after the approved signature is recoverable.
func recordSigned(v *keystore.Vault, req *envelope.Request, review signer.Review, resp *envelope.Response) ([]byte, int64, error) {
	out, err := envelope.Encode(resp)
	if err != nil {
		return nil, 0, err
	}
	in, err := envelope.Encode(req)
	if err != nil {
		return nil, 0, err
	}
	entry := history.Entry{SignedAt: time.Now().UTC(), Request: in, Limits: review.Limits, Response: out, SpecialGasCeiling: review.SpecialGasCeiling}
	if review.Owner != nil {
		entry.Kind = "stealth"
		entry.Owner = review.Owner
		entry.OwnedDestination = review.OwnedDestination
	}
	id, err := v.Append(entry)
	if errors.Is(err, vaultlock.ErrUncertain) {
		return nil, 0, fmt.Errorf("signed request %s (transaction %s): %w. Reopen Transaction history before signing again", resp.ID, resp.Result.Hash, err)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("cannot save Transaction history: %w", err)
	}
	return out, id, nil
}

func storedResponseError(resp *envelope.Response, cause error) error {
	return fmt.Errorf("could not deliver response for signed request %s (transaction %s): %w. Open Transaction history in the unlocked TUI to recover the saved response before signing again", resp.ID, resp.Result.Hash, cause)
}
