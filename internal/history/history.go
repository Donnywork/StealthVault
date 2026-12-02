// Package history reconstructs historical transaction reviews from authenticated vault records.
package history

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/Donnywork/localvault/internal/config"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/common"
)

const PageSize = 10

type Entry struct {
	ID                int64 `json:"id"`
	SignedAt          time.Time
	Request           json.RawMessage
	Limits            signer.Limits
	Response          []byte          // exact JSON delivered to WalletChan
	Kind              string          `json:"kind,omitempty"`
	Owner             *common.Address `json:"owner,omitempty"`
	OwnedDestination  bool            `json:"ownedDestination,omitempty"`
	SpecialGasCeiling uint64          `json:"specialGasCeiling,omitempty"`
	Review            signer.Review   `json:"-"`
	Hash              string          `json:"-"`
	RequestID         string          `json:"-"`
}

// Reconstruct the displayed fields from the transaction and the limits that
// were in force at signing, then verify the response as WalletChan would.
func (e *Entry) Decode() error {
	resp, err := envelope.ParseResponse(e.Response)
	if err != nil {
		return err
	}
	req, err := envelope.ParseRequest(e.Request)
	if err != nil {
		return err
	}
	if _, err := config.FromLimits(e.Limits); err != nil || e.SignedAt.IsZero() || e.SignedAt.Location() != time.UTC {
		return errors.New("incomplete history record")
	}
	r, err := signer.RecordedReview(req, e.Limits, e.SpecialGasCeiling, e.OwnedDestination)
	if err != nil {
		return err
	}
	if r.Owner != nil {
		if e.Kind != "stealth" || e.Owner == nil || *e.Owner != *r.Owner {
			return errors.New("inconsistent stealth owner in signing history")
		}
	} else if e.Kind != "" || e.Owner != nil {
		return errors.New("unexpected stealth owner in signing history")
	}
	if _, err := signer.VerifyResponse(req, resp); err != nil {
		return err
	}
	e.Review, e.Hash, e.RequestID = r, resp.Result.Hash.String(), req.ID
	return nil
}
