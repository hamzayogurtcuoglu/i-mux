//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCtrlZNeverSuspendsAgent (D207, T181.1): a real client's Ctrl+Z in a
// pane where i-mux runs Claude Code reaches it as Claude Code's undo
// (Ctrl+_), in another agent's pane not at all (the status line says why),
// and in any other pane as Ctrl+Z.
func TestCtrlZNeverSuspendsAgent(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, _ := h.startWithSidebar()
	h.run("claude", 1)
	got := filepath.Join(t.TempDir(), "keys")
	// A pane that writes down every byte it reads, raw.
	pane := strings.TrimSpace(h.mustEngine("split-window", "-h", "-t", agentPane, "-P", "-F", "#{pane_id}",
		"sh", "-c", "stty raw -echo; exec dd bs=1 of='"+got+"' 2>/dev/null"))
	h.mustEngine("select-pane", "-t", pane)
	c, _ := h.attach(160, 40)
	read := func() string {
		b, _ := os.ReadFile(got)
		return string(b)
	}
	h.waitFor("the pane reading raw", 10*time.Second, func() bool {
		out, _ := h.engine("display-message", "-p", "-t", pane, "#{pane_current_command}")
		return strings.TrimSpace(out) == "dd"
	})

	h.mustEngine("set-option", "-p", "-t", pane, "@imux_agent", "claude")
	c.Write("\x1a")
	h.waitFor("Claude Code's undo", 10*time.Second, func() bool { return read() != "" })
	if r := read(); r != "\x1f" {
		t.Fatalf("Claude Code got %q, want Ctrl+_", r)
	}

	h.mustEngine("set-option", "-p", "-t", pane, "@imux_agent", "codex")
	c.Write("\x1a")
	h.waitFor("the word on the status line", 10*time.Second, func() bool {
		for _, r := range h.records() {
			if len(r.Args) > 0 && strings.HasPrefix(r.Args[len(r.Args)-1], "Ctrl+Z would suspend this agent") {
				return true
			}
		}
		return strings.Contains(c.Text(), "Ctrl+Z would suspend")
	})

	h.mustEngine("set-option", "-p", "-u", "-t", pane, "@imux_agent")
	c.Write("x\x1a")
	h.waitFor("the key in a pane with no agent", 10*time.Second, func() bool { return strings.HasSuffix(read(), "x\x1a") })
	if r := read(); r != "\x1fx\x1a" {
		t.Errorf("the pane got %q, want Ctrl+_, then nothing for the other agent, then x and Ctrl+Z", r)
	}
}
