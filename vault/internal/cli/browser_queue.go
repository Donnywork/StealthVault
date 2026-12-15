package cli

import (
	"context"
	"slices"
	"sync"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/nmhost"
)

// Socket handlers own public bytes only. The terminal goroutine owns the
// unlocked vault and removes one request at a time for local review.
type browserRequest struct {
	nmhost.Header
	tx      *envelope.Request
	message *envelope.PersonalMessage
	scan    *envelope.ScanRequest
	ctx     context.Context
	done    chan []byte
}

// Parse public data before it consumes a place in the review queue. Ownership
// and policy checks still run under the active vault's limits at review time.
func parseBrowserRequest(ctx context.Context, h nmhost.Header, body []byte) (*browserRequest, error) {
	r := &browserRequest{Header: h, ctx: ctx, done: make(chan []byte, 1)}
	var err error
	switch h.Method {
	case envelope.MethodSignTransaction:
		r.tx, err = envelope.ParseRequest(body)
	case envelope.MethodPersonalSign:
		r.message, err = envelope.ParsePersonalMessage(body)
	case envelope.MethodStealthScan:
		r.scan, err = envelope.ParseScanRequest(body)
	}
	return r, err
}

type browserQueue struct {
	mu      sync.Mutex
	pending []*browserRequest
	notify  func()
	// While the user is at the main menu we can print a fixed notification
	// without interleaving browser input with a password or signing prompt.
	atMenu          bool
	accountsAllowed *bool
	addresses       []string
}

func (q *browserQueue) handle(ctx context.Context, body []byte) []byte {
	h, err := nmhost.Inspect(body)
	if h.ID == "" {
		return nil
	}
	if err != nil {
		return nmhost.Error(h.ID, "invalid", err.Error())
	}
	if h.Method == envelope.MethodSignPayment {
		// The wallet recognizes this response and offers individual approvals.
		return nmhost.Error(h.ID, "invalid", "unsupported native request method")
	}
	if h.Method == "pairViewingKey" {
		return nmhost.Error(h.ID, "refused", "Set up browser scanning in the StealthVault desktop window")
	}
	if h.Method == "walletAccounts" || h.Method == "walletBalances" {
		return nmhost.Error(h.ID, "invalid", "Wallet account status is available in the desktop window")
	}
	if h.Method == "ping" {
		return nmhost.Result(h.ID, map[string]bool{"ready": true})
	}
	r, err := parseBrowserRequest(ctx, h, body)
	if err != nil {
		return nmhost.Error(h.ID, "invalid", err.Error())
	}
	q.mu.Lock()
	if h.Method == "getAccounts" && q.accountsAllowed != nil {
		out := q.accountsResult(h.ID)
		q.mu.Unlock()
		return out
	}
	if len(q.pending) >= 32 {
		q.mu.Unlock()
		return nmhost.Error(h.ID, "busy", "Too many pending requests")
	}
	q.pending = append(q.pending, r)
	if q.atMenu && len(q.pending) == 1 && q.notify != nil {
		q.notify()
	}
	q.mu.Unlock()
	select {
	case out := <-r.done:
		return out
	case <-ctx.Done():
		q.mu.Lock()
		if i := slices.Index(q.pending, r); i >= 0 {
			q.pending = slices.Delete(q.pending, i, i+1)
		}
		q.mu.Unlock()
		return nmhost.Error(h.ID, "unavailable", "StealthVault is not accepting requests")
	}
}

func (q *browserQueue) next() *browserRequest {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.pending) != 0 {
		r := q.pending[0]
		q.pending = slices.Delete(q.pending, 0, 1)
		if r.ctx.Err() == nil {
			return r
		}
	}
	return nil
}

// Caller holds mu.
func (q *browserQueue) accountsResult(id string) []byte {
	if !*q.accountsAllowed {
		return nmhost.Error(id, "rejected", "Account sharing was declined for this session")
	}
	return nmhost.Result(id, map[string][]string{"accounts": q.addresses})
}
