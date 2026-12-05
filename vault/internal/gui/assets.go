package gui

import (
	"bytes"
	"embed"
	"net/http"
	"strings"
)

// The script-free outer document constrains navigation in the app frame.
//
//go:embed web/shell.html web/index.html web/vault.css web/app.js web/app-icon.png
var assets embed.FS

const shellPolicy = "default-src 'none'; style-src 'self'; frame-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

const pagePolicy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; form-action 'none'; object-src 'none'; frame-ancestors 'self'; base-uri 'none'"

func desktopHandler(api *API) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", pagePolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != "localhost" && r.Host != "wails.localhost" {
			http.Error(w, "Unexpected host", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "wails://localhost" && origin != "http://wails.localhost" {
			http.Error(w, "Unexpected origin", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		var name, mime string
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Security-Policy", shellPolicy)
			name, mime = "shell.html", "text/html; charset=utf-8"
		case "/index.html":
			name, mime = "index.html", "text/html; charset=utf-8"
		case "/vault.css":
			name, mime = "vault.css", "text/css; charset=utf-8"
		case "/app.js":
			name, mime = "app.js", "application/javascript; charset=utf-8"
		case "/app-icon.png":
			name, mime = "app-icon.png", "image/png"
		default:
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		body, err := assets.ReadFile("web/" + name)
		if err != nil {
			http.Error(w, "Missing desktop asset", 500)
			return
		}
		if name == "index.html" {
			// Set the saved choice before the stylesheet or window paints.
			body = bytes.Replace(body, []byte(`data-appearance="auto"`), []byte(`data-appearance="`+api.appearance()+`"`), 1)
		}
		w.Header().Set("Content-Type", mime)
		if r.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	})
}
