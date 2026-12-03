package tty

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	testKernel = windows.NewLazySystemDLL("kernel32.dll")
	writeInput = testKernel.NewProc("WriteConsoleInputW")
	readScreen = testKernel.NewProc("ReadConsoleOutputCharacterW")
)

// Never flush or write into the console of the person running go test.
func TestWindowsConsole(t *testing.T) {
	switch os.Args[len(os.Args)-1] {
	case "tty-test-attached":
		checkAttachedConsole(t)
		return
	case "tty-test-detached":
		if terminal, err := Open(); err == nil {
			terminal.Close()
			t.Fatal("opened a terminal without an attached console")
		}
		return
	}
	for _, tc := range []struct {
		arg   string
		flags uint32
	}{{"tty-test-attached", windows.CREATE_NEW_CONSOLE}, {"tty-test-detached", windows.DETACHED_PROCESS}} {
		t.Run(tc.arg, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsConsole$", "--", tc.arg)
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: tc.flags}
			// All three standard handles are redirected, including a prefilled stdin.
			cmd.Stdin = strings.NewReader("redirected input\r\n")
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("child: %v\n%s", err, output)
			}
		})
	}
}

func checkAttachedConsole(t *testing.T) {
	input := openTestDevice(t, "CONIN$")
	output := openTestDevice(t, "CONOUT$")
	inMode, outMode := consoleMode(t, input), consoleMode(t, output)
	terminal, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := terminal.Close(); err != nil {
			t.Error(err)
		}
	})

	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	read := func(prompt string, method func(string) (string, error)) {
		go func() {
			s, err := method(prompt)
			done <- result{s, err}
		}()
		deadline := time.Now().Add(5 * time.Second)
		for !strings.Contains(consoleText(t, output), prompt) {
			if time.Now().After(deadline) {
				t.Fatalf("prompt %q did not reach CONOUT$", prompt)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	expect := func(text string, wantErr error) {
		t.Helper()
		select {
		case got := <-done:
			if got.text != text || !errors.Is(got.err, wantErr) {
				t.Fatalf("prompt returned (%q, %v), want (%q, %v)", got.text, got.err, text, wantErr)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("prompt remained blocked")
		}
	}

	sendText(t, input, "stale\r")
	read("Password?", terminal.ReadPassword)
	if consoleMode(t, input)&(windows.ENABLE_ECHO_INPUT|windows.ENABLE_LINE_INPUT) != 0 {
		t.Fatal("password prompt left console echo or line input enabled")
	}
	sendText(t, input, "fixture🔑x\b\r")
	expect("fixture🔑", nil)
	if strings.Contains(consoleText(t, output), "fixture") || consoleMode(t, input) != inMode {
		t.Fatal("password visible or console mode not restored")
	}

	const approval = "To approve, type the code "
	read(approval, func(string) (string, error) {
		ok, err := terminal.ConfirmCode("approve")
		if !ok && err == nil {
			return "", errors.New("approval rejected")
		}
		return "", err
	})
	_, afterCode, ok := strings.Cut(consoleText(t, output), approval)
	if !ok || len(afterCode) < 4 {
		t.Fatal("approval code missing from review console")
	}
	sendText(t, input, strings.ToLower(afterCode[:4])+"\r")
	expect("", nil)

	read("Menu?", terminal.ReadLine)
	sendRecords(t, input, []inputRecord{
		{eventType: windows.KEY_EVENT, keyDown: 1, repeat: 513, char: 'a'},
		{eventType: windows.KEY_EVENT, keyDown: 1, repeat: 1, char: '\r'},
	})
	expect("", ErrRefused)

	read("Choose path?", terminal.ReadPath)
	// The surrogate pair for the folder crosses a 32-record read boundary.
	path := "C:\\" + strings.Repeat("a", 28) + "📂長.lvault"
	sendText(t, input, path+"\r")
	expect(path, nil)

	read("Paste?", func(s string) (string, error) {
		b, err := terminal.ReadPaste(s, 32768, false)
		return string(b), err
	})
	sendText(t, input, "envelope\r")
	time.Sleep(50 * time.Millisecond)
	sendText(t, input, "yes\r")
	expect("", ErrTrailingInput)

	read("Interrupt?", terminal.ReadPassword)
	sendText(t, input, "partial\x04")
	expect("", ErrInterrupted)

	read("Close?", terminal.ReadLine)
	// Non-character records also signal the console input handle.
	sendRecords(t, input, []inputRecord{{eventType: windows.WINDOW_BUFFER_SIZE_EVENT}})
	if err := terminal.Close(); err != nil {
		t.Fatal(err)
	}
	expect("", ErrInterrupted)
	if consoleMode(t, input) != inMode || consoleMode(t, output) != outMode {
		t.Fatal("Close did not restore both console modes")
	}
	if _, err := terminal.ReadLine("Closed?"); !errors.Is(err, ErrInterrupted) {
		t.Fatal("read after Close:", err)
	}
}

func openTestDevice(t *testing.T, name string) windows.Handle {
	t.Helper()
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return windows.Handle(f.Fd())
}

func consoleMode(t *testing.T, h windows.Handle) uint32 {
	t.Helper()
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		t.Fatal(err)
	}
	return mode
}

func consoleText(t *testing.T, h windows.Handle) string {
	t.Helper()
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(h, &info); err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, int(info.Size.X)*(int(info.CursorPosition.Y)+1))
	var n uint32
	ok, _, err := readScreen.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		t.Fatal(err)
	}
	return string(utf16.Decode(buf[:n]))
}

func sendText(t *testing.T, h windows.Handle, s string) {
	t.Helper()
	var records []inputRecord
	for _, char := range utf16.Encode([]rune(s)) {
		records = append(records, inputRecord{eventType: windows.KEY_EVENT, keyDown: 1, repeat: 1, char: char})
	}
	sendRecords(t, h, records)
}

func sendRecords(t *testing.T, h windows.Handle, records []inputRecord) {
	t.Helper()
	var n uint32
	ok, _, err := writeInput.Call(uintptr(h), uintptr(unsafe.Pointer(&records[0])), uintptr(len(records)), uintptr(unsafe.Pointer(&n)))
	if ok == 0 || int(n) != len(records) {
		t.Fatalf("wrote %d of %d console records: %v", n, len(records), err)
	}
}
