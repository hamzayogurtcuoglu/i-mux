package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

// TestBundledPlugins (D193): the plugins this repository has read without
// an error or a warning, and each has a README.
func TestBundledPlugins(t *testing.T) {
	manifests, err := filepath.Glob(filepath.Join("..", "..", "plugins", "*", ManifestFile))
	if err != nil || len(manifests) == 0 {
		t.Fatalf("no plugin under plugins/: %v", err)
	}
	for _, f := range manifests {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		m, warnings, err := Parse(b)
		if err != nil || len(warnings) > 0 {
			t.Errorf("%s: %v %v", f, err, warnings)
			continue
		}
		if m.ID != filepath.Base(filepath.Dir(f)) {
			t.Errorf("%s: id %q is not its folder's name", f, m.ID)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(f), "README.md")); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
