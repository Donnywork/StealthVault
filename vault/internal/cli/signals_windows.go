package cli

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// AttachConsole resets the control handlers installed by the Go runtime.
// Register after attachment so the session restores its modes before exiting.
func notifyTerminalSignals(sigs chan os.Signal, _ bool) (func(), error) {
	setHandler := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler")
	handler := windows.NewCallback(func(event uint32) uintptr {
		switch event {
		case windows.CTRL_C_EVENT, windows.CTRL_BREAK_EVENT:
			select {
			case sigs <- os.Interrupt:
			default:
			}
			return 1
		case windows.CTRL_CLOSE_EVENT, windows.CTRL_LOGOFF_EVENT, windows.CTRL_SHUTDOWN_EVENT:
			select {
			case sigs <- syscall.SIGTERM:
			default:
			}
			// Returning lets Windows terminate the process immediately. The session's
			// signal handler exits the process after restoring the terminal.
			select {}
		}
		return 0
	})
	if ok, _, err := setHandler.Call(handler, 1); ok == 0 {
		return nil, err
	}
	return func() { setHandler.Call(handler, 0) }, nil
}
