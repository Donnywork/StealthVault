// Command svault is StealthVault: a standalone, offline Ethereum signing vault.
//
// It keeps keys in an encrypted local keystore, decodes signing request
// envelopes produced by WalletChan, shows an independent review, and signs
// only after explicit approval on the terminal. It has no network code.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/tty"
	"github.com/Donnywork/localvault/internal/vaultlock"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/term"
)

const version = "0.0.5-sa1"

// progName is the command name shown in usage, errors and version output.
const progName = "svault"

// Exit codes.
const (
	exitOK        = 0
	exitError     = 1
	exitUsage     = 2
	exitRejected  = 3   // user rejected, or request refused by policy
	exitInterrupt = 130 // Ctrl-C, Ctrl-D or a termination signal
)

const interruptedMsg = "\nInterrupted. No signed response was written."
const sessionInterruptedMsg = "\nInterrupted. Vault session closed."
const transactionRecovery = " Reopen Transaction history before signing again."

// errRejected marks outcomes that produced no signature on purpose.
var errRejected = errors.New("rejected")

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		printUsage(os.Stderr)
		return exitUsage
	}
	name, rest := args[0], args[1:]
	switch name {
	case "help", "-h", "-help", "--help":
		if len(rest) == 0 {
			printUsage(os.Stdout)
			return exitOK
		}
		if len(rest) != 1 {
			fmt.Fprintln(os.Stderr, "Usage: "+progName+" help [COMMAND]")
			return exitUsage
		}
		name, rest = rest[0], []string{"--help"}
	case "-version", "--version":
		name = "version"
	}
	cmd, ok := findCommand(name)
	if !ok {
		fmt.Fprintf(os.Stderr, "%s: unknown command %q\n\n", progName, name)
		printUsage(os.Stderr)
		return exitUsage
	}
	err := cmd.run(rest)
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.Is(err, tty.ErrInterrupted):
		switch name {
		case "tui":
			fmt.Fprintln(os.Stderr, sessionInterruptedMsg)
		default:
			fmt.Fprintln(os.Stderr, interruptedMsg)
		}
		return exitInterrupt
	case err == errUsage: // flag already printed the diagnostic and usage
		return exitUsage
	case errors.Is(err, errUsage):
		fmt.Fprintf(os.Stderr, "%s %s: %v\n", progName, name, err)
		return exitUsage
	case errors.Is(err, errRejected), errors.Is(err, signer.ErrUnsupported), errors.Is(err, signer.ErrInvalid):
		fmt.Fprintf(os.Stderr, "%s %s: %v\nNo signature was produced.\n", progName, name, err)
		return exitRejected
	default:
		fmt.Fprintf(os.Stderr, "%s %s: %v\n", progName, name, err)
		return exitError
	}
}

var errUsage = errors.New("usage")

func usageErr(msg string) error {
	return fmt.Errorf("%w: %s", errUsage, msg)
}

// Standalone inspect never resolves a vault or reads SVAULT_FILE.
func commonFlags(name string, args []string, extra func(*flag.FlagSet)) (*keystore.Store, []string, error) {
	fs := commandFlags(name)
	var path string
	fs.Func("vault", "use vault `FILE`", func(value string) error {
		if value == "" {
			return errors.New("expected a vault filename")
		}
		path = value
		return nil
	})
	if extra != nil {
		extra(fs)
	}
	if err := parseFlags(fs, args); err != nil {
		return nil, nil, err
	}
	if path == "" {
		if name == "inspect" {
			return nil, fs.Args(), nil
		}
		d, err := keystore.DefaultFile()
		if err != nil {
			return nil, nil, err
		}
		path = d
	}
	full, err := vaultlock.Resolve(path)
	if err != nil {
		return nil, nil, err
	}
	return &keystore.Store{File: full}, fs.Args(), nil
}

// openTTY opens the terminal and restores it if the process is interrupted
// (for example Ctrl-C while echo is disabled for a password).
func openTTY() (*tty.TTY, func() error, error) {
	return openTerminal(interruptedMsg, nil, nil)
}

