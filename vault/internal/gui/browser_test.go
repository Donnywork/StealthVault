package gui

import (
	"context"
	"encoding/json"
	"errors"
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

	"github.com/Donnywork/localvault/internal/chromereg"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/ipc"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/nmhost"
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
	c.api.listen = ipc.Listen
	manifest := filepath.Join(t.TempDir(), chromereg.HostName+".json")
	c.api.registerChrome = testRegistration(manifest)
	owner := c.unlocked()
	var initial Status
	c.call("GET", "/api/status", nil, 200, &initial)
	if initial.BrowserOff || !initial.Listening {
		t.Fatal("fresh vault did not register and start", initial)
	}
	c.call("POST", "/api/listening", map[string]any{"enabled": true, "extensionId": "*"}, 400, nil)
	var st Status
	c.call("GET", "/api/status", nil, 200, &st)
	if st.Listening || st.ExtensionID != "" {
		t.Fatal("listening after registration failed")
	}
	if data, err := os.ReadFile(manifest); err != nil || !strings.Contains(string(data), "chrome-extension://"+testWalletID+"/") {
		t.Fatal("invalid override damaged existing registration", err)
	}
	c.call("POST", "/api/listening", map[string]bool{"enabled": true}, 200, &st)
	if !st.Listening || st.ExtensionID != testWalletID {
		t.Fatal("missing active registration", st)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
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
	var other NewAccount
	c.call("POST", "/api/accounts", struct{}{}, 200, &other)
	first := exchange(accounts)
	req := waitReview(t, c)
	if !req.Browser || req.Kind != "accounts" {
		t.Fatalf("review: %+v", req)
	}
	c.call("POST", "/api/approve", Approve{ID: req.ID, Digest: req.Digest, Ticket: req.Ticket + 1}, 409, nil)
	c.call("POST", "/api/approve", Approve{ID: req.ID, Digest: req.Digest, Ticket: req.Ticket, Accounts: &[]string{owner.Hex()}}, 200, nil)
	checkAccounts := func(raw string, want ...string) {
		t.Helper()
		var response struct{ Result *Accounts }
		if err := json.Unmarshal([]byte(raw), &response); err != nil || response.Result == nil || response.Result.Accounts == nil || !slices.Equal(response.Result.Accounts, want) {
			t.Fatalf("accounts reply %s, want %v", raw, want)
		}
	}
	checkAccounts(<-first, owner.Hex())
	c.call("POST", "/api/accounts", struct{}{}, 200, nil)
	checkAccounts(<-exchange(accounts), owner.Hex())
	checkInventory := func(added, toAdd []string) {
		t.Helper()
		var status Status
		c.call("GET", "/api/status", nil, 200, &status)
		if !slices.Equal(status.ConfirmedAccounts, added) || !slices.Equal(status.AccountsToAdd, toAdd) {
			t.Fatalf("account list: confirmed %v, to add %v", status.ConfirmedAccounts, status.AccountsToAdd)
		}
	}
	checkInventory(nil, nil)
	emptyList := []byte(`{"v":1,"id":"empty","method":"walletAccounts","params":{"accounts":[]}}`)
	<-exchange(emptyList)
	checkInventory(nil, []string{owner.Hex()})
	c.api.mu.Lock()
	c.api.accountsReportedAt = time.Now().Add(-2 * time.Minute)
	c.api.mu.Unlock()
	<-exchange([]byte(`{"v":1,"id":"alive","method":"ping"}`))
	checkInventory(nil, nil)
	<-exchange(emptyList)
	for _, shared := range []bool{false, true} {
		c.call("POST", "/api/sharing", map[string]any{"address": owner.Hex(), "shared": shared}, 200, nil)
		checkInventory(nil, nil)
	}
	report := []byte(`{"v":1,"id":"saved","method":"walletAccounts","params":{"accounts":["` + other.Address + `","` + owner.Hex() + `"]}}`)
	c.call("POST", "/api/profiles", NewAccount{Address: owner.Hex()}, 200, nil)
	c.call("POST", "/api/profiles", NewAccount{Address: other.Address}, 200, nil)
	var confirmation struct {
		Result struct {
			Holdings     bool
			BalanceTimes bool
			Shared       []string
			Profiles     map[string]string
		}
	}
	if err := json.Unmarshal([]byte(<-exchange(report)), &confirmation); err != nil {
		t.Fatal(err)
	}
	if !confirmation.Result.Holdings || !confirmation.Result.BalanceTimes || len(confirmation.Result.Profiles) != 1 || !strings.HasPrefix(confirmation.Result.Profiles[owner.Hex()], "st:eth:0x") || !slices.Equal(confirmation.Result.Shared, []string{owner.Hex()}) {
		t.Fatal(confirmation)
	}
	checkInventory([]string{owner.Hex()}, nil)
	reportBalance := func(addr string) string {
		return <-exchange([]byte(`{"v":1,"id":"bal","method":"walletBalances","params":{"account":"` + addr + `","chainId":11155111,"ethWei":"1300000000000000001","usdcUnits":"0"}}`))
	}
	if !strings.Contains(reportBalance(other.Address), `"refused"`) || !strings.Contains(reportBalance(owner.Hex()), `"result":{}`) {
		t.Fatal("incorrect balance grant")
	}
	var reported Status
	c.call("GET", "/api/status", nil, 200, &reported)
	if reported.Balances[owner.Hex()].ETH != "1300000000000000001" || len(reported.Balances) != 1 {
		t.Fatal(reported)
	}
	// The original report and the richer capability-negotiated report both reach Home.
	full, err := os.ReadFile("../../../fixtures/envelope/walletBalances-holdings.request.json")
	if err != nil {
		t.Fatal(err)
	}
	reportFor := func(addr string) string {
		return <-exchange([]byte(strings.Replace(string(full), "0x1111111111111111111111111111111111111111", addr, 1)))
	}
	if !strings.Contains(reportFor(other.Address), `"refused"`) || !strings.Contains(reportFor(owner.Hex()), `"result":{}`) {
		t.Fatal("incorrect holdings grant")
	}
	c.call("GET", "/api/status", nil, 200, &reported)
	rows := reported.Balances[owner.Hex()].Holdings
	if rows == nil || len(rows.Tokens) != 1 || rows.PrivateAddresses == nil || len(*rows.PrivateAddresses) != 1 {
		t.Fatal("missing account holdings", rows)
	}
	if !slices.Equal(reported.ConfirmedAccounts, []string{owner.Hex()}) {
		t.Fatal("unshared address confirmed", reported)
	}
	c.call("POST", "/api/listening", map[string]bool{"enabled": false}, 200, nil)
	c.call("POST", "/api/lock", struct{}{}, 200, nil)
	if _, err := ipc.Exchange(ctx, accounts); !errors.Is(err, ipc.ErrBrowserOff) {
		t.Fatal("Off diagnosis while locked", err)
	}
	configPath, vaultPath := c.api.appearanceFile, c.api.session.Store.File
	c.api.Close()
	if _, err := ipc.Exchange(ctx, accounts); !errors.Is(err, ipc.ErrUnavailable) {
		t.Fatal("closed diagnosis", err)
	}
	c = newClient(t)
	c.api.session.Store.File = vaultPath
	c.api.appearanceFile = configPath
	c.api.listen = ipc.Listen
	c.api.registerChrome = testRegistration(manifest)
	c.call("POST", "/api/unlock", Unlock{Password: password}, 200, &st)
	if !st.BrowserOff || st.Listening || !slices.Equal(st.SharedAccounts, []string{owner.Hex()}) {
		t.Fatal("lost local preferences after restart", st)
	}
	c.call("POST", "/api/listening", map[string]bool{"enabled": true}, 200, nil)
	checkAccounts(<-exchange(accounts), owner.Hex())
	c.call("POST", "/api/sharing", map[string]any{"address": owner.Hex(), "shared": false}, 200, nil)
	checkAccounts(<-exchange(accounts))
	c.call("POST", "/api/sharing", map[string]any{"address": other.Address, "shared": true}, 200, nil)
	checkAccounts(<-exchange(accounts), other.Address)
	c.call("POST", "/api/listening", map[string]any{"enabled": true, "releaseWallet": true, "extensionId": testWalletID}, 400, nil)
	st = Status{}
	c.call("POST", "/api/listening", map[string]any{"enabled": true, "repair": true, "releaseWallet": true}, 200, &st)
	if st.ExtensionID != chromereg.ReleaseID() || len(st.SharedAccounts) != 0 {
		t.Fatalf("switching to the release wallet reused legacy grants: %+v", st)
	}
	second := exchange(accounts)
	req = waitReview(t, c)
	c.call("POST", "/api/reject", map[string]any{"id": req.ID, "ticket": req.Ticket}, 200, nil)
	if !strings.Contains(<-second, `"rejected"`) {
		t.Fatal("previous sharing consent carried over")
	}
	again := exchange(accounts)
	req = waitReview(t, c)
	c.call("POST", "/api/approve", Approve{ID: req.ID, Digest: req.Digest, Ticket: req.Ticket, Accounts: &[]string{}}, 200, nil)
	checkAccounts(<-again)
	checkAccounts(<-exchange(accounts))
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
	for _, path := range []string{"/", "/index.html", "/app.js", "/vault.css", "/app-icon.png", "/api/status", "/app.ts", "/wails/runtime", "/web/index.html"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "wails://localhost"+path, nil))
		policy := pagePolicy
		if path == "/" {
			policy = shellPolicy
		}
		if w.Header().Get("Content-Security-Policy") != policy {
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
	r := httptest.NewRequest("POST", "http://wails.localhost/api/lock", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://example.invalid")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}

func TestDesktopRejectsForeignHost(t *testing.T) {
	h := desktopHandler(newClient(t).api)
	for _, host := range []string{"wails.localhost", "localhost", "wails.localhost.example", "other.invalid", "localhost:80"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/api/status", nil))
		want := http.StatusForbidden
		if host == "wails.localhost" || host == "localhost" {
			want = http.StatusOK
		}
		if w.Code != want {
			t.Errorf("host %q: got %d, want %d", host, w.Code, want)
		}
	}
}

// Check the JSON field names, types and optional markers on both sides.
func TestTypeScriptAPIMirror(t *testing.T) {
	data, err := os.ReadFile("web/api.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []any{Status{}, BackupStatus{}, AccountBalance{}, nmhost.AccountHoldings{}, nmhost.HoldingToken{}, nmhost.PrivateHolding{}, nmhost.HoldingAmount{}, Transfer{}, ReviewDetail{}, ReceiveCode{}, Request{}, Requests{}, Submitted{}, Signed{}, Accounts{}, Profiles{}, HistoryEntry{}, History{}, Settings{}} {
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

func TestUnlockRegistersReleaseWalletWithoutSetup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the packaged Windows smoke test owns the disposable registry entry")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("CHROME_CONFIG_HOME", "")
	t.Setenv("CHROME_USER_DATA_DIR", "")
	socket, err := os.MkdirTemp("/tmp", "sv-pair-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(socket) })
	t.Setenv("XDG_RUNTIME_DIR", socket)
	c := newClient(t)
	c.api.listen = ipc.Listen
	c.unlocked()
	var st Status
	c.call("GET", "/api/status", nil, 200, &st)
	if !st.Listening || st.ExtensionID != chromereg.ReleaseID() || st.Sharing || len(st.SharedAccounts) != 0 {
		t.Fatalf("first unlock did not register the release with empty grants: %+v", st)
	}
	base := dir
	if runtime.GOOS == "darwin" {
		base = filepath.Join(dir, "Library", "Application Support", "Google", "Chrome")
	} else {
		base = filepath.Join(dir, "google-chrome")
	}
	raw, err := os.ReadFile(filepath.Join(base, "NativeMessagingHosts", chromereg.HostName+".json"))
	var host struct {
		Origins []string `json:"allowed_origins"`
	}
	if err != nil || json.Unmarshal(raw, &host) != nil || !slices.Equal(host.Origins, []string{"chrome-extension://" + st.ExtensionID + "/"}) {
		t.Fatalf("wrong first-unlock registration: %s, %v", raw, err)
	}
}

func TestBrowserScanRechecksOwnerSharing(t *testing.T) {
	c := newClient(t)
	owner := c.unlocked().Hex()
	c.api.scan = func(_ *keystore.Vault, _ *envelope.ScanRequest) ([]envelope.Match, error) {
		t.Fatal("unshared profile was scanned")
		return nil, nil
	}
	raw := []byte(`{"v":1,"id":"scan","method":"stealthScan","params":{"chainId":11155111,"account":"` + owner + `","announcements":[]}}`)
	p, err := c.api.prepareScan(raw)
	if err != nil || !strings.Contains(p.request.Review, owner) {
		t.Fatal(err)
	}
	p.request.Browser = true
	if _, err = c.api.complete(p, Approve{ID: "scan"}, [32]byte{}); err == nil || !strings.Contains(err.Error(), "sharing") {
		t.Fatal(err)
	}
}
