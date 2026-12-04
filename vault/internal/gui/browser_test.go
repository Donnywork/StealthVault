package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/ipc"
	"github.com/Donnywork/localvault/internal/keystore"
)

func waitReview(t *testing.T, c *client) Request {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		var q Requests
		c.call("GET", "/api/requests", nil, 200, &q)
		if len(q.Requests) > 0 {
			return q.Requests[0]
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("browser request never appeared")
	return Request{}
}

func TestBrowserReviewLifecycle(t *testing.T) {
	if runtime.GOOS != "windows" {
		// AF_UNIX paths have a short platform-specific byte limit.
		dir, err := os.MkdirTemp("/tmp", "sv-gui-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		t.Setenv("XDG_RUNTIME_DIR", dir)
	}
	c := newClient(t)
	owner := c.unlocked()
	t.Cleanup(c.api.Close)
	manifest := filepath.Join(t.TempDir(), chromeHostName+".json")
	c.api.registerChrome = testRegistration(manifest)
	c.call("POST", "/api/listening", map[string]any{"enabled": true, "extensionId": "*"}, 400, nil)
	var st Status
	c.call("GET", "/api/status", nil, 200, &st)
	if st.Listening || st.ExtensionID != "" {
		t.Fatal("listening after registration failed")
	}
	if _, err := os.Stat(manifest); !os.IsNotExist(err) {
		t.Fatal("created an invalid registration", err)
	}
	c.call("POST", "/api/listening", map[string]bool{"enabled": true}, 200, &st)
	if !st.Listening || st.ExtensionID != testWalletID {
		t.Fatal("missing active registration", st)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	exchange := func(body []byte) <-chan string {
		done := make(chan string, 1)
		go func() {
			out, err := ipc.Exchange(ctx, body)
			if err != nil {
				done <- err.Error()
			} else {
				done <- string(out)
			}
		}()
		return done
	}
	accounts := []byte(`{"v":1,"id":"share","method":"getAccounts"}`)
	first := exchange(accounts)
	req := waitReview(t, c)
	if !req.Browser || req.Kind != "accounts" {
		t.Fatalf("review: %+v", req)
	}
	c.call("POST", "/api/approve", Approve{ID: req.ID, Digest: req.Digest, Ticket: req.Ticket + 1}, 409, nil)
	c.call("POST", "/api/approve", Approve{ID: req.ID, Digest: req.Digest, Ticket: req.Ticket}, 200, nil)
	if !strings.Contains(<-first, owner.Hex()) || !strings.Contains(<-exchange(accounts), owner.Hex()) {
		t.Fatal("account consent not retained")
	}
	c.call("POST", "/api/listening", map[string]bool{"enabled": false}, 200, nil)
	c.call("POST", "/api/listening", map[string]any{"enabled": true, "extensionId": "pppppppppppppppppppppppppppppppp"}, 200, nil)
	second := exchange(accounts)
	req = waitReview(t, c)
	c.call("POST", "/api/reject", map[string]any{"id": req.ID, "ticket": req.Ticket}, 200, nil)
	if !strings.Contains(<-second, `"rejected"`) {
		t.Fatal("previous sharing consent carried over")
	}
	tx := exchange(txRequest(t, "signed", owner, 21000))
	req = waitReview(t, c)
	var signed Signed
	c.call("POST", "/api/approve", Approve{ID: req.ID, Digest: req.Digest, Ticket: req.Ticket}, 200, &signed)
	var h History
	c.call("GET", "/api/history", nil, 200, &h)
	if len(h.Entries) != 1 || h.Entries[0].Response != signed.Response || <-tx != signed.Response {
		t.Fatal("released response differs from durable history")
	}
	tx = exchange(txRequest(t, "limits", owner, 21000))
	waitReview(t, c)
	c.call("POST", "/api/settings", SetLimit{Key: "maxGas", Value: 999999}, 200, nil)
	if !strings.Contains(<-tx, `"rejected"`) {
		t.Fatal("pending browser transaction did not resolve on limit change")
	}
	tx = exchange(txRequest(t, "close", owner, 21000))
	waitReview(t, c)
	c.call("POST", "/api/lock", struct{}{}, 200, nil)
	<-tx
	st = Status{}
	c.call("GET", "/api/status", nil, 200, &st)
	if st.Listening || st.Unlocked || st.Pending != 0 {
		t.Fatalf("after lock: %+v", st)
	}
}

func TestEmbeddedPageBoundary(t *testing.T) {
	h := desktopHandler(newClient(t).api)
	for _, path := range []string{"/", "/app.js", "/vault.css", "/api/status", "/app.ts", "/wails/runtime", "/web/index.html"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Header().Get("Content-Security-Policy") != pagePolicy {
			t.Fatal("missing CSP", path)
		}
		want := 200
		if slices.Contains([]string{"/app.ts", "/wails/runtime", "/web/index.html"}, path) {
			want = 404
		}
		if w.Code != want {
			t.Fatal(path, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "/api/lock", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://example.invalid")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}

// Check the JSON field names, types and optional markers on both sides.
func TestTypeScriptAPIMirror(t *testing.T) {
	data, err := os.ReadFile("web/api.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []any{Status{}, Transfer{}, ReceiveCode{}, Request{}, Requests{}, Submitted{}, Signed{}, Accounts{}, Profiles{}, HistoryEntry{}, History{}, Settings{}} {
		typ := reflect.TypeOf(v)
		match := regexp.MustCompile("export interface " + typ.Name() + ` \{ ([^}]+) \}`).FindStringSubmatch(string(data))
		if len(match) == 0 {
			t.Fatal(typ.Name())
		}
		var fields []string
		for i := range typ.NumField() {
			field := typ.Field(i)
			name, opts, _ := strings.Cut(field.Tag.Get("json"), ",")
			if opts == "omitempty" {
				name += "?"
			}
			fields = append(fields, name+": "+tsType(field.Type))
		}
		got := strings.Split(match[1], "; ")
		slices.Sort(got)
		slices.Sort(fields)
		if !slices.Equal(got, fields) {
			t.Errorf("%s: got %v, want %v", typ, got, fields)
		}
	}
}

func tsType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Pointer:
		return tsType(t.Elem())
	case reflect.Bool:
		return "boolean"
	case reflect.String:
		return "string"
	case reflect.Map:
		return "Record<string, " + tsType(t.Elem()) + ">"
	case reflect.Slice:
		return tsType(t.Elem()) + "[]"
	case reflect.Struct:
		return t.Name()
	default:
		return "number"
	}
}

func TestPastedScanRequiresItsOwnReview(t *testing.T) {
	c := newClient(t)
	c.unlocked()
	scanned := false
	c.api.scan = func(_ *keystore.Vault, req *envelope.ScanRequest) ([]envelope.Match, error) {
		scanned = true
		if len(req.Announcements) != 0 || req.ID != "scan" {
			t.Fatal("unexpected scan", req.ID)
		}
		return nil, nil
	}
	raw := []byte(`{"v":1,"id":"scan","method":"stealthScan","params":{"chainId":11155111,"announcements":[]}}`)
	var sub Submitted
	c.call("POST", "/api/requests", raw, 200, &sub)
	if sub.Request.Kind != "scan" || sub.Request.Browser || !strings.Contains(sub.Request.Review, "0 announcements") {
		t.Fatal(sub)
	}
	c.call("POST", "/api/approve", Approve{ID: "scan", Digest: strings.Repeat("0", 64)}, 422, nil)
	if scanned {
		t.Fatal("scanned before local consent")
	}
	var out Signed
	c.call("POST", "/api/approve", Approve{ID: "scan", Digest: sub.Request.Digest, Ticket: sub.Request.Ticket}, 200, &out)
	if !scanned || !strings.Contains(out.Response, `"matches":[]`) {
		t.Fatal(out)
	}
}
