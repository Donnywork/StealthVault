package signer

import (
	"bytes"
	"crypto/ecdsa"
	"errors"
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rlp"

	"github.com/Donnywork/localvault/internal/envelope"
)

var recipient = common.HexToAddress("0x1111111111111111111111111111111111111111")

func newKey(t *testing.T) (*ecdsa.PrivateKey, common.Address) {
	t.Helper()
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k, crypto.PubkeyToAddress(k.PublicKey)
}

func transferTx() *types.DynamicFeeTx {
	return &types.DynamicFeeTx{
		ChainID:   big.NewInt(SepoliaChainID),
		Nonce:     7,
		GasTipCap: big.NewInt(1_500_000_000),
		GasFeeCap: big.NewInt(30_000_000_000),
		Gas:       21000,
		To:        &recipient,
		Value:     big.NewInt(10_000_000_000_000_000), // 0.01 ETH
	}
}

func unsignedBytes(t *testing.T, inner *types.DynamicFeeTx) []byte {
	t.Helper()
	b, err := EncodeUnsigned(types.NewTx(inner))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func request(from common.Address, chainID uint64, tx []byte) *envelope.Request {
	return &envelope.Request{V: 1, ID: "req1", Method: envelope.MethodSignTransaction,
		Params: &envelope.SignTransactionParams{ChainID: chainID, From: from.Hex(), Tx: tx}}
}

// TestEncodeUnsignedMatchesSigningHash pins our unsigned encoding to the
// go-ethereum signing hash: keccak(unsigned bytes) must be what is signed.
func TestEncodeUnsignedMatchesSigningHash(t *testing.T) {
	tx := types.NewTx(transferTx())
	raw := unsignedBytes(t, transferTx())
	if raw[0] != 0x02 {
		t.Fatalf("type byte %x", raw[0])
	}
	if crypto.Keccak256Hash(raw) != types.NewLondonSigner(big.NewInt(SepoliaChainID)).Hash(tx) {
		t.Fatal("keccak(unsigned) != signing hash")
	}
}

func TestSignAndVerify(t *testing.T) {
	key, from := newKey(t)
	raw := unsignedBytes(t, transferTx())
	req := request(from, SepoliaChainID, raw)

	p, err := Prepare(req, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	r := p.Review
	if r.To == nil || *r.To != recipient || r.Value.String() != "10000000000000000" || r.Nonce != 7 || r.GasLimit != 21000 ||
		r.ChainID != SepoliaChainID || r.From != from || len(r.Warnings) != 0 {
		t.Fatalf("unexpected review: %+v", r)
	}
	if r.MaxNetworkFee.String() != "630000000000000" { // 21000 * 30 gwei
		t.Fatalf("max fee %s", r.MaxNetworkFee)
	}
	text := r.Format()
	for _, want := range []string{"0.01 ETH", recipient.Hex(), "30 gwei", "1.5 gwei", "0.00063 ETH", "chain ID 11155111"} {
		if !strings.Contains(text, want) {
			t.Errorf("review missing %q:\n%s", want, text)
		}
	}

	resp, err := Sign(p, key)
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != req.ID || resp.Error != nil {
		t.Fatalf("bad response %+v", resp)
	}

	// Independently decode the signed transaction and check every field.
	var signed types.Transaction
	if err := signed.UnmarshalBinary(resp.Result.SignedTx); err != nil {
		t.Fatal(err)
	}
	sender, err := types.Sender(types.LatestSignerForChainID(big.NewInt(SepoliaChainID)), &signed)
	if err != nil || sender != from {
		t.Fatalf("sender %s, %v; want %s", sender.Hex(), err, from.Hex())
	}
	want := transferTx()
	if signed.ChainId().Cmp(want.ChainID) != 0 || signed.Nonce() != want.Nonce || signed.GasTipCap().Cmp(want.GasTipCap) != 0 ||
		signed.GasFeeCap().Cmp(want.GasFeeCap) != 0 || signed.Gas() != want.Gas || *signed.To() != *want.To ||
		signed.Value().Cmp(want.Value) != 0 || len(signed.Data()) != 0 || len(signed.AccessList()) != 0 {
		t.Fatal("signed fields differ from request")
	}
	if h := signed.Hash(); !bytes.Equal(h[:], resp.Result.Hash) {
		t.Fatal("hash mismatch")
	}

	// The envelope round-trips and passes the WalletChan-side checks.
	enc, err := envelope.Encode(resp)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := envelope.ParseResponse(enc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyResponse(req, parsed); err != nil {
		t.Fatal(err)
	}
}

func TestSignRejectsWrongKey(t *testing.T) {
	_, from := newKey(t)
	other, _ := newKey(t)
	p, err := Prepare(request(from, SepoliaChainID, unsignedBytes(t, transferTx())), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Sign(p, other); err == nil {
		t.Fatal("signed with a key that does not match from")
	}
}

func TestVerifyResponseRejectsTampering(t *testing.T) {
	key, from := newKey(t)
	otherKey, _ := newKey(t)
	req := request(from, SepoliaChainID, unsignedBytes(t, transferTx()))
	p, err := Prepare(req, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	good, err := Sign(p, key)
	if err != nil {
		t.Fatal(err)
	}

	// A valid signature by the right key over a different transaction.
	changed := transferTx()
	changed.Value = big.NewInt(1)
	differentTx, _ := types.SignNewTx(key, types.NewLondonSigner(big.NewInt(SepoliaChainID)), changed)
	differentRaw, _ := differentTx.MarshalBinary()
	// The requested transaction signed by another key.
	wrongSigner, _ := types.SignNewTx(otherKey, types.NewLondonSigner(big.NewInt(SepoliaChainID)), transferTx())
	wrongSignerRaw, _ := wrongSigner.MarshalBinary()

	cases := map[string]*envelope.Response{
		"id mismatch":      {V: 1, ID: "other", Result: good.Result},
		"different tx":     {V: 1, ID: req.ID, Result: &envelope.SignTransactionResult{SignedTx: differentRaw, Hash: hashOf(differentTx)}},
		"wrong signer":     {V: 1, ID: req.ID, Result: &envelope.SignTransactionResult{SignedTx: wrongSignerRaw, Hash: hashOf(wrongSigner)}},
		"wrong hash":       {V: 1, ID: req.ID, Result: &envelope.SignTransactionResult{SignedTx: good.Result.SignedTx, Hash: make([]byte, 32)}},
		"trailing bytes":   {V: 1, ID: req.ID, Result: &envelope.SignTransactionResult{SignedTx: append(bytes.Clone(good.Result.SignedTx), 0), Hash: good.Result.Hash}},
		"error response":   {V: 1, ID: req.ID, Error: &envelope.Error{Code: "rejected", Message: "no"}},
		"unsigned as sign": {V: 1, ID: req.ID, Result: &envelope.SignTransactionResult{SignedTx: req.Params.Tx, Hash: good.Result.Hash}},
	}
	for name, resp := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := VerifyResponse(req, resp); err == nil {
				t.Fatal("accepted tampered response")
			}
		})
	}
}

func hashOf(tx *types.Transaction) []byte { h := tx.Hash(); return h[:] }

func TestVerifyResponseRejectsZeroChainID(t *testing.T) {
	inner := transferTx()
	inner.ChainID = new(big.Int)
	tx := types.NewTx(inner)
	raw, err := tx.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	req := request(recipient, SepoliaChainID, unsignedBytes(t, inner))
	resp := &envelope.Response{ID: req.ID, Result: &envelope.SignTransactionResult{SignedTx: raw, Hash: hashOf(tx)}}
	if _, err := VerifyResponse(req, resp); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected invalid chain ID, got %v", err)
	}
}

func TestPrepareRejects(t *testing.T) {
	_, from := newKey(t)
	mod := func(f func(*types.DynamicFeeTx)) []byte {
		tx := transferTx()
		f(tx)
		return unsignedBytes(t, tx)
	}
	good := unsignedBytes(t, transferTx())

	legacy, _ := rlp.EncodeToBytes([]any{uint64(0), big.NewInt(1), uint64(21000), recipient, big.NewInt(1), []byte{}})
	accessListTx := append([]byte{0x01}, good[1:]...)
	trailing := append(bytes.Clone(good), 0x00)
	extraField := func() []byte {
		var items []rlp.RawValue
		if err := rlp.DecodeBytes(good[1:], &items); err != nil {
			t.Fatal(err)
		}
		items = append(items, rlp.RawValue{0x80})
		b, _ := rlp.EncodeToBytes(items)
		return append([]byte{0x02}, b...)
	}()
	// Non-canonical: nonce 7 encoded as a 2-byte integer 0x0007.
	nonCanonical := func() []byte {
		var items []rlp.RawValue
		if err := rlp.DecodeBytes(good[1:], &items); err != nil {
			t.Fatal(err)
		}
		items[1] = rlp.RawValue{0x82, 0x00, 0x07}
		b, _ := rlp.EncodeToBytes(items)
		return append([]byte{0x02}, b...)
	}()

	cases := []struct {
		name    string
		from    string
		chainID uint64
		tx      []byte
		want    error
	}{
		{"legacy tx", from.Hex(), SepoliaChainID, legacy, ErrUnsupported},
		{"type 1", from.Hex(), SepoliaChainID, accessListTx, ErrUnsupported},
		{"type 3", from.Hex(), SepoliaChainID, append([]byte{0x03}, good[1:]...), ErrUnsupported},
		{"type 4", from.Hex(), SepoliaChainID, append([]byte{0x04}, good[1:]...), ErrUnsupported},
		{"mainnet", from.Hex(), 1, mod(func(tx *types.DynamicFeeTx) { tx.ChainID = big.NewInt(1) }), ErrUnsupported},
		{"zero transaction chain ID", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.ChainID = new(big.Int) }), ErrInvalid},
		{"params chain differs from tx", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.ChainID = big.NewInt(1) }), ErrInvalid},
		{"calldata", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.Data = []byte{0xa9, 0x05, 0x9c, 0xbb} }), ErrUnsupported},
		{"contract creation", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.To = nil }), ErrUnsupported},
		{"access list", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) {
			tx.AccessList = types.AccessList{{Address: recipient}}
		}), ErrUnsupported},
		{"gas below 21000", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.Gas = 20999 }), ErrInvalid},
		{"gas above maxGas", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.Gas = 300_001 }), ErrUnsupported},
		{"max nonce", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.Nonce = math.MaxUint64 }), ErrInvalid},
		{"fee cap above limit", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) {
			tx.GasFeeCap = new(big.Int).Add(DefaultLimits().MaxFeePerGas, big.NewInt(1))
		}), ErrUnsupported},
		{"tip above fee cap", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.GasTipCap = big.NewInt(31_000_000_000) }), ErrInvalid},
		{"zero fee cap", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.GasFeeCap = big.NewInt(0); tx.GasTipCap = big.NewInt(0) }), ErrInvalid},
		{"value over 256 bits", from.Hex(), SepoliaChainID, mod(func(tx *types.DynamicFeeTx) { tx.Value = new(big.Int).Lsh(big.NewInt(1), 256) }), ErrInvalid},
		{"trailing bytes", from.Hex(), SepoliaChainID, trailing, ErrInvalid},
		{"extra rlp field", from.Hex(), SepoliaChainID, extraField, ErrInvalid},
		{"non-canonical integer", from.Hex(), SepoliaChainID, nonCanonical, ErrInvalid},
		{"truncated", from.Hex(), SepoliaChainID, good[:len(good)-3], ErrInvalid},
		{"type byte only", from.Hex(), SepoliaChainID, []byte{0x02}, ErrInvalid},
		{"bad checksum", badChecksum(from), SepoliaChainID, good, ErrInvalid},
	}
	key, _ := newKey(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := Prepare(requestFrom(c.from, c.chainID, c.tx), DefaultLimits())
			if err == nil {
				// Decoded but refused: still reviewable, never signable.
				if !strings.Contains(p.Review.Format(), "REFUSED: ") {
					t.Fatalf("review does not show the refusal:\n%s", p.Review.Format())
				}
				if _, signErr := Sign(p, key); !errors.Is(signErr, c.want) {
					t.Fatalf("Sign did not refuse: %v", signErr)
				}
				err = p.Refused()
			}
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

// prepareErr returns the decoding error or the first policy refusal.
func prepareErr(req *envelope.Request, lim Limits) error {
	p, err := Prepare(req, lim)
	if err != nil {
		return err
	}
	return p.Refused()
}

// TestRefusedRequestIsReviewable checks that a request above the limits
// shows its full review, including what it would cost.
func TestRefusedRequestIsReviewable(t *testing.T) {
	_, from := newKey(t)
	tx := transferTx()
	tx.Gas = 248_869
	tx.GasFeeCap = big.NewInt(1_254_400_008)
	tx.GasTipCap = big.NewInt(1_254_399_984)
	lim := DefaultLimits()
	lim.MaxGas = 100_000 // A vault created before the default changed.
	p, err := Prepare(request(from, SepoliaChainID, unsignedBytes(t, tx)), lim)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(p.Refused(), ErrUnsupported) || len(p.Review.Refusals) != 1 || len(p.Review.Warnings) != 1 {
		t.Fatalf("refusals %v, warnings %q", p.Review.Refusals, p.Review.Warnings)
	}
	text := p.Review.Format()
	for _, want := range []string{
		"0.000312181275590952 ETH  (gas limit × max fee per gas)",
		"0.010312181275590952 ETH  (amount + max network fee)",
		"WARNING: gas limit 248869 is above the 25200",
		"extra gas to create the account",
		"REFUSED: unsupported request: gas limit 248869 is above your maxGas limit of 100000",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("review missing %q:\n%s", want, text)
		}
	}
}

