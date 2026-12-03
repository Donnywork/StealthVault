//go:build darwin || linux

package tty

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sync"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

const maxPathInput = 4*unix.PathMax + 2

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

func (t *TTY) readRawLine(prompt string, max int, mode lineMode) ([]byte, error) {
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
	return readInput(t.source(), t.f, max, mode, nil)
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
			quiet := unix.NsecToTimeval(drainQuiet.Nanoseconds())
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
