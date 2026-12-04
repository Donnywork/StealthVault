package gui

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/ipc"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

const password = "throwaway test password"

type client struct {
	t   *testing.T
	api *API
}

func newClient(t *testing.T) *client {
	t.Helper()
	s := &core.Session{Store: &keystore.Store{File: filepath.Join(t.TempDir(), "gui.lvault")}}
	t.Cleanup(s.Lock)
	a := New(s)
	a.appearanceFile = filepath.Join(t.TempDir(), "appearance")
	a.listen = func(ipc.Handler) (*ipc.Server, error) { return nil, errors.New("test has no browser listener") }
	t.Cleanup(a.Close)
	return &client{t, a}
}

// call sends a request and decodes a 200 body into out, or returns the error text.
func (c *client) call(method, path string, body any, wantStatus int, out any) string {
	c.t.Helper()
	var r *http.Request
	switch b := body.(type) {
	case nil:
		r = httptest.NewRequest(method, path, nil)
	case []byte:
		r = httptest.NewRequest(method, path, bytes.NewReader(b))
	default:
		data, err := json.Marshal(b)
		if err != nil {
			c.t.Fatal(err)
		}
		r = httptest.NewRequest(method, path, bytes.NewReader(data))
	}
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	c.api.ServeHTTP(w, r)
	if w.Code != wantStatus {
		c.t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, wantStatus, w.Body)
	}
	if wantStatus != http.StatusOK {
		var e Error
		if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e.Error == "" {
			c.t.Fatalf("%s %s: error body %q", method, path, w.Body)
		}
		return e.Error
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.t.Fatal(err)
		}
	}
	return ""
}

func (c *client) unlocked() common.Address {
	c.t.Helper()
	c.call("POST", "/api/unlock", Unlock{Password: password, Confirm: password}, http.StatusOK, nil)
	var acct NewAccount
	c.call("POST", "/api/accounts", struct{}{}, http.StatusOK, &acct)
	return common.HexToAddress(acct.Address)
}

func txRequest(t *testing.T, id string, from common.Address, gas uint64) []byte {
	t.Helper()
	raw, err := signer.EncodeUnsigned(types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(signer.SepoliaChainID), Gas: gas, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(100), To: &from, Value: big.NewInt(1)}))
	if err != nil {
		t.Fatal(err)
	}
	data, err := envelope.Encode(&envelope.Request{V: 1, ID: id, Method: envelope.MethodSignTransaction, Params: &envelope.SignTransactionParams{ChainID: signer.SepoliaChainID, From: from.Hex(), Tx: raw}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestUnlockApproveAndHistory(t *testing.T) {
	t.Parallel()
	c := newClient(t)
	var st Status
	c.call("GET", "/api/status", nil, http.StatusOK, &st)
	if st.Unlocked {
		t.Fatal("starts unlocked")
	}
	c.call("POST", "/api/unlock", Unlock{Password: "short", Confirm: "short"}, http.StatusBadRequest, nil)
	c.call("POST", "/api/unlock", Unlock{Password: password, Confirm: "other"}, http.StatusBadRequest, nil)
	from := c.unlocked()

	var sub Submitted
	c.call("POST", "/api/requests", txRequest(t, "gui-1", from, 21000), http.StatusOK, &sub)
	if sub.Refused != "" || sub.Request.ID != "gui-1" || !strings.Contains(sub.Request.Review, "Request id: gui-1") {
		t.Fatalf("submitted %+v", sub)
	}
	c.call("POST", "/api/approve", Approve{ID: "gui-1", Digest: strings.Repeat("00", 32)}, http.StatusUnprocessableEntity, nil)
	var q Requests
	c.call("GET", "/api/requests", nil, http.StatusOK, &q)
	if len(q.Requests) != 1 {
		t.Fatal("wrong digest dropped the request")
	}
	var signed Signed
	c.call("POST", "/api/approve", Approve{ID: "gui-1", Digest: sub.Request.Digest}, http.StatusOK, &signed)
	resp, err := envelope.ParseResponse([]byte(signed.Response))
	if err != nil || resp.ID != "gui-1" || signed.HistoryID != 1 {
		t.Fatal(signed, err)
	}
	c.call("POST", "/api/approve", Approve{ID: "gui-1", Digest: sub.Request.Digest}, http.StatusConflict, nil)

	var h History
	c.call("GET", "/api/history", nil, http.StatusOK, &h)
	if len(h.Entries) != 1 || h.Entries[0].Response != signed.Response || h.More {
		t.Fatalf("history %+v", h)
	}
}

func TestQueueOrderRejectAndRefusal(t *testing.T) {
	t.Parallel()
	c := newClient(t)
	from := c.unlocked()
	var first, second, refused Submitted
	c.call("POST", "/api/requests", txRequest(t, "first", from, 21000), http.StatusOK, &first)
	c.call("POST", "/api/requests", txRequest(t, "second", from, 21000), http.StatusOK, &second)
	c.call("POST", "/api/requests", txRequest(t, "second", from, 21000), http.StatusBadRequest, nil)
	c.call("POST", "/api/approve", Approve{ID: "second", Digest: second.Request.Digest}, http.StatusConflict, nil)

	c.call("POST", "/api/requests", txRequest(t, "too-much-gas", from, 10_000_000), http.StatusOK, &refused)
	if refused.Refused == "" || refused.Request.Review == "" {
		t.Fatalf("refusal not explained: %+v", refused)
	}
	var q Requests
	c.call("POST", "/api/reject", Reject{ID: "first"}, http.StatusOK, &q)
	if len(q.Requests) != 1 || q.Requests[0].ID != "second" {
		t.Fatalf("queue after reject: %+v", q)
	}
	c.call("POST", "/api/requests", []byte(`{"v":1}`), http.StatusBadRequest, nil)

	c.call("POST", "/api/lock", struct{}{}, http.StatusOK, nil)
	c.call("GET", "/api/requests", nil, http.StatusConflict, nil)
	c.call("POST", "/api/unlock", Unlock{Password: "wrong password"}, http.StatusBadRequest, nil)
	c.call("POST", "/api/unlock", Unlock{Password: password}, http.StatusOK, nil)
	c.call("GET", "/api/requests", nil, http.StatusOK, &q)
	if len(q.Requests) != 0 {
		t.Fatal("lock kept pending requests")
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()
	c := newClient(t)
	c.call("GET", "/api/settings", nil, http.StatusConflict, nil)
	c.unlocked()
	var s Settings
	c.call("POST", "/api/settings", SetLimit{Key: "maxGas", Value: 150000}, http.StatusOK, &s)
	if s.MaxGas != 150000 || s.RecommendedMaxGas == 0 {
		t.Fatalf("settings %+v", s)
	}
	c.call("POST", "/api/settings", SetLimit{Key: "maxGas", Value: 1}, http.StatusBadRequest, nil)
	c.call("POST", "/api/settings", map[string]any{"key": "maxGas", "value": 1, "extra": 1}, http.StatusBadRequest, nil)
}

func TestPostRequiresJSON(t *testing.T) {
	c := newClient(t)
	r := httptest.NewRequest("POST", "/api/lock", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	c.api.ServeHTTP(w, r)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatal(w.Code)
	}
}

// The handler is served in-process by the webview, never on a socket.
func TestNeverListens(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	forbidden := regexp.MustCompile(`net\.Listen|ListenAndServe|http\.Server\b|net\.Dial|http\.Client|http\.Get|http\.Post`)
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if m := forbidden.Find(src); m != nil {
			t.Errorf("%s uses %s", name, m)
		}
	}
}
