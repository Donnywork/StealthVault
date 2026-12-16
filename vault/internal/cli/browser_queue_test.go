package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/nmhost"
	"github.com/Donnywork/localvault/internal/signer"
)

func TestBrowserQueueOffersSeparatePaymentApprovals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := browserQueue{}
		req := []byte(`{"v":1,"id":"pay","method":"signPrivatePayment","params":{}}`)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan []byte, 1)
		go func() { done <- q.handle(ctx, req) }()
		synctest.Wait()
		if len(q.pending) != 0 || len(done) != 1 {
			t.Fatal("desktop-only payment entered the terminal review queue")
		}
		resp, err := envelope.ParseResponse(<-done)
		if err != nil || resp.ID != "pay" || resp.Error == nil || resp.Error.Code != "invalid" || resp.Error.Message != "unsupported native request method" {
			t.Fatal("wallet cannot offer separate approvals", resp, err)
		}
	})
}

func TestBrowserQueueCancellationAndLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := browserQueue{}
		req := []byte(`{"v":1,"id":"a","method":"getAccounts"}`)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		for range 32 {
			go q.handle(ctx, req)
		}
		synctest.Wait()
		reply, err := envelope.ParseResponse(q.handle(ctx, req))
		if err != nil || reply.Error.Code != "busy" {
			t.Fatal(reply, err)
		}
		cancel()
		synctest.Wait()
		if q.next() != nil {
			t.Fatal("disconnected request still queued")
		}
	})
}

func TestBrowserSignsOnlyAfterLocalApprovalAndRecord(t *testing.T) {
	v := vectorVault(t)
	s := vaultSession{Session: core.Session{Vault: v}}
	addr := v.Accounts()[0]
	req := fixtureRequest(t, addr, addr, nil, nil)
	body, err := envelope.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	h, err := nmhost.Inspect(body)
	if err != nil {
		t.Fatal(err)
	}
	r, err := parseBrowserRequest(t.Context(), h, body)
	if err != nil {
		t.Fatal(err)
	}
	term := &messageApprovalFixture{}
	before := v.HistoryCount()
	if out, _, err := s.browserResponse(browserTerminal{term, t.Context()}, r); !errors.Is(err, errUserRejected) || len(out) != 0 || v.HistoryCount() != before {
		t.Fatal("declined", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	term.approved = true
	if out, _, err := s.browserResponse(browserTerminal{term, ctx}, r); !errors.Is(err, context.Canceled) || len(out) != 0 || v.HistoryCount() != before {
		t.Fatal("disconnected", err)
	}
	out, _, err := s.browserResponse(browserTerminal{term, t.Context()}, r)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := envelope.ParseResponse(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signer.VerifyResponse(req, resp); err != nil {
		t.Fatal(err)
	}
	reopened := openCopy(t, readBytes(t, v.Path()))
	if reopened.HistoryCount() != before+1 {
		t.Fatal("released response before saving")
	}
	entries, err := reopened.Page(0)
	if err != nil || len(entries) == 0 || !bytes.Equal(entries[0].Response, out) {
		t.Fatal("stored response differs", err)
	}
}