// For CLI signing, the signal handler and the publisher share one decision.
// The winner owns the exit outcome through terminal cleanup.
func openTerminal(interruptMessage string, transaction *atomic.Bool, claimOutcome func() bool, extraSignals ...os.Signal) (*tty.TTY, func() error, error) {
	t, err := tty.Open()
	if err != nil {
		return nil, nil, err
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, append([]os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}, extraSignals...)...)
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-sigs:
			if claimOutcome != nil && !claimOutcome() {
				return
			}
			t.Close()
			if transaction != nil && transaction.Load() {
				interruptMessage += transactionRecovery
			}
			fmt.Fprintln(os.Stderr, interruptMessage)
			os.Exit(exitInterrupt)
		case <-done:
		}
	}()
	return t, func() error {
		err := t.Close()
		signal.Stop(sigs)
		close(done)
		<-stopped
		return err
	}, nil
}

// newPassword asks for a new password twice.
func newPassword(t *tty.TTY, what string) (string, error) {
	t.Printf("Choose a %s of at least %d characters.\n", what, keystore.MinPasswordLength)
	pw, err := t.ReadPassword("New " + what + ": ")
	if err != nil {
		return "", err
	}
	if len(pw) < keystore.MinPasswordLength {
		return "", fmt.Errorf("%s must be at least %d characters", what, keystore.MinPasswordLength)
	}
	pw2, err := t.ReadPassword("Repeat " + what + ": ")
	if err != nil {
		return "", err
	}
	if pw != pw2 {
		return "", errors.New("passwords do not match")
	}
	return pw, nil
}

