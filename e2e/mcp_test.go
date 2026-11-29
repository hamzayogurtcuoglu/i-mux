//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMCPSelf (D123): `imux mcp self on` adds i-mux's MCP server to every
// installed CLI with each CLI's own command (here the fakes, which log
// them), `imux mcp ls` reads it back from Claude's own file, and `self off`
// removes it from one CLI.
func TestMCPSelf(t *testing.T) {
	h := newH(t, "")
	out, errOut, err := h.imux("mcp", "self", "on")
	if err != nil {
		t.Fatalf("self on: %v\n%s%s", err, out, errOut)
	}
	for _, a := range []string{"claude", "codex", "copilot", "antigravity", "opencode"} {
		got := h.readFile(filepath.Join(h.Log, a+".mcp"))
		if !strings.Contains(got, "mcp add") || !strings.Contains(got, "imux") || !strings.Contains(got, "serve") {
			t.Errorf("%s: %q", a, got)
		}
	}
	// What Claude would have written (in CLAUDE_CONFIG_DIR): imux mcp ls
	// reads it from its file.
	claudeJSON := `{"mcpServers":{"imux":{"type":"stdio","command":"` + strings.ReplaceAll(h.Bin, `\`, `\\`) + `","args":["mcp","serve"],"env":{}}}}`
	if err := os.WriteFile(filepath.Join(h.Homes.Claude, ".claude.json"), []byte(claudeJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, err = h.imux("mcp", "ls")
	if err != nil || !strings.Contains(out, "imux") || !strings.Contains(out, "✓") {
		t.Fatalf("ls: %v\n%s", err, out)
	}
	if out, errOut, err := h.imux("mcp", "self", "off", "--cli", "claude"); err != nil {
		t.Fatalf("self off: %v\n%s%s", err, out, errOut)
	}
	if got := h.readFile(filepath.Join(h.Log, "claude.mcp")); !strings.Contains(got, "mcp remove -s user imux") {
		t.Fatalf("claude after off: %q", got)
	}
}
