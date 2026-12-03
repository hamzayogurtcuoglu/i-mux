package engine

import (
	"strings"
	"testing"
)

// TestTabStripConf (D145): with tabs and the mouse, the wheel and ‹ › are
// bound on the tab bar (a second press on ‹ › within 300 ms too, which the
// engine reports as another key) and the formulas they read are set; the hook that
// forgets the strip's place comes after the sidebars' pane-focus-in line,
// which drops a hook's other commands. Without tabs the wheel keeps the
// engine's default, bound again for a reload that turned the tabs off.
func TestTabStripConf(t *testing.T) {
	in := confInput("3.8")
	got := GenerateConf(in)
	for _, want := range []string{
		"bind -n WheelDownStatus ", "bind -n WheelUpStatus ", "bind -n WheelDownStatusDefault ",
		"bind -n WheelUpStatusDefault ", "bind -n MouseDown1StatusDefault ", "set -g  " + optTabsRight + " ", "set -g  " + optTabsKeep + " ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	sidebars, forget := strings.Index(got, "set-hook -g pane-focus-in "), strings.Index(got, "set-hook -g 'pane-focus-in[9]' ")
	if sidebars < 0 || forget < sidebars {
		t.Errorf("pane-focus-in hooks at %d and %d", sidebars, forget)
	}
	keys := strings.Join(BoundKeys(in), ",")
	for _, k := range []string{
		"root WheelUpStatus", "root WheelDownStatus", "root WheelUpStatusDefault", "root WheelDownStatusDefault",
		"root MouseDown1StatusDefault", "root SecondClick1StatusDefault", "root TripleClick1StatusDefault",
	} {
		if !strings.Contains(keys+",", k+",") {
			t.Errorf("bound keys without %q: %s", k, keys)
		}
	}

	in.Cfg.Workspace.Tabs = false
	got = GenerateConf(in)
	if !strings.Contains(got, "bind -n WheelDownStatus next-window\n") || !strings.Contains(got, "bind -n WheelUpStatus previous-window\n") ||
		strings.Contains(got, OptTabsX) || strings.Contains(strings.Join(BoundKeys(in), ","), "StatusDefault") {
		t.Error("tabs off: the wheel's defaults, and nothing of the strip")
	}
}
