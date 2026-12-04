package cli

import (
	"fmt"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
)

var errUserRejected = fmt.Errorf("%w by user", errRejected)

type approvalTerminal interface {
	Printf(string, ...any) error
	ConfirmCode(string) (bool, error)
}

// Both terminal interfaces check the unlocked owner and show the complete
// review before accepting a fresh approval code.
func reviewForSigning(t approvalTerminal, v *keystore.Vault, req *envelope.Request) (*core.Pending, error) {
	p, err := core.Prepare(v, req)
	if err != nil {
		return nil, err
	}
	if err := confirmPending(t, p); err != nil {
		return nil, err
	}
	return p, nil
}

func confirmPending(t approvalTerminal, p *core.Pending) error {
	shown := p.Review()
	if err := t.Printf("\n%s\n", shown); err != nil {
		return fmt.Errorf("cannot display transaction review: %w", err)
	}
	if err := p.Ready(); err != nil {
		return err
	}
	ok, err := t.ConfirmCode(p.Prepared.Review.ApprovalAction())
	if err != nil {
		return err
	}
	if !ok {
		return errUserRejected
	}
	return p.Approve(p.ID(), core.Digest(shown))
}

func approvePersonalMessage(t approvalTerminal, keys core.MessageKeys, req *envelope.PersonalMessage) ([]byte, error) {
	p, err := core.PrepareMessage(keys, req)
	if err != nil {
		return nil, err
	}
	shown := p.Review()
	if err = t.Printf("%s", shown); err != nil {
		return nil, err
	}
	ok, err := t.ConfirmCode("sign this message")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errUserRejected
	}
	if err := p.Approve(p.ID(), core.Digest(shown)); err != nil {
		return nil, err
	}
	return p.Sign()
}

func storedResponseError(resp *envelope.Response, cause error) error {
	return fmt.Errorf("could not deliver response for signed request %s (transaction %s): %w. Open Transaction history in the unlocked TUI to recover the saved response before signing again", resp.ID, resp.Result.Hash, cause)
}
