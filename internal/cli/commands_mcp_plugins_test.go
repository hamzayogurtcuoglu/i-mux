package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
)

// TestMCPPluginToolsList (D202): only the here commands of the plugins
// that run are tools, named <plugin>_<command>, their words on one line
// without control characters; a disabled plugin has none.
func TestMCPPluginToolsList(t *testing.T) {
	s, _ := useTestPlugins(t)
	dir := t.TempDir()
	manifest := "id = \"web\"\nname = \"Web\"\nversion = \"1\"\ndescription = \"A browser\\nfor\\u001b[2J you\"\n" +
		"[[command]]\nid = \"agent\"\ntitle = \"Drive it\"\nin = \"here\"\nrun = [\"w\"]\n" +
		"[[command]]\nid = \"show\"\ntitle = \"Show it\"\nin = \"tab\"\nrun = [\"w\"]\n"
	if err := os.WriteFile(filepath.Join(dir, plugin.ManifestFile), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Link(dir); err != nil {
		t.Fatal(err)
	}
	m := mcpPlugins{store: pluginStore, self: func() (string, error) { return "imux", nil }}
	tools := m.Tools()
	if len(tools) != 1 || tools[0].Name != "web_agent" || tools[0].Plugin != "web" || tools[0].Command != "agent" {
		t.Fatalf("tools %+v", tools)
	}
	if want := "Drive it. Web: A browser for[2J you (an i-mux plugin's command for agents; start with args [\"help\"])"; tools[0].Description != want {
		t.Errorf("description %q", tools[0].Description)
	}
	if err := s.SetEnabled("web", false); err != nil {
		t.Fatal(err)
	}
	if tools := m.Tools(); len(tools) != 0 {
		t.Errorf("a disabled plugin's tools: %+v", tools)
	}
}
