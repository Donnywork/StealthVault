//go:build darwin && cgo

package tty

/*
#cgo LDFLAGS: -framework ApplicationServices -framework CoreFoundation
#include <ApplicationServices/ApplicationServices.h>
#include <CoreFoundation/CoreFoundation.h>

static CFStringRef systemClipboardName(void) { return kPasteboardClipboard; }
static void releasePasteboard(PasteboardRef board) { CFRelease(board); }

static bool writeClipboardText(PasteboardRef board, const UInt8 *bytes, CFIndex length) {
	CFDataRef text = CFDataCreate(NULL, bytes, length);
	if (text == NULL) return false;
	CFStringRef flavor = CFSTR("public.utf8-plain-text");
	PasteboardItemID item = (PasteboardItemID)1;
	CFDataRef saved = NULL;
	bool copied = PasteboardClear(board) == noErr
		&& PasteboardPutItemFlavor(board, item, flavor, text, kPasteboardFlavorNoFlags) == noErr;
	if (copied) {
		PasteboardSynchronize(board);
		copied = PasteboardCopyItemFlavorData(board, item, flavor, &saved) == noErr
			&& saved != NULL && CFEqual(text, saved);
	}
	if (saved != NULL) CFRelease(saved);
	CFRelease(text);
	return copied;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"unsafe"
)

var errPasteboardUnavailable = errors.New("macOS pasteboard unavailable")

// A null name requests a fresh private pasteboard from macOS.
func writePasteboard(name C.CFStringRef, data []byte) error {
	var board C.PasteboardRef
	if status := C.PasteboardCreate(name, &board); status != 0 {
		return fmt.Errorf("%w (OSStatus %d)", errPasteboardUnavailable, status)
	}
	defer C.releasePasteboard(board)
	if !bool(C.writeClipboardText(board, (*C.UInt8)(unsafe.Pointer(unsafe.SliceData(data))), C.CFIndex(len(data)))) {
		return errors.New("macOS did not confirm the copied text")
	}
	return nil
}

func copyToLocalClipboard(data []byte) bool {
	// An SSH client or a multiplexer may be displaying a different desktop.
	if os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("TMUX") != "" || os.Getenv("STY") != "" {
		return false
	}
	return writePasteboard(C.systemClipboardName(), data) == nil
}
