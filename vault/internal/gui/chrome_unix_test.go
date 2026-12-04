//go:build darwin || linux

package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRegisterChromeForCurrentUser(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CHROME_CONFIG_HOME", "")
	t.Setenv("CHROME_USER_DATA_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir := filepath.Join(home, ".config", "google-chrome", "NativeMessagingHosts")
	if runtime.GOOS == "darwin" {
		dir = filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "NativeMessagingHosts")
	}
	id, err := registerChrome(testWalletID)
	if err != nil || id != testWalletID {
		t.Fatal(id, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, chromeHostName+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest chromeManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil || manifest.Path != exe {
		t.Fatal(manifest.Path, err)
	}
}
