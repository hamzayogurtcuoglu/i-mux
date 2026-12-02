//go:build e2e

package e2e

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// labelAt is where to press pane's border label, 1-based for an SGR report: the label row is
// the line above the pane, under the tab bar (row 1), and its text starts two columns in.
func (h *H) labelAt(pane string) (x, y int) {
	h.t.Helper()
	f := strings.Fields(h.mustEngine("display-message", "-p", "-t", pane, "#{pane_left} #{pane_top}"))
	left, _ := strconv.Atoi(f[0])
	top, _ := strconv.Atoi(f[1])
	return left + 4, top + 1
}

// paneMid is the 1-based cell in pane's left part, halfway down.
func (h *H) paneLeftPart(pane string) (x, y int) {
	h.t.Helper()
	f := strings.Fields(h.mustEngine("display-message", "-p", "-t", pane, "#{pane_left} #{pane_top} #{pane_height}"))
	left, _ := strconv.Atoi(f[0])
	top, _ := strconv.Atoi(f[1])
	height, _ := strconv.Atoi(f[2])
	return left + 2, top + 1 + height/2
}

// dragTo drags from 1-based x0, y0 to x1, y1 with the left button, a report on the way.
func (c *Client) dragTo(x0, y0, x1, y1 int) {
	c.Write(sgrMouse(0, x0, y0, 'M'))
	time.Sleep(30 * time.Millisecond)
	c.Write(sgrMouse(32, x0+1, y0, 'M'))
	time.Sleep(30 * time.Millisecond)
	c.Write(sgrMouse(32, x1, y1, 'M'))
	time.Sleep(30 * time.Millisecond)
	c.Write(sgrMouse(0, x1, y1, 'm'))
}

// TestDragPaneByLabel (D141, T134.1): an agent's border label dragged onto the left part of
// another agent moves it there, beside the sidebar, and gives it the focus.
func TestDragPaneByLabel(t *testing.T) {
	h := newH(t, sidebarConfig)
	claude, bar := h.startWithSidebar()
	h.run("claude", 1)
	codex := strings.TrimSpace(h.mustImux("split", "codex", "-h", "--pane", claude))
	h.run("codex", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.tabCol(claude, " + ")
	if h.paneOpt(bar, "#{drag-drop}") == "1" {
		t.Fatal("the sidebar can be dragged")
	}
	x0, y0 := h.labelAt(codex)
	x1, y1 := h.paneLeftPart(claude)
	c.dragTo(x0, y0, x1, y1)
	h.waitFor("codex left of claude", 10*time.Second, func() bool {
		cl, _ := strconv.Atoi(h.paneOpt(claude, "#{pane_left}"))
		cx, _ := strconv.Atoi(h.paneOpt(codex, "#{pane_left}"))
		return cx < cl && h.paneOpt(codex, "#{pane_active}") == "1"
	})
	if b, _ := strconv.Atoi(h.paneOpt(bar, "#{pane_left}")); b != 0 {
		t.Fatalf("the sidebar moved: left %d", b)
	}
}

// TestDragPaneToTab (D141, T134.1): a tab's only agent dragged onto another tab of the tab bar
// joins that tab, and the tab it left, with only its sidebar, closes.
func TestDragPaneToTab(t *testing.T) {
	h := newH(t, sidebarConfig)
	claude, _ := h.startWithSidebar()
	h.run("claude", 1)
	h.mustImux("tab", "codex", "--pane", claude)
	h.run("codex", 1)
	c, client := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.mustEngine("switch-client", "-c", client, "-t", ":0")
	x := h.tabCol(claude, "1 Codex") + 1
	h.waitFor("the client on the first tab", 5*time.Second, func() bool {
		return strings.TrimSpace(h.mustEngine("display-message", "-p", "-c", client, "#{window_index}")) == "0"
	})
	time.Sleep(300 * time.Millisecond)
	x0, y0 := h.labelAt(claude)
	c.dragTo(x0, y0, x, 1)
	h.waitFor("claude in codex's tab, the first tab closed", 10*time.Second, func() bool {
		windows := strings.TrimSpace(h.mustEngine("list-windows", "-F", "#{window_index}"))
		return windows == "1" && h.paneOpt(claude, "#{window_index}") == "1"
	})
	agents := h.mustEngine("list-panes", "-t", ":1", "-F", "#{@imux_agent}")
	if !strings.Contains(agents, "claude") || !strings.Contains(agents, "codex") {
		t.Fatalf("panes of the tab: %q", agents)
	}
}
