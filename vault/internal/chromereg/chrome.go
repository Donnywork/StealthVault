// Package chromereg installs the per-user Chrome native messaging manifest.
package chromereg

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const HostName = "com.donnywork.stealthvault"

//go:embed release-public-key.der
var releasePublicKey []byte

// ReleaseID is the Chrome ID of the GitHub release ZIP, in every extraction folder.
func ReleaseID() string {
	digest := sha256.Sum256(releasePublicKey)
	var id [32]byte
	for i, b := range digest[:16] {
		id[2*i] = 'a' + (b >> 4)
		id[2*i+1] = 'a' + (b & 15)
	}
	return string(id[:])
}

// make build sets this to Chrome's ID for the wallet built from the same checkout.
var buildExtensionID string

var extensionID = regexp.MustCompile("^[a-p]{32}$")

type chromeManifest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Path        string   `json:"path"`
	Type        string   `json:"type"`
	Origins     []string `json:"allowed_origins"`
}

func ValidID(id string) bool { return extensionID.MatchString(id) }

var ErrExtensionID = errors.New("enter the 32-letter StealthVault Wallet ID from chrome://extensions")

// Register installs the current executable as the per-user native host.
func Register(id string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir, err := chromeHostDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, HostName+".json")
	defaultID := buildExtensionID
	if defaultID == "" {
		defaultID = ReleaseID()
	}
	id, err = WriteManifest(path, exe, defaultID, id)
	if err != nil {
		return "", err
	}
	if err := publishChromeManifest(path); err != nil {
		return "", err
	}
	return id, nil
}

// WriteManifest preserves a previously selected wallet when selectedID is empty.
func WriteManifest(path, exe, defaultID, selectedID string) (string, error) {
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
			if json.Unmarshal(old, &previous) != nil || previous.Name != HostName || len(previous.Origins) != 1 {
				return "", errors.New("to replace the existing Chrome registration, supply the wallet extension ID explicitly")
			}
			origin := previous.Origins[0]
			previousID := strings.TrimSuffix(strings.TrimPrefix(origin, "chrome-extension://"), "/")
			if !ValidID(previousID) || origin != "chrome-extension://"+previousID+"/" {
				return "", errors.New("the existing Chrome registration has an invalid origin; supply the wallet extension ID explicitly")
			}
			id = previousID
		}
	}
	if !ValidID(id) {
		return "", ErrExtensionID
	}
	manifest := chromeManifest{Name: HostName, Description: "StealthVault desktop relay", Path: exe, Type: "stdio", Origins: []string{"chrome-extension://" + id + "/"}}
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
