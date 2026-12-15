package envelope

import (
	"bytes"
	"strings"
	"testing"
)

const ep = "0x0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798"
const account = "0x1111111111111111111111111111111111111111"
const ann = `{"stealthAddress":"` + account + `","ephemeralPubKey":"` + ep + `","viewTag":255}`
const scanPrefix = `{"v":1,"id":"q","method":"stealthScan","params":{"chainId":11155111,"announcements":`

func TestScanBoundaries(t *testing.T) {
	full := scanPrefix + "[" + strings.Repeat(ann+",", MaxAnnouncements-1) + ann + "]}}"
	req, err := ParseScanRequest([]byte(full))
	if err != nil || len(req.Announcements) != MaxAnnouncements || req.Announcements[0].ViewTag != 255 {
		t.Fatalf("full request: %v", err)
	}
	if _, err := ParseRequest([]byte(full)); err == nil {
		t.Fatal("scan was accepted as sign request")
	}
	good := scanPrefix + "[" + ann + "]}}"
	for name, s := range map[string]string{"extra records": strings.Replace(full, "[", "["+ann+",", 1), "oversize": strings.Repeat(" ", MaxSize) + good, "negative tag": strings.Replace(good, "255", "-1", 1), "tag over byte": strings.Replace(good, "255", "256", 1), "key": strings.Replace(good, ep, "0x0278", 1), "bad point": strings.Replace(good, ep, "0x02"+strings.Repeat("ff", 32), 1), "wrong chain": strings.Replace(good, "11155111", "1", 1), "unknown key": strings.Replace(good, "viewTag", "tag", 1), "duplicate": strings.Replace(good, `"viewTag":`, `"viewTag":0,"viewTag":`, 1), "null": scanPrefix + "null}}", "bad address": strings.Replace(good, account, "0x01", 1)} {
		if _, err := ParseScanRequest([]byte(s)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	b, err := EncodeScanResult("q", nil)
	if err != nil || !bytes.Contains(b, []byte(`"matches":[]`)) {
		t.Fatalf("%s %v", b, err)
	}
	if _, err := ParseResponse(b); err == nil {
		t.Fatal("scan result accepted as a signature")
	}
}
func TestSignStealthSender(t *testing.T) {
	good := `{"v":1,"id":"q","method":"signTransaction","params":{"chainId":11155111,"from":"` + account + `","tx":"0x02","stealth":{"account":"` + account + `","ephemeralPubKey":"` + ep + `"}}}`
	req, err := ParseRequest([]byte(good))
	if err != nil || req.Params.Stealth.Account != account {
		t.Fatal(err)
	}
	for _, b := range []string{strings.Replace(good, ep, "0x02", 1), strings.Replace(good, `"account":`, `"Account":`, 1), strings.Replace(good, `"account":`, `"s":1,"account":`, 1), strings.Replace(good, `{"account":"`+account+`","ephemeralPubKey":"`+ep+`"}`, "null", 1)} {
		if _, err := ParseRequest([]byte(b)); err == nil {
			t.Fatal("accepted malformed stealth sender")
		}
	}
}

func TestOwnerScanFixture(t *testing.T) {
	data := readFixture(t, "stealthScan-owner.request.json")
	req, err := ParseScanRequest(data)
	if err != nil || req.Account != account || len(req.Announcements) != 1 {
		t.Fatalf("owner scan: %+v, %v", req, err)
	}
	for _, invalid := range []string{"null", `""`, `"0x12"`} {
		if _, err := ParseScanRequest(bytes.Replace(data, []byte(`"`+account+`"`), []byte(invalid), 1)); err == nil {
			t.Fatalf("accepted invalid owner %s", invalid)
		}
	}
}
