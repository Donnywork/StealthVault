// Package tty reads approvals, passwords and pasted envelopes from the
// controlling terminal (/dev/tty), independent of stdin and stdout. This
// lets `pbpaste | localvault sign | pbcopy` still prompt the user, and keeps
// secrets out of command-line arguments, pipes and shell history.
//
// Pending terminal input is discarded before every prompt and whenever the
// terminal is closed or the process is interrupted, so nothing typed or
// pasted into LocalVault can answer a later prompt or reach the shell (where
// it would run, or land in shell history).
package tty

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// ErrInterrupted is returned when the user presses Ctrl-C in raw mode, or
// Ctrl-D at any prompt.
var ErrInterrupted = errors.New("interrupted")

// TTY is the controlling terminal.
type TTY struct {
	f     *os.File
	fd    int
	saved *term.State // terminal state at Open, restored on exit
}

// Open opens /dev/tty for reading and writing.
func Open() (*TTY, error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("no controlling terminal: approval must be given interactively (%v)", err)
	}
	fd := int(f.Fd()) // Fd also switches the descriptor to blocking mode
	if !term.IsTerminal(fd) {
		f.Close()
		return nil, errors.New("/dev/tty is not a terminal")
	}
	st, err := term.GetState(fd)
	if err != nil {
		f.Close()
		return nil, err
	}
	if err := flushInput(fd); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot discard pending terminal input: %w", err)
	}
	return &TTY{f: f, fd: fd, saved: st}, nil
}

// Restore discards pending input and puts the terminal back into the state
// it had at Open. It only issues ioctls, so it is safe to call from a
// signal handler goroutine, also more than once.
func (t *TTY) Restore() {
	_ = flushInput(t.fd)
	_ = term.Restore(t.fd, t.saved)
}

// Close restores the terminal and closes it.
func (t *TTY) Close() error {
	t.Restore()
	return t.f.Close()
}

// Printf writes to the terminal.
func (t *TTY) Printf(format string, args ...any) error {
	_, err := fmt.Fprintf(t.f, format, args...)
	return err
}

// prompt discards pending input, so nothing typed or pasted earlier can
// answer it, and prints text.
func (t *TTY) prompt(text string) error {
	if err := flushInput(t.fd); err != nil {
		return fmt.Errorf("cannot discard pending terminal input: %w", err)
	}
	return t.Printf("%s", text)
}

// codeAlphabet avoids characters that are easy to confuse (0/O, 1/I/L, 2/Z,
// 5/S, 8/B, 6/G).
const codeAlphabet = "ACDEFHJKMNPRTUVWXY3479"

// newApprovalCode returns a fresh random code for one approval.
func newApprovalCode() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b), nil
}

// ConfirmCode discards pending input, shows a fresh random code and returns
// true only if the user types it back (case-insensitive). Text prepared in
// advance, such as a pasted "yes", cannot know the code.
func (t *TTY) ConfirmCode(action string) (bool, error) {
	code, err := newApprovalCode()
	if err != nil {
		return false, err
	}
	if err := t.prompt(fmt.Sprintf("To %s, type the code %s and press Enter (anything else rejects): ", action, code)); err != nil {
		return false, err
	}
	// In canonical mode one read returns at most one line. Anything beyond
	// the buffer stays queued and is discarded by the next flush.
	buf := make([]byte, 64)
	n, err := t.f.Read(buf)
	if errors.Is(err, io.EOF) {
		return false, ErrInterrupted
	}
	if err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(string(buf[:n])), code), nil
}

// ReadPassword prompts for a password without echo, after discarding any
// pending input.
func (t *TTY) ReadPassword(prompt string) (string, error) {
	if err := t.prompt(prompt); err != nil {
		return "", err
	}
	pw, err := term.ReadPassword(t.fd)
	t.Printf("\n")
	if errors.Is(err, io.EOF) {
		return "", ErrInterrupted
	}
	if err != nil {
		return "", err
	}
	return string(pw), nil
}

// ReadPaste reads one pasted line of up to max bytes in raw mode, then
// waits until input has been quiet and rejects the paste if anything but
// whitespace followed the line.
//
// Raw mode avoids the 1024-byte limit of canonical terminal input on macOS.
// Enter finishes the line, Backspace deletes, Ctrl-C or Ctrl-D aborts, and
// any other control or non-ASCII byte is refused.
func (t *TTY) ReadPaste(prompt string, max int) ([]byte, error) {
	if err := t.prompt(prompt); err != nil {
		return nil, err
	}
	st, err := term.MakeRaw(t.fd)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = flushInput(t.fd)
		_ = term.Restore(t.fd, st)
		t.Printf("\r\n")
	}()
	return readPaste(&rawSource{fd: t.fd}, t.f, max)
}

// rawSource reads the terminal with read(2) directly so VMIN/VTIME apply.
type rawSource struct{ fd int }

func (r *rawSource) Read(p []byte) (int, error) {
	for {
		n, err := unix.Read(r.fd, p)
		if err == unix.EINTR {
			continue
		}
		if n < 0 {
			n = 0
		}
		return n, err
	}
}

// enterDrain switches the raw terminal to "return after 0.5 s of silence".
func (r *rawSource) enterDrain() error { return setReadTimeout(r.fd, 5) }
