package main

import (
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type messageApprovalFixture struct {
	approved bool
	review   strings.Builder
}

func (f *messageApprovalFixture) Printf(format string, args ...any) error {
	_, err := fmt.Fprintf(&f.review, format, args...)
	return err
}
func (f *messageApprovalFixture) ConfirmCode(string) (bool, error) { return f.approved, nil }

type vectorKey struct{}

func (vectorKey) StealthKey(_ common.Address, _ []byte, from common.Address) (*ecdsa.PrivateKey, error) {
	key, err := crypto.HexToECDSA("cd36b55d26196fc0b96312b01dd978fc5e380c8afeab49aae283f0ca6a814ff5")
	if crypto.PubkeyToAddress(key.PublicKey) != from {
		return nil, errors.New("wrong signing address")
	}
	return key, err
}
func TestApprovePersonalMessageAgreesWithWalletChan(t *testing.T) {
	m := &envelope.PersonalMessage{ID: "test", From: "0x7f7d3Bae345AE700dCdA65D1b1f98F43835a17c4", Owner: "0x1111111111111111111111111111111111111111", Text: []byte("Review this message\n東京")}
	terminal := &messageApprovalFixture{}
	if out, err := approvePersonalMessage(terminal, vectorKey{}, m); !errors.Is(err, errRejected) || len(out) != 0 {
		t.Fatal("rejected message produced output", err)
	}
	terminal.approved = true
	out, err := approvePersonalMessage(terminal, vectorKey{}, m)
	if err != nil {
		t.Fatal(err)
	}
	var reply struct {
		ID     string
		Result struct{ Signature string }
	}
	if err = json.Unmarshal(out, &reply); err != nil || reply.ID != m.ID || reply.Result.Signature != "0x9a2b8411f6ad364951bfaf50f41fe2fe37506f8741a3b4fcce9cee4c14cd98be76a83c2f97d6e0ec363a80524aea370ee0a4081e7151d9585834d3104f3007bc1c" {
		t.Fatalf("signature differs from viem: %s", out)
	}
	m.Text = []byte("first\n\x1b[31m")
	if strings.Contains(core.MessageReview(m), "\x1b") || !strings.Contains(core.MessageReview(m), `\x1b`) {
		t.Fatal("terminal control was not escaped")
	}
}
