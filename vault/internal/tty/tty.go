// Package tty reads approvals, passwords and pasted envelopes from the
// controlling terminal, independent of stdin and stdout. This
// lets `pbpaste | svault sign | pbcopy` still prompt the user, and keeps
// secrets out of command-line arguments, pipes and shell history.
//
// Pending terminal input is discarded before every prompt and whenever the
// terminal is closed or the process is interrupted, so nothing typed or
// pasted into the vault can answer a later prompt or reach the shell (where
// it would run, or land in shell history).
package tty

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// ErrInterrupted is returned when the user presses Ctrl-C in raw mode, or
// Ctrl-D at any prompt.
var ErrInterrupted = errors.New("interrupted")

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
	return t.readRawLine(prompt+"\r\n", max, mode)
}

// ReadPath accepts even a fully escaped spelling of a platform-length path.
func (t *TTY) ReadPath(prompt string) (string, error) {
	b, err := t.readRawLine(prompt, maxPathInput, pathInput)
	return string(b), err
}
