package gui

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/nmhost"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
)

func TestViewingAccessRequiresConsentAndOnlyWrapsViewingScalar(t *testing.T) {
	c := newClient(t)
	owner := c.unlocked()
	c.call("POST", "/api/profiles", NewAccount{Address: owner.Hex()}, 200, nil)
	recipient, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&recipient.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	wire, _ := json.Marshal(map[string]any{"v": 1, "id": "pair", "method": "pairViewingKey", "params": map[string]string{"account": owner.Hex(), "recipient": base64.StdEncoding.EncodeToString(der)}})
	h, err := nmhost.Inspect(wire)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.api.viewingRequest(h); err == nil {
		t.Fatal("accepted unshared account")
	}
	c.api.enrollment = map[string]bool{owner.Hex(): true}
	p, err := c.api.viewingRequest(h)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	if p.request.Viewing[1].Value != fmt.Sprintf("%X %X %X", sum[:2], sum[2:4], sum[4:6]) {
		t.Fatal("pairing code mismatch")
	}
	p.ctx = context.Background()
	p.reply = make(chan []byte, 1)
	if err := c.api.enqueue(p); err != nil {
		t.Fatal(err)
	}
	c.call("POST", "/api/approve", Approve{ID: "pair", Digest: strings.Repeat("0", 64), Ticket: p.request.Ticket}, 422, nil)
	select {
	case <-p.reply:
		t.Fatal("released before consent")
	default:
	}
	c.call("POST", "/api/approve", Approve{ID: "pair", Digest: p.request.Digest, Ticket: p.request.Ticket}, 200, nil)
	var response struct {
		Result struct{ Ciphertext, MetaAddress string }
	}
	if err := json.Unmarshal(<-p.reply, &response); err != nil {
		t.Fatal(err)
	}
	sealed, err := base64.StdEncoding.DecodeString(response.Result.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	label := []byte("stealthvault/viewing/v1/pair/" + strings.ToLower(owner.Hex()) + "/" + response.Result.MetaAddress)
	plain, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, recipient, sealed, label)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(plain)
	key, err := ethcrypto.ToECDSA(plain)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(key.D.Bits())
	if hex.EncodeToString(ethcrypto.CompressPubkey(&key.PublicKey)) != response.Result.MetaAddress[len("st:eth:0x")+66:] {
		t.Fatal("incorrect viewing key")
	}
	delete(c.api.enrollment, owner.Hex())
	if _, err = c.api.releaseViewing(p); err == nil {
		t.Fatal("released after permission was withdrawn")
	}
}