func TestAddressCaseForms(t *testing.T) {
	_, from := newKey(t)
	good := unsignedBytes(t, transferTx())
	h := from.Hex()
	for _, s := range []string{h, strings.ToLower(h), "0x" + strings.ToUpper(h[2:])} {
		if _, err := Prepare(requestFrom(s, SepoliaChainID, good), DefaultLimits()); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
}

// TestLimits checks WalletChan's normal buffered gas passes, and that the
// user's limits decide what is accepted.
func TestLimits(t *testing.T) {
	_, from := newKey(t)
	tx := transferTx()
	tx.Gas = 25_200 // WalletChan: 21000 estimate + 20% buffer
	if err := prepareErr(request(from, SepoliaChainID, unsignedBytes(t, tx)), DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	tx.Gas = 248_869
	raw := unsignedBytes(t, tx)
	lim := DefaultLimits()
	if lim.MaxGas != 300_000 {
		t.Fatal("unexpected new-vault gas limit", lim.MaxGas)
	}
	if err := prepareErr(request(from, SepoliaChainID, raw), lim); err != nil {
		t.Fatal(err)
	}
	lim.MaxGas = 100_000
	if err := prepareErr(request(from, SepoliaChainID, raw), lim); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("saved ceiling not enforced: %v", err)
	}
	lim = DefaultLimits()
	lim.MaxFeePerGas = big.NewInt(29_000_000_000) // below the tx's 30 gwei
	if err := prepareErr(request(from, SepoliaChainID, raw), lim); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("lowered fee limit accepted 30 gwei: %v", err)
	}
}

