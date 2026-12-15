// Package gui serves the desktop app's JSON API over internal/core. The
// handler is given only to the webview's in-process asset server; it is never
// bound to a socket (DESIGN §17.4).
package gui

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Donnywork/localvault/internal/chromereg"
	"github.com/Donnywork/localvault/internal/config"
	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/history"
	"github.com/Donnywork/localvault/internal/ipc"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/nmhost"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/vaultlock"
)

const (
	maxBody    = envelope.MaxSize + 1024
	maxPending = 32
)

var (
	errLocked    = errors.New("vault is locked")
	errBadInput  = errors.New("bad input")
	errNotQueued = errors.New("no pending request with this id")
	errNotFirst  = errors.New("approve the first pending request first")
	errQueueFull = errors.New("pending request queue is full")
)

// API is the JSON API. Requests are reviewed one at a time, in order.
type API struct {
	nextTicket uint64
	mu         sync.Mutex
	// HTTP operations are serialized separately so listener shutdown can join its
	// workers without holding the mutex they need for cancellation.
	httpMu     sync.Mutex
	server     *ipc.Server
	stopped    chan struct{}
	prefs      walletPreferences
	setupError string
	offMarker  *os.File
	listen     func(ipc.Handler) (*ipc.Server, error)
	balances   map[string]AccountBalance
	// Only accounts shared when the last Chrome account list arrived have an entry.
	enrollment         map[string]bool
	accountsReportedAt time.Time
	scan               func(*keystore.Vault, *envelope.ScanRequest) ([]envelope.Match, error)
	notify             func()
	registerChrome     func(string) (string, error)
	extensionID        string
	appearanceFile     string
	chooseBackupFolder func() (string, error)
	backup             backupPreferences
	backupDigest       vaultlock.SnapshotDigest
	backupError        string
	lastContact        time.Time
	nextArrival        time.Time
	burst              int
	session            *core.Session
	queue              []*pending
	mux                *http.ServeMux
}

type pending struct {
	request Request
	payment *core.Payment
	viewing *viewingRecipient
	tx      *core.Pending
	msg     *core.PendingMessage
	scan    *envelope.ScanRequest
	ctx     context.Context
	reply   chan []byte
}

func requestOf(kind string, a interface {
	ID() string
	Review() string
	Digest() [32]byte
}) Request {
	d := a.Digest()
	return Request{ID: a.ID(), Kind: kind, Review: a.Review(), Digest: hex.EncodeToString(d[:])}
}

// New returns the API for a session whose Store names the vault file.
func New(s *core.Session) *API {
	a := &API{session: s, mux: http.NewServeMux(), appearanceFile: computerAppearanceFile(), registerChrome: chromereg.Register, listen: ipc.Listen}
	routes := map[string]func(*http.Request) (any, error){
		"POST /api/backup/folder":    a.selectBackupFolder,
		"POST /api/backup/save":      a.saveBackup,
		"POST /api/backup/automatic": a.setAutomaticBackup,
		"POST /api/appearance":       a.setAppearance,
		"GET /api/status":            a.status,
		"POST /api/unlock":           a.unlock,
		"POST /api/lock":             a.lock,
		"GET /api/accounts":          a.accounts,
		"POST /api/accounts":         a.newAccount,
		"GET /api/requests":          a.requests,
		"POST /api/requests":         a.submit,
		"POST /api/approve":          a.approve,
		"POST /api/reject":           a.reject,
		"GET /api/history":           a.history,
		"GET /api/settings":          a.settings,
		"POST /api/settings":         a.setLimit,
		"POST /api/listening":        a.setListening,
		"POST /api/receive":          a.receive,
		"POST /api/sharing/reset":    a.resetSharing,
		"POST /api/sharing":          a.setAccountSharing,
		"GET /api/profiles":          a.profiles,
		"POST /api/profiles":         a.newProfile,
	}
	for pattern, h := range routes {
		a.mux.HandleFunc(pattern, a.wrap(h))
	}
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.mux.ServeHTTP(w, r) }

