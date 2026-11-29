package paths

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/oldnames"
)

// TestMoveOldConfs (D128): the user's old-named local config becomes
// engine.local.conf, never over one already there; the old generated one
// goes.
func TestMoveOldConfs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("IMUX_HOME", home)
	write := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(home, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(home, name))
		if err != nil {
			return "<none>"
		}
		return string(b)
	}
	if err := MoveOldConfs(); err != nil {
		t.Fatalf("nothing to move: %v", err)
	}
	write(oldnames.LocalConfFile, "set -g status off\n")
	write(oldnames.ConfFile, "# generated\n")
	if err := MoveOldConfs(); err != nil {
		t.Fatal(err)
	}
	if read("engine.local.conf") != "set -g status off\n" || read(oldnames.LocalConfFile) != "<none>" || read(oldnames.ConfFile) != "<none>" {
		t.Fatalf("moved: local %q, old local %q, old generated %q", read("engine.local.conf"), read(oldnames.LocalConfFile), read(oldnames.ConfFile))
	}
	// Both: the new one stays, the old is left for the user.
	write(oldnames.LocalConfFile, "old\n")
	if err := MoveOldConfs(); err != nil {
		t.Fatal(err)
	}
	if read("engine.local.conf") != "set -g status off\n" || read(oldnames.LocalConfFile) != "old\n" {
		t.Fatal("an old local config replaced the new one")
	}
}
