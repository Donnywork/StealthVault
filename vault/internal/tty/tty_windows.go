package tty

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"golang.org/x/sys/windows"
)

// A Windows path can contain up to 32,767 UTF-16 code units. Allow the
// four-byte quoted spelling of each UTF-8 byte, including the quotes.
const maxPathInput = 4*3*32767 + 2

// TTY owns the input and active screen buffer of the attached console.
type TTY struct {
	in, f                   *os.File
	input, output, stop     windows.Handle
	savedInput, savedOutput uint32
	inputMu                 sync.Mutex
	closed                  bool
	closeOnce               sync.Once
	closeErr                error
}

// Open uses the console devices even when stdin and stdout are redirected.
func Open() (*TTY, error) {
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("no controlling console: approval must be given interactively: %w", err)
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		in.Close()
		return nil, err
	}
	t := &TTY{in: in, f: out, input: windows.Handle(in.Fd()), output: windows.Handle(out.Fd())}
	if err := t.initConsole(); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	return t, nil
}

func (t *TTY) initConsole() error {
	if err := windows.GetConsoleMode(t.input, &t.savedInput); err != nil {
		return err
	}
	if err := windows.GetConsoleMode(t.output, &t.savedOutput); err != nil {
		return err
	}
	if err := windows.FlushConsoleInputBuffer(t.input); err != nil {
		return err
	}
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	t.stop = stop
	// Process newlines and OSC 52 on the same screen that shows the review.
	mode := t.savedOutput | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if err := windows.SetConsoleMode(t.output, mode&^windows.DISABLE_NEWLINE_AUTO_RETURN); err != nil {
		windows.CloseHandle(stop)
		return err
	}
	return nil
}

// Close wakes a blocked prompt before taking ownership of input for the exit drain.
func (t *TTY) Close() error {
	t.closeOnce.Do(func() {
		wakeErr := windows.SetEvent(t.stop)
		t.inputMu.Lock()
		defer t.inputMu.Unlock()
		t.closed = true
		err := t.rawMode()
		if err == nil {
			_, err = drain(&terminalSource{input: t.input}, nil)
		}
		t.closeErr = errors.Join(wakeErr, err, windows.FlushConsoleInputBuffer(t.input),
			windows.SetConsoleMode(t.input, t.savedInput), windows.SetConsoleMode(t.output, t.savedOutput),
			windows.CloseHandle(t.stop), t.in.Close(), t.f.Close())
	})
	return t.closeErr
}

func (t *TTY) rawMode() error {
	const cooked = windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT | windows.ENABLE_VIRTUAL_TERMINAL_INPUT
	return windows.SetConsoleMode(t.input, t.savedInput&^cooked)
}

// ReadLine accepts short, edited menu and approval answers.
func (t *TTY) ReadLine(prompt string) (string, error) {
	line, err := t.readConsole(prompt, 512, menuInput, nil)
	return string(line), err
}

// ReadPassword edits without echo. Clear the whole buffer, including erased text.
func (t *TTY) ReadPassword(prompt string) (string, error) {
	var buf [8192]byte
	defer clear(buf[:])
	line, err := t.readConsole(prompt, len(buf)-1, passwordInput, buf[:0])
	return string(line), err
}

func (t *TTY) readRawLine(prompt string, max int, mode lineMode) ([]byte, error) {
	return t.readConsole(prompt, max, mode, nil)
}

func (t *TTY) readConsole(prompt string, max int, mode lineMode, buf []byte) (line []byte, err error) {
	t.inputMu.Lock()
	defer t.inputMu.Unlock()
	if t.closed {
		return nil, ErrInterrupted
	}
	if err := t.rawMode(); err != nil {
		return nil, err
	}
	defer func() {
		if cleanup := errors.Join(windows.FlushConsoleInputBuffer(t.input), windows.SetConsoleMode(t.input, t.savedInput), t.Printf("\r\n")); cleanup != nil {
			line, err = nil, errors.Join(err, cleanup)
		}
	}()
	if err := windows.FlushConsoleInputBuffer(t.input); err != nil {
		return nil, fmt.Errorf("cannot discard pending terminal input: %w", err)
	}
	if err := t.Printf("%s", prompt); err != nil {
		return nil, err
	}
	src := &terminalSource{input: t.input, stop: t.stop}
	var echo io.Writer = t.f
	if mode == passwordInput {
		echo = io.Discard
	}
	return readInput(src, echo, max, mode, buf)
}