// wrap serialises calls, enforces JSON bodies and maps errors to statuses.
func (a *API) wrap(h func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
				writeJSON(w, http.StatusUnsupportedMediaType, Error{Error: "POST requires application/json"})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		a.httpMu.Lock()
		defer a.httpMu.Unlock()
		a.mu.Lock()
		defer a.finishOperation()
		v := a.session.Vault
		var before string
		if v != nil && r.Method == http.MethodPost {
			before = v.SnapshotID()
		}
		out, err := h(r)
		if v != nil && v == a.session.Vault && before != "" && v.SnapshotID() != before && a.backup.Folder != "" {
			a.afterVaultChange()
		}
		if err != nil {
			if core.ForcesLock(err) {
				a.lockSession()
			}
			writeJSON(w, statusOf(err), Error{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func statusOf(err error) int {
	switch {
	case errors.Is(err, errLocked), errors.Is(err, errNotQueued), errors.Is(err, errNotFirst):
		return http.StatusConflict
	case errors.Is(err, errBadInput), errors.Is(err, chromereg.ErrExtensionID), errors.Is(err, keystore.ErrWrongPassword), errors.Is(err, signer.ErrInvalid):
		return http.StatusBadRequest
	case errors.Is(err, core.ErrRejected), errors.Is(err, core.ErrNotApproved), errors.Is(err, core.ErrQuoteExpired), errors.Is(err, signer.ErrUnsupported):
		return http.StatusUnprocessableEntity
	case errors.Is(err, errQueueFull):
		return http.StatusTooManyRequests
	}
	return http.StatusInternalServerError
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("%w: %v", errBadInput, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%w: trailing data", errBadInput)
	}
	return nil
}

func (a *API) vault() (*keystore.Vault, error) {
	if a.session.Vault == nil {
		return nil, errLocked
	}
	return a.session.Vault, nil
}

func (a *API) lockSession() {
	a.stopListening()
	a.prefs = walletPreferences{}
	a.setupError = ""
	a.lastContact = time.Time{}
	a.queue = nil
	a.backup = backupPreferences{}
	a.backupDigest = vaultlock.SnapshotDigest{}
	a.backupError = ""
	a.session.Lock()
}

func (a *API) status(*http.Request) (any, error) {
	s := Status{
		MinPasswordLength: keystore.MinPasswordLength,
		Vault:             a.session.Store.File,
		Unlocked:          a.session.Vault != nil,
		Pending:           len(a.queue),
		Listening:         a.server != nil,
		ExtensionID:       a.extensionID,
	}
	if s.Unlocked {
		s.Backup = a.backupStatus()
		s.Accounts = len(a.session.Vault.Accounts())
		s.BrowserOff = a.prefs.Off
		s.SetupError = a.setupError
		s.Balances = a.balances
		s.SharedAccounts = a.sharedAccounts()
		// A recent ping or payment alone says nothing about which accounts Chrome saved.
		if time.Since(a.accountsReportedAt) < time.Minute {
			for _, addr := range s.SharedAccounts {
				added, known := a.enrollment[addr]
				if !known {
					continue
				}
				if added {
					s.ConfirmedAccounts = append(s.ConfirmedAccounts, addr)
				} else {
					s.AccountsToAdd = append(s.AccountsToAdd, addr)
				}
			}
		}
		s.Sharing = len(s.SharedAccounts) > 0
		if !a.lastContact.IsZero() {
			s.LastContact = a.lastContact.UTC().Format(time.RFC3339)
		}
	} else {
		_, err := os.Lstat(a.session.Store.File)
		s.Missing = errors.Is(err, os.ErrNotExist)
	}
	return s, nil
}

func (a *API) unlock(r *http.Request) (any, error) {
	var in Unlock
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	wasLocked := a.session.Vault == nil
	err := a.session.Unlock(func(l *keystore.Locked) (*keystore.Vault, error) {
		if !l.Exists() {
			if !keystore.ValidPasswordLength(in.Password) {
				return nil, fmt.Errorf("%w: password must be at least %d characters", errBadInput, keystore.MinPasswordLength)
			}
			if in.Confirm != in.Password {
				return nil, fmt.Errorf("%w: passwords do not match", errBadInput)
			}
		}
		createFirst := !l.Exists() && in.FirstAccount
		v, err := l.Unlock(in.Password)
		if err == nil && createFirst {
			if _, err = v.NewKey(); err != nil {
				v.Close()
				return nil, err
			}
		}
		return v, err
	})
	if err != nil {
		return nil, err
	}
	if wasLocked {
		a.loadWallet()
		a.loadBackup()
	}
	return a.status(r)
}

func (a *API) lock(r *http.Request) (any, error) {
	a.lockSession()
	return a.status(r)
}

func (a *API) accounts(*http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	out := Accounts{Accounts: []string{}}
	for _, addr := range v.Accounts() {
		out.Accounts = append(out.Accounts, addr.Hex())
	}
	return out, nil
}

func (a *API) newAccount(*http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	addr, err := v.NewKey()
	if err != nil {
		return nil, err
	}
	return NewAccount{Address: addr.Hex()}, nil
}

func (a *API) requests(*http.Request) (any, error) {
	if _, err := a.vault(); err != nil {
		return nil, err
	}
	out := Requests{Requests: []Request{}}
	for _, p := range a.queue {
		out.Requests = append(out.Requests, p.request)
	}
	return out, nil
}

// submit queues a pasted signing or scan envelope. A request
// the vault refuses is answered with its review and the reason, and not queued.
func (a *API) submit(r *http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	if len(a.queue) >= maxPending {
		return nil, errQueueFull
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errBadInput, err)
	}
	var header struct {
		Method string `json:"method"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, fmt.Errorf("%w: %v", errBadInput, err)
	}
	p, refused, err := a.prepare(v, data, header.Method)
	if err != nil {
		return nil, err
	}
	if refused == "" {
		if err := a.enqueue(p); err != nil {
			return nil, err
		}
	}
	return Submitted{Request: p.request, Refused: refused}, nil
}

func (a *API) enqueue(p *pending) error {
	if _, err := a.find(p.request.ID); err == nil {
		return fmt.Errorf("%w: request %s is already pending", errBadInput, p.request.ID)
	}
	a.nextTicket++
	p.request.Ticket = a.nextTicket
	p.request.Browser = p.reply != nil
	a.queue = append(a.queue, p)
	return nil
}

func (a *API) prepare(v *keystore.Vault, data []byte, method string) (*pending, string, error) {
	if method == envelope.MethodStealthScan {
		p, err := a.prepareScan(data)
		return p, "", err
	}
	req, msg, err := envelope.ParseSigningInput(data)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", signer.ErrInvalid, err)
	}
	p := &pending{}
	if msg != nil {
		if p.msg, err = core.PrepareMessage(v, msg); err != nil {
			return nil, "", fmt.Errorf("%w: %w", core.ErrRejected, err)
		}
		p.request = requestOf("message", p.msg)
	} else {
		if p.tx, err = core.Prepare(v, req); err != nil {
			return nil, "", err
		}
		p.request = requestOf("transaction", p.tx)
		rv := p.tx.Prepared.Review

		if err := p.tx.Ready(); err != nil {
			if core.ForcesLock(err) {
				return nil, "", err
			}
			reason := err.Error()
			if len(rv.Refusals) == 1 && rv.GasLimit > rv.Limits.MaxGas {
				reason = fmt.Sprintf("This request needs a limit of %s gas. Your vault allows %s. Nothing was signed. Check the expected fee in your wallet. Your saved limit is in StealthVault’s Settings → Fee safety limits.", groupNumber(fmt.Sprint(rv.GasLimit)), groupNumber(fmt.Sprint(rv.Limits.MaxGas)))
			}
			return p, reason, nil
		}
		p.request.Transfer = desktopTransfer(rv)
	}
	return p, "", nil
}

func (a *API) find(id string) (int, error) {
	for i, p := range a.queue {
		if p.request.ID == id {
			return i, nil
		}
	}
	return 0, errNotQueued
}

// approve signs the first pending request if the digest matches its review.
// A transaction is recorded in history before its response is returned.
func (a *API) approve(r *http.Request) (any, error) {
	if _, err := a.vault(); err != nil {
		return nil, err
	}
	var in Approve
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	i, err := a.find(in.ID)
	if err != nil {
		return nil, err
	}
	if i != 0 {
		return nil, errNotFirst
	}
	b, err := hex.DecodeString(in.Digest)
	if err != nil || len(b) != 32 {
		return nil, fmt.Errorf("%w: digest must be 32 bytes of hex", errBadInput)
	}
	digest := [32]byte(b)
	p := a.queue[0]
	if in.Ticket != 0 && p.request.Ticket != in.Ticket {
		return nil, errNotQueued
	}
	if p.request.Digest != hex.EncodeToString(digest[:]) {
		return nil, core.ErrNotApproved
	}
	a.queue = slices.Delete(a.queue, 0, 1)
	if p.ctx != nil && p.ctx.Err() != nil {
		return nil, errNotQueued
	}
	out, err := a.complete(p, in, digest)
	if p.reply != nil {
		if err != nil {
			p.reply <- browserError(p.request.ID, err)
		} else {
			p.reply <- []byte(out.Response)
		}
	}
	return out, err
}

func (a *API) complete(p *pending, in Approve, digest [32]byte) (Signed, error) {
	if p.payment != nil {
		if err := p.payment.Approve(in.ID, digest); err != nil {
			return Signed{}, err
		}
		results, last, err := p.payment.SignAndRecord()
		if err != nil {
			return Signed{}, err
		}
		return Signed{Response: string(nmhost.Result(in.ID, map[string]any{"transactions": results})), HistoryID: last}, nil
	}
	if p.viewing != nil {
		return a.releaseViewing(p)
	}
	if p.request.Kind == "accounts" {
		if in.Accounts == nil {
			return Signed{}, fmt.Errorf("%w: choose the accounts to share", errBadInput)
		}
		if err := a.shareSelection(*in.Accounts, p.request.Accounts); err != nil {
			return Signed{}, err
		}
		a.resolveAccountRequests(true)
		return Signed{Response: string(a.accountsResult(in.ID))}, nil
	}
	if p.scan != nil {
		if p.request.Browser && p.scan.Account != "" && !slices.Contains(a.sharedAccounts(), p.scan.Account) {
			return Signed{}, fmt.Errorf("%w: turn on Browser sharing for the selected receiving account", core.ErrRejected)
		}
		matches, err := a.scan(a.session.Vault, p.scan)
		if err != nil {
			return Signed{}, fmt.Errorf("%w: %w", core.ErrRejected, err)
		}
		if p.request.Browser && p.scan.Account == "" {
			shared := a.sharedAccounts()
			matches = slices.DeleteFunc(matches, func(m envelope.Match) bool {
				return !slices.Contains(shared, m.Account)
			})
		}
		out, err := envelope.EncodeScanResult(in.ID, matches)
		return Signed{Response: string(out)}, err
	}
	if p.msg != nil {
		if err := p.msg.Approve(in.ID, digest); err != nil {
			return Signed{}, err
		}
		out, err := p.msg.Sign()
		if err != nil {
			return Signed{}, err
		}
		return Signed{Response: string(out)}, nil
	}
	if err := p.tx.Approve(in.ID, digest); err != nil {
		return Signed{}, err
	}
	if err := p.tx.Ready(); err != nil {
		return Signed{}, err
	}
	resp, err := p.tx.Sign()
	if err != nil {
		return Signed{}, err
	}
	out, id, err := p.tx.Record(resp)
	if err != nil {
		return Signed{}, err
	}
	return Signed{Response: string(out), HistoryID: id}, nil
}

func (a *API) reject(r *http.Request) (any, error) {
	var in Reject
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	i, err := a.find(in.ID)
	if err != nil {
		return nil, err
	}
	p := a.queue[i]
	if in.Ticket != 0 && p.request.Ticket != in.Ticket {
		return nil, errNotQueued
	}
	a.queue = slices.Delete(a.queue, i, i+1)
	if p.reply != nil {
		p.reply <- rejected(p.request.ID)
		if p.request.Kind == "accounts" && p.ctx.Err() == nil {
			a.resolveAccountRequests(false)
		}
	}
	return a.requests(r)
}

func (a *API) history(r *http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	var before int64
	if s := r.URL.Query().Get("before"); s != "" {
		if before, err = strconv.ParseInt(s, 10, 64); err != nil || before < 1 {
			return nil, fmt.Errorf("%w: before must be a positive entry id", errBadInput)
		}
	}
	entries, err := v.Page(before)
	if err != nil {
		return nil, err
	}
	out := History{Entries: []HistoryEntry{}}
	for i, e := range entries {
		if i == history.PageSize {
			out.More = true
			break
		}
		rv := e.Review
		out.Entries = append(out.Entries, HistoryEntry{
			ID: e.ID, SignedAt: e.SignedAt.UTC().Format(time.RFC3339), Summary: rv.Summary(), Nonce: rv.Nonce,
			From: rv.From.Hex(), To: rv.Recipient().Hex(), Hash: e.Hash, RequestID: e.RequestID,
			Review: rv.Format(), Response: string(e.Response),
		})
	}
	return out, nil
}

func (a *API) settings(*http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	return settingsOf(v.Limits()), nil
}

func settingsOf(lim signer.Limits) Settings {
	rec := signer.DefaultLimits()
	return Settings{
		MaxGasText: strconv.FormatUint(lim.MaxGas, 10), MaxGas: lim.MaxGas, MaxFeePerGasGwei: signer.FormatUnits(lim.MaxFeePerGas, 9),
		RecommendedMaxGas: rec.MaxGas, RecommendedMaxFeePerGasGwei: signer.FormatUnits(rec.MaxFeePerGas, 9),
	}
}

// setLimit changes one limit. The click in the app is the approval.
func (a *API) setLimit(r *http.Request) (any, error) {
	v, err := a.vault()
	if err != nil {
		return nil, err
	}
	var in SetLimit
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	current := v.Limits()
	next, err := config.Apply(current, in.Key, in.Value)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errBadInput, err)
	}
	if err := v.SetLimit(in.Key, in.Value); err != nil {
		return nil, err
	}
	if next.MaxGas != current.MaxGas || next.MaxFeePerGas.Cmp(current.MaxFeePerGas) != 0 {
		a.queue = slices.DeleteFunc(a.queue, func(p *pending) bool {
			if p.tx != nil && p.reply != nil {
				p.reply <- rejected(p.request.ID)
			}
			return p.tx != nil
		})
	}
	return settingsOf(next), nil
}
