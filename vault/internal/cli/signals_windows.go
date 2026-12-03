package cli

import "os"

// Windows consoles have no job-control suspend signal.
var suspendSignals []os.Signal
