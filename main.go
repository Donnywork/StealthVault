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
	"slices"
	"syscall"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/term"

	"github.com/Donnywork/localvault/internal/config"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/signer"
	"github.com/Donnywork/localvault/internal/tty"
)

const version = "0.0.1-m0"

// Exit codes.
const (
	exitOK        = 0
	exitError     = 1
	exitUsage     = 2
	exitRejected  = 3   // user rejected, or request refused by policy
	exitInterrupt = 130 // Ctrl-C, Ctrl-D or a termination signal
)

const interruptedMsg = "\nInterrupted. No signature was produced."

const usage = `localvault - offline Ethereum signing vault (M0, Sepolia only)

Usage:
  localvault new                     Generate a new key and add it to the vault
                                     (creates the vault on first use)
  localvault accounts                List vault addresses (public only)
  localvault inspect [FILE|-]        Decode and review a request without signing
  localvault sign [-o FILE] [FILE|-] Review, approve and sign a request;
                                     writes the response envelope to stdout
  localvault export [-format localvault|v3] ADDRESS FILE
                                     Export one key with its own password:
                                     localvault = scrypt + AES-256-GCM (default),
                                     v3 = standard keystore file (AES-128)
  localvault verify-backup FILE      Check that a backup or export decrypts
  localvault import FILE             Add the keys from a backup or export
  localvault version

Requests are read from FILE, from stdin when piped (pbpaste | localvault sign),
or by interactive paste. Approval and passwords are always read from the
terminal, never from arguments or stdin.

Every command accepts -keystore DIR, the vault folder (default:
$LOCALVAULT_KEYSTORE or ~/Library/Application Support/LocalVault/keystore).
It holds vault.json and the optional gas and fee limits in config.json; see
README.
`

// errRejected marks outcomes that produced no signature on purpose.
var errRejected = errors.New("rejected")

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return exitUsage
	}
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "new":
		err = cmdNew(rest)
	case "accounts":
		err = cmdAccounts(rest)
	case "inspect":
		err = cmdInspect(rest)
	case "sign":
		err = cmdSign(rest)
	case "export":
		err = cmdExport(rest)
	case "verify-backup":
		err = cmdVerifyBackup(rest)
	case "import":
		err = cmdImport(rest)
	case "version", "-version", "--version":
		fmt.Println("localvault", version)
		return exitOK
	case "help", "-h", "-help", "--help":
		fmt.Print(usage)
		return exitOK
	default:
		fmt.Fprintf(os.Stderr, "localvault: unknown command %q\n\n%s", cmd, usage)
		return exitUsage
	}
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.Is(err, tty.ErrInterrupted):
		fmt.Fprintln(os.Stderr, interruptedMsg)
		return exitInterrupt
	case errors.Is(err, errUsage):
		fmt.Fprintf(os.Stderr, "localvault %s: %v\n", cmd, err)
		return exitUsage
	case errors.Is(err, errRejected), errors.Is(err, signer.ErrUnsupported), errors.Is(err, signer.ErrInvalid):
		fmt.Fprintf(os.Stderr, "localvault %s: %v\nNo signature was produced.\n", cmd, err)
		return exitRejected
	default:
		fmt.Fprintf(os.Stderr, "localvault %s: %v\n", cmd, err)
		return exitError
	}
}

var errUsage = errors.New("usage")

func usageErr(msg string) error {
	return fmt.Errorf("%w: %s", errUsage, msg)
}

// commonFlags parses -keystore and returns the store and positional args.
func commonFlags(name string, args []string, extra func(*flag.FlagSet)) (*keystore.Store, []string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dir := fs.String("keystore", "", "keystore directory")
	if extra != nil {
		extra(fs)
	}
	if err := fs.Parse(args); err != nil {
		return nil, nil, err
	}
	if *dir == "" {
		d, err := keystore.DefaultDir()
		if err != nil {
			return nil, nil, err
		}
		*dir = d
	}
	st := &keystore.Store{Dir: *dir}
	if w := st.PermissionWarning(); w != "" {
		fmt.Fprintln(os.Stderr, "WARNING:", w)
	}
	return st, fs.Args(), nil
}

