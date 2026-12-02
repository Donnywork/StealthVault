package envelope

import (
	"fmt"
	"strings"
	"testing"
)

func TestPersonalSigningInput(t *testing.T) {
	const key = "0x0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798"
	const address = "0x1111111111111111111111111111111111111111"
	input := fmt.Sprintf(`{"v":1,"id":"abc","method":"personal_sign","params":{"chainId":11155111,"from":"%s","message":"0x6869","stealth":{"account":"%s","ephemeralPubKey":"%s"}}}`, address, address, key)
	tx, m, err := ParseSigningInput([]byte(input))
	if err != nil || tx != nil || m == nil || string(m.Text) != "hi" {
		t.Fatalf("message dispatch: %v", err)
	}
	for _, v := range [][2]string{{"11155111", "1"}, {"6869", "fffe"}, {"6869", ""}, {"6869", strings.Repeat("61", 4097)}, {key, "0x00"}, {`"v":1`, `"v":1,"v":1`}, {`"message":`, `"payload":1,"message":`}} {
		if _, _, err := ParseSigningInput([]byte(strings.Replace(input, v[0], v[1], 1))); err == nil {
			t.Fatalf("accepted invalid %s", v[0])
		}
	}
}
