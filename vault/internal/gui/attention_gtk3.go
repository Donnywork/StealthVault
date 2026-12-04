//go:build linux && gtk3 && cgo && !nogui && !server

package gui

// #cgo pkg-config: gtk+-3.0
// #include <gtk/gtk.h>
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// Wails Flash is a no-op on Linux. Tell the window manager a background
// request is waiting without taking keyboard focus from another application.
func requestAttention(window *application.WebviewWindow) {
	if native := window.NativeWindow(); native != nil && !window.IsFocused() {
		C.gtk_window_set_urgency_hint((*C.GtkWindow)(native), C.TRUE)
	}
}
