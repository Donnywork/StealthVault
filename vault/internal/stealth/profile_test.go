package stealth

import (
	"bytes"
	"encoding/json"
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestPinnedSDKVectors(t *testing.T) {
	var fixture struct {
		SDK     string
		Vectors []struct {
			SpendingPrivateKey, ViewingPrivateKey, MetaAddress, EphemeralPublicKey, ViewTag, StealthAddress, StealthPrivateKey string
		}
		RejectedScalars []string
	}
	raw, err := os.ReadFile("testdata/sdk_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.SDK != "@scopelift/stealth-address-sdk@1.0.0-beta.5" || len(fixture.Vectors) < 3 || len(fixture.RejectedScalars) < 3 {
		t.Fatal("missing pinned SDK cases")
	}
	for _, v := range fixture.Vectors {
		p, err := Decode(append(hexutil.MustDecode(v.SpendingPrivateKey), hexutil.MustDecode(v.ViewingPrivateKey)...))
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		if hexutil.Encode(p.MetaAddress()) != v.MetaAddress {
			t.Fatal("meta-address differs from SDK")
		}
		ephemeral, tag, addr := hexutil.MustDecode(v.EphemeralPublicKey), hexutil.MustDecode(v.ViewTag)[0], common.HexToAddress(v.StealthAddress)
		ok, err := p.Match(ephemeral, tag, addr)
		if !ok || err != nil {
			t.Fatalf("match %s: %v", addr, err)
		}
		ok, err = p.Match(ephemeral, tag^1, addr)
		if ok || err != nil {
			t.Fatal("wrong tag")
		}
		ok, err = p.Match(ephemeral, tag, common.Address{})
		if ok || err != nil {
			t.Fatal("wrong address")
		}
		key, err := p.Key(ephemeral, addr)
		if err != nil {
			t.Fatal(err)
		}
		if hexutil.Encode(crypto.FromECDSA(key)) != v.StealthPrivateKey {
			t.Fatal("unexpected signing key")
		}
		wipe(key)
		if _, err := p.Key(ephemeral, common.Address{}); err == nil {
			t.Fatal("derived a signing key for wrong address")
		}
		for _, bad := range [][]byte{nil, make([]byte, 33), append([]byte{2}, bytes.Repeat([]byte{0xff}, 32)...)} {
			if _, err := p.Key(bad, addr); err == nil {
				t.Fatal("accepted invalid ephemeral curve point")
			}
		}
	}
	for _, scalar := range fixture.RejectedScalars {
		if validTweak(hexutil.MustDecode(scalar)) {
			t.Fatal("accepted invalid SDK tweak", scalar)
		}
	}
}

func TestInvalidProfileAndCancellation(t *testing.T) {
	if _, err := Decode(make([]byte, 64)); err == nil {
		t.Fatal("accepted zero scalar")
	}
	v := big.NewInt(2).FillBytes(make([]byte, 32))
	if _, err := Decode(append(bytes.Clone(v), v...)); err == nil {
		t.Fatal("accepted equal spending and viewing keys")
	}

	p, err := Decode(append(big.NewInt(1).FillBytes(make([]byte, 32)), v...))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ephemeral := crypto.CompressPubkey(&p.spending.PublicKey)
	hash, err := p.sharedHash(ephemeral)
	if err != nil {
		t.Fatal(err)
	}
	m := new(big.Int).Sub(crypto.S256().Params().N, new(big.Int).SetBytes(hash))
	p2, err := Decode(append(m.FillBytes(make([]byte, 32)), v...))
	if err != nil {
		t.Fatal(err)
	}
	defer p2.Close()
	if _, err := p2.Key(ephemeral, common.Address{}); err == nil {
		t.Fatal("accepted zero signing key")
	}
	if ok, err := p2.Match(ephemeral, hash[0], common.Address{}); ok || err == nil {
		t.Fatal("accepted point at infinity")
	}
}
