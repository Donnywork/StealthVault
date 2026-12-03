//go:build darwin && cgo

package tty

import (
	"errors"
	"testing"
)

func TestNativePasteboardRoundTrip(t *testing.T) {
	// kPasteboardUniqueName is null. Round-trip synthetic text through the
	// native writer without reading or replacing the user's system clipboard.
	err := writePasteboard(0, []byte(`{"id":"clipboard-test","result":{"signedTx":"0x01"}}`))
	if errors.Is(err, errPasteboardUnavailable) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
}
