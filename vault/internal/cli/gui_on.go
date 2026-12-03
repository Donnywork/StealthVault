//go:build !nogui

package cli

import (
	"fmt"
	"os"
)

// P10 will open the Wails window here.
func launchDefault() int {
	fmt.Fprintln(os.Stderr, "The desktop window is not available yet. Run 'svault tui' for the terminal interface.")
	return exitError
}
