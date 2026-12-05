// Command lvtool is a development helper for LocalVault. It plays the
// WalletChan side of the envelope exchange until M1 exists: it builds
// unsigned signTransaction request envelopes and verifies response
// envelopes with the §3 rules. It never touches keys and is not part of the
// vault binary.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/signer"
)

const usage = `lvtool - StealthVault development helper (plays the browser wallet side)

Usage:
  lvtool request -from ADDR -to ADDR -value ETH -nonce N [-max-fee GWEI] [-tip GWEI] [-gas N] [-chain ID]
      Print an unsigned signTransaction request envelope.
  lvtool verify REQUEST_FILE RESPONSE_FILE
      Verify a response against its request (§3 rules) and decode the signed transaction.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "request":
		err = cmdRequest(os.Args[2:])
	case "verify":
		err = cmdVerify(os.Args[2:])
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lvtool:", err)
		os.Exit(1)
	}
}

func cmdRequest(args []string) error {
	fs := flag.NewFlagSet("request", flag.ContinueOnError)
	from := fs.String("from", "", "sender address (a vault account)")
	to := fs.String("to", "", "recipient address")
	value := fs.String("value", "", "amount in ETH, e.g. 0.01")
	nonce := fs.Uint64("nonce", 0, "sender nonce")
	maxFee := fs.String("max-fee", "30", "maxFeePerGas in gwei")
	tip := fs.String("tip", "1.5", "maxPriorityFeePerGas in gwei")
	gas := fs.Uint64("gas", signer.TransferGas, "gas limit")
	chain := fs.Uint64("chain", signer.SepoliaChainID, "chain ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !common.IsHexAddress(*from) || !common.IsHexAddress(*to) || *value == "" {
		return errors.New("-from, -to and -value are required")
	}
	wei, err := parseUnits(*value, 18)
	if err != nil {
		return fmt.Errorf("-value: %w", err)
	}
	feeCap, err := parseUnits(*maxFee, 9)
	if err != nil {
		return fmt.Errorf("-max-fee: %w", err)
	}
	tipCap, err := parseUnits(*tip, 9)
	if err != nil {
		return fmt.Errorf("-tip: %w", err)
	}
	toAddr := common.HexToAddress(*to)
	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID:   new(big.Int).SetUint64(*chain),
		Nonce:     *nonce,
		GasTipCap: tipCap,
		GasFeeCap: feeCap,
		Gas:       *gas,
		To:        &toAddr,
		Value:     wei,
	})
	raw, err := signer.EncodeUnsigned(tx)
	if err != nil {
		return err
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	out, err := envelope.Encode(&envelope.Request{
		V:      envelope.Version,
		ID:     hex.EncodeToString(id),
		Method: envelope.MethodSignTransaction,
		Params: &envelope.SignTransactionParams{ChainID: *chain, From: common.HexToAddress(*from).Hex(), Tx: raw},
	})
	if err != nil {
		return err
	}
	fmt.Println(string(out))
	return nil
}

func cmdVerify(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: lvtool verify REQUEST_FILE RESPONSE_FILE")
	}
	reqData, err := readFile(args[0])
	if err != nil {
		return err
	}
	respData, err := readFile(args[1])
	if err != nil {
		return err
	}
	req, err := envelope.ParseRequest(reqData)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	resp, err := envelope.ParseResponse(respData)
	if err != nil {
		return fmt.Errorf("response: %w", err)
	}
	tx, err := signer.VerifyResponse(req, resp)
	if err != nil {
		return fmt.Errorf("REJECT: %w", err)
	}
	to := "(contract creation)"
	if tx.To() != nil {
		to = tx.To().Hex()
	}
	v, r, s := tx.RawSignatureValues()
	fmt.Println("OK: response matches request, sender and hash")
	fmt.Printf("  hash        %s\n  chainId     %s\n  from        %s\n  to          %s\n  value       %s ETH\n  nonce       %d\n  gas         %d\n  maxFee      %s gwei\n  maxPriority %s gwei\n  data        %d bytes\n  v,r,s       %s, 0x%x, 0x%x\n",
		tx.Hash().Hex(), tx.ChainId(), req.Params.From, to, signer.FormatUnits(tx.Value(), 18), tx.Nonce(), tx.Gas(),
		signer.FormatUnits(tx.GasFeeCap(), 9), signer.FormatUnits(tx.GasTipCap(), 9), len(tx.Data()), v, r, s)
	fmt.Println("StealthVault Wallet must still re-check chain and nonce before broadcasting.")
	return nil
}

func readFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return envelope.ReadAll(f)
}

// parseUnits parses a non-negative decimal string such as "0.015" into an
// integer amount of 10^-decimals units. Excess precision is an error.
func parseUnits(s string, decimals int) (*big.Int, error) {
	intPart, frac, _ := strings.Cut(s, ".")
	if intPart == "" && frac == "" {
		return nil, errors.New("empty amount")
	}
	if strings.Trim(intPart+frac, "0123456789") != "" {
		return nil, errors.New("amount must be a non-negative decimal number")
	}
	if len(frac) > decimals {
		return nil, errors.New("amount has too many decimal places")
	}
	v, _ := new(big.Int).SetString(intPart+frac+strings.Repeat("0", decimals-len(frac)), 10)
	return v, nil
}
