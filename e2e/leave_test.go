//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestExitButton (T56.1, T56.2): ⏻ Exit at the right of the tab bar opens
// its menu; Back to the terminal detaches the client and the agents keep
// running. Quit ends the server; `imux` started elsewhere then offers the
// last session, and Enter brings the project back with its agent.
func TestExitButton(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, _ := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	time.Sleep(500 * time.Millisecond)

	// " ⏻ Exit " then a blank end the bar: the x of Exit is 4 from the end.
	mark := c.Mark()
	c.Click(0, 140-4, 1)
	c.waitScreenAfter(h, mark, "Leave i-mux", 5*time.Second)
	c.waitScreenAfter(h, mark, "Back to the terminal", 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	mark = c.Mark()
	c.Write("b")
	c.waitScreenAfter(h, mark, "detached", 5*time.Second)
	if got := h.paneOpt(agentPane, "#{@imux_agent}|#{pane_dead}"); got != "claude|0" {
		t.Fatalf("the agent after detaching: %q", got)
	}
	if out, _ := h.engine("list-clients", "-F", "#{client_name}"); strings.TrimSpace(out) != "" {
		t.Fatalf("clients left: %q", out)
	}

	// Quit: the project is recorded and the server ends.
	h.mustImux("quit", "--yes")
	h.waitFor("the server gone", 5*time.Second, func() bool {
		_, err := h.engine("list-sessions")
		return err != nil
	})
	elsewhere := filepath.Join(h.Homes.Home, "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	c2 := h.startClient(120, 40, elsewhere, h.Bin)
	c2.waitScreen(h, "Restore last session", 10*time.Second)
	c2.waitScreen(h, "this folder", 5*time.Second)
	c2.Write("\r")
	h.run("claude", 2)
	h.waitFor("the project back", 10*time.Second, func() bool {
		out, _ := h.engine("list-sessions", "-F", "#{session_path}")
		return strings.Contains(out, h.Homes.Project)
	})
}

// TestStartPicker (T56.2): `imux` in a new folder while a project is open
// asks which project to open, this folder first; Enter opens it.
func TestStartPicker(t *testing.T) {
	h := newH(t, sidebarConfig)
	h.startWithSidebar()
	h.run("claude", 1)
	dir := filepath.Join(h.Homes.Home, "newproj")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	c := h.startClient(120, 40, dir, h.Bin)
	c.waitScreen(h, "Open a project", 10*time.Second)
	c.waitScreen(h, "this folder", 5*time.Second)
	if strings.Contains(c.Text(), "Restore last session") {
		t.Error("restore offered while the projects are open")
	}
	c.Write("\r")
	h.waitFor("a project for the folder", 10*time.Second, func() bool {
		out, _ := h.engine("list-sessions", "-F", "#{session_path}")
		return strings.Contains(out, dir)
	})
	h.run("claude", 2)
}
