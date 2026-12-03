package envelope

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const validReq = `{"v":1,"id":"7f3c9a01","method":"signTransaction","params":{"chainId":11155111,"from":"0x00000000000000000000000000000000000000aa","tx":"0x02c2"}}`

func TestParseRequestValid(t *testing.T) {
	req, err := ParseRequest([]byte("  " + validReq + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if req.ID != "7f3c9a01" || req.Method != MethodSignTransaction || req.Params.ChainID != 11155111 ||
		req.Params.From != "0x00000000000000000000000000000000000000aa" || !bytes.Equal(req.Params.Tx, []byte{0x02, 0xc2}) {
		t.Fatalf("unexpected request: %+v %+v", req, req.Params)
	}
	// Round trip produces the same compact single-line JSON.
	out, err := Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != validReq {
		t.Fatalf("round trip mismatch:\n got %s\nwant %s", out, validReq)
	}
}

func TestParseRequestRejects(t *testing.T) {
	big := `{"v":1,"id":"a","method":"signTransaction","params":{"chainId":1,"from":"0x00000000000000000000000000000000000000aa","tx":"0x` + strings.Repeat("00", MaxSize) + `"}}`
	cases := map[string]string{
		"empty":                 ``,
		"not json":              `hello`,
		"array":                 `[1]`,
		"trailing data":         validReq + `{}`,
		"two objects":           validReq + " " + validReq,
		"oversized":             big,
		"invalid utf8":          strings.Replace(validReq, "7f3c9a01", "7f\xff", 1),
		"missing v":             `{"id":"a","method":"signTransaction","params":{}}`,
		"v=2":                   strings.Replace(validReq, `"v":1`, `"v":2`, 1),
		"v=0":                   strings.Replace(validReq, `"v":1`, `"v":0`, 1),
		"v string":              strings.Replace(validReq, `"v":1`, `"v":"1"`, 1),
		"v float":               strings.Replace(validReq, `"v":1`, `"v":1.0`, 1),
		"unknown method":        strings.Replace(validReq, `signTransaction`, `eth_sign`, 1),
		"ping not yet":          `{"v":1,"id":"1","method":"ping"}`,
		"method case":           strings.Replace(validReq, `signTransaction`, `SignTransaction`, 1),
		"unknown top field":     strings.Replace(validReq, `"id"`, `"extra":1,"id"`, 1),
		"key case alias":        strings.Replace(validReq, `"id"`, `"ID"`, 1),
		"duplicate id":          strings.Replace(validReq, `"id":"7f3c9a01"`, `"id":"7f3c9a01","id":"other"`, 1),
		"duplicate nested":      strings.Replace(validReq, `"chainId":11155111`, `"chainId":11155111,"chainId":1`, 1),
		"unknown param":         strings.Replace(validReq, `"tx"`, `"value":"1","tx"`, 1),
		"missing params":        `{"v":1,"id":"a","method":"signTransaction"}`,
		"null params":           `{"v":1,"id":"a","method":"signTransaction","params":null}`,
		"params array":          `{"v":1,"id":"a","method":"signTransaction","params":[]}`,
		"null id":               strings.Replace(validReq, `"7f3c9a01"`, `null`, 1),
		"empty id":              strings.Replace(validReq, `"7f3c9a01"`, `""`, 1),
		"id with escape":        strings.Replace(validReq, `"7f3c9a01"`, `"a\u001b[2J"`, 1),
		"id too long":           strings.Replace(validReq, `"7f3c9a01"`, `"`+strings.Repeat("a", 65)+`"`, 1),
		"id number":             strings.Replace(validReq, `"7f3c9a01"`, `7`, 1),
		"chainId string":        strings.Replace(validReq, `11155111`, `"11155111"`, 1),
		"chainId negative":      strings.Replace(validReq, `11155111`, `-1`, 1),
		"chainId float":         strings.Replace(validReq, `11155111`, `11155111.0`, 1),
		"chainId exponent":      strings.Replace(validReq, `11155111`, `1.1155111e7`, 1),
		"chainId zero":          strings.Replace(validReq, `11155111`, `0`, 1),
		"chainId overflow":      strings.Replace(validReq, `11155111`, `18446744073709551616`, 1),
		"from short":            strings.Replace(validReq, `00aa"`, `0aa"`, 1),
		"from no prefix":        strings.Replace(validReq, `"0x0000`, `"000000`, 1),
		"from null":             strings.Replace(validReq, `"0x00000000000000000000000000000000000000aa"`, `null`, 1),
		"tx no prefix":          strings.Replace(validReq, `"0x02c2"`, `"02c2"`, 1),
		"tx odd":                strings.Replace(validReq, `"0x02c2"`, `"0x02c"`, 1),
		"tx not hex":            strings.Replace(validReq, `"0x02c2"`, `"0x02zz"`, 1),
		"tx empty":              strings.Replace(validReq, `"0x02c2"`, `"0x"`, 1),
		"tx too large":          strings.Replace(validReq, `"0x02c2"`, `"0x`+strings.Repeat("00", maxTxBytes+1)+`"`, 1),
		"tx number":             strings.Replace(validReq, `"0x02c2"`, `2`, 1),
		"tx uppercase X prefix": strings.Replace(validReq, `"0x02c2"`, `"0X02c2"`, 1),
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if req, err := ParseRequest([]byte(in)); err == nil {
				t.Fatalf("accepted invalid request: %+v", req)
			}
		})
	}
}