// openTTY opens the terminal and restores it if the process is interrupted
// (for example Ctrl-C while echo is disabled for a password).
func openTTY() (*tty.TTY, func(), error) {
	t, err := tty.Open()
	if err != nil {
		return nil, nil, err
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	done := make(chan struct{})
	go func() {
		select {
		case <-sigs:
			t.Restore()
			fmt.Fprintln(os.Stderr, interruptedMsg)
			os.Exit(exitInterrupt)
		case <-done:
		}
	}()
	return t, func() {
		signal.Stop(sigs)
		close(done)
		t.Close()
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
	t.Printf("Creating a new vault in %s\n", st.Dir)
	pw, err := newPassword(t, "vault password")
	if err != nil {
		return nil, err
	}
	return st.Init(pw)
}

// checkNew fails early if an output file already exists, so the user is
// not asked to approve something that cannot be written. An empty path
// means stdout.
func checkNew(path string) error {
	if _, err := os.Lstat(path); path != "" && err == nil {
		return fmt.Errorf("%s already exists; choose a new file", path)
	}
	return nil
}

// inVault reports whether addr is one of the vault's accounts.
func inVault(st *keystore.Store, addr common.Address) (bool, error) {
	accts, err := st.Accounts()
	return slices.Contains(accts, addr), err
}

func cmdNew(args []string) error {
	st, rest, err := commonFlags("new", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return usageErr("new takes no arguments")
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
	t.Printf("Back up the vault now; see README \"Backup and recovery\".\n")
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
	accts, err := st.Accounts()
	if err != nil {
		return err
	}
	if len(accts) == 0 {
		fmt.Fprintf(os.Stderr, "No accounts in %s. Create one with: localvault new\n", st.Dir)
		return nil
	}
	for _, a := range accts {
		fmt.Println(a.Hex())
	}
	return nil
}

// readRequest reads and parses a request envelope from a file, piped stdin,
// or an interactive paste on the terminal.
func readRequest(rest []string, t *tty.TTY) (*envelope.Request, error) {
	if len(rest) > 1 {
		return nil, usageErr("expected at most one FILE argument")
	}
	var data []byte
	var err error
	switch {
	case len(rest) == 1 && rest[0] != "-":
		var f *os.File
		if f, err = os.Open(rest[0]); err != nil {
			return nil, err
		}
		data, err = envelope.ReadAll(f)
		f.Close()
	case !term.IsTerminal(int(os.Stdin.Fd())):
		data, err = envelope.ReadAll(os.Stdin)
	default:
		if t == nil {
			var closeTTY func()
			if t, closeTTY, err = openTTY(); err != nil {
				return nil, err
			}
			defer closeTTY()
		}
		data, err = t.ReadPaste("Paste the request envelope and press Enter:\n", envelope.MaxSize)
	}
	if errors.Is(err, envelope.ErrTooLarge) || errors.Is(err, tty.ErrRefused) {
		return nil, fmt.Errorf("%w: %v", signer.ErrInvalid, err)
	}
	if err != nil {
		return nil, err
	}
	req, err := envelope.ParseRequest(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", signer.ErrInvalid, err)
	}
	return req, nil
}

func cmdInspect(args []string) error {
	st, rest, err := commonFlags("inspect", args, nil)
	if err != nil {
		return err
	}
	lim, err := config.Load(st.Dir)
	if err != nil {
		return err
	}
	req, err := readRequest(rest, nil)
	if err != nil {
		return err
	}
	p, err := signer.Prepare(req, lim)
	if err != nil {
		return err
	}
	fmt.Printf("Request id: %s\n", p.ID)
	fmt.Print(p.Review.Format())
	ok, err := inVault(st, p.From)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Printf("  NOTE: %s is not an account in %s; this vault cannot sign it.\n", p.From.Hex(), st.Dir)
		return nil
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
	if err := checkNew(outPath); err != nil {
		return err
	}
	lim, err := config.Load(st.Dir)
	if err != nil {
		return err
	}
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()

	req, err := readRequest(rest, t)
	if err != nil {
		return err
	}
	p, err := signer.Prepare(req, lim)
	if err != nil {
		return err
	}
	if ok, err := inVault(st, p.From); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("%w: %w: %s", errRejected, keystore.ErrNotFound, p.From.Hex())
	}

	if err := t.Printf("\nRequest id: %s\n%s\n", p.ID, p.Review.Format()); err != nil {
		return fmt.Errorf("cannot display transaction review: %w", err)
	}
	ok, err := t.ConfirmCode("sign this transaction")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w by user", errRejected)
	}
	pw, err := t.ReadPassword("Vault password: ")
	if err != nil {
		return err
	}
	v, err := st.Open(pw)
	if err != nil {
		return err
	}
	key, err := v.Key(p.From)
	v.Close()
	if err != nil {
		return err
	}
	resp, err := signer.Sign(p, key)
	keystore.Wipe(key)
	if err != nil {
		return err
	}
	out, err := envelope.Encode(resp)
	if err != nil {
		return err
	}
	out = append(out, '\n')

	t.Printf("Signed. Transaction hash %s\n", resp.Result.Hash)
	if outPath != "" {
		if err := keystore.WriteNewFile(outPath, out); err != nil {
			return err
		}
		t.Printf("Response envelope written to %s\n", outPath)
		return nil
	}
	if term.IsTerminal(int(os.Stdout.Fd())) {
		t.Printf("Response envelope (copy it into WalletChan):\n")
	}
	_, err = os.Stdout.Write(out)
	return err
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
	if ok, err := inVault(st, addr); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("%w: %s", keystore.ErrNotFound, addr.Hex())
	}
	if err := checkNew(out); err != nil {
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
	t.Printf("The exported file is protected by its own password.\n")
	epw, err := newPassword(t, "export password")
	if err != nil {
		return err
	}
	data, err := v.Export(addr, format, epw)
	if err != nil {
		return err
	}
	if err := keystore.WriteNewFile(out, data); err != nil {
		return err
	}
	t.Printf("Exported %s to %s (%s format).\n", addr.Hex(), out, format)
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
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	pw, err := t.ReadPassword("Backup password: ")
	if err != nil {
		return err
	}
	keys, err := keystore.ReadBackup(rest[0], pw)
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
	t, closeTTY, err := openTTY()
	if err != nil {
		return err
	}
	defer closeTTY()
	pw, err := t.ReadPassword("Backup password: ")
	if err != nil {
		return err
	}
	keys, err := keystore.ReadBackup(rest[0], pw)
	if err != nil {
		return err
	}
	defer wipeAll(keys)
	v, err := openVault(t, st)
	if err != nil {
		return err
	}
	defer v.Close()
	if err := v.Import(keys...); err != nil {
		return err
	}
	for _, k := range keys {
		fmt.Printf("Imported %s\n", crypto.PubkeyToAddress(k.PublicKey).Hex())
	}
	return nil
}

func wipeAll(keys []*ecdsa.PrivateKey) {
	for _, k := range keys {
		keystore.Wipe(k)
	}
}
