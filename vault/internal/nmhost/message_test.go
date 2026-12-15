package nmhost

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/Donnywork/localvault/internal/ipc"
)

func TestRelayClosesWithoutReplyForUnreadableID(t *testing.T) {
	var in, out bytes.Buffer
	if err := ipc.WriteFrame(&in, []byte(`{"v":1,"id":"a","id":"b","method":"ping"}`)); err != nil {
		t.Fatal(err)
	}
	if err := Run(io.NopCloser(&in), &out); err == nil || out.Len() != 0 {
		t.Fatal("ambiguous reply", &out, err)
	}
}

func TestNativeMethods(t *testing.T) {
	for _, method := range []string{"ping", "getAccounts", "walletAccounts", "walletBalances"} {
		b, err := os.ReadFile("../../../fixtures/envelope/" + method + ".request.json")
		if err != nil {
			t.Fatal(err)
		}
		h, err := Inspect(b)
		if err != nil || h.Method != method || h.ID == "" {
			t.Fatal(h, err)
		}
	}
	for _, tt := range []struct{ body, id string }{
		{`{"id":"test","v":1,"method":"walletAccounts","params":{"accounts":[],"accounts":[]}}`, "test"},
		{`{"id":"test","v":1,"method":"walletAccounts","params":{"Accounts":[]}}`, "test"},
		{`{"id":"test","v":1,"method":"walletAccounts","params":{"accounts":["invalid"]}}`, "test"},
		{`{"id":"test","v":1,"method":"ping","params":null}`, "test"},
		{`{"id":"test","v":1,"method":"ping","method":"getAccounts"}`, "test"},
		{`{"id":"test","v":1.0,"method":"ping"}`, "test"},
		{`{"id":"test","v":1,"method":"approve"}`, "test"},
		{`{"id":"test","v":1,"method":"signTransaction","params":{},"unknown":0}`, "test"},
		{`{"ID":"test","v":1,"method":"ping"}`, ""},
		{`{"id":"test","id":"other","v":1,"method":"ping"}`, ""},
		{`{"id":"!"}`, ""}, {`[]`, ""}, {`{"id":"a"}{}`, ""},
	} {
		h, err := Inspect([]byte(tt.body))
		if err == nil || h.ID != tt.id {
			t.Errorf("%s: got %v, %v", tt.body, h, err)
		}
	}
	balance, err := os.ReadFile("../../../fixtures/envelope/walletBalances.request.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{"11155111", "1"}, {`"1000000"`, `"-1"`}, {`"1000000"`, `1`}, {`"1000000"`, `"01"`}, {`"ethWei":`, `"ethWei":"0","ethWei":`}} {
		body := bytes.ReplaceAll(balance, []byte(change[0]), []byte(change[1]))
		if _, err := Inspect(body); err == nil {
			t.Fatal(string(body))
		}
	}
	fixture, err := os.ReadFile("../../../fixtures/envelope/error-unavailable.response.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := Error("0d3a4f6c2b1e49a8b7c6d5e4f3a2b1c0", "unavailable", "StealthVault is not accepting requests"); !bytes.Equal(got, bytes.TrimSpace(fixture)) {
		t.Fatalf("%s", got)
	}
}

func TestWalletHoldings(t *testing.T) {
	b, err := os.ReadFile("../../../fixtures/envelope/walletBalances-holdings.request.json")
	if err != nil {
		t.Fatal(err)
	}
	h, err := Inspect(b)
	if err != nil || h.Balance.Holdings == nil || h.Balance.Holdings.Tokens[0].Ready != "12345" || len(*h.Balance.Holdings.PrivateAddresses) != 1 {
		t.Fatal(h, err)
	}
	for _, change := range [][2]string{{`"balanceAt":1700000000001`, `"balanceAt":8640000000000001`}, {`"12345"`, `"-1"`}, {`"decimals":2`, `"decimals":256`}, {`"symbol":"TEST"`, `"symbol":"<TEST>"`}, {`"units":"15"`, `"units":"01"`}, {`"units":"15"`, `"extra":"15"`}, {`"tokens":`, `"tokens":[],"tokens":`}} {
		if _, err := Inspect(bytes.Replace(b, []byte(change[0]), []byte(change[1]), 1)); err == nil {
			t.Fatal(change)
		}
	}
}
