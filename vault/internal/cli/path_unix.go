//go:build darwin || linux

package cli

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"unicode"
)

// Preserve symlink/.. traversal and trailing slashes as typed.
func prefixDirectory(dir, path string) string {
	return strings.TrimSuffix(dir, "/") + "/" + path
}

func parsePath(line string) (string, error) {
	line = strings.TrimLeftFunc(line, unicode.IsSpace)
	if strings.HasPrefix(line, `"`) {
		// Receipts escape control bytes and quotes using Go string syntax.
		return strconv.Unquote(strings.TrimRightFunc(line, unicode.IsSpace))
	}
	var path strings.Builder
	var escaped, quoted bool
	shellQuoted := strings.HasPrefix(line, "'")
	end := 0 // exclude only unquoted, unescaped trailing padding
	for _, r := range line {
		switch {
		case escaped:
			escaped = false
		case r == '\\' && !quoted:
			escaped = true
			continue
		case r == '\'' && shellQuoted:
			quoted = !quoted
			continue
		case unicode.IsSpace(r) && !quoted:
			path.WriteRune(r)
			continue
		}
		path.WriteRune(r)
		end = path.Len()
	}
	if escaped || quoted {
		return "", errors.New("incomplete path escape or quote")
	}
	value := path.String()[:end]
	if strings.HasPrefix(line, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return prefixDirectory(home, value[2:]), nil
	}
	return value, nil
}
