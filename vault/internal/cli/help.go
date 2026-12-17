package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/Donnywork/localvault/internal/keystore"
)

// Keep each command's help and entry point together.
type cliCommand struct {
	name, args, description string
	run                     func([]string) error
}

func commands() []cliCommand {
	return []cliCommand{
		{"tui", "", "Start an interactive vault session.", cmdTUI},
		{"browser", "install [EXTENSION_ID]", "Register this executable with Chrome for the current user.", cmdBrowser},
		{"native-host", "", "Relay framed browser requests to the listening vault.", cmdNativeHost},
		{"new", "", "Generate a key and save it in the vault. Creates the vault on first use.", cmdNew},
		{"accounts", "", "List public addresses in the vault.", cmdAccounts},
		{"stealth", "init|show ADDRESS", "Create a stealth profile or show its public meta-address.", cmdStealth},
		{"config", "[set KEY VALUE]", "Show fee limits, or review and confirm a change.", cmdConfig},
		{"inspect", "[FILE|-]", "Decode and review a request without signing.", cmdInspect},
		{"sign", "[-o FILE] [FILE|-]", "Review, approve and sign. Writes the response to stdout or a new file.", cmdSign},
		{"verify", "FILE", "Verify a vault file and its complete Transaction history offline.", cmdVerify},
		{"history", "clear [-vault FILE] (-all | -older-than Nd)", "Preview and confirm removal from Transaction history.", cmdHistory},
		{"export", "[-format localvault|v3] ADDRESS FILE", "Export one key with its own password.", cmdExport},
		{"import", "FILE", "Import one ordinary account from a key export.", cmdImport},
		{"version", "", "Print the StealthVault version.", cmdVersion},
	}
}

func findCommand(name string) (cliCommand, bool) {
	for _, cmd := range commands() {
		if cmd.name == name {
			return cmd, true
		}
	}
	return cliCommand{}, false
}

func (c cliCommand) synopsis() string {
	if c.args == "" {
		return progName + " " + c.name
	}
	return progName + " " + c.name + " " + c.args
}

func (c cliCommand) help(w io.Writer) {
	fmt.Fprintf(w, "Usage: %s\n%s\n", c.synopsis(), c.description)
}

func commandFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() {
		cmd, _ := findCommand(name)
		cmd.help(fs.Output())
		fs.PrintDefaults()
	}
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) error {
	err := fs.Parse(args)
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		return errUsage
	}
	return err
}

func cmdVersion(args []string) error {
	fs := commandFlags("version")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return usageErr("version takes no arguments")
	}
	fmt.Println(progName, buildVersion)
	return nil
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "StealthVault — offline Ethereum signing vault (Sepolia only)\n\nUsage:")
	for _, cmd := range commands() {
		fmt.Fprintf(w, "  %-52s %s\n", cmd.synopsis(), cmd.description)
	}
	fmt.Fprintf(w, "\nRun %s help COMMAND for its arguments and flags.\n", progName)
	fmt.Fprintf(w, `For vault commands, place -vault FILE before positional arguments.
The default is $%s or StealthVault/personal.lvault under your OS user config directory.
Signing requests can come from a file, piped stdin or an interactive paste.
Passwords and approvals are read from the terminal. To browse Transaction history, unlock the TUI and type history.
`, keystore.EnvFile)
}
