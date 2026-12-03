package signer

import (
	"bytes"
	"encoding/json"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// These requests were encoded by WalletChan's offlinePaymentRequest using SDK vector 1.
func TestWalletChanOrderedPayments(t *testing.T) {
	raw, err := os.ReadFile("testdata/walletchan_payments.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	key, err := crypto.ToECDSA(common.LeftPadBytes([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	for name, fixture := range cases {
		t.Run(name, func(t *testing.T) {
			req, err := envelope.ParseRequest(fixture)
			if err != nil {
				t.Fatal(err)
			}
			for i, raw := range req.Params.Payment {
				req.Params.Tx = raw
				p, err := Prepare(req, DefaultLimits())
				if err != nil {
					t.Fatal(err)
				}
				if r := p.Review; r.Payment.Step != i || !strings.Contains(r.Format(), "Max fees for all steps") || !strings.Contains(r.Format(), name) {
					t.Fatal(r.Format())
				}
				res, err := Sign(p, key)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := VerifyResponse(req, res); err != nil {
					t.Fatal(err)
				}
				if _, err := RecordedReview(req, DefaultLimits(), 0, false); err != nil {
					t.Fatal(err)
				}
			}
			original := req.Params.Payment
			last := len(original) - 1
			tx, err := decodeUnsigned(original[last])
			if err != nil {
				t.Fatal(err)
			}
			for _, offset := range []int{0, 35, 67, 99, 131, 163, 164, 259, 261, 270, 316, 323} {
				data := bytes.Clone(tx.Data())
				data[offset] ^= 0xff
				changed := types.NewTx(&types.DynamicFeeTx{ChainID: tx.ChainId(), Nonce: tx.Nonce(), GasTipCap: tx.GasTipCap(), GasFeeCap: tx.GasFeeCap(), Gas: tx.Gas(), To: tx.To(), Value: big.NewInt(0), Data: data})
				corrupt, err := EncodeUnsigned(changed)
				if err != nil {
					t.Fatal(err)
				}
				req.Params.Payment = append([]envelope.HexBytes(nil), original...)
				req.Params.Payment[last] = corrupt
				for _, selected := range []int{0, last} {
					req.Params.Tx = req.Params.Payment[selected]
					if p, err := Prepare(req, DefaultLimits()); err == nil && p.Refused() == nil {
						t.Fatalf("accepted altered notice at byte %d for step %d", offset, selected)
					}
				}
			}
			req.Params.Payment = nil
			req.Params.Tx = original[last]
			p, err := Prepare(req, DefaultLimits())
			if err != nil || p.Refused() == nil {
				t.Fatal("standalone announcement must be refused")
			}
		})
	}
}

func TestDataOnPrivateETHTransfer(t *testing.T) {
	raw, err := os.ReadFile("testdata/walletchan_payments.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	// Public test vector 1 used to generate the frozen WalletChan requests.
	recipient, err := crypto.HexToECDSA("cd36b55d26196fc0b96312b01dd978fc5e380c8afeab49aae283f0ca6a814ff5")
	if err != nil {
		t.Fatal(err)
	}
	for name, fixture := range cases {
		req, err := envelope.ParseRequest(fixture)
		if err != nil {
			t.Fatal(err)
		}
		fund, err := decodeUnsigned(req.Params.Payment[0])
		if err != nil {
			t.Fatal(err)
		}
		calldata := []byte{0xca, 0xfe}
		withData := types.NewTx(&types.DynamicFeeTx{ChainID: fund.ChainId(), Nonce: fund.Nonce(), GasTipCap: fund.GasTipCap(), GasFeeCap: fund.GasFeeCap(), Gas: fund.Gas(), To: fund.To(), Value: fund.Value(), Data: calldata})
		req.Params.Payment[0], err = EncodeUnsigned(withData)
		if err != nil {
			t.Fatal(err)
		}
		req.Params.RecipientPublicKey = crypto.CompressPubkey(&recipient.PublicKey)
		for _, step := range req.Params.Payment {
			req.Params.Tx = step
			wire, err := json.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := envelope.ParseRequest(wire)
			if name != "ETH" {
				if err == nil {
					t.Fatal("accepted data and a recipient key on token gas funding")
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			p, err := Prepare(parsed, DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			if p.Refused() != nil || !strings.Contains(p.Review.Format(), "0xcafe (2 bytes)") {
				t.Fatal(p.Review.Format())
			}
			key := parsed.Params.RecipientPublicKey
			parsed.Params.RecipientPublicKey = nil
			if _, err := Prepare(parsed, DefaultLimits()); err == nil {
				t.Fatal("accepted missing recipient key")
			}
			key[0] ^= 1
			parsed.Params.RecipientPublicKey = key
			if _, err := Prepare(parsed, DefaultLimits()); err == nil {
				t.Fatal("accepted mismatched recipient key")
			}
		}
	}
}
