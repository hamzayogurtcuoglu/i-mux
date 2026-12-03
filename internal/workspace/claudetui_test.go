package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// noRendererEnv clears the variables that pick Claude's renderer for the
// test, whatever the environment running it has.
func noRendererEnv(t *testing.T) {
	t.Helper()
	keys := []string{envClaudeNoFlicker, envClaudeNoAltScreen}
	for _, kv := range claudeFullscreenExtra {
		keys = append(keys, kv[0])
	}
	for _, k := range keys {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
}

// Claude starts in its fullscreen renderer (D148) unless the user chose one:
// the config, either variable, or a tui key in Claude's own settings.
func TestClaudeFullscreen(t *testing.T) {
	w, _, h := testWS(t)
	w.Cfg.Workspace.ClaudeFullscreen = true
	noRendererEnv(t)
	settings := filepath.Join(h.Claude, "settings.json")
	run := func() map[string]string {
		env := map[string]string{}
		w.claudeFullscreen(env)
		return env
	}

	env := run()
	if env[envClaudeNoFlicker] != "1" {
		t.Fatalf("no choice made: %v", env)
	}
	for _, kv := range claudeFullscreenExtra {
		if env[kv[0]] != kv[1] {
			t.Fatalf("%s: %v", kv[0], env)
		}
	}
	if len(env) != 1+len(claudeFullscreenExtra) {
		t.Fatalf("only the renderer's variables: %v", env)
	}

	// Settings that name no renderer, or cannot be read, change nothing.
	for _, body := range []string{`{"model":"opus"}`, `not json`} {
		if err := os.WriteFile(settings, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if env := run(); env[envClaudeNoFlicker] != "1" {
			t.Fatalf("settings %s: %v", body, env)
		}
	}

	// Claude's /tui saved a renderer: i-mux leaves it be.
	if err := os.WriteFile(settings, []byte(`{"tui":"classic"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if env := run(); len(env) != 0 {
		t.Fatalf("tui saved: %v", env)
	}
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}

	// The configured home is where Claude's settings are read.
	other := filepath.Join(h.Home, "claude-other")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "settings.json"), []byte(`{"tui":"fullscreen"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	w.Cfg.Agents["claude"].Home = other
	if env := run(); len(env) != 0 {
		t.Fatalf("tui in the configured home: %v", env)
	}
	w.Cfg.Agents["claude"].Home = ""

	// A variable the user set, even empty or 0, is their choice.
	for _, k := range []string{envClaudeNoFlicker, envClaudeNoAltScreen} {
		t.Setenv(k, "0")
		if env := run(); len(env) != 0 {
			t.Fatalf("%s set: %v", k, env)
		}
		_ = os.Unsetenv(k)
	}

	w.Cfg.Workspace.ClaudeFullscreen = false
	if env := run(); len(env) != 0 {
		t.Fatalf("turned off: %v", env)
	}
}

// Only Claude's spec gets the renderer, and a pane's environment (D84),
// applied after it, may set its own value.
func TestClaudeFullscreenSpec(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, _, h := testWS(t)
	w.Cfg.Workspace.ClaudeFullscreen = true
	noRendererEnv(t)
	s, _, err := w.Spec(Launch{Agent: "claude", CWD: h.Project})
	if err != nil {
		t.Fatal(err)
	}
	if s.Env[envClaudeNoFlicker] != "1" {
		t.Fatalf("claude: %v", s.Env)
	}
	s, _, err = w.Spec(Launch{Agent: "antigravity", CWD: h.Project})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Env[envClaudeNoFlicker]; ok {
		t.Fatalf("antigravity: %v", s.Env)
	}
	writeEnv(t, "classic", envClaudeNoFlicker+"=0\n")
	s, _, err = w.Spec(Launch{Agent: "claude", CWD: h.Project, Env: "classic"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Env[envClaudeNoFlicker] != "0" {
		t.Fatalf("the pane's environment: %v", s.Env)
	}
}
