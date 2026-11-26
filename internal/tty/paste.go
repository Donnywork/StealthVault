package tty

import (
	"errors"
	"fmt"
	"io"
)

// ErrRefused marks a paste that was rejected because of its content.
var ErrRefused = errors.New("paste refused")

// ErrTrailingInput is returned when anything but whitespace follows the
// pasted line. A paste carrying extra lines (an approval answer, shell
// commands) is treated as hostile and rejected as a whole.
var ErrTrailingInput = fmt.Errorf("%w: unexpected input after the envelope; paste only the envelope", ErrRefused)

// maxDrainBytes bounds how much trailing input is read and discarded.
const maxDrainBytes = 4 << 20

// pasteSource is the terminal as seen by readPaste. Read blocks until input
// arrives; after enterDrain it returns (0, nil) once input has been quiet.
type pasteSource interface {
	Read(p []byte) (int, error)
	enterDrain() error
}

// readPaste reads one line of printable ASCII (echoing it), then reads
// until the input is quiet. It fails if the line was refused or anything
// but whitespace followed it. Either way, nothing from the paste is left to
// answer a later prompt or reach the shell.
func readPaste(src pasteSource, echo io.Writer, max int) ([]byte, error) {
	line, rest, lineErr := readLine(src, echo, max)
	trailing, err := drain(src)
	switch {
	case lineErr != nil:
		return nil, lineErr
	case err != nil:
		return nil, err
	case trailing || !onlySpace(rest):
		return nil, ErrTrailingInput
	}
	return line, nil
}

// readLine reads up to the first non-empty line. It returns the line and
// any bytes that arrived after it in the same read.
func readLine(src pasteSource, echo io.Writer, max int) (line, rest []byte, err error) {
	buf := make([]byte, 4096)
	for {
		n, err := src.Read(buf)
		if err != nil {
			return nil, nil, err
		}
		if n == 0 {
			return nil, nil, io.ErrUnexpectedEOF
		}
		for i, c := range buf[:n] {
			switch {
			case c == '\r' || c == '\n':
				if len(line) > 0 {
					return line, buf[i+1 : n], nil
				}
			case c == 0x03 || c == 0x04: // Ctrl-C, Ctrl-D
				return nil, nil, ErrInterrupted
			case c == 0x7f || c == 0x08: // Backspace
				if len(line) > 0 {
					line = line[:len(line)-1]
					echo.Write([]byte("\b \b"))
				}
			case c < 0x20 || c > 0x7e:
				return nil, nil, fmt.Errorf("%w: input contains control or non-ASCII characters", ErrRefused)
			case len(line) >= max:
				return nil, nil, fmt.Errorf("%w: input exceeds %d bytes", ErrRefused, max)
			default:
				line = append(line, c)
				echo.Write([]byte{c})
			}
		}
	}
}

// drain reads until the input has been quiet and reports whether anything
// but whitespace arrived. Endless input counts as trailing input.
func drain(src pasteSource) (trailing bool, err error) {
	if err := src.enterDrain(); err != nil {
		return false, err
	}
	buf := make([]byte, 4096)
	for total := 0; total <= maxDrainBytes; {
		n, err := src.Read(buf)
		if err != nil || n == 0 {
			return trailing, err
		}
		trailing = trailing || !onlySpace(buf[:n])
		total += n
	}
	return true, nil
}

func onlySpace(b []byte) bool {
	for _, c := range b {
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			return false
		}
	}
	return true
}