func TestReviewWarnings(t *testing.T) {
	_, from := newKey(t)
	tx := transferTx()
	tx.To = &from
	tx.Value = big.NewInt(0)
	p, err := Prepare(request(from, SepoliaChainID, unsignedBytes(t, tx)), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Review.Warnings) != 2 {
		t.Fatalf("warnings: %q", p.Review.Warnings)
	}
}

func TestUnits(t *testing.T) {
	for _, c := range []struct {
		v    string
		dec  int
		want string
	}{
		{"0", 18, "0"}, {"1", 18, "0.000000000000000001"}, {"10000000000000000", 18, "0.01"},
		{"1000000000000000000", 18, "1"}, {"1500000000", 9, "1.5"}, {"123456789012345678901", 18, "123.456789012345678901"},
	} {
		v, _ := new(big.Int).SetString(c.v, 10)
		if got := FormatUnits(v, c.dec); got != c.want {
			t.Errorf("FormatUnits(%s, %d) = %s, want %s", c.v, c.dec, got, c.want)
		}
	}
}

func requestFrom(from string, chainID uint64, tx []byte) *envelope.Request {
	r := request(common.Address{}, chainID, tx)
	r.Params.From = from
	return r
}

// badChecksum flips the case of the first letter in a checksummed address.
func badChecksum(a common.Address) string {
	h := []byte(a.Hex())
	for i := 2; i < len(h); i++ {
		switch {
		case h[i] >= 'a' && h[i] <= 'f':
			h[i] -= 32
			return string(h)
		case h[i] >= 'A' && h[i] <= 'F':
			h[i] += 32
			return string(h)
		}
	}
	panic("address has no letters")
}
