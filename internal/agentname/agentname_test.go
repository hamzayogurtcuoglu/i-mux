package agentname

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

func TestName(t *testing.T) {
	for _, c := range []struct{ name, title, want string }{
		{"", "", ""},
		{"", "Fix the login bug", "Fix the login bug"},
		{"Login work", "Fix the login bug", "Login work"},
		{"Login work", "", "Login work"},
		{"Claude ⑂ 2", "Fix the login bug", "Fix the login bug ⑂"},
		{"Claude ⑂", "", "Claude ⑂"},
		{"Claude", "Fix the login bug", "Claude"}, // typed by the user
	} {
		if got := Name(c.name, c.title, session.Claude); got != c.want {
			t.Errorf("Name(%q, %q) = %q, want %q", c.name, c.title, got, c.want)
		}
	}
}

func TestDefaultName(t *testing.T) {
	for name, want := range map[string]bool{
		"Claude ⑂": true, "Claude ⑂ 2": true, "claude ⑂ ⑂": true,
		"Claude": false, "Claude 2": false, "My ⑂": false, "Claude ⑂ x": false,
	} {
		if got := DefaultName(name, session.Claude); got != want {
			t.Errorf("DefaultName(%q) = %v, want %v", name, got, want)
		}
	}
	if DefaultName("Claude ⑂", "") {
		t.Error("a shell's name is never a fork's default")
	}
}

func TestCleanTitle(t *testing.T) {
	for title, want := range map[string]string{
		"✳ Fix the login bug": "Fix the login bug",
		"⠂ Working":           "Working",
		"claude":              "",
		"~/src/app":           "",
		"/usr/bin":            "",
		"zsh":                 "",
		"macbook":             "",
		"macbook.local":       "",
	} {
		if got := CleanTitle(title, "macbook.local", session.Claude); got != want {
			t.Errorf("CleanTitle(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestCut(t *testing.T) {
	if got := Cut("short", 10); got != "short" {
		t.Errorf("Cut kept %q", got)
	}
	long := strings.Repeat("ş", 100)
	got := Cut(long, MaxTitle)
	if n := len([]rune(got)); n != MaxTitle || !strings.HasSuffix(got, "…") {
		t.Errorf("Cut gave %d runes: %q", n, got)
	}
}
