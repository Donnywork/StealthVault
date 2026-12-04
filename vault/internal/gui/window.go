//go:build !nogui && !server

package gui

import (
	"errors"
	"log/slog"
	"net/http"
	"os"

	"github.com/Donnywork/localvault/internal/core"
	"github.com/Donnywork/localvault/internal/envelope"
	"github.com/Donnywork/localvault/internal/keystore"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Run owns the session until the native event loop exits.
func Run(store *keystore.Store, scan func(*keystore.Vault, *envelope.ScanRequest) ([]envelope.Match, error)) error {
	if os.Getenv("FRONTEND_DEVSERVER_URL") != "" || os.Getenv("WAILS_INTERNAL_DEV_READY_TOKEN") != "" {
		return errors.New("external Wails development servers are disabled in StealthVault")
	}
	api := New(&core.Session{Store: store})
	api.scan = scan
	defer api.Close()
	return runWindow(api, desktopHandler(api), "com.donnywork.stealthvault")
}

func runWindow(api *API, local http.Handler, instance string) error {
	app := application.New(application.Options{
		Name:           "StealthVault",
		SingleInstance: &application.SingleInstanceOptions{UniqueID: instance},
		OnShutdown:     api.Close,
		Logger:         slog.New(slog.DiscardHandler),
		Assets: application.AssetOptions{
			DisableLogging: true,
			// This window uses the JSON API directly. Expose only vault routes,
			// including when Wails adds its own runtime asset handlers.
			Middleware: func(http.Handler) http.Handler { return local },
		},
		Windows: application.WindowsOptions{AdditionalBrowserArgs: []string{"--disable-background-networking", "--disable-component-update", "--disable-sync", "--no-first-run"}},
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "StealthVault", Width: 960, Height: 740, MinWidth: 420, MinHeight: 460,
		URL: "/", DefaultContextMenuDisabled: true,
	})
	api.chooseBackupFolder = func() (string, error) {
		return app.Dialog.OpenFile().SetTitle("Choose a backup folder").CanChooseFiles(false).
			CanChooseDirectories(true).CanCreateDirectories(true).AttachToWindow(window).PromptForSingleSelection()
	}
	api.notify = func() { application.InvokeAsync(func() { requestAttention(window) }) }
	return app.Run()
}
