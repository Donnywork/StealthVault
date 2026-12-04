// Command svault-launcher is the console-subsystem companion to the Windows
// desktop executable. It waits so shells and pipelines see the vault's status.
package main

import (
	"os"
	"os/signal"
	"path/filepath"
	"strings"
)

func main() {
	self, err := os.Executable()
	if err != nil {
		fail(err)
	}
	desktop := strings.TrimSuffix(self, filepath.Ext(self)) + ".exe"
	// The child shares this console and handles Ctrl+C during terminal cleanup.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	child, err := os.StartProcess(desktop, append([]string{desktop}, os.Args[1:]...), &os.ProcAttr{
		Files: []*os.File{os.Stdin, os.Stdout, os.Stderr},
	})
	if err != nil {
		fail(err)
	}
	state, err := child.Wait()
	if err != nil {
		fail(err)
	}
	os.Exit(state.ExitCode())
}

func fail(err error) {
	os.Stderr.WriteString("svault launcher: " + err.Error() + "\n")
	os.Exit(1)
}
