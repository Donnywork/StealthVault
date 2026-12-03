package main

import (
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

func messageReview(req *envelope.PersonalMessage) string {
	lines := strings.Split(string(req.Text), "\n")
	for i, line := range lines {
		lines[i] = strconv.QuoteToASCII(line)
	}
	return fmt.Sprintf("\nPersonal message (EIP-191)\nFrom     %s\nOwner    %s\n\nMessage (%d bytes)\n  %s\n\nThis signature can be verified on any chain. Check the site and every line before approving.\n", req.From, req.Owner, len(req.Text), strings.Join(lines, "\n  "))
}

type approvalTerminal interface {
	Printf(string, ...any) error
	ConfirmCode(string) (bool, error)
}
type messageKeys interface {
	StealthKey(common.Address, []byte, common.Address) (*ecdsa.PrivateKey, error)
}

func approvePersonalMessage(t approvalTerminal, vault messageKeys, req *envelope.PersonalMessage) ([]byte, error) {
	from := common.HexToAddress(req.From)
	key, err := vault.StealthKey(common.HexToAddress(req.Owner), req.Ephemeral, from)
	if err != nil {
		return nil, err
	}
	defer keystore.Wipe(key)
	digest := crypto.Keccak256([]byte(fmt.Sprintf("\x19Ethereum Signed Message:\n%d", len(req.Text))), req.Text)
	if err = t.Printf("%s", messageReview(req)); err != nil {
		return nil, err
	}
	ok, err := t.ConfirmCode("sign this message")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errRejected
	}
	sig, err := crypto.Sign(digest, key)
	if err != nil {
		return nil, err
	}
	pub, err := crypto.SigToPub(digest, sig)
	if err != nil || crypto.PubkeyToAddress(*pub) != from {
		return nil, errors.New("signature self-check failed")
	}
	sig[64] += 27
	return json.Marshal(map[string]any{"v": 1, "id": req.ID, "result": map[string]string{"signature": hexutil.Encode(sig)}})
}
func (s *vaultSession) signPersonalMessage(req *envelope.PersonalMessage) error {
	var err error
	s.response, err = approvePersonalMessage(s.t, s.vault, req)
	if err != nil {
		return err
	}
	if err = s.t.Printf("Message signed. Use show, copy or save while this session is unlocked.\n"); err != nil {
		return err
	}
	return s.writeResponse("copy", s.response)
}
