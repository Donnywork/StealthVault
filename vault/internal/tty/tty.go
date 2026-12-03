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
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// ErrInterrupted is returned when the user presses Ctrl-C in raw mode, or
// Ctrl-D at any prompt.
var ErrInterrupted = errors.New("interrupted")

// TTY is the controlling terminal.
type TTY struct {
	f            *os.File
	fd           int
	saved        *term.State // terminal state at Open, restored on exit
	inputMu      sync.Mutex  // one owner of input and terminal modes, including the exit drain
	stopR, stopW *os.File    // closing stopW wakes a blocked prompt
	closed       bool        // guarded by inputMu
}

// Open opens /dev/tty for reading and writing.
func Open() (*TTY, error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("no controlling terminal: approval must be given interactively (%v)", err)
	}
	fd := int(f.Fd())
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
	r, w, err := os.Pipe()
	if err != nil {
		f.Close()
		return nil, err
	}
	if fd >= unix.FD_SETSIZE || r.Fd() >= unix.FD_SETSIZE {
		f.Close()
		r.Close()
		w.Close()
		return nil, errors.New("too many open files to monitor terminal input")
	}
	return &TTY{f: f, fd: fd, saved: st, stopR: r, stopW: w}, nil
}

// Close interrupts any active prompt, consumes arriving input until quiet,
// then restores the original mode. The signal handler uses the same path.
func (t *TTY) Close() error {
	t.stopW.Close()
	t.inputMu.Lock()
	defer t.inputMu.Unlock()
	if t.closed {
		return nil
	}
	t.closed = true
	t.stopR.Close()
	_, err := term.MakeRaw(t.fd)
	if err == nil {
		_, err = drain(&terminalSource{fd: t.fd, stopFD: -1}, nil)
	}
	return errors.Join(err, flushInput(t.fd), term.Restore(t.fd, t.saved), t.f.Close())
}

// Printf writes to the terminal.
func (t *TTY) Printf(format string, args ...any) error {
	_, err := fmt.Fprintf(t.f, format, args...)
	return err
}

// Copy delivers public data to the user's clipboard. A terminal may ignore
// OSC 52, so only a successful native write can confirm delivery.
func (t *TTY) Copy(data []byte) (confirmed bool, err error) {
	if copyToLocalClipboard(data) {
		return true, nil
	}
	return false, t.Printf("\x1b]52;c;%s\x07", base64.StdEncoding.EncodeToString(data))
}

// ReadLine reads a short menu command in canonical mode. Keep the
// bound below the OS line limit so a truncated answer is never acted on.
func (t *TTY) ReadLine(prompt string) (string, error) {
	t.inputMu.Lock()
	defer t.inputMu.Unlock()
	var buf [513]byte
	return t.canonicalLine(prompt, buf[:])
}

func (t *TTY) canonicalLine(prompt string, buf []byte) (string, error) {
	if err := t.prompt(prompt); err != nil {
		return "", err
	}
	n, err := t.source().Read(buf)
	if n == 0 && err == nil {
		return "", ErrInterrupted
	}
	if err != nil {
		return "", err
	}
	line, complete := bytes.CutSuffix(buf[:n], []byte{'\n'})
	if !complete {
		if n < len(buf) {
			return "", ErrInterrupted // Ctrl-D after a partial line
		}
		return "", fmt.Errorf("%w: use at most %d bytes and press Enter", ErrRefused, len(buf)-1)
	}
	return string(line), nil
}

// prompt discards pending input, so nothing typed or pasted earlier can
// answer it, and prints text.
func (t *TTY) prompt(text string) error {
	if t.closed {
		return ErrInterrupted
	}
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
	answer, err := t.ReadLine(fmt.Sprintf("To %s, type the code %s and press Enter (anything else rejects): ", action, code))
	if errors.Is(err, ErrRefused) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(answer), code), nil
}

