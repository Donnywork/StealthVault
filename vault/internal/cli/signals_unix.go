//go:build darwin || linux

package cli

import (
	"os"
	"syscall"
)

var suspendSignals = []os.Signal{syscall.SIGTSTP}
