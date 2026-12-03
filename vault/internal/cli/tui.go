package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/Donnywork/localvault/internal/tty"
	"github.com/Donnywork/localvault/internal/vaultlock"
)

// The menu is synchronous: only this session owns the unlocked vault. A
// review and its approval live on the stack for exactly one sign operation.
type vaultSession struct {
	core.Session
	t           *tty.TTY
	transaction atomic.Bool // read by the terminal signal handler
	responseID  int64       // zero for personal messages
	response    []byte      // last signed public envelope, for copy/save retries
}

var errPasteAtMenu = errors.New("choose sign first, then paste the request")

func cmdTUI(args []string) (err error) {
	st, rest, err := commonFlags("tui", args, nil)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return usageErr("tui takes no positional arguments")
	}
	s := vaultSession{Session: core.Session{Store: st}}
	t, closeTTY, err := openTerminal(sessionInterruptedMsg, &s.transaction, nil, suspendSignals...)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeTTY()) }()
	s.t = t
	defer s.lock()
	return s.run()
}

func (s *vaultSession) dismiss() {
	s.transaction.Store(false)
	clear(s.response)
	s.response = nil
	s.responseID = 0
}

func (s *vaultSession) lock() {
	s.dismiss()
	s.Lock()
}

func (s *vaultSession) menu() string {
	if s.Vault == nil {
		label := "Active vault"
		if _, err := os.Lstat(s.Store.File); errors.Is(err, os.ErrNotExist) {
			label = "Creating new vault"
		}
		return fmt.Sprintf("%s: %q\n[Locked]  unlock | verify | quit (q)", label, s.Store.File)
	}
	vault := fmt.Sprintf("Active vault: %q\n", s.Store.File)
	if !s.Vault.HasAccounts() {
		return vault + "[Unlocked]  new | import | verify | lock | quit (q)\nChoose new or import to add the first account."
	}
	menu := vault + "[Unlocked]  sign | history (Transaction history) | accounts | stealth | new | import | export | verify | config | lock | quit (q)"
	if s.response != nil {
		menu += "\nLast signed response (this session): show | copy | save | dismiss"
	}
	return menu
}

func (s *vaultSession) run() error {
	if err := s.t.Printf("LocalVault · Sepolia\n"); err != nil {
		return err
	}
	for {
		choice, err := s.readCommand()
		switch {
		case errors.Is(err, tty.ErrRefused): // an over-long line, most likely a paste
			err = errPasteAtMenu
		case err != nil:
			return err
		case choice == "quit" || choice == "q":
			return nil
		default:
			err = s.action(choice)
		}
		if err := s.reportActionError(err); err != nil {
			return err
		}
	}
}

// Report a recoverable error at the current prompt. An interrupt ends the session.
func (s *vaultSession) reportActionError(err error) error {
	if core.ForcesLock(err) {
		s.lock()
	}
	if err == nil || errors.Is(err, tty.ErrInterrupted) {
		return err
	}
	if reportErr := s.t.Printf("Error: %s\n", printable(err.Error())); reportErr != nil {
		return errors.Join(err, reportErr)
	}
	return nil
}

func (s *vaultSession) readCommand() (string, error) {
	prompt := "\n" + s.menu() + "\n> "
	for {
		line, err := s.t.ReadLine(prompt)
		choice := strings.TrimSpace(line)
		if err != nil || choice != "" {
			return choice, err
		}
		prompt = "> "
	}
}

// printable replaces control and non-ASCII characters, because paths and
// parser errors can include untrusted terminal bytes.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return '?'
		}
		return r
	}, text)
}

func (s *vaultSession) action(choice string) error {
	switch choice {
	case "verify":
		return s.verifyVault()
	case "unlock":
		return s.Unlock(func(l *keystore.Locked) (*keystore.Vault, error) { return promptUnlock(s.t, l) })
	case "lock":
		s.lock()
		return nil
	case "sign", "history", "accounts", "stealth", "new", "import", "export", "config", "show", "copy", "save", "dismiss":
		if s.Vault == nil {
			return errors.New("choose unlock first")
		}
	default:
		if strings.HasPrefix(choice, "{") {
			return errPasteAtMenu
		}
		return errors.New("choose a command from the menu")
	}
	if !s.Vault.HasAccounts() && choice != "new" && choice != "import" {
		return errors.New("choose new or import to add the first account")
	}
	switch choice {
	case "sign":
		return s.sign()
	case "history":
		return s.history()
	case "config":
		return s.config()
	case "accounts":
		return s.accounts()
	case "stealth":
		return s.stealthMenu()
	case "new":
		addr, err := s.Vault.NewKey()
		if err != nil {
			return err
		}
		return s.t.Printf("New account: %s\nCopy the full vault file to back up this account.\n", addr.Hex())
	case "import":
		return s.importKey()
	case "export":
		return s.export()
	default: // show, copy, save, dismiss
		return s.output(choice)
	}
}

// config shows the limits and optionally changes one of them.
func (s *vaultSession) config() error {
	text := describeConfig(s.Vault)
	if err := s.t.Printf("%s", text); err != nil {
		return err
	}
	key, err := s.t.ReadLine("\nSetting to change (maxGas or maxFeePerGasGwei; Enter to go back): ")
	key = strings.TrimSpace(key)
	if err != nil || key == "" {
		return err
	}
	if key != "maxGas" && key != "maxFeePerGasGwei" {
		return errors.New("choose maxGas or maxFeePerGasGwei")
	}
	value, err := s.t.ReadLine("New " + key + ": ")
	if err != nil {
		return err
	}
	return changeLimit(s.t, s.Vault, key, value)
}

