package tty

import (
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// INPUT_RECORD with its union laid out as KEY_EVENT_RECORD. Other event
// types occupy the same 20 bytes and are consumed without echo.
type inputRecord struct {
	eventType                          uint16
	_                                  uint16
	keyDown                            int32
	repeat, virtualKey, scanCode, char uint16
	controlState                       uint32
}

var readConsoleInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")

type terminalSource struct {
	input, stop windows.Handle
	draining    bool
	batch       [32]inputRecord
	records     []inputRecord
	high        uint16 // high surrogate, possibly from the previous batch
	pending     []byte
}

func (r *terminalSource) enterDrain() error {
	r.draining = true
	return nil
}

func (r *terminalSource) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(r.pending) == 0 {
		if len(r.records) == 0 {
			ready, err := r.nextBatch()
			if err != nil {
				return 0, err
			}
			if !ready {
				if r.high == 0 {
					return 0, nil
				}
				r.high = 0
				r.pending = append(r.pending, 0xff) // incomplete UTF-16 in the tail
				break
			}
		}
		r.decodeRecords()
	}
	n := copy(p, r.pending)
	clear(r.pending[:n])
	r.pending = r.pending[n:]
	return n, nil
}

// Bound the UTF-8 buffer even when a held key has a large repeat count.
func (r *terminalSource) decodeRecords() {
	for len(r.records) > 0 && len(r.pending) < 4096 {
		k := &r.records[0]
		if k.repeat > 0 && k.hasText() {
			r.appendUnit(k.char)
			k.repeat--
			continue
		}
		*k = inputRecord{}
		r.records = r.records[1:]
	}
}

func (k inputRecord) hasText() bool {
	// Alt+numpad produces its character on the Alt key-up event.
	const vkMenu = 0x12
	if k.eventType != windows.KEY_EVENT || (k.keyDown == 0 && k.virtualKey != vkMenu) {
		return false
	}
	// Modifier and navigation keys have no text. A literal pasted NUL,
	// or Ctrl+Space, is input and must reach the shared line validator.
	return k.char != 0 || k.virtualKey == 0 ||
		(k.virtualKey == ' ' && k.controlState&(windows.LEFT_CTRL_PRESSED|windows.RIGHT_CTRL_PRESSED) != 0)
}

func (r *terminalSource) appendUnit(u uint16) {
	if r.high != 0 {
		high := r.high
		r.high = 0
		if 0xdc00 <= u && u <= 0xdfff {
			r.pending = utf8.AppendRune(r.pending, utf16.DecodeRune(rune(high), rune(u)))
			return
		}
		r.pending = append(r.pending, 0xff) // let the shared line reader refuse malformed input
	}
	switch {
	case 0xd800 <= u && u <= 0xdbff:
		r.high = u
	case 0xdc00 <= u && u <= 0xdfff:
		r.pending = append(r.pending, 0xff)
	default:
		r.pending = utf8.AppendRune(r.pending, rune(u))
	}
}

// Wait for input records, not characters: a resize or key-up can signal
// the console while a ReadConsoleW would still block waiting for text.
func (r *terminalSource) nextBatch() (bool, error) {
	handles := []windows.Handle{r.input}
	if r.stop != 0 {
		handles = []windows.Handle{r.stop, r.input} // cancellation wins if both are ready
	}
	ms := uint32(windows.INFINITE)
	if r.draining {
		ms = uint32(drainQuiet.Milliseconds())
	}
	event, err := windows.WaitForMultipleObjects(handles, false, ms)
	if err != nil || event == uint32(windows.WAIT_TIMEOUT) {
		return false, err
	}
	if r.stop != 0 && event == windows.WAIT_OBJECT_0 {
		return false, ErrInterrupted
	}
	var n uint32
	ok, _, callErr := readConsoleInput.Call(uintptr(r.input), uintptr(unsafe.Pointer(&r.batch[0])),
		uintptr(len(r.batch)), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return false, callErr
	}
	r.records = r.batch[:n]
	return true, nil
}
