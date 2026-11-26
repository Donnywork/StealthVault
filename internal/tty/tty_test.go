package tty

import (
	"strings"
	"testing"
)

func TestApprovalCode(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		c, err := newApprovalCode()
		if err != nil || len(c) != 4 || strings.Trim(c, codeAlphabet) != "" {
			t.Fatalf("bad code %q, %v", c, err)
		}
		seen[c] = true
	}
	if len(seen) < 40 {
		t.Fatalf("codes are not random: %d distinct of 50", len(seen))
	}
}