func TestParseRequestErrorKinds(t *testing.T) {
	_, err := ParseRequest([]byte(strings.Replace(validReq, `"v":1`, `"v":2`, 1)))
	if !errors.Is(err, errUnsupportedVersion) {
		t.Fatalf("want errUnsupportedVersion, got %v", err)
	}
	_, err = ParseRequest([]byte(strings.Replace(validReq, `signTransaction`, `personal_sign`, 1)))
	if !errors.Is(err, errUnknownMethod) {
		t.Fatalf("want errUnknownMethod, got %v", err)
	}
	_, err = ParseRequest(make([]byte, MaxSize+1))
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}

func TestReadAllCapsInput(t *testing.T) {
	if _, err := ReadAll(bytes.NewReader(make([]byte, MaxSize+1))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
	data, err := ReadAll(strings.NewReader(validReq))
	if err != nil || string(data) != validReq {
		t.Fatalf("ReadAll = %q, %v", data, err)
	}
}

func TestResponseRoundTrip(t *testing.T) {
	hash := bytes.Repeat([]byte{0xab}, 32)
	resp := &Response{V: 1, ID: "7f3c9a01", Result: &SignTransactionResult{SignedTx: []byte{0x02, 0xf8}, Hash: hash}}
	out, err := Encode(resp)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"v":1,"id":"7f3c9a01","result":{"signedTx":"0x02f8","hash":"0x` + strings.Repeat("ab", 32) + `"}}`
	if string(out) != want {
		t.Fatalf("got  %s\nwant %s", out, want)
	}
	if bytes.ContainsAny(out, "\n\r") {
		t.Fatal("envelope is not single-line")
	}
	got, err := ParseResponse(out)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != resp.ID || !bytes.Equal(got.Result.SignedTx, resp.Result.SignedTx) || !bytes.Equal(got.Result.Hash, hash) {
		t.Fatalf("round trip mismatch: %+v", got.Result)
	}

	errResp := &Response{V: 1, ID: "x", Error: &Error{Code: "rejected", Message: "User rejected the request"}}
	out, err = Encode(errResp)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"v":1,"id":"x","error":{"code":"rejected","message":"User rejected the request"}}` {
		t.Fatalf("unexpected error encoding %s", out)
	}
	if got, err := ParseResponse(out); err != nil || got.Error.Code != "rejected" {
		t.Fatalf("ParseResponse(error) = %+v, %v", got, err)
	}
}

func TestParseResponseRejects(t *testing.T) {
	h := `"0x` + strings.Repeat("ab", 32) + `"`
	cases := map[string]string{
		"both":           `{"v":1,"id":"a","result":{"signedTx":"0x02","hash":` + h + `},"error":{"code":"x","message":"y"}}`,
		"neither":        `{"v":1,"id":"a"}`,
		"short hash":     `{"v":1,"id":"a","result":{"signedTx":"0x02","hash":"0xab"}}`,
		"extra result":   `{"v":1,"id":"a","result":{"signedTx":"0x02","hash":` + h + `,"from":"0x"}}`,
		"v2":             `{"v":2,"id":"a","result":{"signedTx":"0x02","hash":` + h + `}}`,
		"dup":            `{"v":1,"id":"a","id":"b","result":{"signedTx":"0x02","hash":` + h + `}}`,
		"error no code":  `{"v":1,"id":"a","error":{"message":"y"}}`,
		"null result":    `{"v":1,"id":"a","result":null}`,
		"unknown member": `{"v":1,"id":"a","result":{"signedTx":"0x02","hash":` + h + `},"x":1}`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if resp, err := ParseResponse([]byte(in)); err == nil {
				t.Fatalf("accepted invalid response: %+v", resp)
			}
		})
	}
}

func TestEncodeRefusesInvalid(t *testing.T) {
	if _, err := Encode(&Response{V: 1, ID: "a"}); err == nil {
		t.Fatal("encoded response without result or error")
	}
	if _, err := Encode(&Request{V: 2, ID: "a", Method: MethodSignTransaction, Params: &SignTransactionParams{}}); err == nil {
		t.Fatal("encoded v2 request")
	}
}
