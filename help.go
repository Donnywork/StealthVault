package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// Keep each command's help and entry point together.
type cliCommand struct {
	name, args, description string
	run                     func([]string) error
}

func commands() []cliCommand {
	return []cliCommand{
		{"tui", "", "Start an interactive vault session.", cmdTUI},
		{"new", "", "Generate a key and save it in the vault. Creates the vault on first use.", cmdNew},
		{"accounts", "", "List public addresses in the vault.", cmdAccounts},
		{"stealth", "init|show ADDRESS", "Create a stealth profile or show its public meta-address.", cmdStealth},
		{"config", "[set KEY VALUE]", "Show fee limits, or review and confirm a change.", cmdConfig},
		{"inspect", "[FILE|-]", "Decode and review a request without signing.", cmdInspect},
		{"sign", "[-o FILE] [FILE|-]", "Review, approve and sign. Writes the response to stdout or a new file.", cmdSign},
		{"backup", "[FILE]", "Save keys, signing history and fee limits in one encrypted .lvbackup file. Omit FILE to choose a path interactively.", cmdBackup},
		{"restore", "-keystore NEW_DIR FILE", "Restore a .lvbackup file into a new directory.", cmdRestore},
		{"verify-backup", "FILE", "Check a backup or key file without restoring it.", cmdVerifyBackup},
		{"export", "[-format localvault|v3] ADDRESS FILE", "Export one key with its own password.", cmdExport},
		{"import", "FILE", "Add keys from an export or vault.json copy.", cmdImport},
		{"version", "", "Print the LocalVault version.", cmdVersion},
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
		return "localvault " + c.name
	}
	return "localvault " + c.name + " " + c.args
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
	fmt.Println("localvault", version)
	return nil
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "LocalVault — offline Ethereum signing vault (Sepolia only)\n\nUsage:")
	for _, cmd := range commands() {
		fmt.Fprintf(w, "  %-52s %s\n", cmd.synopsis(), cmd.description)
	}
	fmt.Fprint(w, `
Run localvault help COMMAND for its arguments and flags.
For vault commands, place -keystore DIR before positional arguments.
The default is $LOCALVAULT_KEYSTORE or LocalVault/keystore under your OS user config directory.
Signing requests can come from a file, piped stdin or an interactive paste.
Passwords and approvals are read from the terminal. To browse history, unlock the TUI and type history.
`)
}
