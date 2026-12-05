//go:build !windows

package chromereg

import (
	"os"
	"path/filepath"
	"runtime"
)

func chromeHostDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(dir, "Google", "Chrome", "NativeMessagingHosts"), nil
	}
	if custom := os.Getenv("CHROME_USER_DATA_DIR"); custom != "" {
		return filepath.Join(custom, "NativeMessagingHosts"), nil
	}
	if custom := os.Getenv("CHROME_CONFIG_HOME"); custom != "" {
		dir = custom
	}
	return filepath.Join(dir, "google-chrome", "NativeMessagingHosts"), nil
}

// Chrome discovers the file directly on macOS and Linux.
func publishChromeManifest(string) error { return nil }
