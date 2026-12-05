package signer

import (
	"bytes"
	"fmt"
	"math/big"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

var announcer = common.HexToAddress("0x55649E01B5Df198D18D95b5cc5051630cfD45564")
var announceSelector = crypto.Keccak256([]byte("announce(uint256,address,bytes,bytes)"))[:4]

type paymentReview struct {
	Step, Count           int
	TransferData          []byte
	Recipient             common.Address
	Token                 *common.Address
	Amount, Funding, Fees *big.Int
}

func (p *paymentReview) action() string {
	switch {
	case p.Step == p.Count-1:
		return "Publish payment announcement"
	case p.Token == nil:
		return "Send ETH"
	case p.Step == 0:
		return "Fund recipient network fees"
	default:
		return "Send token"
	}
}

func (p *paymentReview) amountText() string {
	switch {
	case p.Token == nil:
		return FormatUnits(p.Amount, 18) + " ETH"
	case *p.Token == sepoliaUSDC:
		return FormatUnits(p.Amount, 6) + " USDC"
	default:
		return p.Amount.String() + " raw units of UNKNOWN TOKEN " + p.Token.Hex()
	}
}

// Check the entire ordered payment on every approval. Only params.tx gets signed.
func (r *Review) checkPayment(params *envelope.SignTransactionParams) error {
	fail := func(reason string) error { return fmt.Errorf("%w: stealth payment: %s", ErrUnsupported, reason) }
	if len(params.Payment) != 2 && len(params.Payment) != 3 {
		return fail("invalid number of steps")
	}
	p := &paymentReview{Step: -1, Count: len(params.Payment), Fees: new(big.Int)}
	txs := make([]*types.Transaction, p.Count)
	for i, raw := range params.Payment {
		tx, err := decodeUnsigned(raw)
		if err != nil {
			return err
		}
		if tx.ChainId().Uint64() != SepoliaChainID || tx.To() == nil {
			return fail("all steps must use Sepolia and have a destination")
		}
		if errs := checkPolicy(tx, r.Limits); len(errs) > 0 {
			return errs[0]
		}
		if i > 0 && tx.Nonce() <= txs[i-1].Nonce() {
			return fail("step nonces must increase")
		}
		if bytes.Equal(raw, params.Tx) {
			p.Step = i
		}
		p.Fees.Add(p.Fees, new(big.Int).Mul(new(big.Int).SetUint64(tx.Gas()), tx.GasFeeCap()))
		txs[i] = tx
	}
	if p.Step < 0 {
		return fail("the transaction to sign is absent from the payment")
	}
	fund := txs[0]
	p.Recipient = *fund.To()
	if p.Recipient == (common.Address{}) || fund.Value().Sign() <= 0 {
		return fail("invalid ETH funding transfer")
	}
	if len(fund.Data()) != 0 {
		if p.Count != 2 {
			return fail("token gas funding must have empty data")
		}
		key, err := crypto.DecompressPubkey(params.RecipientPublicKey)
		if err != nil || crypto.PubkeyToAddress(*key) != p.Recipient {
			return fail("ETH transaction data requires the public key of the funded address")
		}
		p.TransferData = fund.Data()
	} else if len(params.RecipientPublicKey) != 0 {
		return fail("unexpected recipient public key on plain funding")
	}
	p.Funding = fund.Value()
	p.Amount = fund.Value()
	if p.Count == 3 {
		token := txs[1]
		data := token.Data()
		if *token.To() == (common.Address{}) || token.Value().Sign() != 0 || len(data) != 68 || !bytes.Equal(data[:4], transferSelector) || !bytes.Equal(data[4:36], common.LeftPadBytes(p.Recipient.Bytes(), 32)) {
			return fail("token transfer must pay the funded one-time address")
		}
		p.Token = token.To()
		p.Amount = new(big.Int).SetBytes(data[36:])
		if p.Amount.Sign() <= 0 {
			return fail("zero token amount")
		}
	}
	notice := txs[p.Count-1]
	if *notice.To() != announcer || notice.Value().Sign() != 0 || !p.matchesAnnouncement(notice.Data()) {
		return fail("announcement must match the recipient, asset and amount of the transfer")
	}
	r.Payment = p
	return nil
}

// Rebuild the canonical scheme-1 ABI encoding including dynamic offsets, lengths
// and zero padding. Only the compressed curve point and view tag come from the notice.
func (p *paymentReview) matchesAnnouncement(data []byte) bool {
	if len(data) != 324 {
		return false
	}
	if _, err := crypto.DecompressPubkey(data[164:197]); err != nil {
		return false
	}
	want := make([]byte, 324)
	copy(want, announceSelector)
	want[35] = 1
	copy(want[48:68], p.Recipient.Bytes())
	want[99], want[131] = 128, 224
	want[163], want[259] = 33, 57
	copy(want[164:197], data[164:197])
	want[260] = data[260]
	if p.Token == nil {
		copy(want[261:285], bytes.Repeat([]byte{0xee}, 24))
	} else {
		copy(want[261:265], transferSelector)
		copy(want[265:285], p.Token.Bytes())
	}
	p.Amount.FillBytes(want[285:317])
	return bytes.Equal(data, want)
}

func (p *paymentReview) Groupable() bool {
	return len(p.TransferData) == 0 && (p.Token == nil || *p.Token == sepoliaUSDC)
}

func (p *paymentReview) AmountText() string { return p.amountText() }
