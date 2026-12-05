// Package envelope implements the LocalVault v1 request/response envelope.
//
// The envelope is the only contract between WalletChan and the vault. The
// same compact JSON is moved by copy-paste (M0-M2) and later carried
// unchanged over Native Messaging (M3). See docs/ENVELOPE.md.
//
// Decoding is deliberately strict: the input size is capped before parsing,
// keys are matched case-sensitively, duplicate keys, unknown keys, nulls,
// trailing data and unknown versions or methods are all rejected. This
// package checks syntax only; transaction semantics live in package signer.
package envelope

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Version is the only envelope version this package accepts and produces.
const Version = 1

// MaxSize is the largest envelope accepted, in bytes. An EIP-1559 ETH
// transfer request is roughly 300 bytes; the cap only exists to bound
// memory before parsing.
const MaxSize = 32 * 1024

// maxTxBytes bounds the decoded transaction payload inside an envelope.
const maxTxBytes = 8 * 1024

// Methods.
const (
	MethodSignTransaction = "signTransaction"
	MethodStealthScan     = "stealthScan"
	// MethodPing and MethodGetAccounts are reserved for M3 and are rejected
	// until implemented.
)

// ErrTooLarge is returned when input exceeds MaxSize.
var ErrTooLarge = fmt.Errorf("envelope exceeds %d bytes", MaxSize)

// errUnsupportedVersion is returned for any "v" other than Version.
var errUnsupportedVersion = errors.New("unsupported envelope version")

// errUnknownMethod is returned for methods this version does not implement.
var errUnknownMethod = errors.New("unknown or unsupported method")

var (
	idPattern      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	addressPattern = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
)

// HexBytes is a byte slice encoded in JSON as a 0x-prefixed hex string.
type HexBytes []byte

// MarshalJSON encodes b as lowercase 0x-prefixed hex.
func (b HexBytes) MarshalJSON() ([]byte, error) {
	return json.Marshal("0x" + hex.EncodeToString(b))
}

// String returns b as lowercase 0x-prefixed hex.
func (b HexBytes) String() string { return "0x" + hex.EncodeToString(b) }

// SignTransactionParams are the params of a signTransaction request.
//
// ChainID and From are expectations that the vault cross-checks against the
// transaction bytes and its keystore; they are never trusted on their own.
type SignTransactionParams struct {
	ChainID            uint64         `json:"chainId"`
	From               string         `json:"from"`
	Tx                 HexBytes       `json:"tx"`
	Stealth            *StealthSender `json:"stealth,omitempty"`
	Payment            []HexBytes     `json:"payment,omitempty"`
	RecipientPublicKey HexBytes       `json:"recipientPublicKey,omitempty"`
}

// Request is a decoded request envelope.
type Request struct {
	V      int                    `json:"v"`
	ID     string                 `json:"id"`
	Method string                 `json:"method"`
	Params *SignTransactionParams `json:"params,omitempty"`
}

// SignTransactionResult is the result of a successful signTransaction.
type SignTransactionResult struct {
	SignedTx HexBytes `json:"signedTx"`
	Hash     HexBytes `json:"hash"`
}

// Error is the error member of an error response.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Response is a response envelope. Exactly one of Result and Error is set.
type Response struct {
	V      int                    `json:"v"`
	ID     string                 `json:"id"`
	Result *SignTransactionResult `json:"result,omitempty"`
	Error  *Error                 `json:"error,omitempty"`
}

// ReadAll reads at most MaxSize bytes from r and fails with ErrTooLarge if
// more are available. Use it before ParseRequest when reading untrusted
// streams so memory is bounded before any parsing happens.
func ReadAll(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxSize {
		return nil, ErrTooLarge
	}
	return data, nil
}

// ParseRequest strictly decodes a request envelope. Surrounding whitespace
// (for example a trailing newline from a paste) is ignored.
func ParseRequest(data []byte) (*Request, error) {
	return parseTransactionRequest(data, MethodSignTransaction)
}

// ParsePaymentRequest uses the same strict parser and produces an ordinary
// signing request for each step's existing policy and history verifier.
const MethodSignPayment = "signPrivatePayment"

func ParsePaymentRequest(data []byte) (*Request, error) {
	return parseTransactionRequest(data, MethodSignPayment)
}

func parseTransactionRequest(data []byte, expected string) (*Request, error) {
	obj, err := parseObject(data)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(obj); err != nil {
		return nil, err
	}
	method, err := requiredString(obj, "method")
	if err != nil {
		return nil, err
	}
	if method != expected {
		return nil, fmt.Errorf("%w: %q", errUnknownMethod, truncate(method))
	}
	if err := allowKeys(obj, "", "v", "id", "method", "params"); err != nil {
		return nil, err
	}
	id, err := parseID(obj)
	if err != nil {
		return nil, err
	}
	rawParams, ok := obj["params"]
	if !ok || isNull(rawParams) {
		return nil, errors.New("missing params")
	}
	params, err := parseSignTransactionParams(rawParams)
	if err != nil {
		return nil, err
	}
	return &Request{V: Version, ID: id, Method: MethodSignTransaction, Params: params}, nil
}

