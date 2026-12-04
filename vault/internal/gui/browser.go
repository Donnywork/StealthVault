package gui

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/ipc"
	"github.com/Donnywork/localvault/internal/nmhost"
	"github.com/Donnywork/localvault/internal/signer"
)

// Release the session mutex before joining socket workers. An HTTP caller
// still owns httpMu, so listen-on cannot overtake a previous listen-off.
func (a *API) finishOperation() {
	done := a.stopped
	a.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (a *API) Close() {
	a.httpMu.Lock()
	defer a.httpMu.Unlock()
	a.mu.Lock()
	a.lockSession()
	a.finishOperation()
}

func (a *API) stopListening() {
	server := a.server
	if server == nil {
		return
	}
	a.server = nil
	a.extensionID = ""
	a.accountsAllowed = nil
	a.lastContact = time.Time{}
	a.queue = slices.DeleteFunc(a.queue, func(p *pending) bool { return p.ctx != nil })
	done := make(chan struct{})
	a.stopped = done
	go func() { server.Close(); close(done) }()
}

func (a *API) setListening(r *http.Request) (any, error) {
	if _, err := a.vault(); err != nil {
		return nil, err
	}
	var in struct {
		Enabled     *bool  `json:"enabled"`
		ExtensionID string `json:"extensionId,omitempty"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Enabled == nil {
		return nil, fmt.Errorf("%w: enabled is required", errBadInput)
	}
	if !*in.Enabled {
		a.stopListening()
		return a.status(r)
	}
	if a.server == nil {
		if done := a.stopped; done != nil {
			a.mu.Unlock()
			<-done
			a.mu.Lock()
		}
		server, err := ipc.Listen(a.browserRequest)
		if err != nil {
			return nil, err
		}
		a.server = server
		id, err := a.registerChrome(in.ExtensionID)
		if err != nil {
			a.stopListening()
			return nil, fmt.Errorf("Chrome registration failed: %w", err)
		}
		a.extensionID = id
		a.burst = 0
	}
	return a.status(r)
}

func rejected(id string) []byte { return nmhost.Error(id, "rejected", "Declined in StealthVault") }

func browserError(id string, err error) []byte {
	switch {
	case errors.Is(err, errQueueFull):
		return nmhost.Error(id, "busy", err.Error())
	case errors.Is(err, errBadInput), errors.Is(err, signer.ErrInvalid):
		return nmhost.Error(id, "invalid", err.Error())
	case errors.Is(err, core.ErrRejected), errors.Is(err, signer.ErrUnsupported), errors.Is(err, core.ErrQuoteExpired):
		return nmhost.Error(id, "refused", err.Error())
	default:
		return nmhost.Error(id, "internal", "The vault could not complete the request. Check Transaction history")
	}
}

func (a *API) accountsResult(id string) []byte {
	if !*a.accountsAllowed {
		return rejected(id)
	}
	accounts, _ := a.accounts(nil)
	return nmhost.Result(id, accounts)
}

func (a *API) resetSharing(r *http.Request) (any, error) {
	if _, err := a.vault(); err != nil {
		return nil, err
	}
	a.accountsAllowed = nil
	return a.status(r)
}

func (a *API) rememberAccounts(allow bool) {
	a.accountsAllowed = &allow
	a.queue = slices.DeleteFunc(a.queue, func(p *pending) bool {
		if p.request.Kind != "accounts" {
			return false
		}
		p.reply <- a.accountsResult(p.request.ID)
		return true
	})
}

func consentRequest(id, kind, review string) *pending {
	digest := core.Digest(review)
	return &pending{request: Request{ID: id, Kind: kind, Review: review, Digest: hex.EncodeToString(digest[:])}}
}

func (a *API) browserRequest(ctx context.Context, body []byte) []byte {
	h, err := nmhost.Inspect(body)
	if h.ID == "" {
		return nil
	}
	if err != nil {
		return nmhost.Error(h.ID, "invalid", err.Error())
	}
	a.mu.Lock()
	p, out := a.queueBrowser(ctx, h, body)
	a.mu.Unlock()
	if p == nil {
		return out
	}
	select {
	case out := <-p.reply:
		return out
	case <-ctx.Done():
		a.mu.Lock()
		if i := slices.Index(a.queue, p); i >= 0 {
			a.queue = slices.Delete(a.queue, i, i+1)
		}
		a.mu.Unlock()
		return nil
	}
}

func (a *API) queueBrowser(ctx context.Context, h nmhost.Header, body []byte) (*pending, []byte) {
	if a.server == nil || a.session.Vault == nil || ctx.Err() != nil {
		return nil, nmhost.Error(h.ID, "unavailable", ipc.ErrUnavailable.Error())
	}
	a.lastContact = time.Now()
	if h.Method == "ping" {
		return nil, nmhost.Result(h.ID, map[string]bool{"ready": true})
	}
	if h.Method == "getAccounts" && a.accountsAllowed != nil {
		return nil, a.accountsResult(h.ID)
	}
	now := time.Now()
	if !now.Before(a.nextArrival) {
		a.nextArrival = now.Add(time.Second)
		a.burst = 0
	}
	if len(a.queue) >= maxPending || a.burst >= maxPending {
		return nil, browserError(h.ID, errQueueFull)
	}
	a.burst++
	var p *pending
	switch h.Method {
	case "getAccounts":
		p = consentRequest(h.ID, "accounts", "Share ordinary account addresses with WalletChan for this unlocked session?\nRequest id: "+h.ID)
	default:
		var reason string
		var err error
		p, reason, err = a.prepare(a.session.Vault, body, h.Method)
		if err != nil {
			if core.ForcesLock(err) {
				a.lockSession()
			}
			return nil, browserError(h.ID, err)
		}
		if reason != "" {
			return nil, nmhost.Error(h.ID, "refused", reason)
		}
	}
	p.ctx = ctx
	p.reply = make(chan []byte, 1)
	if err := a.enqueue(p); err != nil {
		return nil, browserError(h.ID, err)
	}
	if len(a.queue) == 1 && a.notify != nil {
		a.notify()
	}
	return p, nil
}

func (a *API) prepareScan(body []byte) (*pending, error) {
	scan, err := envelope.ParseScanRequest(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errBadInput, err)
	}
	if a.scan == nil {
		return nil, errors.New("stealth scanning is unavailable")
	}
	var review strings.Builder
	fmt.Fprintf(&review, "Scan %d announcements and share matching public addresses with WalletChan?\nRequest id: %s", len(scan.Announcements), scan.ID)
	for _, ann := range scan.Announcements {
		fmt.Fprintf(&review, "\n%s  %x  tag %02x", ann.StealthAddress, []byte(ann.EphemeralPubKey), ann.ViewTag)
	}
	p := consentRequest(scan.ID, "scan", review.String())
	p.scan = scan

	return p, nil
}
