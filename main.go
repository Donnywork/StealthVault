// Command localvault is a standalone, offline Ethereum signing vault.
//
// It keeps keys in an encrypted local keystore, decodes signing request
// envelopes produced by WalletChan, shows an independent review, and signs
// only after explicit approval on the terminal. It has no network code.
package main

import (
	"crypto/ecdsa"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/term"

	"github.com/Donnywork/localvault/internal/config"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/filecheck"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/tty"
)

const version = "0.0.4-sa1"

// Exit codes.
const (
	exitOK        = 0
	exitError     = 1
	exitUsage     = 2
	exitRejected  = 3   // user rejected, or request refused by policy
	exitInterrupt = 130 // Ctrl-C, Ctrl-D or a termination signal
)

const interruptedMsg = "\nInterrupted. No signed response was written."
const signInterruptedMsg = "\nInterrupted. No signed response was written to the output. If you approved the request, check history in the unlocked TUI before signing again."
const sessionInterruptedMsg = "\nInterrupted. Vault session closed. If you approved a request, reopen history before signing again."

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
			fmt.Fprintln(os.Stderr, "Usage: localvault help [COMMAND]")
			return exitUsage
		}
		name, rest = rest[0], []string{"--help"}
	case "-version", "--version":
		name = "version"
	}
	cmd, ok := findCommand(name)
	if !ok {
		fmt.Fprintf(os.Stderr, "localvault: unknown command %q\n\n", name)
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
		case "sign":
			fmt.Fprintln(os.Stderr, signInterruptedMsg)
		default:
			fmt.Fprintln(os.Stderr, interruptedMsg)
		}
		return exitInterrupt
	case err == errUsage: // flag already printed the diagnostic and usage
		return exitUsage
	case errors.Is(err, errUsage):
		fmt.Fprintf(os.Stderr, "localvault %s: %v\n", name, err)
		return exitUsage
	case errors.Is(err, errRejected), errors.Is(err, signer.ErrUnsupported), errors.Is(err, signer.ErrInvalid):
		fmt.Fprintf(os.Stderr, "localvault %s: %v\nNo signature was produced.\n", name, err)
		return exitRejected
	default:
		fmt.Fprintf(os.Stderr, "localvault %s: %v\n", name, err)
		return exitError
	}
}

var errUsage = errors.New("usage")

func usageErr(msg string) error {
	return fmt.Errorf("%w: %s", errUsage, msg)
}

// commonFlags parses -keystore and returns the store and positional args.
func commonFlags(name string, args []string, extra func(*flag.FlagSet)) (*keystore.Store, []string, error) {
	fs := commandFlags(name)
	dir := fs.String("keystore", "", "use vault directory `DIR`")
	if extra != nil {
		extra(fs)
	}
	if err := parseFlags(fs, args); err != nil {
		return nil, nil, err
	}
	if *dir == "" {
		d, err := keystore.DefaultDir()
		if err != nil {
			return nil, nil, err
		}
		*dir = d
	}
	// All file joins inside a store start from its physical directory.
	// Keep restore's raw final component for its exclusive-destination check.
	path := *dir
	if name != "restore" && name != "verify-backup" {
		var err error
		path, err = filecheck.VaultPath(path, "")
		if err != nil {
			return nil, nil, err
		}
	}
	st := &keystore.Store{Dir: path}
	if w := st.PermissionWarning(); w != "" {
		fmt.Fprintln(os.Stderr, "WARNING:", w)
	}
	return st, fs.Args(), nil
}

// openTTY opens the terminal and restores it if the process is interrupted
// (for example Ctrl-C while echo is disabled for a password).
func openTTY() (*tty.TTY, func() error, error) {
	return openTerminal(interruptedMsg, nil)
}