// ParseResponse strictly decodes a response envelope.
func ParseResponse(data []byte) (*Response, error) {
	obj, err := parseObject(data)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(obj); err != nil {
		return nil, err
	}
	if err := allowKeys(obj, "", "v", "id", "result", "error"); err != nil {
		return nil, err
	}
	id, err := parseID(obj)
	if err != nil {
		return nil, err
	}
	rawResult, hasResult := obj["result"]
	rawError, hasError := obj["error"]
	if hasResult == hasError {
		return nil, errors.New("response must contain exactly one of result or error")
	}
	resp := &Response{V: Version, ID: id}
	if hasResult {
		o, err := subObject(rawResult, "result")
		if err != nil {
			return nil, err
		}
		if err := allowKeys(o, "result.", "signedTx", "hash"); err != nil {
			return nil, err
		}
		signed, err := requiredHex(o, "signedTx", "result.", maxTxBytes)
		if err != nil {
			return nil, err
		}
		hash, err := requiredHex(o, "hash", "result.", 32)
		if err != nil {
			return nil, err
		}
		if len(hash) != 32 {
			return nil, errors.New("result.hash must be 32 bytes")
		}
		resp.Result = &SignTransactionResult{SignedTx: signed, Hash: hash}
		return resp, nil
	}
	o, err := subObject(rawError, "error")
	if err != nil {
		return nil, err
	}
	if err := allowKeys(o, "error.", "code", "message"); err != nil {
		return nil, err
	}
	code, err := requiredString(o, "code")
	if err != nil {
		return nil, fmt.Errorf("error.%w", err)
	}
	msg, err := requiredString(o, "message")
	if err != nil {
		return nil, fmt.Errorf("error.%w", err)
	}
	resp.Error = &Error{Code: code, Message: msg}
	return resp, nil
}

// Encode returns the compact, single-line JSON encoding of v (a *Request or
// *Response), without a trailing newline.
func Encode(v any) ([]byte, error) {
	switch e := v.(type) {
	case *Request:
		if e.V != Version || !idPattern.MatchString(e.ID) || e.Method != MethodSignTransaction || e.Params == nil {
			return nil, errors.New("refusing to encode invalid request")
		}
	case *Response:
		if e.V != Version || !idPattern.MatchString(e.ID) || (e.Result == nil) == (e.Error == nil) {
			return nil, errors.New("refusing to encode invalid response")
		}
	default:
		return nil, fmt.Errorf("cannot encode %T", v)
	}
	return json.Marshal(v)
}

func parseSignTransactionParams(raw json.RawMessage) (*SignTransactionParams, error) {
	o, err := subObject(raw, "params")
	if err != nil {
		return nil, err
	}
	if err := allowKeys(o, "params.", "chainId", "from", "tx", "stealth", "payment", "recipientPublicKey"); err != nil {
		return nil, err
	}
	chainID, err := requiredUint(o, "chainId")
	if err != nil {
		return nil, fmt.Errorf("params.%w", err)
	}
	if chainID == 0 {
		return nil, errors.New("params.chainId must be positive")
	}
	from, err := requiredString(o, "from")
	if err != nil {
		return nil, fmt.Errorf("params.%w", err)
	}
	if !addressPattern.MatchString(from) {
		return nil, errors.New("params.from must be a 0x-prefixed 20-byte hex address")
	}
	tx, err := requiredHex(o, "tx", "params.", maxTxBytes)
	if err != nil {
		return nil, err
	}
	if len(tx) == 0 {
		return nil, errors.New("params.tx is empty")
	}
	params := &SignTransactionParams{ChainID: chainID, From: from, Tx: tx}
	if raw, ok := o["stealth"]; ok {
		stealth, err := subObject(raw, "params.stealth")
		if err != nil {
			return nil, err
		}
		if err := allowKeys(stealth, "params.stealth.", "account", "ephemeralPubKey"); err != nil {
			return nil, err
		}
		account, err := requiredAddress(stealth, "account")
		if err != nil {
			return nil, err
		}
		ephemeral, err := compressedKey(stealth)
		if err != nil {
			return nil, err
		}
		params.Stealth = &StealthSender{Account: account, EphemeralPubKey: ephemeral}
	}
	if raw, ok := o["payment"]; ok {
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil || (len(items) != 2 && len(items) != 3) {
			return nil, errors.New("payment must contain the two or three unsigned transactions in order")
		}
		for _, item := range items {
			fields := map[string]json.RawMessage{"tx": item}
			tx, err := requiredHex(fields, "tx", "payment.", maxTxBytes)
			if err != nil {
				return nil, err
			}
			params.Payment = append(params.Payment, tx)
		}
	}
	if _, ok := o["recipientPublicKey"]; ok {
		key, err := requiredHex(o, "recipientPublicKey", "params.", 33)
		if err != nil || len(key) != 33 || len(params.Payment) != 2 {
			return nil, errors.New("recipientPublicKey requires a compressed public key and a two-step ETH payment")
		}
		params.RecipientPublicKey = key
	}
	return params, nil
}