func promptUnlock(t *tty.TTY, l *keystore.Locked) (*keystore.Vault, error) {
	if err := t.Printf("Vault: %q\n", l.Path()); err != nil {
		return nil, err
	}
	var pw string
	var err error
	if l.Exists() {
		pw, err = t.ReadPassword("Vault password: ")
	} else {
		pw, err = newPassword(t, "vault password")
	}
	if err != nil {
		return nil, err
	}
	return l.Unlock(pw)
}
func withVault(st *keystore.Store, create bool, action func(*tty.TTY, *keystore.Vault) error) error {
	l, err := st.Acquire(create)
	if err != nil {
		return err
	}
	defer l.Close()
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	v, err := promptUnlock(t, l)
	if err != nil {
		return err
	}
	defer v.Close()
	return action(t, v)
}
func cmdNew(args []string) error {
	st, rest, err := commonFlags("new", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return usageErr("new takes no arguments")
	}
	return withVault(st, true, func(t *tty.TTY, v *keystore.Vault) error {
		addr, err := v.NewKey()
		if err != nil {
			return err
		}
		if err = t.Printf("Copy the full vault file %q to back up this account.\n", v.Path()); err != nil {
			return err
		}
		_, err = fmt.Println(addr.Hex())
		return err
	})
}
func cmdAccounts(args []string) error {
	st, rest, err := commonFlags("accounts", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return usageErr("accounts takes no arguments")
	}
	err = withVault(st, false, func(t *tty.TTY, v *keystore.Vault) error {
		for _, a := range v.Accounts() {
			fmt.Println(a.Hex())
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "No vault at %q. Create one with %s\n", st.File, vaultCommand("new", st.File))
		return nil
	}
	return err
}

// readRequest reads and parses a request envelope from a file, piped stdin,
// or an interactive paste on the terminal.
func readRequest(rest []string, t *tty.TTY) (*envelope.Request, *envelope.PersonalMessage, error) {
	if len(rest) > 1 {
		return nil, nil, usageErr("expected at most one FILE argument")
	}
	var data []byte
	var err error
	switch {
	case len(rest) == 1 && rest[0] != "-":
		var f *os.File
		if f, err = os.Open(rest[0]); err != nil {
			return nil, nil, err
		}
		data, err = envelope.ReadAll(f)
		f.Close()
	case !term.IsTerminal(int(os.Stdin.Fd())):
		data, err = envelope.ReadAll(os.Stdin)
	default:
		if t == nil {
			var closeTTY func() error
			t, closeTTY, err = openTTY()
			if err != nil {
				return nil, nil, err
			}
			defer closeTTY()
		}
		data, err = t.ReadPaste("Paste the request envelope and press Enter:", envelope.MaxSize, false)
	}
	if errors.Is(err, envelope.ErrTooLarge) || errors.Is(err, tty.ErrRefused) {
		return nil, nil, fmt.Errorf("%w: %v", signer.ErrInvalid, err)
	}
	if err != nil {
		return nil, nil, err
	}
	req, msg, err := envelope.ParseSigningInput(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", signer.ErrInvalid, err)
	}
	return req, msg, nil
}

func cmdInspect(args []string) error {
	st, rest, err := commonFlags("inspect", args, nil)
	if err != nil {
		return err
	}
	req, msg, err := readRequest(rest, nil)
	if err != nil {
		return err
	}
	inspect := func(v *keystore.Vault) error {
		lim := signer.DefaultLimits()
		if v == nil {
			fmt.Println("Limits from built-in defaults.")
		} else {
			lim = v.Limits()
			fmt.Printf("Limits stored in %q.\n", v.Path())
		}
		if msg != nil {
			fmt.Print(messageReview(msg))
			fmt.Println("Inspection only. Nothing was signed.")
			return nil
		}
		p, err := signer.Prepare(req, lim)
		if err != nil {
			return err
		}
		if v != nil && p.RequiresProfile() && p.Refused() == nil {
			if err := p.CheckProfile(vaultProfileVerifier{v}); err != nil {
				return err
			}
		}
		fmt.Printf("Request id: %s\n", p.ID)
		fmt.Print(p.Review.Format())
		if err := p.Refused(); err != nil {
			return err
		}
		fmt.Println("Inspection only. Nothing was signed.")
		return nil
	}

	if st == nil {
		return inspect(nil)
	}
	return withVault(st, false, func(_ *tty.TTY, v *keystore.Vault) error { return inspect(v) })
}
func cmdSign(args []string) error {
	var outPath string
	st, rest, err := commonFlags("sign", args, func(fs *flag.FlagSet) {
		fs.StringVar(&outPath, "o", "", "write the response envelope to a new `FILE` instead of stdout")
	})
	if err != nil {
		return err
	}
	if outPath != "" {
		outPath, err = vaultlock.CheckOutput(outPath)
		if err != nil {
			return err
		}
	}
	// A named input or invalid argument list can be checked without a terminal.
	// Keep one terminal and signal handler throughout interactive paste and approval.
	var req *envelope.Request
	var msg *envelope.PersonalMessage
	if len(rest) > 0 && (rest[0] != "-" || len(rest) > 1) {
		req, msg, err = readRequest(rest, nil)
		if err != nil {
			return err
		}
	}
	l, err := st.Acquire(false)
	if err != nil {
		return err
	}
	defer l.Close()
	var decided, transaction atomic.Bool
	claimOutcome := func() bool { return decided.CompareAndSwap(false, true) }
	t, closeTTY, err := openTerminal(interruptedMsg, &transaction, claimOutcome)
	if err != nil {
		return err
	}
	defer closeTTY()

	if req == nil && msg == nil {
		req, msg, err = readRequest(rest, t)
		if err != nil {
			return err
		}
	}
	v, err := promptUnlock(t, l)
	if err != nil {
		return err
	}
	defer v.Close()
	if msg != nil {
		out, err := approvePersonalMessage(t, v, msg)
		if err != nil {
			return err
		}
		if !claimOutcome() {
			return tty.ErrInterrupted
		}
		out = append(out, '\n')
		if outPath != "" {
			_, err = vaultlock.WriteOutput(outPath, out)
		} else {
			_, err = os.Stdout.Write(out)
		}
		return err
	}
	p, err := signer.Prepare(req, v.Limits())
	if err != nil {
		return err
	}
	if err := reviewForSigning(t, v, p); err != nil {
		return err
	}
	transaction.Store(true)
	resp, err := signApproved(v, p)
	if err != nil {
		return err
	}
	if decided.Load() {
		return tty.ErrInterrupted
	}
	out, _, err := recordSigned(v, req, p.Review, resp)
	if err != nil {
		return err
	}

	if outPath == "" {
		// A downstream reader can close before the response arrives. Receive
		// SIGPIPE so Write returns EPIPE and we can report the stored response.
		brokenPipe := make(chan os.Signal, 1)
		signal.Notify(brokenPipe, syscall.SIGPIPE)
		defer signal.Stop(brokenPipe)
		if term.IsTerminal(int(os.Stdout.Fd())) {
			if err := t.Printf("Response envelope (copy it into WalletChan):\n"); err != nil {
				return storedResponseError(resp, err)
			}
		}
	}
	// A signal may win throughout the history commit. Only the actual
	// output operation takes ownership of the outcome, through cleanup.
	if !claimOutcome() {
		return tty.ErrInterrupted
	}
	if outPath != "" {
		if _, err := vaultlock.WriteOutput(outPath, out); err != nil {
			return storedResponseError(resp, err)
		}
		t.Printf("Signed. Transaction hash %s\nResponse envelope written to %q\n", resp.Result.Hash, outPath)
	} else {
		if _, err := os.Stdout.Write(out); err != nil {
			return storedResponseError(resp, err)
		}
		if term.IsTerminal(int(os.Stdout.Fd())) {
			t.Printf("\n")
		}
		t.Printf("Signed. Transaction hash %s\n", resp.Result.Hash)
	}
	return nil
}

func cmdExport(args []string) error {
	var format string
	st, rest, err := commonFlags("export", args, func(fs *flag.FlagSet) {
		fs.StringVar(&format, "format", keystore.FormatLocalVault, "`localvault` (scrypt + AES-256-GCM) or v3 (standard keystore, AES-128)")
	})
	if err != nil {
		return err
	}
	if len(rest) != 2 || !common.IsHexAddress(rest[0]) {
		return usageErr("export takes an ADDRESS and a FILE")
	}
	if format != keystore.FormatLocalVault && format != keystore.FormatV3 {
		return usageErr("-format must be localvault or v3")
	}
	addr, out := common.HexToAddress(rest[0]), rest[1]
	out, err = vaultlock.CheckOutput(out)
	if err != nil {
		return err
	}
	return withVault(st, false, func(t *tty.TTY, v *keystore.Vault) error {
		if !v.Has(addr) {
			return fmt.Errorf("%w: %s", keystore.ErrNotFound, addr.Hex())
		}
		t.Printf("Single-key export saves the account key only. Copy the full vault file to include its stealth profile.\nThe exported file is protected by its own password.\n")
		epw, err := newPassword(t, "export password")
		if err != nil {
			return err
		}
		data, err := v.Export(addr, format, epw)
		if err != nil {
			return err
		}
		if _, err := vaultlock.WriteOutput(out, data); err != nil {
			return err
		}
		t.Printf("Exported %s to %q (%s format).\n", addr.Hex(), out, format)
		t.Printf("Anyone with this file and its password controls the key; store it safely.\n")
		return nil
	})
}

func cmdVerify(args []string) error {
	fs := commandFlags("verify")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return usageErr("verify takes exactly one vault FILE")
	}
	return withVault(&keystore.Store{File: fs.Arg(0)}, false, func(t *tty.TTY, v *keystore.Vault) error {
		if err := v.Verify(); err != nil {
			return err
		}
		return t.Printf("Verified %q (%d accounts, %d transaction records).\n", v.Path(), len(v.Accounts()), v.HistoryCount())
	})
}

func cmdImport(args []string) error {
	st, rest, err := commonFlags("import", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return usageErr("import takes exactly one FILE")
	}
	source, err := keystore.InspectKey(rest[0])
	if err != nil {
		return err
	}
	l, err := st.Acquire(true)
	if err != nil {
		return err
	}
	defer l.Close()
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	pw, err := t.ReadPassword("Key export password: ")
	if err != nil {
		return err
	}
	key, err := source.Decrypt(pw)
	if err != nil {
		return err
	}
	defer keystore.Wipe(key)
	v, err := promptUnlock(t, l)
	if err != nil {
		return err
	}
	defer v.Close()
	if err := v.Import(key); err != nil {
		return err
	}
	fmt.Printf("Imported %s\n", crypto.PubkeyToAddress(key.PublicKey).Hex())
	return t.Printf("Copy the full vault file %q to back up this account.\n", v.Path())
}
