package signer

import (
	"bytes"
	"crypto/ecdsa"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Donnywork/localvault/internal/envelope"
)

// Sign signs a prepared, user-approved transaction that the policy allows and returns the success
// response envelope. The result is verified with the same checks WalletChan
// applies (verifySigned) before it is returned.
func Sign(p *Prepared, key *ecdsa.PrivateKey) (*envelope.Response, error) {
	if err := p.Refused(); err != nil {
		return nil, err
	}
	if p.RequiresProfile() && !p.profileVerified {
		return nil, errors.New("the unlocked vault must verify the stealth profile before signing")
	}
	if crypto.PubkeyToAddress(key.PublicKey) != p.From {
		return nil, errors.New("key does not belong to the requested from address")
	}
	signed, err := types.SignTx(p.Tx, types.NewLondonSigner(p.Tx.ChainId()), key)
	if err != nil {
		return nil, fmt.Errorf("signing failed: %w", err)
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		return nil, err
	}
	hash := signed.Hash()
	if _, err := verifySigned(p.Unsigned, p.From, raw, hash[:]); err != nil {
		return nil, fmt.Errorf("self-check of signed transaction failed: %w", err)
	}
	return &envelope.Response{
		V:      envelope.Version,
		ID:     p.ID,
		Result: &envelope.SignTransactionResult{SignedTx: raw, Hash: hash[:]},
	}, nil
}

// VerifyResponse applies the §3 acceptance rules to a response for req: the
// ids match, the unsigned part of signedTx is byte-identical to the
// requested tx, the recovered sender is params.from, and hash is the hash
// of signedTx. This is the reference for WalletChan's own verification;
// WalletChan must additionally re-check chain and nonce before broadcasting.
func VerifyResponse(req *envelope.Request, resp *envelope.Response) (*types.Transaction, error) {
	if req.Params == nil {
		return nil, errors.New("request has no params")
	}
	if resp.ID != req.ID {
		return nil, fmt.Errorf("response id %q does not match request id %q", resp.ID, req.ID)
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("vault returned error %q: %q", resp.Error.Code, resp.Error.Message)
	}
	if resp.Result == nil {
		return nil, errors.New("response has no result")
	}
	from, err := parseAddress(req.Params.From)
	if err != nil {
		return nil, err
	}
	return verifySigned(req.Params.Tx, from, resp.Result.SignedTx, resp.Result.Hash)
}

// verifySigned checks a signed transaction against the unsigned bytes that
// were requested and the expected sender.
func verifySigned(unsigned []byte, from common.Address, signedRaw, hash []byte) (*types.Transaction, error) {
	var signed types.Transaction
	if err := signed.UnmarshalBinary(signedRaw); err != nil {
		return nil, fmt.Errorf("cannot decode signed transaction: %w", err)
	}
	if signed.Type() != types.DynamicFeeTxType {
		return nil, fmt.Errorf("signed transaction has type 0x%02x, want 0x02", signed.Type())
	}
	if err := checkChainID(signed.ChainId()); err != nil {
		return nil, err
	}
	reencoded, err := signed.MarshalBinary()
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(reencoded, signedRaw) {
		return nil, errors.New("signed transaction encoding is not canonical")
	}
	unsignedPart, err := EncodeUnsigned(&signed)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(unsignedPart, unsigned) {
		return nil, errors.New("signed transaction does not match the requested transaction")
	}
	sender, err := types.Sender(types.NewLondonSigner(signed.ChainId()), &signed)
	if err != nil {
		return nil, fmt.Errorf("cannot recover sender: %w", err)
	}
	if sender != from {
		return nil, fmt.Errorf("signature recovers to %s, want %s", sender.Hex(), from.Hex())
	}
	if h := signed.Hash(); !bytes.Equal(h[:], hash) {
		return nil, errors.New("hash does not match the signed transaction")
	}
	return &signed, nil
}
