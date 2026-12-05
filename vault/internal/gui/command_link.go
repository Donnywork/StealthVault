//go:build !nogui && !server

package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Called on macOS only, when running from the desktop bundle.
func addCommandLineMenu(app *application.App) {
	exe, err := os.Executable()
	if err != nil || !strings.HasSuffix(exe, ".app/Contents/MacOS/svault") {
		return
	}
	menu := application.DefaultApplicationMenu()
	menu.AddSubmenu("Tools").Add("Install command-line tool").OnClick(func(*application.Context) {
		home, err := os.UserHomeDir()
		if err == nil {
			err = installCommandLink(filepath.Join(home, ".local", "bin", "svault"), exe)
		}
		if err != nil {
			app.Dialog.Error().SetTitle("Could not install svault").SetMessage(err.Error()).Show()
			return
		}
		app.Dialog.Info().SetTitle("Command-line tool installed").SetMessage("Use ~/.local/bin/svault in Terminal. Add ~/.local/bin to your PATH to run svault by name.").Show()
	})
	app.Menu.Set(menu)
}

func installCommandLink(path, target string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	err := os.Symlink(target, path)
	if errors.Is(err, os.ErrExist) {
		if current, readErr := os.Readlink(path); readErr == nil && current == target {
			return nil
		}
		return fmt.Errorf("%s already exists. Move it first to install the command here", path)
	}
	return err
}
