//go:build e2e

package e2e

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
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

// TestDragPaneToNewTab (T140.4, D152): one of a tab's two agents dragged by
// its label onto the tab bar outside the tabs gets a tab of its own at the
// end of the bar, with a sidebar; the tab it left keeps the other agent. An
// editor dragged so makes an Editor tab, named after its file.
func TestDragPaneToNewTab(t *testing.T) {
	h := newH(t, sidebarConfig)
	claude, _ := h.startWithSidebar()
	h.run("claude", 1)
	codex := strings.TrimSpace(h.mustImux("split", "codex", "-h", "--pane", claude))
	h.run("codex", 1)
	c, client := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.tabCol(claude, " + ")
	x0, y0 := h.labelAt(codex)
	c.dragTo(x0, y0, 110, 1)
	h.waitFor("codex in a tab of its own, with a sidebar", 10*time.Second, func() bool {
		panes := strings.Fields(h.mustEngine("list-panes", "-t", codex, "-F", "#{pane_id}:#{@imux_role}"))
		return h.paneOpt(codex, "#{window_index}") == "1" && h.paneOpt(codex, "#{window_active}") == "1" &&
			len(panes) == 2 && strings.HasSuffix(panes[0], ":sidebar") && panes[1] == codex+":"
	})
	if roles := h.mustEngine("list-panes", "-t", claude, "-F", "#{@imux_role}:#{@imux_agent}"); !strings.Contains(roles, "sidebar:") || !strings.Contains(roles, ":claude") {
		t.Errorf("the first tab's panes: %q", roles)
	}

	testutil.WriteFile(t, filepath.Join(h.Homes.Project, "notes.txt"), []byte("hello\n"))
	h.mustImux("__edit", "--pane", claude, filepath.Join(h.Homes.Project, "notes.txt"))
	ed := ""
	h.waitFor("the editor beside claude", 10*time.Second, func() bool {
		if e := h.editors(); len(e) == 1 {
			ed = e[0]
		}
		return ed != "" && h.paneOpt(ed, "#{@imux_label}") == "proj" // where notes.txt is (D185)
	})
	time.Sleep(300 * time.Millisecond)
	h.mustEngine("switch-client", "-c", client, "-t", ":0")
	h.waitFor("the client on the first tab", 5*time.Second, func() bool {
		return strings.TrimSpace(h.mustEngine("display-message", "-p", "-c", client, "#{window_index}")) == "0"
	})
	time.Sleep(300 * time.Millisecond)
	x0, y0 = h.labelAt(ed)
	c.dragTo(x0, y0, 110, 1)
	h.waitFor("the editor in an Editor tab of its own, named after its file", 10*time.Second, func() bool {
		return h.paneOpt(ed, "#{window_index}") == "2" && h.paneOpt(ed, "#{@imux_editor_tab}") == "1" &&
			strings.TrimSpace(h.mustEngine("list-panes", "-t", ed, "-F", "#{@imux_role}")) == "sidebar\neditor" &&
			h.paneOpt(ed, "#{@imux_tab_auto}") == "notes.txt"
	})
}
