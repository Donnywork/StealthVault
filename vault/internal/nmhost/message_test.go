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
	for _, method := range []string{"ping", "getAccounts"} {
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
	fixture, err := os.ReadFile("../../../fixtures/envelope/error-unavailable.response.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := Error("0d3a4f6c2b1e49a8b7c6d5e4f3a2b1c0", "unavailable", "StealthVault is not accepting requests"); !bytes.Equal(got, bytes.TrimSpace(fixture)) {
		t.Fatalf("%s", got)
	}
}
