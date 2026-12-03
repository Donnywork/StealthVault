package history

import (
	"math/big"
	"testing"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func signedEntry(t *testing.T) Entry {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	addr := crypto.PubkeyToAddress(key.PublicKey)
	raw, err := signer.EncodeUnsigned(types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(signer.SepoliaChainID), Gas: 21000, To: &addr, GasFeeCap: big.NewInt(100), GasTipCap: big.NewInt(1), Value: big.NewInt(7)}))
	if err != nil {
		t.Fatal(err)
	}
	req := &envelope.Request{V: 1, ID: "sample", Method: envelope.MethodSignTransaction, Params: &envelope.SignTransactionParams{ChainID: signer.SepoliaChainID, From: addr.Hex(), Tx: raw}}
	lim := signer.DefaultLimits()
	p, err := signer.Prepare(req, lim)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := signer.Sign(p, key)
	if err != nil {
		t.Fatal(err)
	}
	in, err := envelope.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := envelope.Encode(resp)
	if err != nil {
		t.Fatal(err)
	}
	return Entry{SignedAt: time.Now().UTC(), Request: in, Limits: lim, Response: out}
}

func TestHistoricalResponse(t *testing.T) {
	e := signedEntry(t)
	if err := e.Decode(); err != nil {
		t.Fatal(err)
	}
	e.SignedAt = time.Time{}
	if err := e.Decode(); err == nil {
		t.Fatal("missing timestamp accepted")
	}
	e = signedEntry(t)
	e.Response = signedEntry(t).Response
	if err := e.Decode(); err == nil {
		t.Fatal("wrong sender accepted")
	}
}