func (s *vaultSession) sign() error {
	data, err := s.t.ReadPaste("Paste the WalletChan request and press Enter (blank Enter to go back):", envelope.MaxSize, true)
	if err != nil {
		s.dismiss()
		return err
	}
	if len(data) == 0 {
		return nil
	}
	s.dismiss()
	req, msg, err := envelope.ParseSigningInput(data)
	if err != nil {
		return err
	}
	if msg != nil {
		return s.signPersonalMessage(msg)
	}
	p, err := reviewForSigning(s.t, s.Vault, req)
	if err != nil {
		return err
	}
	s.transaction.Store(true)
	defer func() { s.transaction.Store(s.responseID != 0) }()
	resp, err := p.Sign()
	if err != nil {
		return err
	}
	s.response, s.responseID, err = p.Record(resp)
	if err != nil {
		return err
	}
	return s.deliverSignedResponse(resp)
}

func (s *vaultSession) deliverSignedResponse(resp *envelope.Response) error {
	if err := s.t.Printf("Signed request %s\nTransaction hash: %s\nPaste this response into WalletChan:\n%s\n", resp.ID, resp.Result.Hash, s.response); err != nil {
		return storedResponseError(resp, err)
	}
	if err := s.writeResponse("copy", s.response); err != nil {
		return storedResponseError(resp, err)
	}
	return nil
}

func (s *vaultSession) output(choice string) error {
	if s.response == nil {
		return errors.New("no signed response in this session")
	}
	if choice == "dismiss" {
		s.dismiss()
		return s.t.Printf("Signed response dismissed.\n")
	}
	return s.writeResponse(choice, s.response)
}

func (s *vaultSession) writeResponse(choice string, response []byte) error {
	switch choice {
	case "show":
		return s.t.Printf("%s\n", response)
	case "copy":
		return s.copyPublic(response, "Use show to copy the JSON manually or save to write it to a file.")
	case "save":
		if err := showCurrentDirectory(s.t); err != nil {
			return err
		}
		path, err := readPath(s.t, "New response file (relative or absolute, Enter to cancel): ")
		if err != nil || path == "" {
			return err
		}
		savedPath, err := vaultlock.WriteOutput(path, response)
		if err != nil {
			return err
		}
		return s.t.Printf("Saved response to %q.\n", savedPath)
	default:
		return errors.New("choose show, copy or save")
	}
}

// Preserve symlink/.. traversal and trailing slashes as typed.
func prefixDirectory(dir, path string) string {
	return strings.TrimSuffix(dir, "/") + "/" + path
}

func (s *vaultSession) copyPublic(data []byte, fallback string) error {
	confirmed, err := s.t.Copy(data)
	if err != nil {
		return fmt.Errorf("could not send clipboard request: %w. %s", err, fallback)
	}
	if confirmed {
		return s.t.Printf("Copied to clipboard.\n")
	}
	return s.t.Printf("Clipboard copy requested. Paste now to check.\n%s\n", fallback)
}

// readPath reads a file path the way a shell user types or drags it in:
// surrounding spaces are ignored, backslash escapes such as "\ " are
// removed, and a leading ~/ means the home directory. Blank means cancel.
func readPath(t *tty.TTY, prompt string) (string, error) {
	line, err := t.ReadPath(prompt)
	if err != nil {
		return "", err
	}
	return parsePath(line)
}

func parsePath(line string) (string, error) {
	if runtime.GOOS == "windows" {
		return parseWindowsPath(strings.TrimSpace(line))
	}
	line = strings.TrimLeftFunc(line, unicode.IsSpace)
	if strings.HasPrefix(line, `"`) {
		// Receipts escape control bytes and quotes using Go string syntax.
		return strconv.Unquote(strings.TrimRightFunc(line, unicode.IsSpace))
	}
	var path strings.Builder
	var escaped, quoted bool
	shellQuoted := strings.HasPrefix(line, "'")
	end := 0 // exclude only unquoted, unescaped trailing padding
	for _, r := range line {
		switch {
		case escaped:
			escaped = false
		case r == '\\' && !quoted:
			escaped = true
			continue
		case r == '\'' && shellQuoted:
			quoted = !quoted
			continue
		case unicode.IsSpace(r) && !quoted:
			path.WriteRune(r)
			continue
		}
		path.WriteRune(r)
		end = path.Len()
	}
	if escaped || quoted {
		return "", errors.New("incomplete path escape or quote")
	}
	value := path.String()[:end]
	if strings.HasPrefix(line, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return prefixDirectory(home, value[2:]), nil
	}
	return value, nil
}

// Windows drag-and-drop uses double quotes around a literal path. Receipts
// use Go quoting, which doubles backslashes in drive paths.
func parseWindowsPath(line string) (string, error) {
	if strings.HasPrefix(line, "\"") {
		if len(line) < 2 || !strings.HasSuffix(line, "\"") {
			return "", errors.New("incomplete quoted path")
		}
		if path, err := strconv.Unquote(line); err == nil && (strings.Contains(line, `\\`) || !filepath.IsAbs(line[1:len(line)-1])) {
			return path, nil
		}
		return line[1 : len(line)-1], nil
	}
	if strings.HasPrefix(line, "'") {
		if len(line) < 2 || !strings.HasSuffix(line, "'") {
			return "", errors.New("incomplete quoted path")
		}
		return strings.ReplaceAll(line[1:len(line)-1], "''", "'"), nil
	}
	if strings.HasPrefix(line, "~/") || strings.HasPrefix(line, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return home + line[1:], nil
	}
	return line, nil
}
