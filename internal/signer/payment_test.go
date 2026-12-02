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
