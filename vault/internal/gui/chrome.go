package gui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const chromeHostName = "com.donnywork.stealthvault"

// make build sets this to Chrome's ID for the wallet built from the same checkout.
var buildExtensionID string

var chromeExtensionID = regexp.MustCompile("^[a-p]{32}$")

type chromeManifest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Path        string   `json:"path"`
	Type        string   `json:"type"`
	Origins     []string `json:"allowed_origins"`
}

func registerChrome(id string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir, err := chromeHostDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, chromeHostName+".json")
	id, err = installChromeManifest(path, exe, buildExtensionID, id)
	if err != nil {
		return "", err
	}
	if err := publishChromeManifest(path); err != nil {
		return "", err
	}
	return id, nil
}

func installChromeManifest(path, exe, defaultID, selectedID string) (string, error) {
	if !filepath.IsAbs(path) || !filepath.IsAbs(exe) {
		return "", errors.New("Chrome registration requires absolute paths")
	}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	id := selectedID
	if id == "" {
		id = defaultID
		if err == nil {
			var previous chromeManifest
			if json.Unmarshal(old, &previous) != nil || previous.Name != chromeHostName || len(previous.Origins) != 1 {
				return "", errors.New("to replace the existing Chrome registration, enter your wallet’s extension ID under Browser wallet → Set up again")
			}
			origin := previous.Origins[0]
			previousID := strings.TrimSuffix(strings.TrimPrefix(origin, "chrome-extension://"), "/")
			if !chromeExtensionID.MatchString(previousID) || origin != "chrome-extension://"+previousID+"/" {
				return "", errors.New("the existing Chrome registration has an invalid origin; enter your wallet’s extension ID under Browser wallet → Set up again")
			}
			id = previousID
		}
	}
	if !chromeExtensionID.MatchString(id) {
		return "", fmt.Errorf("%w: enter the 32-letter StealthVault Wallet ID from chrome://extensions under Wallet extension ID, then choose Set up browser wallet", errBadInput)
	}
	manifest := chromeManifest{Name: chromeHostName, Description: "StealthVault desktop relay", Path: exe, Type: "stdio", Origins: []string{"chrome-extension://" + id + "/"}}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if bytes.Equal(old, data) {
		return id, nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".stealthvault-host-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return "", err
	}
	return id, os.Rename(f.Name(), path)
}