// ParseObject validates a native-message parameter object with the same
// size, encoding and duplicate-key rules as a signing envelope.
func ParseObject(data []byte) (map[string]json.RawMessage, error) { return parseObject(data) }

// parseObject validates size, encoding and JSON syntax, rejects duplicate
// keys anywhere in the document, and returns the top-level object's members.
func parseObject(data []byte) (map[string]json.RawMessage, error) {
	if len(data) > MaxSize {
		return nil, ErrTooLarge
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, errors.New("empty envelope")
	}
	if !utf8.Valid(data) {
		return nil, errors.New("envelope is not valid UTF-8")
	}
	if !json.Valid(data) {
		return nil, errors.New("envelope is not valid JSON (or has trailing data)")
	}
	if err := checkDuplicateKeys(data); err != nil {
		return nil, err
	}
	return subObject(data, "envelope")
}

func subObject(raw json.RawMessage, name string) (map[string]json.RawMessage, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return nil, fmt.Errorf("%s must be a JSON object", name)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("%s: %v", name, err)
	}
	return obj, nil
}

// checkDuplicateKeys walks the token stream and fails on any object that
// repeats a key. encoding/json would otherwise silently keep the last one,
// letting two parsers disagree about the same envelope.
func checkDuplicateKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	type frame struct {
		keys     map[string]struct{}
		isObject bool
		wantKey  bool
	}
	var stack []*frame
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		switch t := tok.(type) {
		case json.Delim:
			switch t {
			case '{', '[':
				if top != nil && top.isObject {
					top.wantKey = true // this value completes a member
				}
				stack = append(stack, &frame{keys: map[string]struct{}{}, isObject: t == '{', wantKey: t == '{'})
			case '}', ']':
				stack = stack[:len(stack)-1]
			}
		default:
			if top != nil && top.isObject {
				if top.wantKey {
					key, _ := t.(string)
					if _, dup := top.keys[key]; dup {
						return fmt.Errorf("duplicate key %q", truncate(key))
					}
					top.keys[key] = struct{}{}
					top.wantKey = false
				} else {
					top.wantKey = true
				}
			}
		}
	}
}

func checkVersion(obj map[string]json.RawMessage) error {
	raw, ok := obj["v"]
	if !ok {
		return errors.New("missing v")
	}
	if string(bytes.TrimSpace(raw)) != strconv.Itoa(Version) {
		return fmt.Errorf("%w: %q", errUnsupportedVersion, truncate(string(raw)))
	}
	return nil
}

// allowKeys rejects members not in allowed. Keys are compared exactly, so
// "ID" or "Method" are unknown keys rather than aliases.
func allowKeys(obj map[string]json.RawMessage, prefix string, allowed ...string) error {
	for k := range obj {
		known := false
		for _, a := range allowed {
			if k == a {
				known = true
				break
			}
		}
		if !known {
			return fmt.Errorf("unknown field %q", prefix+truncate(k))
		}
	}
	return nil
}

func parseID(obj map[string]json.RawMessage) (string, error) {
	id, err := requiredString(obj, "id")
	if err != nil {
		return "", err
	}
	if !idPattern.MatchString(id) {
		return "", errors.New("id must be 1-64 characters of [A-Za-z0-9_-]")
	}
	return id, nil
}

func isNull(raw json.RawMessage) bool { return string(bytes.TrimSpace(raw)) == "null" }

func requiredString(obj map[string]json.RawMessage, key string) (string, error) {
	raw, ok := obj[key]
	if !ok || isNull(raw) {
		return "", fmt.Errorf("missing %s", key)
	}
	raw = bytes.TrimSpace(raw)
	if raw[0] != '"' {
		return "", fmt.Errorf("%s must be a string", key)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fmt.Errorf("%s: %v", key, err)
	}
	return s, nil
}

func requiredUint(obj map[string]json.RawMessage, key string) (uint64, error) {
	raw, ok := obj[key]
	if !ok || isNull(raw) {
		return 0, fmt.Errorf("missing %s", key)
	}
	s := string(bytes.TrimSpace(raw))
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, fmt.Errorf("%s must be a non-negative integer", key)
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s out of range", key)
	}
	return n, nil
}

func requiredHex(obj map[string]json.RawMessage, key, prefix string, maxBytes int) ([]byte, error) {
	s, err := requiredString(obj, key)
	if err != nil {
		return nil, fmt.Errorf("%s%w", prefix, err)
	}
	if !strings.HasPrefix(s, "0x") {
		return nil, fmt.Errorf("%s%s must be 0x-prefixed hex", prefix, key)
	}
	h := s[2:]
	if len(h)%2 != 0 {
		return nil, fmt.Errorf("%s%s has odd hex length", prefix, key)
	}
	if len(h)/2 > maxBytes {
		return nil, fmt.Errorf("%s%s exceeds %d bytes", prefix, key, maxBytes)
	}
	b, err := hex.DecodeString(h)
	if err != nil {
		return nil, fmt.Errorf("%s%s is not valid hex", prefix, key)
	}
	return b, nil
}

// truncate shortens attacker-controlled strings echoed in error messages.
func truncate(s string) string {
	const max = 40
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}