// ReadPassword prompts for a password without echo, after discarding any
// pending input.
func (t *TTY) ReadPassword(prompt string) (string, error) {
	t.inputMu.Lock()
	defer t.inputMu.Unlock()
	if t.closed {
		return "", ErrInterrupted
	}
	// Keep line editing and EOF in the terminal driver. One canonical read
	// distinguishes Enter from Ctrl-D, including Ctrl-D after partial input.
	saved, err := unix.IoctlGetTermios(t.fd, getTermios)
	if err != nil {
		return "", err
	}
	hidden := *saved
	hidden.Lflag |= unix.ICANON | unix.ISIG
	hidden.Lflag &^= unix.ECHO | unix.ECHONL
	hidden.Iflag |= unix.ICRNL
	if err := unix.IoctlSetTermios(t.fd, setTermios, &hidden); err != nil {
		return "", err
	}
	defer unix.IoctlSetTermios(t.fd, setTermios, saved)
	defer t.Printf("\n")
	var buf [8192]byte // larger than a canonical input line on macOS or Linux
	defer clear(buf[:])
	return t.canonicalLine(prompt, buf[:])
}

// ReadPaste reads one pasted line of up to max bytes in raw mode, then
// waits until input has been quiet and rejects the paste if anything but
// whitespace followed the line.
//
// Raw mode avoids the 1024-byte limit of canonical terminal input on macOS.
// Enter finishes the line, Backspace deletes, Ctrl-C or Ctrl-D aborts, and
// any other control or non-ASCII byte is refused.
func (t *TTY) ReadPaste(prompt string, max int, blankCancels bool) ([]byte, error) {
	mode := cliRequest
	if blankCancels {
		mode = sessionRequest
	}
	return t.readRawLine(prompt+"\r\n", max, mode, t.f)
}

// ReadPath accepts even a fully escaped spelling of a platform-length path.
func (t *TTY) ReadPath(prompt string) (string, error) {
	b, err := t.readRawLine(prompt, 4*unix.PathMax+2, pathInput, t.f)
	return string(b), err
}

// ReadScanPaste accepts the same bounded envelope without echoing it beside the result.
func (t *TTY) ReadScanPaste(prompt string, max int) ([]byte, error) {
	return t.readRawLine(prompt+"\r\n", max, sessionRequest, io.Discard)
}

func (t *TTY) readRawLine(prompt string, max int, mode lineMode, echo io.Writer) ([]byte, error) {
	t.inputMu.Lock()
	defer t.inputMu.Unlock()
	if t.closed {
		return nil, ErrInterrupted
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
	if err := t.prompt(prompt); err != nil {
		return nil, err
	}
	return readInput(t.source(), echo, max, mode)
}

func (t *TTY) source() *terminalSource {
	return &terminalSource{fd: t.fd, stopFD: int(t.stopR.Fd())}
}

type terminalSource struct {
	fd, stopFD int
	draining   bool
}

func (r *terminalSource) Read(p []byte) (int, error) {
	for {
		// Darwin supports select, but not poll, on /dev/tty.
		var readable unix.FdSet
		readable.Set(r.fd)
		if r.stopFD >= 0 {
			readable.Set(r.stopFD)
		}
		var timeout *unix.Timeval
		if r.draining {
			quiet := unix.NsecToTimeval((500 * time.Millisecond).Nanoseconds())
			timeout = &quiet
		}
		n, err := unix.Select(max(r.fd, r.stopFD)+1, &readable, nil, nil, timeout)
		if err == unix.EINTR {
			continue
		}
		if err != nil || n == 0 {
			return 0, err
		}
		if r.stopFD >= 0 && readable.IsSet(r.stopFD) {
			return 0, ErrInterrupted
		}
		n, err = unix.Read(r.fd, p)
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		return max(n, 0), err
	}
}

func (r *terminalSource) enterDrain() error {
	r.draining = true
	return nil
}
