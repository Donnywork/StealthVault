package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"
)

// go run may use either a temporary work directory or the Go build cache.
var goRunExecutable = regexp.MustCompile(`(/go-build[0-9]+/b[0-9]+/exe/|/[a-f0-9]{2}/[a-f0-9]{64}-d/)[^/]+$`)

// Use this build and vault even when the user reopens them from another directory.
func vaultCommand(command, dir string) string {
	binary, err := os.Executable()
	if err != nil {
		binary = os.Args[0]
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	launcher := shellPath(binary)
	if goRunExecutable.MatchString(binary) {
		_, source, _, _ := runtime.Caller(0)
		project := filepath.Dir(source)
		if !filepath.IsAbs(source) { // go run -trimpath . from the repository
			project, _ = os.Getwd()
		}
		launcher = "go -C " + shellPath(project) + " run ."
	}
	return launcher + " " + command + " -keystore " + shellPath(dir)
}

func shellPath(path string) string {
	if strings.IndexFunc(path, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		// Bash and zsh accept ANSI-C quoting. Keep control bytes off the terminal.
		quoted := strconv.QuoteToASCII(path)
		return "$'" + strings.ReplaceAll(quoted[1:len(quoted)-1], "'", "\\'") + "'"
	}
	return "'" + strings.ReplaceAll(path, "'", "'\\''") + "'"
}
