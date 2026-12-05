package gui

import (
	"os"

	"github.com/Donnywork/localvault/internal/chromereg"
)

const testWalletID = "abcdefghijklmnopabcdefghijklmnop"

func testRegistration(path string) func(string) (string, error) {
	return func(selected string) (string, error) {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return chromereg.WriteManifest(path, exe, testWalletID, selected)
	}
}
