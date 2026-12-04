package cli

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

// Explorer quotes a literal Windows path. Our receipts quote with %q, which
// doubles every path separator. Prefer the literal spelling for a UNC path.
func parsePath(line string) (string, error) {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "\"") {
		if len(line) < 2 || !strings.HasSuffix(line, "\"") {
			return "", errors.New("incomplete quoted path")
		}
		path := line[1 : len(line)-1]
		const pair = `\\`
		rawUNC := strings.HasPrefix(path, pair) && !strings.HasPrefix(path, pair+pair)
		if !rawUNC && strings.Contains(path, pair) {
			if decoded, err := strconv.Unquote(line); err == nil {
				return decoded, nil
			}
		}
		return path, nil
	}
	if strings.HasPrefix(line, "'") {
		if len(line) < 2 || !strings.HasSuffix(line, "'") {
			return "", errors.New("incomplete quoted path")
		}
		return strings.ReplaceAll(line[1:len(line)-1], "''", "'"), nil
	}
	if strings.HasPrefix(line, "~/") || strings.HasPrefix(line, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return home + line[1:], nil
	}
	return line, nil
}
