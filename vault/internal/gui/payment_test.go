package gui

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestExactPaymentApprovesAllReviewedStepsOnce(t *testing.T) {
	data, err := os.ReadFile("../signer/testdata/walletchan_payments.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]json.RawMessage
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			sample, err := envelope.ParseRequest(raw)
			if err != nil {
				t.Fatal(err)
			}
			c := newClient(t)
			owner := c.unlocked()
			sample.Method = envelope.MethodSignPayment
			sample.Params.From = owner.Hex()
			sample.Params.Tx = sample.Params.Payment[0]
			body, err := json.Marshal(sample)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := core.PreparePayment(c.api.session.Vault, body)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := plan.SignAndRecord(); err == nil {
				t.Fatal("signed before approval")
			}
			if err := plan.Approve(plan.ID(), [32]byte{}); err == nil {
				t.Fatal("accepted a different review")
			}
			if rows, err := c.api.session.Vault.Page(0); err != nil || len(rows) != 0 {
				t.Fatal("history changed before approval")
			}
			review := desktopPayment(plan.First())
			if review.From != owner.Hex() || review.Amount == "" || review.Fee == "" || review.Total == "" || review.To == "" {
				t.Fatal("missing payment terms", review)
			}
			p := &pending{payment: plan, request: requestOf("payment", plan)}
			out, err := c.api.complete(p, Approve{ID: plan.ID()}, plan.Digest())
			if err != nil {
				t.Fatal(err)
			}
			var reply struct {
				Result struct {
					Transactions []json.RawMessage
				}
			}
			if err := json.Unmarshal([]byte(out.Response), &reply); err != nil {
				t.Fatal(err)
			}
			if len(reply.Result.Transactions) != len(sample.Params.Payment) {
				t.Fatal("incomplete result")
			}
			for i, raw := range reply.Result.Transactions {
				wrapped, _ := json.Marshal(map[string]any{"v": 1, "id": plan.ID(), "result": raw})
				response, err := envelope.ParseResponse(wrapped)
				if err != nil {
					t.Fatal(err)
				}
				result := response.Result
				var tx types.Transaction
				if err := tx.UnmarshalBinary(result.SignedTx); err != nil {
					t.Fatal(err)
				}
				signer := types.LatestSignerForChainID(tx.ChainId())
				from, err := types.Sender(signer, &tx)
				if err != nil || from != owner || tx.Hash().Hex() != result.Hash.String() {
					t.Fatal("wrong signature", i)
				}
				h := signer.Hash(&tx)
				// The unsigned EIP-1559 serialization is exactly its signing preimage.
				if crypto.Keccak256Hash(sample.Params.Payment[i]) != h {
					t.Fatal("substituted transaction", i)
				}
			}
			rows, err := c.api.session.Vault.Page(0)
			if err != nil || len(rows) != len(reply.Result.Transactions) {
				t.Fatal("missing durable history", err)
			}
			if _, _, err := plan.SignAndRecord(); err == nil {
				t.Fatal("reused the approval")
			}
			sample.Params.Tx = sample.Params.Payment[1]
			changed, _ := json.Marshal(sample)
			if _, err := core.PreparePayment(c.api.session.Vault, changed); err == nil {
				t.Fatal("accepted a partial plan")
			}
		})
	}
}
