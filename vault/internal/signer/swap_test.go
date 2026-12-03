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
	"github.com/ethereum/go-ethereum/common/hexutil"
)

func TestWalletChanSwapEnvelopes(t *testing.T) {
	raw, err := os.ReadFile("testdata/walletchan_swaps.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures map[string]struct {
		From, To common.Address
		Value    string
		Data     hexutil.Bytes
	}
	if err = json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	for name, f := range fixtures {
		t.Run(name, func(t *testing.T) {
			tx := transferTx()
			tx.Value, _ = new(big.Int).SetString(f.Value, 10)
			tx.To = &f.To
			_, owner := newKey(t)
			profile := profileFixture{ephemeral: publicKey(t), derived: f.From, owner: owner}
			prepareCall := func(data []byte) *Prepared {
				tx.Data = data
				req := request(f.From, tx.ChainID.Uint64(), unsignedBytes(t, tx))
				req.Params.Stealth = &envelope.StealthSender{Account: owner.Hex(), EphemeralPubKey: profile.ephemeral}
				p, err := Prepare(req, DefaultLimits())
				if err != nil {
					t.Fatal(err)
				}
				return p
			}
			good := prepareCall(f.Data)
			if err = good.CheckProfile(profile); err != nil {
				t.Fatal(err)
			}
			if good.Review.Swap == nil || !strings.Contains(good.Review.Format(), swapRouter.Hex()) {
				t.Fatal("missing router review")
			}
			foreign := profile
			foreign.derived = common.Address{}
			if good.CheckProfile(foreign) == nil {
				t.Fatal("unowned address accepted")
			}
			different := bytes.Clone(f.Data)
			if name == "approve" {
				different[35] ^= 1
			} else {
				offset := 1
				if name == "sell" {
					offset = 2
				}
				different[4+32*(offset+1)+31] ^= 1
			}
			badCalls := [][]byte{different, append(bytes.Clone(f.Data), 0), f.Data[:len(f.Data)-1]}
			if name == "approve" {
				unlimited := bytes.Clone(f.Data)
				copy(unlimited[36:], bytes.Repeat([]byte{255}, 32))
				badCalls = append(badCalls, unlimited)
			} else {
				zero := bytes.Clone(f.Data)
				offset := 4
				if name == "sell" {
					offset += 32
				}
				clear(zero[offset : offset+32])
				badCalls = append(badCalls, zero)
			}
			for _, data := range badCalls {
				if prepareCall(data).Refused() == nil {
					t.Fatal("accepted substituted terms")
				}
			}
		})
	}
}
