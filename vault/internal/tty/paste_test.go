package tty

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// fakeTerm replays chunks of terminal input. A nil chunk means "input went
// quiet" and is only valid after enterDrain.
type fakeTerm struct {
	t        *testing.T
	chunks   [][]byte
	draining bool
}

func (f *fakeTerm) Read(p []byte) (int, error) {
	if len(f.chunks) == 0 {
		if !f.draining {
			f.t.Fatal("read past end of input before drain")
		}
		return 0, nil
	}
	c := f.chunks[0]
	if c == nil {
		if !f.draining {
			f.t.Fatal("quiet period before the line ended")
		}
		f.chunks = f.chunks[1:]
		return 0, nil
	}
	n := copy(p, c)
	if n < len(c) {
		f.chunks[0] = c[n:]
	} else {
		f.chunks = f.chunks[1:]
	}
	return n, nil
}

func (f *fakeTerm) enterDrain() error { f.draining = true; return nil }

func paste(t *testing.T, chunks ...string) (string, string, error) {
	t.Helper()
	ft := &fakeTerm{t: t}
	for _, c := range chunks {
		if c == "<quiet>" {
			ft.chunks = append(ft.chunks, nil)
		} else {
			ft.chunks = append(ft.chunks, []byte(c))
		}
	}
	var echo bytes.Buffer
	line, err := readInput(ft, &echo, 64, cliRequest, nil)
	if len(ft.chunks) != 0 {
		t.Fatalf("input left unread for the shell: %q", ft.chunks)
	}
	return string(line), echo.String(), err
}

func TestReadPaste(t *testing.T) {
	line, echo, err := paste(t, `{"v":1}`+"\r", "<quiet>")
	if err != nil || line != `{"v":1}` || echo != `{"v":1}` {
		t.Fatalf("got %q echo %q err %v", line, echo, err)
	}
	// Trailing whitespace and a leading empty line are fine; the line may
	// arrive in several chunks.
	line, _, err = paste(t, "\r\n{\"v\"", ":1}\r\n", "  \n", "<quiet>")
	if err != nil || line != `{"v":1}` {
		t.Fatalf("got %q err %v", line, err)
	}
	// Backspace edits the line.
	line, _, err = paste(t, "ab\x7fc\r", "<quiet>")
	if err != nil || line != "ac" {
		t.Fatalf("got %q err %v", line, err)
	}
}

func TestReadPasteRejectsTrailingInput(t *testing.T) {
	cases := map[string][]string{
		"same chunk":       {"env\ryes\r", "<quiet>"},
		"later chunk":      {"env\r", "yes\r", "<quiet>"},
		"after kill chars": {"env\r", strings.Repeat("\x15", 5000), "yes\r", "<quiet>"},
		"shell command":    {"env\r" + strings.Repeat("#\r", 3000) + "echo LEAK\r", "<quiet>"},
		"no newline":       {"env\rcurl x", "<quiet>"},
	}
	for name, chunks := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := paste(t, chunks...); !errors.Is(err, ErrTrailingInput) {
				t.Fatalf("want ErrTrailingInput, got %v", err)
			}
		})
	}
}

func TestInterruptAfterPasteEnter(t *testing.T) {
	for name, chunks := range map[string][]string{
		"same read":  {"env\r\x04", "remaining bytes", "<quiet>"},
		"later read": {"env\n", "extra", "\x03", "remaining bytes", "<quiet>"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := paste(t, chunks...); !errors.Is(err, ErrInterrupted) {
				t.Fatalf("expected a drained interrupt, got %v", err)
			}
		})
	}
}

func TestReadPasteDrainsLargePaste(t *testing.T) {
	chunks := []string{"env\r"}
	for range 1200 { // about 5 MB of filler, then a command
		chunks = append(chunks, strings.Repeat("\r", 4096))
	}
	chunks = append(chunks, "echo LEAK\r", "<quiet>")
	if _, _, err := paste(t, chunks...); !errors.Is(err, ErrTrailingInput) {
		t.Fatalf("want ErrTrailingInput, got %v", err)
	}
}

func TestReadPasteRejectsBadBytes(t *testing.T) {
	for name, in := range map[string]string{
		"ctrl-c":    "ab\x03",
		"ctrl-d":    "\x04",
		"escape":    "ab\x1b[31m",
		"non-ascii": "ab\xc2\x9b",
		"tab":       "a\tb",
		"too long":  strings.Repeat("a", 65),
	} {
		t.Run(name, func(t *testing.T) {
			// The rest of a refused paste is discarded too (checked by paste).
			if _, echo, err := paste(t, in+"\r", "echo LEAK\r", "<quiet>"); err == nil || strings.ContainsAny(echo, "\x1b\xc2") {
				t.Fatalf("accepted %q (echo %q)", in, echo)
			}
		})
	}
}

func TestBlankPasteCancelsOnlyAfterDraining(t *testing.T) {
	for _, tc := range []struct {
		input string
		err   error
	}{{"\r", nil}, {"\ryes\n", ErrTrailingInput}} {
		ft := &fakeTerm{t: t, chunks: [][]byte{[]byte(tc.input), nil}}
		var echo bytes.Buffer
		data, err := readInput(ft, &echo, 64, sessionRequest, nil)
		if !errors.Is(err, tc.err) || len(data) != 0 || len(ft.chunks) != 0 {
			t.Fatalf("blank paste %q: data=%q err=%v left=%d", tc.input, data, err, len(ft.chunks))
		}
	}
}

func TestPathInputPreservesLongUnicodePaths(t *testing.T) {
	path := strings.Repeat("a/長/", 250) + "backup file.lvbackup"
	chunks := [][]byte{[]byte(path + "é"), {0x7f, '\r'}, nil}
	term := &fakeTerm{t: t, chunks: chunks}
	var echo bytes.Buffer
	line, err := readInput(term, &echo, 4096, pathInput, nil)
	if err != nil || string(line) != path || len(term.chunks) != 0 {
		t.Fatalf("path has %d bytes after reading %d, err=%v", len(line), len(path), err)
	}
	term.chunks = [][]byte{[]byte("archive\nmore input\n"), nil}
	if _, err := readInput(term, &echo, 4096, pathInput, nil); !errors.Is(err, ErrTrailingInput) {
		t.Fatalf("accepted trailing input after a path: %v", err)
	}
}
