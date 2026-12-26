package sidebar

import (
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// TestDefaultName (D208): only the names i-mux gives a fork of an unnamed
// agent are its own.
func TestDefaultName(t *testing.T) {
	for name, want := range map[string]bool{
		"Claude ⑂":         true,
		"Claude ⑂ 2":       true,
		"claude ⑂ 12":      true,
		"Claude ⑂ ⑂":       true,
		"Claude ⑂ ⑂ 3":     true,
		"Claude":           false, // typed by the user
		"Claude 2":         false,
		"blim-developer ⑂": false, // the fork of an agent the user named
		"my Claude ⑂":      false,
		"Codex ⑂":          false, // another agent's name
		"⑂":                false,
		"":                 false,
	} {
		if got := DefaultName(name, session.Claude); got != want {
			t.Errorf("DefaultName(%q) = %v, want %v", name, got, want)
		}
	}
	if DefaultName("Claude ⑂", "") {
		t.Error("a shell has no default name")
	}
}

// TestDisplay (D208): the user's name over everything; the agent's title
// over i-mux's default name and the agent's name.
func TestDisplay(t *testing.T) {
	for _, c := range []struct {
		name, title, want string
	}{
		{"", "", "Claude"},
		{"", "Next steps", "Next steps"},
		{"mine", "Next steps", "mine"},
		{"Claude ⑂", "Next steps", "Next steps ⑂"},
		{"Claude ⑂ 2", "Next steps", "Next steps ⑂"},
		{"Claude ⑂ 2", "", "Claude ⑂ 2"},
		{"blim-developer ⑂", "Next steps", "blim-developer ⑂"},
	} {
		p := PaneRow{Agent: session.Claude, Name: c.name, Title: c.title}
		if got := p.Display("Shell"); got != c.want {
			t.Errorf("Display(name %q, title %q) = %q, want %q", c.name, c.title, got, c.want)
		}
	}
	// The Commander (D224) is marked, and called so without a name.
	for name, want := range map[string]string{"": "🎙️ Commander", "boss": "🎙️ boss"} {
		if got := (PaneRow{Agent: session.Claude, Name: name, Commander: true}).Display("Shell"); got != want {
			t.Errorf("the Commander named %q: %q, want %q", name, got, want)
		}
	}
	if got := (PaneRow{}).Display("Shell"); got != "Shell" {
		t.Errorf("a shell: %q", got)
	}
}
