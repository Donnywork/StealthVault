package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testWalletID = "abcdefghijklmnopabcdefghijklmnop"

func testRegistration(path string) func(string) (string, error) {
	return func(selected string) (string, error) {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return installChromeManifest(path, exe, testWalletID, selected)
	}
}

func TestChromeManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "NativeMessagingHosts", chromeHostName+".json")
	exe := filepath.Join(dir, "Vault App", "svault")
	const other = "pppppppppppppppppppppppppppppppp"

	check := func(binary, override, wantID string) {
		t.Helper()
		gotID, err := installChromeManifest(path, binary, testWalletID, override)
		if err != nil || gotID != wantID {
			t.Fatal(gotID, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var got chromeManifest
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		if got.Name != chromeHostName || got.Type != "stdio" || got.Path != binary || got.Description == "" ||
			!reflect.DeepEqual(got.Origins, []string{"chrome-extension://" + wantID + "/"}) {
			t.Fatalf("wrong registration: %+v", got)
		}
	}
	check(exe, "", testWalletID)
	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	check(exe, "", testWalletID)
	second, err := os.Stat(path)
	if err != nil || !os.SameFile(first, second) {
		t.Fatal("repeated registration replaced the file", err)
	}

	for _, invalid := range []string{"*", "chrome-extension://" + other + "/", testWalletID[:31], testWalletID + "a"} {
		if _, err := installChromeManifest(path, exe, testWalletID, invalid); err == nil {
			t.Fatal("accepted invalid ID", invalid)
		}
	}
	check(exe, "", testWalletID)
	check(exe, other, other)
	check(filepath.Join(dir, "moved svault"), "", other)
	if err := os.WriteFile(path, []byte("invalid registration"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := installChromeManifest(path, exe, testWalletID, ""); err == nil {
		t.Fatal("replaced an unrecognized registration without a selection")
	}
	check(exe, other, other)
	fresh := filepath.Join(dir, "another", chromeHostName+".json")
	if _, err := installChromeManifest(fresh, exe, "", ""); err == nil {
		t.Fatal("registered without an extension ID")
	}
}
