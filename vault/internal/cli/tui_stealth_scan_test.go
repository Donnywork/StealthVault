package cli

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/common"
)

type scanFixture struct {
	owners   []common.Address
	eligible common.Address
	calls    int
}

func (s *scanFixture) StealthAccounts() []common.Address { return s.owners }
func (s *scanFixture) MatchStealth(owner common.Address, _ []byte, tag byte, _ common.Address) (bool, error) {
	s.calls++
	return owner == s.eligible && tag == 2, nil
}
func TestScanAllProfilesAndReturnOnlyPublicMatches(t *testing.T) {
	a := common.HexToAddress("0x1111111111111111111111111111111111111111")
	b := common.HexToAddress("0x2222222222222222222222222222222222222222")
	dest := common.HexToAddress("0x3333333333333333333333333333333333333333")
	v := &scanFixture{owners: []common.Address{a, b}, eligible: b}
	ann := envelope.Announcement{StealthAddress: dest.Hex(), ViewTag: 2}
	another := ann
	another.StealthAddress = "0x4444444444444444444444444444444444444444"
	miss := ann
	miss.ViewTag = 1
	matches, err := matchScanRequest(v, &envelope.ScanRequest{ID: "s", Announcements: []envelope.Announcement{miss, ann, another, ann}})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := envelope.EncodeScanResult("s", matches)
	want := `{"v":1,"id":"s","result":{"matches":[{"account":"` + b.Hex() + `","stealthAddress":"` + dest.Hex() + `"},{"account":"` + b.Hex() + `","stealthAddress":"` + another.StealthAddress + `"}]}}`
	if err != nil || string(resp) != want || v.calls != 8 {
		t.Fatalf("matches: %s calls=%d err=%v", resp, v.calls, err)
	}
}

type scanTerminalFixture struct {
	input      string
	commands   []string
	copies     []string
	transcript strings.Builder
	confirmed  bool
}

func (s *scanTerminalFixture) ReadPaste(string, int, bool) ([]byte, error) {
	return []byte(s.input), nil
}
func (s *scanTerminalFixture) Printf(format string, args ...any) error {
	_, err := fmt.Fprintf(&s.transcript, format, args...)
	return err
}
func (s *scanTerminalFixture) Copy(data []byte) (bool, error) {
	s.copies = append(s.copies, string(data))
	return s.confirmed, nil
}
func (s *scanTerminalFixture) ReadLine(string) (string, error) {
	if len(s.commands) == 0 {
		return "", io.EOF
	}
	command := s.commands[0]
	s.commands = s.commands[1:]
	return command, nil
}

func TestScanResultMenu(t *testing.T) {
	const input = `{"v":1,"id":"scan1","method":"stealthScan","params":{"chainId":11155111,"announcements":[{"stealthAddress":"0x2222222222222222222222222222222222222222","ephemeralPubKey":"0x0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798","viewTag":2}]}}`
	owner := common.HexToAddress("0x1111111111111111111111111111111111111111")
	for _, confirmed := range []bool{true, false} {
		terminal := &scanTerminalFixture{input: input, confirmed: confirmed, commands: []string{"copy", "back"}}
		if err := scanToClipboard(terminal, &scanFixture{owners: []common.Address{owner}, eligible: owner}); err != nil {
			t.Fatal(err)
		}
		screen := terminal.transcript.String()
		for _, label := range []string{"Announcements checked  1", "Matching addresses     1", owner.Hex(), "Apply matches"} {
			if !strings.Contains(screen, label) {
				t.Fatalf("missing %q", label)
			}
		}
		if len(terminal.copies) != 2 || terminal.copies[0] != terminal.copies[1] {
			t.Fatal("clipboard response changed")
		}
		if strings.Count(screen, "StealthVault Wallet scan response (JSON)\n"+terminal.copies[0]+"\n") != 1 {
			t.Fatal("the scan must display the same JSON it copies once, before any menu command")
		}
		if strings.Contains(screen, "Clipboard delivery unconfirmed") == confirmed {
			t.Fatal("incorrect clipboard status")
		}
	}
	terminal := &scanTerminalFixture{input: input, confirmed: true, commands: []string{"show", "back"}}
	if err := scanToClipboard(terminal, &scanFixture{owners: []common.Address{owner}}); err != nil {
		t.Fatal(err)
	}
	if strings.Count(terminal.transcript.String(), terminal.copies[0]) != 2 || !strings.Contains(terminal.copies[0], `"matches":[]`) {
		t.Fatal("show did not reveal the empty result")
	}
	if !strings.Contains(terminal.transcript.String(), "No stealth profile in this vault matched this batch") {
		t.Fatal("missing explanation for an unmatched batch")
	}
	terminal = &scanTerminalFixture{input: input}
	if err := scanToClipboard(terminal, &scanFixture{}); err == nil || !strings.Contains(err.Error(), "no stealth profiles") || len(terminal.copies) != 0 {
		t.Fatal("a vault without profiles should report the missing profile before returning a result", err)
	}
}

func TestScanOnlyRequestedProfile(t *testing.T) {
	a, b := common.HexToAddress("0x01"), common.HexToAddress("0x02")
	v := &scanFixture{owners: []common.Address{a, b}, eligible: b}
	req := &envelope.ScanRequest{Account: a.Hex(), Announcements: []envelope.Announcement{{StealthAddress: common.HexToAddress("0x03").Hex(), ViewTag: 2}}}
	if rows, err := matchScanRequest(v, req); err != nil || len(rows) != 0 || v.calls != 1 {
		t.Fatal(rows, err, v.calls)
	}
	req.Account = b.Hex()
	if rows, err := matchScanRequest(v, req); err != nil || len(rows) != 1 || rows[0].Account != b.Hex() || v.calls != 2 {
		t.Fatal(rows, err, v.calls)
	}
	req.Account = common.HexToAddress("0x04").Hex()
	if _, err := matchScanRequest(v, req); err == nil {
		t.Fatal("absent profile accepted")
	}
}
