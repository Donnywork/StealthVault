package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	"github.com/Donnywork/localvault/internal/tty"
)

// go run may use either a temporary work directory or the Go build cache.
var goRunExecutable = regexp.MustCompile(`(/go-build[0-9]+/b[0-9]+/exe/|/[a-f0-9]{2}/[a-f0-9]{64}-d/)[^/]+$`)

// Use this build and vault even when the user reopens them from another directory.
func vaultCommand(command, vault string) string {
	binary, err := os.Executable()
	if err != nil {
		binary = os.Args[0]
	}
	if abs, err := filepath.Abs(vault); err == nil {
		vault = abs
	}
	launcher := shellPath(binary)
	if runtime.GOOS == "windows" {
		companion := strings.TrimSuffix(binary, filepath.Ext(binary)) + ".com"
		if info, err := os.Stat(companion); err == nil && info.Mode().IsRegular() {
			launcher = shellPath(companion)
		}
		launcher = "& " + launcher
	}
	if goRunExecutable.MatchString(filepath.ToSlash(binary)) {
		_, source, _, _ := runtime.Caller(0)
		project := filepath.Join(filepath.Dir(source), "..", "..")
		if !filepath.IsAbs(source) { // go run -trimpath . from the repository
			project, _ = os.Getwd()
		}
		launcher = "go -C " + shellPath(project) + " run ."
	}
	return launcher + " " + command + " -vault " + shellPath(vault)
}

func shellPath(path string) string {
	if runtime.GOOS == "windows" {
		return "'" + strings.ReplaceAll(path, "'", "''") + "'"
	}
	if strings.IndexFunc(path, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		// Bash and zsh accept ANSI-C quoting. Keep control bytes off the terminal.
		quoted := strconv.QuoteToASCII(path)
		return "$'" + strings.ReplaceAll(quoted[1:len(quoted)-1], "'", "\\'") + "'"
	}
	return "'" + strings.ReplaceAll(path, "'", "'\\''") + "'"
}

func showCurrentDirectory(t *tty.TTY) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("cannot determine the current directory: %w", err)
	}
	return t.Printf("Current directory: %q\n", cwd)
}
