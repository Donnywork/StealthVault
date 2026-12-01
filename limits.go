package main

import (
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"

	"github.com/Donnywork/localvault/internal/config"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/tty"
)

var limitsHelp = fmt.Sprintf(`What the limits mean:
  Gas limit: the maximum gas a transaction may use. A plain ETH transfer to
    another already-funded address without code typically uses %d gas, and
    WalletChan requests %d with its 20%% buffer. Funding a new Sepolia
    address for the first time costs extra gas to create its account.
    A recipient running code may also need a higher limit.
  Max fee per gas: the most paid per unit of gas, tip included. You pay
    gas used × (base fee + tip), never more than gas limit × max fee per gas.
    Sepolia fees are usually a few gwei or less.
  The vault refuses any request above your limits. They are a backstop for
  moments when the review is not read carefully, so keep them close to what
  you actually use.
`, signer.TransferGas, signer.BufferedTransferGas)

func cmdConfig(args []string) error {
	st, rest, err := commonFlags("config", args, nil)
	if err != nil {
		return err
	}
	switch {
	case len(rest) == 0:
		text, err := describeConfig(st.Dir)
		if err != nil {
			return err
		}
		fmt.Print(text)
		fmt.Printf("To change a limit, run %s set maxGas 150000\n", vaultCommand("config", st.Dir))
		return nil
	case len(rest) == 3 && rest[0] == "set":
		return changeLimit(nil, st.Dir, rest[1], rest[2])
	default:
		return usageErr("use config, or config set KEY VALUE")
	}
}

// describeConfig shows the limits that the next request is checked against,
// how they compare with the recommended values, and what they mean.
func describeConfig(dir string) (string, error) {
	lim, err := config.Load(dir)
	if err != nil {
		return "", err
	}
	rec := signer.DefaultLimits()
	path := config.Path(dir)
	source := "not present; using defaults"
	if _, err := os.Lstat(path); err == nil {
		source = "loaded"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Settings file: %q (%s)\n\n", path, source)
	fmt.Fprintf(&b, "  %-18s %-10s %s\n", "Setting", "Current", "Recommended")
	for _, key := range []string{"maxGas", "maxFeePerGasGwei"} {
		fmt.Fprintf(&b, "  %-18s %-10s %s\n", key, limitValue(lim, key), limitValue(rec, key))
	}
	fmt.Fprintf(&b, "\nWorst-case network fee per transaction: %s ETH (maxGas × max fee per gas).\n", worstFee(lim))
	for _, w := range limitWarnings(lim) {
		fmt.Fprintf(&b, "WARNING: %s\n", w)
	}
	b.WriteString("\n" + limitsHelp)
	return b.String(), nil
}

// changeLimit explains a change, shows its effect and saves it only after
// the user types a fresh approval code on the terminal.
func changeLimit(t *tty.TTY, dir, key, text string) error {
	v, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return fmt.Errorf("%s must be a whole number", key)
	}
	cur, err := config.Load(dir)
	if err != nil {
		return err
	}
	next, err := config.Apply(cur, key, v)
	if err != nil {
		return err
	}
	if err := config.CheckWritable(dir); err != nil {
		return err
	}
	if t == nil {
		var closeTTY func() error
		t, closeTTY, err = openTTY()
		if err != nil {
			return err
		}
		defer closeTTY()
	}
	rec := signer.DefaultLimits()
	if err := t.Printf("\n%s\nChange %s from %s to %s (recommended: %s).\nWorst-case network fee per transaction: %s ETH, then %s ETH.\n",
		limitsHelp, key, limitValue(cur, key), limitValue(next, key), limitValue(rec, key), worstFee(cur), worstFee(next)); err != nil {
		return err
	}
	for _, w := range limitWarnings(next) {
		if err := t.Printf("WARNING: %s\n", w); err != nil {
			return err
		}
	}
	ok, err := t.ConfirmCode("change this limit")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w by user; limits unchanged", errRejected)
	}
	if err := config.Set(dir, cur, key, v); err != nil {
		return err
	}
	return t.Printf("Saved %q. The new limit applies from the next request.\n", config.Path(dir))
}

// limitWarnings explains limits that are outside the recommended range.
func limitWarnings(lim signer.Limits) []string {
	rec := signer.DefaultLimits()
	var w []string
	if lim.MaxGas < signer.BufferedTransferGas {
		w = append(w, fmt.Sprintf("maxGas is below %d, so WalletChan's normal transfers will be refused.", signer.BufferedTransferGas))
	}
	if lim.MaxGas > rec.MaxGas {
		w = append(w, fmt.Sprintf("maxGas is above the recommended %d. Recipients that run code can use up to %d gas without a refusal. Lower it again once you no longer need it.", rec.MaxGas, lim.MaxGas))
	}
	if lim.MaxFeePerGas.Cmp(rec.MaxFeePerGas) > 0 {
		w = append(w, fmt.Sprintf("maxFeePerGasGwei is above the recommended %s. A compromised or faulty wallet could set fees up to this value, and you would pay them.", limitValue(rec, "maxFeePerGasGwei")))
	}
	return w
}

func limitValue(lim signer.Limits, key string) string {
	if key == "maxGas" {
		return strconv.FormatUint(lim.MaxGas, 10)
	}
	return signer.FormatUnits(lim.MaxFeePerGas, 9)
}

func worstFee(lim signer.Limits) string {
	return signer.FormatUnits(new(big.Int).Mul(new(big.Int).SetUint64(lim.MaxGas), lim.MaxFeePerGas), 18)
}
