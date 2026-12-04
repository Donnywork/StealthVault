package gui

import (
	"bytes"
	"embed"
	"net/http"
	"strings"
)

// Only the shipped document, stylesheet and compiled script are addressable.
//
//go:embed web/index.html web/vault.css web/app.js
var assets embed.FS

const pagePolicy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'none'; form-action 'none'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'"

func desktopHandler(api *API) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", pagePolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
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
		case "/", "/index.html":
			name, mime = "index.html", "text/html; charset=utf-8"
		case "/vault.css":
			name, mime = "vault.css", "text/css; charset=utf-8"
		case "/app.js":
			name, mime = "app.js", "application/javascript; charset=utf-8"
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
