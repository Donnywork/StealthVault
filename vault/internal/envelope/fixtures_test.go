package envelope

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

// The shared vectors in fixtures/envelope (see docs/ENVELOPE.md).
const fixtureDir = "../../../fixtures/envelope"

// Error codes from docs/ENVELOPE.md, "Error codes".
var errorCodes = []string{"unavailable", "browser_off", "locked", "rejected", "refused", "invalid", "busy", "internal"}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestFixturesAreCompactEnvelopes(t *testing.T) {
	names, err := filepath.Glob(filepath.Join(fixtureDir, "*.json"))
	if err != nil || len(names) == 0 {
		t.Fatal("no fixtures", err)
	}
	for _, path := range names {
		name := filepath.Base(path)
		data := bytes.TrimSuffix(readFixture(t, name), []byte("\n"))
		var compact bytes.Buffer
		if err := json.Compact(&compact, data); err != nil || !bytes.Equal(compact.Bytes(), data) || len(data) > MaxSize {
			t.Errorf("%s: not one compact JSON line within MaxSize: %v", name, err)
			continue
		}
		obj, err := parseObject(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if err := checkVersion(obj); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := parseID(obj); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestErrorFixtures(t *testing.T) {
	for _, code := range errorCodes {
		resp, err := ParseResponse(readFixture(t, "error-"+code+".response.json"))
		if err != nil {
			t.Errorf("%s: %v", code, err)
			continue
		}
		if resp.Error.Code != code || resp.Error.Message == "" || len(resp.Error.Message) > 500 {
			t.Errorf("%s: unexpected error member %+v", code, resp.Error)
		}
	}
	names, _ := filepath.Glob(filepath.Join(fixtureDir, "error-*.response.json"))
	for _, path := range names {
		code := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "error-"), ".response.json")
		if !slices.Contains(errorCodes, code) {
			t.Errorf("fixture for undocumented error code %q", code)
		}
	}
}

// ping and getAccounts are not parsed by this package until ROADMAP P7, so
// check their exact shape here.
func TestPingAndGetAccountsFixtures(t *testing.T) {
	decode := func(name string) map[string]any {
		var v map[string]any
		if err := json.Unmarshal(readFixture(t, name), &v); err != nil {
			t.Fatal(name, err)
		}
		return v
	}
	for method, result := range map[string]any{
		"ping":        map[string]any{"ready": true},
		"getAccounts": nil, // checked below
	} {
		req, resp := decode(method+".request.json"), decode(method+".response.json")
		if !reflect.DeepEqual(req, map[string]any{"v": 1.0, "id": req["id"], "method": method}) {
			t.Errorf("%s request has extra or missing members: %v", method, req)
		}
		if resp["id"] != req["id"] || len(resp) != 3 {
			t.Errorf("%s response does not answer its request: %v", method, resp)
		}
		if result != nil && !reflect.DeepEqual(resp["result"], result) {
			t.Errorf("%s result = %v", method, resp["result"])
		}
	}
	result, _ := decode("getAccounts.response.json")["result"].(map[string]any)
	accounts, ok := result["accounts"].([]any)
	if !ok || len(result) != 1 {
		t.Fatalf("getAccounts result = %v", result)
	}
	for _, a := range accounts {
		s, _ := a.(string)
		if !common.IsHexAddress(s) || common.HexToAddress(s).Hex() != s {
			t.Errorf("getAccounts address %q is not EIP-55", s)
		}
	}
}
