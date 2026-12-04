package gui

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComputerAppearance(t *testing.T) {
	c := newClient(t)
	path := filepath.Join(t.TempDir(), "prefs", "appearance")
	c.api.appearanceFile = path
	page := func(want string) {
		t.Helper()
		w := httptest.NewRecorder()
		desktopHandler(c.api).ServeHTTP(w, httptest.NewRequest("GET", "wails://localhost/index.html", nil))
		if !strings.Contains(w.Body.String(), `<html lang="en" data-appearance="`+want+`">`) {
			t.Fatalf("expected initial document theme %s", want)
		}
	}
	page("auto")
	for _, choice := range []string{"dark", "light", "auto", "dark"} {
		c.call("POST", "/api/appearance", map[string]string{"choice": choice}, 200, nil)
		page(choice)
	}
	c.call("POST", "/api/appearance", map[string]string{"choice": "unknown"}, 400, nil)
	page("dark")
	other := newClient(t)
	other.api.appearanceFile = path
	if other.api.appearance() != "dark" {
		t.Fatal("different vault did not inherit computer preference")
	}
	if err := os.WriteFile(path, []byte(`dark" hidden="true`), 0600); err != nil {
		t.Fatal(err)
	}
	page("auto")
}
