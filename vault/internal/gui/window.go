//go:build !nogui && !server

package gui

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"runtime"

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
	// Both engines accept environment overrides before window creation. A
	// remote inspector can open an IP listener even with production assets.
	var overrides []string
	switch runtime.GOOS {
	case "windows":
		overrides = []string{"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"}
	case "linux":
		overrides = []string{"WEBKIT_INSPECTOR_SERVER", "WEBKIT_INSPECTOR_HTTP_SERVER"}
	}
	for _, key := range overrides {
		if os.Getenv(key) != "" {
			return errors.New("unset " + key + " before starting the offline desktop window")
		}
	}
	api := New(&core.Session{Store: store})
	api.scan = scan
	defer api.Close()
	return runWindow(api, desktopHandler(api), "com.donnywork.stealthvault")
}

func runWindow(api *API, local http.Handler, instance string) error {
	icon, err := assets.ReadFile("web/app-icon.png")
	if err != nil {
		return err
	}
	app := application.New(application.Options{
		Name:           "StealthVault",
		Icon:           icon,
		SingleInstance: &application.SingleInstanceOptions{UniqueID: instance},
		OnShutdown:     api.Close,
		Logger:         slog.New(slog.DiscardHandler),
		Assets: application.AssetOptions{
			DisableLogging: true,
			// This window uses the JSON API directly. Expose only vault routes,
			// including when Wails adds its own runtime asset handlers.
			Middleware: func(http.Handler) http.Handler { return local },
		},
		Windows: application.WindowsOptions{AdditionalBrowserArgs: []string{
			"--disable-background-networking", "--disable-component-update", "--disable-sync", "--no-first-run",
			// Wails serves wails.localhost in-process. No request from this
			// webview requires DNS resolution or a system proxy.
			`--host-resolver-rules="MAP * ^NOTFOUND"`, "--no-proxy-server",
		}},
	})
	if runtime.GOOS == "darwin" {
		addCommandLineMenu(app)
	}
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
