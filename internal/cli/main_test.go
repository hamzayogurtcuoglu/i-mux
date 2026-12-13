package cli

import (
	"os"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

// TestMain pins the UI language: tests compare English output, and imux
// would otherwise follow the developer's LANG (tr_TR selects Turkish).
func TestMain(m *testing.M) {
	if os.Getenv("IMUX_TEST_SELF_UPDATE") == "1" {
		if code, ok := selfUpdateHelper(); ok {
			os.Exit(code)
		}
	}
	if os.Getenv("IMUX_TEST_PLUGIN") == "1" {
		os.Exit(pluginHelper())
	}
	os.Setenv("IMUX_LANG", "en")
	// The sh form whatever the system (T90.9), as internal/engine's tests.
	engine.ArgvForm = false
	// The plugins are a store in a temp folder with none (D190): no test
	// reads the real ~/.imux/plugins.json; useTestPlugins gives one its own.
	dir, err := os.MkdirTemp("", "imux-plugins-")
	if err != nil {
		panic(err)
	}
	none := func() *plugin.Store { return &plugin.Store{Home: dir, System: plugin.System()} }
	pluginStore, workspace.PluginStore = none, none
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
