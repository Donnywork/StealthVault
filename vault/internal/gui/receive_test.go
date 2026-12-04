package gui

import (
	"strings"
	"testing"
)

func TestFirstAccountCreatedOnlyForNewFile(t *testing.T) {
	c := newClient(t)
	var s Status
	c.call("GET", "/api/status", nil, 200, &s)
	if !s.Missing || s.MinPasswordLength != 8 {
		t.Fatal("new file should show the setup form")
	}
	short := strings.Repeat("é", 7)
	c.call("POST", "/api/unlock", Unlock{Password: short, Confirm: short, FirstAccount: true}, 400, nil)
	eight := short + "🔑"
	in := Unlock{Password: eight, Confirm: eight, FirstAccount: true}
	c.call("POST", "/api/unlock", in, 200, &s)
	if s.Missing || s.Accounts != 1 {
		t.Fatal(s)
	}
	c.call("POST", "/api/lock", struct{}{}, 200, &s)
	if s.Missing || s.Unlocked {
		t.Fatal(s)
	}
	c.call("POST", "/api/unlock", in, 200, &s)
	if s.Accounts != 1 {
		t.Fatal("reopen created another account")
	}
}

func TestReceiveUsesOwnedPublicAddress(t *testing.T) {
	c, owner := fixtureClient(t)
	var p Profiles
	c.call("GET", "/api/profiles", nil, 200, &p)
	for _, private := range []bool{false, true} {
		var code ReceiveCode
		c.call("POST", "/api/receive", map[string]any{"address": owner.Hex(), "private": private}, 200, &code)
		want := owner.Hex()
		if private {
			want = p.Profiles[want]
		}
		if want == "" || code.Address != want || len(code.Rows) < 29 {
			t.Fatal("wrong QR payload or size")
		}
		for _, row := range code.Rows {
			if len(row) != len(code.Rows) || strings.Trim(row, "01") != "" || !strings.HasPrefix(row, "0000") || !strings.HasSuffix(row, "0000") {
				t.Fatal("invalid QR matrix or missing quiet zone")
			}
		}
	}
	c.call("POST", "/api/receive", map[string]string{"address": "0x0000000000000000000000000000000000000000"}, 400, nil)
	c.call("POST", "/api/lock", struct{}{}, 200, nil)
	c.call("POST", "/api/receive", map[string]string{"address": owner.Hex()}, 409, nil)
}

func TestTransferSummaryMatchesCanonicalReview(t *testing.T) {
	c := newClient(t)
	from := c.unlocked()
	var sub Submitted
	c.call("POST", "/api/requests", txRequest(t, "summary", from, 21000), 200, &sub)
	s := sub.Request.Transfer
	if s == nil || len(s.Warnings) == 0 {
		t.Fatal("missing transfer or self-transfer warning")
	}
	for _, value := range append([]string{s.Amount, s.From, s.To, s.Fee, s.Total}, s.Warnings...) {
		if value == "" || !strings.Contains(sub.Request.Review, value) {
			t.Fatalf("summary field %q is absent from the bound review", value)
		}
	}
}
