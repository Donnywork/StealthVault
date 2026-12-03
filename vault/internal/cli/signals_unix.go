//go:build darwin || linux

package cli

import (
	"os"
	"os/signal"
	"syscall"
)

func notifyTerminalSignals(sigs chan os.Signal, watchSuspend bool) (func(), error) {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}
	if watchSuspend {
		signals = append(signals, syscall.SIGTSTP)
	}
	signal.Notify(sigs, signals...)
	return func() { signal.Stop(sigs) }, nil
}
