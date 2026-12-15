package gui

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func paymentRequests(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile("../signer/testdata/walletchan_payments.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]json.RawMessage
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func paymentRequest(t *testing.T, raw json.RawMessage, from string) (*envelope.Request, []byte) {
	t.Helper()
	sample, err := envelope.ParseRequest(raw)
	if err != nil {
		t.Fatal(err)
	}
	sample.Method = envelope.MethodSignPayment
	sample.Params.From = from
	sample.Params.Tx = sample.Params.Payment[0]
	body, err := json.Marshal(sample)
	if err != nil {
		t.Fatal(err)
	}
	return sample, body
}

func TestPaymentLimitChangeCancelsReviewAndStopsSigning(t *testing.T) {
	for _, change := range []SetLimit{{Key: "maxGas", Value: 21000}, {Key: "maxFeePerGasGwei", Value: 1}} {
		t.Run(change.Key, func(t *testing.T) {
			c, owner := fixtureClient(t)
			_, body := paymentRequest(t, paymentRequests(t)["USDC"], owner.Hex())
			plan, err := core.PreparePayment(c.api.session.Vault, body)
			if err != nil {
				t.Fatal(err)
			}
			p := &pending{payment: plan, request: requestOf("payment", plan), ctx: t.Context(), reply: make(chan []byte, 1)}
			if err := c.api.enqueue(p); err != nil {
				t.Fatal(err)
			}
			var settings Settings
			c.call("GET", "/api/settings", nil, 200, &settings)
			c.call("POST", "/api/settings", SetLimit{Key: "maxGas", Value: settings.MaxGas}, 200, nil)
			if len(c.api.queue) != 1 || len(p.reply) != 0 {
				t.Fatal("saving unchanged limits interrupted the review")
			}
			c.call("POST", "/api/settings", change, 200, nil)
			if len(c.api.queue) != 0 || len(p.reply) != 1 || string(<-p.reply) != string(rejected(plan.ID())) {
				t.Fatal("changing limits did not remove the payment and notify the browser")
			}
			c.call("POST", "/api/approve", Approve{ID: plan.ID(), Digest: p.request.Digest, Ticket: p.request.Ticket}, 409, nil)

			// Even a retained plan with the original approval must fail in core.
			before := c.api.session.Vault.HistoryCount()
			if err := plan.Approve(plan.ID(), plan.Digest()); err != nil {
				t.Fatal(err)
			}
			results, last, err := plan.SignAndRecord()
			if !errors.Is(err, core.ErrRejected) || len(results) != 0 || last != 0 || c.api.session.Vault.HistoryCount() != before {
				t.Fatal("signed or recorded a payment under stale limits", err)
			}
		})
	}
}

func TestDesktopPaymentIncludesWarningsFromLaterSteps(t *testing.T) {
	c, owner := fixtureClient(t)
	_, body := paymentRequest(t, paymentRequests(t)["USDC"], owner.Hex())
	plan, err := core.PreparePayment(c.api.session.Vault, body)
	if err != nil {
		t.Fatal(err)
	}
	steps := plan.Reviews()
	// Exercise the summary independently of the current signer warning rules.
	for i := range steps {
		steps[i].OwnedDestination = true
	}
	steps[2].Warnings = []string{"announcement warning"}
	warnings := strings.Join(desktopPayment(steps).Warnings, "\n")
	if strings.Count(warnings, ownedDestinationWarning) != 1 || !strings.Contains(warnings, "Step 3 · announcement warning") {
		t.Fatal("missing or duplicated warning", warnings)
	}
}

func TestExactPaymentApprovesAllReviewedStepsOnce(t *testing.T) {
	for name, raw := range paymentRequests(t) {
		t.Run(name, func(t *testing.T) {
			c := newClient(t)
			owner := c.unlocked()
			sample, body := paymentRequest(t, raw, owner.Hex())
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
			review := desktopPayment(plan.Reviews())
			if len(review.Warnings) < 2 || !strings.Contains(review.Warnings[0], "Step 1 · gas limit") {
				t.Fatal("missing gas warning", review.Warnings)
			}
			for _, tx := range sample.Params.Payment {
				if !strings.Contains(plan.Review(), crypto.Keccak256Hash(tx).Hex()) {
					t.Fatal("missing step signing hash")
				}
			}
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
