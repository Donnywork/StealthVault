package chromereg

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const chromeHostKey = `Software\Google\Chrome\NativeMessagingHosts\` + HostName

func chromeHostDir() (string, error) {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		return "", errors.New("cannot locate LocalAppData for Chrome registration")
	}
	return filepath.Join(dir, "StealthVault", "NativeMessagingHosts"), nil
}

func publishChromeManifest(path string) error {
	return setChromeManifestKey(chromeHostKey, path)
}

func setChromeManifestKey(name, path string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, name, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue("", path)
}
