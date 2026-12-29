//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCopyReachesClipboard (D114): text a program in an agent's pane copies
// with OSC 52 becomes a paste buffer, which the engine passes on to the
// terminal's clipboard (set-clipboard on), and the agent starts with
// COPILOT_MULTIPLEXER=none, so Copilot copies with that plain OSC 52.
func TestCopyReachesClipboard(t *testing.T) {
	t.Setenv("COPILOT_MULTIPLEXER", "")
	if err := os.Unsetenv("COPILOT_MULTIPLEXER"); err != nil {
		t.Fatal(err)
	}
	h := newH(t, "")
	h.control("copilot", "printf '%s' \"${COPILOT_MULTIPLEXER-unset}\" >\"$log/$agent-$n.mux\"\n"+
		"printf '\\033]52;c;Y29waWVkIGJ5IGNvcGlsb3Q=\\007'\n"+ // "copied by copilot"
		"sleep 60\n")
	h.startSession("copilot")
	h.run("copilot", 1)
	mux := filepath.Join(h.Log, "copilot-1.mux")
	h.waitFor("the agent's COPILOT_MULTIPLEXER", 5*time.Second, func() bool {
		return h.readFile(mux) != ""
	})
	if v := h.readFile(mux); v != "none" {
		t.Fatalf("COPILOT_MULTIPLEXER in the agent's pane: %q", v)
	}
	h.waitFor("the copy as a paste buffer", 5*time.Second, func() bool {
		out, err := h.engine("show-buffer")
		return err == nil && out == "copied by copilot"
	})
}

// TestWrappedCopyKeepsDrawing (D234): an agent that copies as Claude Code does inside tmux, with a
// plain OSC 52 and again in tmux's passthrough, goes on drawing. On Windows the console swallows
// the passthrough's end, and the pane stood still from then on.
func TestWrappedCopyKeepsDrawing(t *testing.T) {
	h := newH(t, "")
	h.control("claude", "printf 'about to copy\\n'\nsleep 1\n"+
		"printf '\\033]52;c;d3JhcHBlZCBjb3B5\\007'\n"+ // "wrapped copy"
		"printf '\\033Ptmux;\\033\\033]52;c;d3JhcHBlZCBjb3B5\\007\\033\\134'\n"+
		"printf 'still drawing\\n'\n"+
		"sleep 60\n")
	pane := h.startSession("claude")
	h.run("claude", 1)
	h.waitFor("the agent", 5*time.Second, func() bool {
		return strings.Contains(h.capture(pane), "about to copy")
	})
	start := time.Now()
	h.waitFor("what the agent draws after its copy", 10*time.Second, func() bool {
		return strings.Contains(h.capture(pane), "still drawing")
	})
	// Not only once the engine gives up on a sequence with no end, 5 s after it began.
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("the pane stood still for %v after the copy", d)
	}
	h.waitFor("the copy as a paste buffer", 5*time.Second, func() bool {
		out, err := h.engine("show-buffer")
		return err == nil && out == "wrapped copy"
	})
}

// TestSelectionReachesSystemClipboard (D121): text selected in i-mux's own
// copy mode (a shell, an SSH session) reaches the system clipboard through
// the pane-set-clipboard hook, for terminals that ignore OSC 52.
func TestSelectionReachesSystemClipboard(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "") // as on the desk, not under SSH
	h := newH(t, "")
	h.control("claude", "printf 'the relay link is here\\n'\nsleep 60\n")
	pane := h.startSession("claude")
	h.run("claude", 1)
	h.waitFor("the line on screen", 5*time.Second, func() bool {
		return strings.Contains(h.capture(pane), "the relay link is here")
	})
	// The whole screen, as a mouse drag over it would select.
	h.mustEngine("copy-mode", "-t", pane)
	for _, x := range []string{"history-top", "start-of-line", "begin-selection", "history-bottom", "end-of-line", "copy-pipe-and-cancel"} {
		h.mustEngine("send", "-t", pane, "-X", x)
	}
	copied := filepath.Join(h.Log, "copied")
	h.waitFor("the selection on the system clipboard", 10*time.Second, func() bool {
		return strings.Contains(h.readFile(copied), "the relay link is here")
	})
}
