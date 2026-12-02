package cli

import "testing"

// TestOnlySidebars (D141): a window whose panes are its sidebars alone is a
// tab left empty by a moved pane; one with an agent, a terminal (no role) or
// the editor is not.
func TestOnlySidebars(t *testing.T) {
	for in, want := range map[string]bool{
		"sidebar\n":         true,
		"sidebar":           true,
		"sidebar\n\n":       false,
		"sidebar\neditor\n": false,
		"":                  false,
		"\n":                false,
		"empty\n":           false,
	} {
		if got := OnlySidebars(in); got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}