// For CLI signing, the signal handler and the publisher share one decision.
// The winner owns the exit outcome through terminal cleanup.
func openTerminal(interruptMessage string, claimOutcome func() bool, extraSignals ...os.Signal) (*tty.TTY, func() error, error) {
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

// openVault unlocks the vault, creating it first if it does not exist.
func openVault(t *tty.TTY, st *keystore.Store) (*keystore.Vault, error) {
	if st.Exists() {
		pw, err := t.ReadPassword("Vault password: ")
		if err != nil {
			return nil, err
		}
		return st.Open(pw)
	}
	t.Printf("Creating a new vault in %q. The first account saves this vault and its password.\n", st.Dir)
	pw, err := newPassword(t, "vault password")
	if err != nil {
		return nil, err
	}
	return st.Init(pw)
}

func cmdNew(args []string) error {
	st, rest, err := commonFlags("new", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return usageErr("new takes no arguments")
	}
	if err := filecheck.WritableDir(filepath.Clean(st.Dir), true); err != nil {
		return err
	}
	if err := st.CheckAvailable(true); err != nil {
		return err
	}
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()

	t.Printf("Use this vault for Sepolia testing only.\n")
	v, err := openVault(t, st)
	if err != nil {
		return err
	}
	defer v.Close()
	addr, err := v.NewKey()
	if err != nil {
		return err
	}
	t.Printf("Added a new key to %s\n", st.Path())
	t.Printf("Back up this vault with %s\n", vaultCommand("backup", st.Dir))
	fmt.Println(addr.Hex())
	return nil
}

func cmdAccounts(args []string) error {
	st, rest, err := commonFlags("accounts", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return usageErr("accounts takes no arguments")
	}
	if !st.Exists() {
		fmt.Fprintf(os.Stderr, "No vault in %q. Create one with %s\n", st.Dir, vaultCommand("new", st.Dir))
		return nil
	}
	if err := st.CheckAvailable(false); err != nil {
		return err
	}
	// Addresses are encrypted, so listing them needs the vault password.
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	pw, err := t.ReadPassword("Vault password: ")
	if err != nil {
		return err
	}
	v, err := st.Open(pw)
	if err != nil {
		return err
	}
	defer v.Close()
	for _, a := range v.Accounts() {
		fmt.Println(a.Hex())
	}
	return nil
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
	if msg != nil {
		fmt.Print(messageReview(msg))
		fmt.Println("Inspection only. Nothing was signed.")
		return nil
	}
	lim, err := config.Load(st.Dir)
	if err != nil {
		return err
	}
	p, err := signer.Prepare(req, lim)
	if err != nil {
		return err
	}
	fmt.Printf("Request id: %s\n", p.ID)
	fmt.Print(p.Review.Format())
	if err := p.Refused(); err != nil {
		return err
	}
	fmt.Println("Inspection only. Nothing was signed.")
	return nil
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
		outPath, err = st.OutputPath(outPath)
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
	if err := st.CheckAvailable(false); err != nil {
		return err
	}
	if err := st.CheckSigningStorage(nil); err != nil {
		return err
	}
	var decided atomic.Bool
	claimOutcome := func() bool { return decided.CompareAndSwap(false, true) }
	t, closeTTY, err := openTerminal(signInterruptedMsg, claimOutcome)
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
	unlock := func() (*keystore.Vault, error) {
		pw, err := t.ReadPassword("Vault password: ")
		if err != nil {
			return nil, err
		}
		return st.Open(pw)
	}
	if msg != nil {
		v, err := unlock()
		if err != nil {
			return err
		}
		defer v.Close()
		out, err := approvePersonalMessage(t, v, msg)
		if err != nil {
			return err
		}
		if !claimOutcome() {
			return tty.ErrInterrupted
		}
		out = append(out, '\n')
		if outPath != "" {
			_, err = st.WriteOutput(outPath, out)
		} else {
			_, err = os.Stdout.Write(out)
		}
		return err
	}
	lim, err := config.Load(st.Dir)
	if err != nil {
		return err
	}
	// Existing ETH transfers can be reviewed before unlock. A stealth
	// transaction needs the vault's own profile to construct its review.
	p, err := signer.Prepare(req, lim)
	if err != nil {
		return err
	}
	var v *keystore.Vault
	if p.RequiresProfile() && p.Refused() == nil {
		v, err = unlock()
		if err != nil {
			return err
		}
		defer v.Close()
	}
	if err := reviewForSigning(t, v, p); err != nil {
		return err
	}
	if v == nil {
		v, err = unlock()
		if err != nil {
			return err
		}
		defer v.Close()
	}
	if err := st.CheckSigningStorage(v); err != nil {
		return err
	}
	resp, err := signApproved(v, p)
	if err != nil {
		return err
	}
	if decided.Load() {
		return tty.ErrInterrupted
	}
	out, err := recordSigned(v, req, p.Review, resp)
	if err != nil {
		return err
	}
	out = append(out, '\n')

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
		if _, err := st.WriteOutput(outPath, out); err != nil {
			return storedResponseError(resp, err)
		}
		t.Printf("Signed. Transaction hash %s\nResponse envelope written to %q\n", resp.Result.Hash, outPath)
	} else {
		if _, err := os.Stdout.Write(out); err != nil {
			return storedResponseError(resp, err)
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
	out, err = st.OutputPath(out)
	if err != nil {
		return err
	}
	if err := st.CheckAvailable(false); err != nil {
		return err
	}
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()

	pw, err := t.ReadPassword("Vault password: ")
	if err != nil {
		return err
	}
	v, err := st.Open(pw)
	if err != nil {
		return err
	}
	defer v.Close()
	if !v.Has(addr) {
		return fmt.Errorf("%w: %s", keystore.ErrNotFound, addr.Hex())
	}
	t.Printf("Single-key export saves the account key only. Use backup to include its stealth profile.\nThe exported file is protected by its own password.\n")
	epw, err := newPassword(t, "export password")
	if err != nil {
		return err
	}
	data, err := v.Export(addr, format, epw)
	if err != nil {
		return err
	}
	if _, err := st.WriteOutput(out, data); err != nil {
		return err
	}
	t.Printf("Exported %s to %q (%s format).\n", addr.Hex(), out, format)
	t.Printf("Anyone with this file and its password controls the key; store it safely.\n")
	return nil
}

func cmdVerifyBackup(args []string) error {
	_, rest, err := commonFlags("verify-backup", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return usageErr("verify-backup takes exactly one FILE")
	}
	source, err := keystore.InspectBackup(rest[0])
	if err != nil {
		return err
	}
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	pw, err := t.ReadPassword("Backup password: ")
	if err != nil {
		return err
	}
	if source.Archive {
		summary, err := keystore.ReadArchive(rest[0], pw, "")
		if err != nil {
			return err
		}
		fmt.Printf("Archive verified (%s).\n", summary)
		return nil
	}
	keys, err := source.Keys(pw)
	if err != nil {
		return err
	}
	defer wipeAll(keys)
	fmt.Printf("OK: %s decrypts to %d key(s):\n", rest[0], len(keys))
	for _, k := range keys {
		fmt.Println(crypto.PubkeyToAddress(k.PublicKey).Hex())
	}
	return nil
}

func cmdImport(args []string) error {
	st, rest, err := commonFlags("import", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return usageErr("import takes exactly one FILE")
	}
	source, err := openImportSource(rest[0])
	if err != nil {
		return err
	}
	if err := filecheck.WritableDir(filepath.Clean(st.Dir), true); err != nil {
		return err
	}
	if err := st.CheckAvailable(true); err != nil {
		return err
	}
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	pw, err := t.ReadPassword("Backup password: ")
	if err != nil {
		return err
	}
	data, err := source.Decrypt(pw)
	if err != nil {
		return err
	}
	defer data.Close()
	v, err := openVault(t, st)
	if err != nil {
		return err
	}
	defer v.Close()
	if err := v.ImportBackup(data); err != nil {
		return err
	}
	for _, k := range data.Keys {
		fmt.Printf("Imported %s\n", crypto.PubkeyToAddress(k.PublicKey).Hex())
	}
	return nil
}

func wipeAll(keys []*ecdsa.PrivateKey) {
	for _, k := range keys {
		keystore.Wipe(k)
	}
}
