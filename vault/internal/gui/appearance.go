package gui

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func computerAppearanceFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "StealthVault", "appearance")
}

func validAppearance(choice string) bool {
	return choice == "auto" || choice == "light" || choice == "dark"
}

// Only these three literal values can enter the embedded HTML.
func (a *API) appearance() string {
	f, err := os.Open(a.appearanceFile)
	if err == nil {
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, 16))
		if choice := strings.TrimSpace(string(b)); err == nil && len(b) < 16 && validAppearance(choice) {
			return choice
		}
	}
	return "auto"
}

func (a *API) setAppearance(r *http.Request) (any, error) {
	var in struct {
		Choice string `json:"choice"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !validAppearance(in.Choice) {
		return nil, fmt.Errorf("%w: choose auto, light or dark", errBadInput)
	}
	if a.appearanceFile == "" {
		return nil, errors.New("cannot find the computer’s settings directory")
	}
	dir := filepath.Dir(a.appearanceFile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, ".appearance-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, writeErr := io.WriteString(f, in.Choice+"\n")
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return nil, err
	}
	if err := os.Rename(f.Name(), a.appearanceFile); err != nil {
		return nil, err
	}
	return in, nil
}
