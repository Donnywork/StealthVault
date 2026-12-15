package core

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
)

// Payment contains exactly the decoded steps covered by one local decision.
type Payment struct {
	approval
	steps []*Pending
}

func PreparePayment(v *keystore.Vault, data []byte) (*Payment, error) {
	req, err := envelope.ParsePaymentRequest(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", signer.ErrInvalid, err)
	}
	raw := req.Params.Payment
	if (len(raw) != 2 && len(raw) != 3) || !bytes.Equal(req.Params.Tx, raw[0]) {
		return nil, fmt.Errorf("%w: expected a complete private payment starting at its first step", signer.ErrInvalid)
	}
	p := &Payment{approval: approval{id: req.ID}}
	var review strings.Builder
	for i, tx := range raw {
		params := *req.Params
		params.Tx = tx
		entry := *req
		entry.Params = &params
		step, err := Prepare(v, &entry)
		if err != nil {
			return nil, err
		}
		if err := step.Ready(); err != nil {
			return nil, err
		}
		d := step.Prepared.Review.Payment
		if d == nil || d.Step != i || !d.Groupable() {
			return nil, fmt.Errorf("%w: the payment must send plain ETH or Sepolia USDC", signer.ErrUnsupported)
		}
		if i > 0 && step.Prepared.Review.Nonce-1 != p.steps[i-1].Prepared.Review.Nonce {
			return nil, fmt.Errorf("%w: payment transaction numbers must be consecutive", signer.ErrInvalid)
		}
		p.steps = append(p.steps, step)
		fmt.Fprintf(&review, "Step %d of %d\n%s\n", i+1, len(raw), step.Review())
	}
	p.review = review.String()
	return p, nil
}

// Reviews returns the decoded steps in signing order.
func (p *Payment) Reviews() []signer.Review {
	reviews := make([]signer.Review, len(p.steps))
	for i, step := range p.steps {
		reviews[i] = step.Prepared.Review
	}
	return reviews
}

// SignAndRecord releases the bundle only after every signature is recorded.
// The unlocked session's mutex covers the operation and the single save.
func (p *Payment) SignAndRecord() ([]*envelope.SignTransactionResult, int64, error) {
	if !p.approved {
		return nil, 0, ErrNotApproved
	}
	p.approved = false
	entries := make([]history.Entry, 0, len(p.steps))
	results := make([]*envelope.SignTransactionResult, 0, len(p.steps))
	for _, step := range p.steps {
		if err := step.Ready(); err != nil {
			return nil, 0, err
		}
		if err := step.Approve(step.ID(), step.Digest()); err != nil {
			return nil, 0, err
		}
		signed, err := step.Sign()
		if err != nil {
			return nil, 0, err
		}
		entry, _, err := step.signedEntry(signed)
		if err != nil {
			return nil, 0, err
		}
		entries = append(entries, entry)
		results = append(results, signed.Result)
	}
	last, err := p.steps[0].vault.AppendRecords(entries)
	if err != nil {
		return nil, 0, fmt.Errorf("cannot save payment history: %w", err)
	}
	return results, last, nil
}
