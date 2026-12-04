//go:build (!linux || !gtk3 || !cgo) && !nogui && !server

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

func requestAttention(window *application.WebviewWindow) { window.Flash(true) }
