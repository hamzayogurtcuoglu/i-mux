package workspace

import (
	"os"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
)

// TestMain runs the tests in the sh form whatever the system (T90.9), as
// internal/engine's do: the menus' commands are compared as sh lines, and the
// argv form of Windows has tests of its own.
//
// The plugins are a store in a temp folder with none (D190): a menu built
// by a test never reads the real ~/.imux/plugins.json.
func TestMain(m *testing.M) {
	engine.ArgvForm = false
	dir, err := os.MkdirTemp("", "imux-plugins-")
	if err != nil {
		panic(err)
	}
	PluginStore = func() *plugin.Store { return &plugin.Store{Home: dir, System: plugin.System()} }
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
