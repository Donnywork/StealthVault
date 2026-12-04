package chromereg

import (
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/sys/windows/registry"
)

func TestChromeRegistry(t *testing.T) {
	name := `Software\StealthVault-Test-` + uuid.NewString()
	t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, name) })
	for _, dir := range []string{"first", "moved vault"} {
		path := filepath.Join(t.TempDir(), dir, HostName+".json")
		if err := setChromeManifestKey(name, path); err != nil {
			t.Fatal(err)
		}
		k, err := registry.OpenKey(registry.CURRENT_USER, name, registry.QUERY_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		value, kind, err := k.GetStringValue("")
		k.Close()
		if err != nil || kind != registry.SZ || value != path {
			t.Fatal(value, kind, err)
		}
	}
}
