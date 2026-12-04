package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/ipc"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/nmhost"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/tty"
)

// Chrome launches the manifest executable with the calling origin as argv[1].
// The manifest pins allowed_origins. An origin argument never grants approval.
var chromeOrigin = regexp.MustCompile(`^chrome-extension://[a-p]{32}/?$`)
var chromeParent = regexp.MustCompile(`^--parent-window=[0-9]+$`)

func cmdNativeHost(args []string) error {
	fs := commandFlags("native-host")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return usageErr("native-host takes no positional arguments")
	}
	return nmhost.Run(os.Stdin, os.Stdout)
}

func (s *vaultSession) listening() bool {
	s.serverMu.Lock()
	defer s.serverMu.Unlock()
	return s.server != nil
}

func (s *vaultSession) startBrowser() error {
	s.serverMu.Lock()
	defer s.serverMu.Unlock()
	if s.interrupted {
		return tty.ErrInterrupted
	}
	if s.server != nil {
		return nil
	}
	if s.browser.accountsAllowed != nil && *s.browser.accountsAllowed {
		s.browser.addresses = s.publicAddresses()
	}
	s.browser.notify = func() { s.t.Printf("\nBrowser request waiting. Type requests to review it.\n> ") }
	server, err := ipc.Listen(s.browser.handle)
	if err == nil {
		s.server = server
	}
	return err
}

func (s *vaultSession) stopBrowser() {
	s.serverMu.Lock()
	defer s.serverMu.Unlock()
	s.closeListener()
}

// The signal handler exits the process directly after restoring the terminal.
func (s *vaultSession) interruptBrowser() bool {
	s.serverMu.Lock()
	defer s.serverMu.Unlock()
	s.interrupted = true
	s.closeListener()
	return true
}

func (s *vaultSession) closeListener() {
	if s.server != nil {
		s.server.Close()
		s.server = nil
	}
}

func (s *vaultSession) browserMenu() string {
	if !s.listening() {
		return "\nBrowser listening is off. Use listen on to accept requests."
	}
	s.browser.mu.Lock()
	defer s.browser.mu.Unlock()
	return fmt.Sprintf("\nBrowser listening is on. requests (%d waiting) | listen off", len(s.browser.pending))
}

func (s *vaultSession) browserPrompt(visible bool) {
	if !s.listening() {
		return
	}
	q := &s.browser
	q.mu.Lock()
	defer q.mu.Unlock()
	q.atMenu = visible
	if visible && q.accountsAllowed != nil && *q.accountsAllowed {
		q.addresses = s.publicAddresses()
	}
}

func (s *vaultSession) publicAddresses() []string {
	addrs := s.Vault.Accounts()
	out := make([]string, len(addrs))
	for i, a := range addrs {
		out[i] = a.Hex()
	}
	return out
}

type browserTerminal struct {
	approvalTerminal
	ctx context.Context
}

func (t browserTerminal) ConfirmCode(action string) (bool, error) {
	if err := t.ctx.Err(); err != nil {
		return false, err
	}
	ok, err := t.approvalTerminal.ConfirmCode(action)
	if err == nil {
		err = t.ctx.Err()
	}
	return ok, err
}

func (s *vaultSession) reviewBrowser() error {
	r := s.browser.next()
	if r == nil {
		return s.t.Printf("No browser requests are waiting.\n")
	}
	if err := s.t.Printf("Browser request %s (%s)\n", r.ID, r.Method); err != nil {
		r.done <- nmhost.Error(r.ID, "internal", "Could not display the request")
		return err
	}
	t := browserTerminal{s.t, r.ctx}
	out, code, err := s.browserResponse(t, r)
	if err != nil {
		if code == "" {
			switch {
			case errors.Is(err, errUserRejected), errors.Is(err, tty.ErrInterrupted):
				code = "rejected"
			case errors.Is(err, core.ErrRejected), errors.Is(err, core.ErrQuoteExpired), errors.Is(err, signer.ErrUnsupported), errors.Is(err, keystore.ErrNotFound):
				code = "refused"
			case errors.Is(err, signer.ErrInvalid):
				code = "invalid"
			default:
				code = "internal"
			}
		}
		message := err.Error()
		if code == "internal" {
			message = "The vault could not complete the request. Check the terminal and Transaction history"
		}
		out = nmhost.Error(r.ID, code, message)
	}
	r.done <- out
	if err != nil {
		return err
	}
	return s.t.Printf("Completed browser request %s.\n", r.ID)
}

func (s *vaultSession) browserResponse(t browserTerminal, r *browserRequest) ([]byte, string, error) {
	switch r.Method {
	case "getAccounts":
		q := &s.browser
		ok, err := t.ConfirmCode("share this vault's ordinary account addresses for this unlocked session")
		if err != nil {
			return nil, "", err
		}
		q.mu.Lock()
		defer q.mu.Unlock()
		q.accountsAllowed = &ok
		if ok {
			q.addresses = s.publicAddresses()
		}
		// Resolve any account requests that arrived before the decision.
		q.pending = slices.DeleteFunc(q.pending, func(p *browserRequest) bool {
			if p.Method != "getAccounts" {
				return false
			}
			p.done <- q.accountsResult(p.ID)
			return true
		})
		return q.accountsResult(r.ID), "", nil
	case envelope.MethodStealthScan:
		req, err := envelope.ParseScanRequest(r.body)
		if err != nil {
			return nil, "invalid", err
		}
		ok, err := t.ConfirmCode(fmt.Sprintf("scan %d announcements and share matching public addresses", len(req.Announcements)))
		if err != nil {
			return nil, "", err
		}
		if !ok {
			return nil, "rejected", errUserRejected
		}
		matches, err := matchScanRequest(s.Vault, req)
		if err != nil {
			return nil, "refused", err
		}
		out, err := envelope.EncodeScanResult(req.ID, matches)
		return out, "", err
	case envelope.MethodPersonalSign:
		msg, err := envelope.ParsePersonalMessage(r.body)
		if err != nil {
			return nil, "invalid", err
		}
		out, err := approvePersonalMessage(t, s.Vault, msg)
		return out, "", err
	case envelope.MethodSignTransaction:
		req, err := envelope.ParseRequest(r.body)
		if err != nil {
			return nil, "invalid", err
		}
		p, err := core.Prepare(s.Vault, req)
		if err != nil {
			return nil, "", err
		}
		if err := confirmPending(t, p); err != nil {
			if p.Prepared.Refused() != nil {
				return nil, "refused", err
			}
			return nil, "", err
		}
		s.transaction.Store(true)
		defer func() { s.transaction.Store(s.responseID != 0) }()
		resp, err := p.Sign()
		if err != nil {
			return nil, "", err
		}
		out, _, err := p.Record(resp)
		return out, "", err
	default:
		return nil, "invalid", errors.New("unknown browser request")
	}
}
