package tty

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const drainQuiet = 500 * time.Millisecond

// ErrRefused marks a paste that was rejected because of its content.
var ErrRefused = errors.New("paste refused")

// ErrTrailingInput is returned when anything but whitespace follows the
// pasted line. A paste carrying extra lines (an approval answer, shell
// commands) is treated as hostile and rejected as a whole.
var ErrTrailingInput = fmt.Errorf("%w: unexpected input after the envelope; paste only the envelope", ErrRefused)

// pasteSource is the terminal as seen by readPaste. Read blocks until input
// arrives; after enterDrain it returns (0, nil) once input has been quiet.
type pasteSource interface {
	Read(p []byte) (int, error)
	enterDrain() error
}

type lineMode uint8

const (
	cliRequest lineMode = iota // allow leading empty lines in a CLI paste
	sessionRequest
	pathInput
	menuInput
	passwordInput
)

// Drain pastes and refused input before a later prompt can receive the tail.
func readInput(src pasteSource, echo io.Writer, max int, mode lineMode, buf []byte) ([]byte, error) {
	reader := bufio.NewReader(src)
	line, lineErr := readInputLine(reader, echo, max, mode, buf)
	if (mode == menuInput || mode == passwordInput) && !errors.Is(lineErr, ErrRefused) {
		return line, lineErr
	}
	rest, _ := reader.Peek(reader.Buffered())
	tailErr, err := drain(src, rest)
	switch {
	case errors.Is(err, ErrInterrupted) || tailErr == ErrInterrupted:
		return nil, ErrInterrupted
	case lineErr != nil:
		return nil, lineErr
	case err != nil:
		return nil, err
	case tailErr != nil:
		return nil, tailErr
	}
	return line, nil
}

// Raw input avoids the kernel's canonical line limit. Requests use printable
// ASCII. File prompts also accept printable Unicode and line-editing keys.
func readInputLine(reader *bufio.Reader, echo io.Writer, max int, mode lineMode, line []byte) ([]byte, error) {
	text := mode == pathInput || mode == menuInput || mode == passwordInput
	for {
		r, size, err := reader.ReadRune()
		if err != nil {
			return nil, err
		}
		switch {
		case r == '\r' || r == '\n':
			if mode != cliRequest || len(line) > 0 {
				return line, nil
			}
		case r == 3 || r == 4: // Ctrl-C, Ctrl-D
			return nil, ErrInterrupted
		case text && (r == 0x1a || r == 0x1c): // Ctrl-Z, Ctrl-backslash
			return nil, ErrInterrupted
		case r == 0x7f || r == '\b' || (text && (r == 0x15 || r == 0x17)):
			cut := eraseStart(line, r)
			if _, err := io.WriteString(echo, strings.Repeat("\b \b", utf8.RuneCount(line[cut:]))); err != nil {
				return nil, err
			}
			line = line[:cut]
		case !text && (r < 0x20 || r > 0x7e):
			return nil, fmt.Errorf("%w: input contains control or non-ASCII characters", ErrRefused)
		case (r == utf8.RuneError && size == 1) || (mode != passwordInput && !unicode.IsPrint(r)):
			return nil, fmt.Errorf("%w: input contains an invalid or non-printable character", ErrRefused)
		case len(line)+size > max:
			return nil, fmt.Errorf("%w: input exceeds %d bytes", ErrRefused, max)
		default:
			start := len(line)
			line = utf8.AppendRune(line, r)
			if _, err := echo.Write(line[start:]); err != nil {
				return nil, err
			}
		}
	}
}

func eraseStart(line []byte, key rune) int {
	switch key {
	case 0x15: // Ctrl-U clears the line.
		return 0
	case 0x17: // Ctrl-W erases trailing space and the preceding word.
		word := bytes.TrimRightFunc(line, unicode.IsSpace)
		return len(bytes.TrimRightFunc(word, func(r rune) bool { return !unicode.IsSpace(r) }))
	default:
		_, size := utf8.DecodeLastRune(line)
		return len(line) - size
	}
}

// drain reports the strongest input outcome separately from I/O errors so
// Close can discard the tail and readInput can honor a late Ctrl-C or Ctrl-D.
func drain(src pasteSource, rest []byte) (tailErr, readErr error) {
	if err := src.enterDrain(); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	for {
		for _, c := range rest {
			switch c {
			case 0x03, 0x04:
				tailErr = ErrInterrupted
			case ' ', '\t', '\r', '\n':
			default:
				if tailErr == nil {
					tailErr = ErrTrailingInput
				}
			}
		}
		n, err := src.Read(buf)
		if err != nil || n == 0 {
			return tailErr, err
		}
		rest = buf[:n]
	}
}
