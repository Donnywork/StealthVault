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

	"github.com/Donnywork/localvault/internal/chromereg"
	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/ipc"
	"github.com/Donnywork/localvault/internal/nmhost"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/common"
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
	a.clearOffMarker()
	a.finishOperation()
}

func (a *API) stopListening() {
	server := a.server
	if server == nil {
		return
	}
	a.server = nil
	a.extensionID = ""
	a.balances = nil
	a.enrollment = nil
	a.accountsReportedAt = time.Time{}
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
		ReleaseWallet bool   `json:"releaseWallet,omitempty"`
		Repair        bool   `json:"repair,omitempty"`
		Enabled       *bool  `json:"enabled"`
		ExtensionID   string `json:"extensionId,omitempty"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Enabled == nil {
		return nil, fmt.Errorf("%w: enabled is required", errBadInput)
	}
	if !*in.Enabled {
		p := a.prefs
		p.Off = true
		if err := a.saveWallet(p); err != nil {
			return nil, err
		}
		a.stopListening()
		if err := a.markOff(); err != nil {
			return nil, err
		}
		a.setupError = ""
		return a.status(r)
	}
	if in.ReleaseWallet {
		if in.ExtensionID != "" {
			return nil, fmt.Errorf("%w: choose one wallet", errBadInput)
		}
		in.ExtensionID = chromereg.ReleaseID()
	}
	if in.Repair || (in.ExtensionID != "" && in.ExtensionID != a.extensionID) {
		a.stopListening()
	}
	if err := a.startBrowser(in.ExtensionID); err != nil {
		a.setupError = err.Error()
		return nil, err
	}
	return a.status(r)
}

func (a *API) clearOffMarker() {
	if a.offMarker != nil {
		a.offMarker.Close()
		a.offMarker = nil
	}
}
func (a *API) markOff() error {
	if a.offMarker != nil {
		return nil
	}
	marker, err := ipc.MarkBrowserOff()
	a.offMarker = marker
	return err
}

func (a *API) startBrowser(selectedID string) error {
	if a.server == nil {
		if done := a.stopped; done != nil {
			a.mu.Unlock()
			<-done
			a.mu.Lock()
		}
		server, err := a.listen(a.browserRequest)
		if err != nil {
			return err
		}
		a.server = server
		id, err := a.registerChrome(selectedID)
		if err != nil {
			a.stopListening()
			return fmt.Errorf("Chrome registration failed: %w", err)
		}
		p := a.prefs
		if p.Wallet != id {
			p = walletPreferences{Wallet: id}
			a.lastContact = time.Time{}
		}
		if p.Off || a.prefs.Wallet != id {
			p.Off = false
			if err := a.saveWallet(p); err != nil {
				a.stopListening()
				return err
			}
		}
		a.clearOffMarker()
		a.setupError = ""
		a.extensionID = id
		a.burst = 0
	}
	return nil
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
	return nmhost.Result(id, Accounts{Accounts: a.sharedAccounts()})
}

func (a *API) resetSharing(r *http.Request) (any, error) {
	if _, err := a.vault(); err != nil {
		return nil, err
	}
	p := a.prefs
	p.Decided = false
	p.Grants = nil
	if err := a.saveWallet(p); err != nil {
		return nil, err
	}
	return a.status(r)
}

func (a *API) resolveAccountRequests(allow bool) {
	a.queue = slices.DeleteFunc(a.queue, func(p *pending) bool {
		if p.request.Kind != "accounts" {
			return false
		}
		if allow {
			p.reply <- a.accountsResult(p.request.ID)
		} else {
			p.reply <- rejected(p.request.ID)
		}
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
	if h.Method == "walletBalances" {
		address := common.HexToAddress(h.Balance.Account).Hex()
		if !a.enrollment[address] {
			return nil, nmhost.Error(h.ID, "refused", "Account is not shared with this wallet")
		}
		if rows := h.Balance.Holdings; rows != nil && (rows.PrivateAddresses != nil || rows.ScanBlock != nil) {
			if _, err := a.session.Vault.StealthMetaAddress(common.HexToAddress(address)); err != nil {
				rows.PrivateAddresses, rows.ScanBlock = nil, nil
			}
		}
		if a.balances == nil {
			a.balances = make(map[string]AccountBalance)
		}
		a.balances[address] = AccountBalance{ETH: h.Balance.ETH, USDC: h.Balance.USDC, Holdings: h.Balance.Holdings, Seen: time.Now().UTC().Format(time.RFC3339)}
		return nil, nmhost.Result(h.ID, struct{}{})
	}
	if h.Method == "walletAccounts" {
		reported := make(map[string]bool, len(h.Accounts))
		for _, addr := range h.Accounts {
			reported[strings.ToLower(addr)] = true
		}
		a.accountsReportedAt = a.lastContact
		a.enrollment = make(map[string]bool)
		var confirmed []string
		for _, addr := range a.sharedAccounts() {
			added := reported[strings.ToLower(addr)]
			a.enrollment[addr] = added
			if added {
				confirmed = append(confirmed, addr)
			}
		}
		for addr := range a.balances {
			if !a.enrollment[addr] {
				delete(a.balances, addr)
			}
		}
		profiles := make(map[string]string)
		for _, addr := range a.session.Vault.StealthAccounts() {
			if a.enrollment[addr.Hex()] {
				meta, err := a.session.Vault.StealthMetaAddress(addr)
				if err != nil {
					return nil, browserError(h.ID, err)
				}
				profiles[addr.Hex()] = fmt.Sprintf("st:eth:0x%x", meta)
			}
		}
		return nil, nmhost.Result(h.ID, struct {
			Holdings     bool              `json:"holdings,omitempty"`
			BalanceTimes bool              `json:"balanceTimes,omitempty"`
			Shared       []string          `json:"shared,omitempty"`
			Profiles     map[string]string `json:"profiles,omitempty"`
		}{len(confirmed) > 0, len(confirmed) > 0, confirmed, profiles})
	}
	if h.Method == "getAccounts" && a.prefs.Decided {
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
	case envelope.MethodSignPayment:
		group, err := core.PreparePayment(a.session.Vault, body)
		if err != nil {
			if core.ForcesLock(err) {
				a.lockSession()
			}
			return nil, browserError(h.ID, err)
		}
		p = &pending{payment: group, request: requestOf("payment", group)}
		p.request.Transfer = desktopPayment(group.Reviews())
	case "pairViewingKey":
		var err error
		p, err = a.viewingRequest(h)
		if err != nil {
			return nil, browserError(h.ID, err)
		}
	case "getAccounts":
		addresses := a.ordinaryAccounts()
		p = consentRequest(h.ID, "accounts", "Share selected account addresses with the browser wallet\nRequest "+h.ID+"\n"+strings.Join(addresses, "\n"))
		p.request.Accounts = addresses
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
	noun := "announcements"
	if len(scan.Announcements) == 1 {
		noun = "announcement"
	}
	fmt.Fprintf(&review, "Check %d %s and share matching public addresses with StealthVault Wallet?\nRequest id: %s", len(scan.Announcements), noun, scan.ID)
	if scan.Account != "" {
		fmt.Fprintf(&review, "\nReceiving account: %s", scan.Account)
	}
	for _, ann := range scan.Announcements {
		fmt.Fprintf(&review, "\n%s  %x  tag %02x", ann.StealthAddress, []byte(ann.EphemeralPubKey), ann.ViewTag)
	}
	p := consentRequest(scan.ID, "scan", review.String())
	p.scan = scan

	return p, nil
}
