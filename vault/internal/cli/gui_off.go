//go:build nogui

package cli

import "os"

func launchDefault() int {
	printUsage(os.Stderr)
	return exitUsage
}
