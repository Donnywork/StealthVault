package envelope

import (
	"encoding/json"
	"errors"
	"unicode/utf8"
)

type PersonalMessage struct {
	ID, From, Owner string
	Ephemeral, Text []byte
}

const MethodPersonalSign = "personal_sign"

func ParsePersonalMessage(data []byte) (*PersonalMessage, error) {
	o, err := parseObject(data)
	if err != nil {
		return nil, err
	}
	if err = allowKeys(o, "", "v", "id", "method", "params"); err != nil {
		return nil, err
	}
	if err = checkVersion(o); err != nil {
		return nil, err
	}
	id, err := parseID(o)
	if err != nil {
		return nil, err
	}
	method, err := requiredString(o, "method")
	if err != nil || method != MethodPersonalSign {
		return nil, errors.New("expected personal_sign")
	}
	p, err := subObject(o["params"], "params")
	if err != nil {
		return nil, err
	}
	if err = allowKeys(p, "params.", "chainId", "from", "stealth", "message"); err != nil {
		return nil, err
	}
	chain, err := requiredUint(p, "chainId")
	if err != nil || chain != 11155111 {
		return nil, errors.New("expected a Sepolia address")
	}
	from, err := requiredAddress(p, "from")
	if err != nil {
		return nil, err
	}
	s, err := subObject(p["stealth"], "stealth")
	if err != nil {
		return nil, err
	}
	if err = allowKeys(s, "stealth.", "account", "ephemeralPubKey"); err != nil {
		return nil, err
	}
	owner, err := requiredAddress(s, "account")
	if err != nil {
		return nil, err
	}
	ephemeral, err := compressedKey(s)
	if err != nil {
		return nil, err
	}
	msg, err := requiredHex(p, "message", "params.", 4096)
	if err != nil || len(msg) == 0 || !utf8.Valid(msg) {
		return nil, errors.New("personal_sign requires 1 to 4096 bytes of UTF-8 text")
	}
	return &PersonalMessage{ID: id, From: from, Owner: owner, Ephemeral: ephemeral, Text: msg}, nil
}

// ParseSigningInput dispatches terminal input to a strict method-specific decoder.
func ParseSigningInput(data []byte) (*Request, *PersonalMessage, error) {
	var header struct {
		Method string `json:"method"`
	}
	if len(data) <= MaxSize && json.Unmarshal(data, &header) == nil && header.Method == MethodPersonalSign {
		msg, err := ParsePersonalMessage(data)
		return nil, msg, err
	}
	tx, err := ParseRequest(data)
	return tx, nil, err
}
