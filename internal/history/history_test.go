package history

import (
	"bytes"
	"math/big"
	"testing"
	"time"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/ethereum/go-ethereum/common"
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

func TestHistoryRecoveryAndAuthentication(t *testing.T) {
	dir, key := t.TempDir(), bytes.Repeat([]byte{7}, 32)
	head := Head{}
	binding := Binding{Expected: &head, Owns: func(common.Address) bool { return true }, Save: func(h Head) error { head = h; return nil }}
	s, err := Open(dir, key, true, binding)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	entry := signedEntry(t)
	for range PageSize + 2 {
		if err := s.Append(entry); err != nil {
			t.Fatal(err)
		}
	}
	first, err := s.Page(0)
	if err != nil || len(first) != PageSize+1 || first[0].ID != PageSize+2 {
		t.Fatalf("first page: %d records, %v", len(first), err)
	}
	older, err := s.Page(first[PageSize-1].ID)
	if err != nil || len(older) != 2 || older[0].ID != 2 || !bytes.Equal(older[1].Response, entry.Response) {
		t.Fatalf("older page: %d records, %v", len(older), err)
	}
	if other, err := Open(dir, bytes.Repeat([]byte{8}, 32), true, binding); err == nil {
		other.Close()
		t.Fatal("opened another vault's history for append")
	}
	if _, err := s.db.Exec(`UPDATE signed SET payload=(SELECT payload FROM signed WHERE id=1) WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Page(3); err == nil {
		t.Fatal("accepted a valid ciphertext substituted from another row")
	}
}
