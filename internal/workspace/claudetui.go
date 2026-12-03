package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// The variables that pick Claude Code's renderer (D148).
const (
	envClaudeNoFlicker   = "CLAUDE_CODE_NO_FLICKER"
	envClaudeNoAltScreen = "CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN"
)

// claudeFullscreen adds to env what starts Claude Code in its fullscreen
// renderer (D148): it takes the mouse, so a drag selects in Claude and is
// copied on release, instead of entering the engine's copy mode. Nothing
// when the config turns it off or the user chose a renderer: either
// variable in the environment, or a tui key in Claude's user settings (what
// Claude's /tui saves). Variables the system adds (claudeFullscreenExtra)
// keep a value the user set.
func (w *WS) claudeFullscreen(env map[string]string) {
	if !w.Cfg.Workspace.ClaudeFullscreen {
		return
	}
	for _, k := range []string{envClaudeNoFlicker, envClaudeNoAltScreen} {
		if _, ok := os.LookupEnv(k); ok {
			return
		}
	}
	home := session.Env{ClaudeHome: w.Cfg.Agent(string(session.Claude)).Home}.Resolve(session.Claude)
	if claudeChoseTUI(filepath.Join(home, "settings.json")) {
		return
	}
	env[envClaudeNoFlicker] = "1"
	for _, kv := range claudeFullscreenExtra {
		if _, ok := os.LookupEnv(kv[0]); !ok {
			env[kv[0]] = kv[1]
		}
	}
}

// claudeChoseTUI reports whether Claude's settings file at path names a
// renderer (its tui key). A missing or unreadable file names none.
func claudeChoseTUI(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var s map[string]json.RawMessage
	if json.Unmarshal(b, &s) != nil {
		return false
	}
	_, ok := s["tui"]
	return ok
}
