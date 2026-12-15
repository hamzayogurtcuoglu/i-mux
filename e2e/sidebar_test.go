//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

const sidebarConfig = "[workspace]\nsidebar = true\nagent_bar = false\n"

// sidebarPanes starts claude with the sidebar and returns the agent pane and
// the sidebar pane.
func (h *H) startWithSidebar() (agentPane, bar string) {
	h.t.Helper()
	h.mustImux("claude", "-d")
	h.waitFor("sidebar pane", 10*time.Second, func() bool {
		agentPane, bar = "", ""
		for _, l := range strings.Split(strings.TrimSpace(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_role} #{@imux_agent}")), "\n") {
			f := strings.Fields(l)
			switch {
			case len(f) >= 2 && f[1] == "sidebar":
				bar = f[0]
			case len(f) >= 2:
				agentPane = f[0]
			}
		}
		return agentPane != "" && bar != ""
	})
	return agentPane, bar
}

// screen captures pane row by row (no -J: the sidebar's full-width rows
// would be joined).
func (h *H) screen(pane string) string {
	out, _ := h.engine("capture-pane", "-p", "-t", pane)
	return out
}

// lineOf returns the sidebar line containing text.
func (h *H) lineOf(bar, text string) string {
	for _, l := range strings.Split(h.screen(bar), "\n") {
		if strings.Contains(l, text) {
			return l
		}
	}
	return ""
}

// plusOf returns the client screen position of the "+" of a section
// header ("PROJECTS", "AGENTS").
func (h *H) plusOf(bar, title string) (x, y int) {
	h.t.Helper()
	_, y = h.rowOf(bar, " "+title+" ")
	left, _ := strconv.Atoi(strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", bar, "#{pane_left}")))
	w, _ := strconv.Atoi(strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", bar, "#{pane_width}")))
	return left + w - 1, y
}

// rowOf returns the client screen position (1-based) of the first sidebar
// line containing text.
func (h *H) rowOf(bar, text string) (x, y int) {
	h.t.Helper()
	// The sidebar takes its width back after a client attached.
	h.waitFor("sidebar width", 10*time.Second, func() bool {
		f := strings.Fields(h.mustEngine("display-message", "-p", "-t", bar, "#{pane_width} #{window_width}"))
		ww, _ := strconv.Atoi(f[1])
		return f[0] == "45" || ww < 58
	})
	width, _ := strconv.Atoi(strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", bar, "#{pane_width}")))
	var lines []string
	drawn := false
	found := func() bool {
		lines = strings.Split(strings.TrimSuffix(h.screen(bar), "\n"), "\n")
		// Drawn for this size (a capture right after a resize still shows
		// the old frame): for its width the "+" of Projects is in the last
		// but one column, for its height the rail's Help is on the last row
		// (the rail packs its icons tighter on a short pane: right after a
		// client attached, 🔀 was where 🔍 is now).
		drawn = len(lines) > 1 && sidebar.DisplayWidth(strings.TrimRight(lines[0], " ")) == width-1 &&
			strings.TrimSpace(lines[len(lines)-1]) != ""
		if !drawn {
			return false
		}
		for _, l := range lines {
			if strings.Contains(l, text) {
				return true
			}
		}
		return false
	}
	for deadline := time.Now().Add(10 * time.Second); !found(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out after 10s waiting for sidebar line %s (a frame drawn for the %s pane: %v):\n%s",
				text, h.paneOpt(bar, "#{pane_width}x#{pane_height}"), drawn, strings.Join(lines, "\n"))
		}
	}
	pos := strings.Fields(h.mustEngine("display-message", "-p", "-t", bar, "#{pane_left} #{pane_top} #{status-position} #{status}"))
	left, _ := strconv.Atoi(pos[0])
	top, _ := strconv.Atoi(pos[1])
	if pos[2] == "top" && pos[3] != "off" {
		top++ // the tab bar takes the client's first line
	}
	for i, l := range lines {
		if j := strings.Index(l, text); j >= 0 {
			return left + sidebar.DisplayWidth(l[:j]) + 1, top + i + 1
		}
	}
	return 0, 0
}

// TestSidebar (T10.6): the sidebar shows the window's panes and the agents to
// continue in; a real click on "Antigravity" switches the agent pane with
// context; "Split right" asks for an agent and opens a pane with it; the
// sidebar never becomes a target; prefix b hides and shows it; closing the
// last agent pane leaves the project open, without agents.
func TestSidebar(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	// A bigger client grows the panes; the sidebar takes its width back.
	h.waitFor("sidebar width 45", 5*time.Second, func() bool {
		return strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", bar, "#{pane_width}")) == "45"
	})
	if got := h.paneOpt(agentPane, "#{pane_active}"); got != "1" {
		t.Errorf("the agent pane should keep the focus, active=%s", got)
	}

	// A click on "Antigravity" under "Continue this chat in" switches the
	// agent pane.
	x, y := h.rowOf(bar, "▲ Antigravity")
	c.Click(0, x, y)
	argv := h.run("antigravity", 1)
	if len(argv) != 2 || argv[0] != "-i" || !strings.HasPrefix(argv[1], "[i-mux handoff · Claude Code → Antigravity CLI") ||
		!strings.Contains(argv[1], "fake claude request 1") {
		t.Fatalf("antigravity argv %.300q", argv)
	}
	h.waitFor("agent pane runs antigravity", 5*time.Second, func() bool { return h.paneOpt(agentPane, "#{@imux_agent}") == "antigravity" })
	h.waitFor("sidebar shows the antigravity card", 5*time.Second, func() bool {
		for _, l := range strings.Split(h.capture(bar), "\n") {
			if strings.Contains(l, "▲  Antigravity") {
				return true
			}
		}
		return false
	})
	if h.paneOpt(bar, "#{@imux_agent}") != "" {
		t.Fatal("the sidebar must never run an agent")
	}

	// The "+" of Agents asks which agent, then where: Codex left of the agent
	// pane (T48.1). A person does not click twice within the engine's double-click
	// time.
	time.Sleep(500 * time.Millisecond)
	x, y = h.plusOf(bar, "AGENTS")
	mark := c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "New agent with:", 5*time.Second)
	c.Write("x")
	c.waitScreenAfter(h, mark, "Codex: open where?", 5*time.Second)
	c.Write("l")
	h.run("codex", 1)
	var panes string
	h.waitFor("codex pane left of antigravity", 5*time.Second, func() bool {
		panes = strings.Join(strings.Fields(h.mustEngine("list-panes", "-t", agentPane, "-F", "#{@imux_role}:#{@imux_agent}")), " ")
		return panes == "sidebar: :codex :antigravity"
	})
	h.rowOf(bar, "◎  Codex") // its row

	// prefix b hides the sidebar, and shows it again.
	c.Write(keyPrefix + "b")
	h.waitFor("sidebar hidden", 5*time.Second, func() bool {
		return !strings.Contains(h.mustEngine("list-panes", "-t", agentPane, "-F", "#{@imux_role}"), "sidebar")
	})
	c.Write(keyPrefix + "b")
	h.waitFor("sidebar shown", 5*time.Second, func() bool {
		return strings.Contains(h.mustEngine("list-panes", "-t", agentPane, "-F", "#{@imux_role}"), "sidebar")
	})

	// Closing every agent pane of the project's only tab keeps the project:
	// the sidebar opens the "No agents" pane beside it (TestNoAgents).
	win := strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", agentPane, "#{window_id}"))
	for _, l := range strings.Split(strings.TrimSpace(h.mustEngine("list-panes", "-t", agentPane, "-F", "#{pane_id} #{@imux_role}")), "\n") {
		if f := strings.Fields(l); len(f) == 1 {
			h.mustEngine("kill-pane", "-t", f[0])
		}
	}
	h.waitFor("No agents in the window", 10*time.Second, func() bool {
		out, _ := h.engine("list-panes", "-t", win, "-F", "#{@imux_role}")
		return strings.Join(strings.Fields(out), " ") == "sidebar empty"
	})
}

// TestSidebarDoubleClick: people double-click buttons. A double click on
// the "+" of Agents opens the menu once, the menu stays open (the engine's late
// DoubleClick1Pane must not close it) and the key typed next goes to the
// menu, not to the sidebar, where "x" would switch the agent pane instead.
func TestSidebarDoubleClick(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	x, y := h.plusOf(bar, "AGENTS")
	mark := c.Mark()
	// Both presses at once: from version 3.5 the menu opens on the first press
	// and takes the mouse, so a second press that comes after it is drawn
	// lands outside it and closes it, as a click outside any menu does.
	c.Write(sgrMouse(0, x, y, 'M') + sgrMouse(0, x, y, 'm') + sgrMouse(0, x, y, 'M') + sgrMouse(0, x, y, 'm'))
	c.waitScreenAfter(h, mark, "New agent with:", 5*time.Second)
	time.Sleep(600 * time.Millisecond) // past the double-click window
	c.Write("x")
	c.waitScreenAfter(h, mark, "Codex: open where?", 5*time.Second)
	c.Write("t") // a new tab (T48.1)
	h.run("codex", 1)
	h.waitFor("codex in a new tab", 5*time.Second, func() bool {
		return strings.Contains(h.mustEngine("list-panes", "-s", "-t", agentPane, "-F", "#{window_index}:#{@imux_agent}"), "1:codex")
	})
	if got := h.paneOpt(agentPane, "#{@imux_agent}"); got != "claude" {
		t.Fatalf("the key switched the agent pane to %q instead of opening a tab", got)
	}
	if n := strings.Count(h.mustEngine("list-panes", "-s", "-t", agentPane, "-F", "#{@imux_agent}"), "codex"); n != 1 || h.runs("codex") != 1 {
		t.Fatalf("codex opened %d times (%d codex runs)", n, h.runs("codex"))
	}
}

// TestSidebarDoubleClickFocus: a click on an agent's card focuses its pane at
// once, and a double click leaves it focused (the engine's own double click,
// 300 ms after the second press, selected the sidebar again).
func TestSidebarDoubleClickFocus(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, bar := h.startWithSidebar()
	h.run("claude", 1)
	h.mustImux("split", "codex", "-h", "--pane", agentPane)
	h.run("codex", 1)
	c, _ := h.attach(160, 45)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	// Codex's card, once drawn, is the selected agent's (a click opens its
	// menu); Claude's focuses Claude.
	h.rowOf(bar, "◎  Codex")
	x, y := h.rowOf(bar, "✻  Claude")
	c.Click(0, x, y)
	time.Sleep(80 * time.Millisecond)
	c.Click(0, x, y)
	h.waitFor("claude pane focused", 5*time.Second, func() bool { return h.paneOpt(agentPane, "#{pane_active}") == "1" })
	time.Sleep(700 * time.Millisecond) // past the engine's double click
	if got := h.paneOpt(agentPane, "#{pane_active}"); got != "1" {
		t.Fatalf("the double click took the focus from the claude pane: active=%s, sidebar active=%s", got, h.paneOpt(bar, "#{pane_active}"))
	}
}

// TestSidebarDoubleClickProject (T47.1): a double click on another project
// switches to it at once, and once: its second press does not act in that
// project's sidebar, where the same row is the first project.
func TestSidebarDoubleClickProject(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, bar := h.startWithSidebar()
	h.run("claude", 1)
	dir := filepath.Join(t.TempDir(), "beta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	h.mustImux("open", "-d", dir)
	h.run("claude", 2)
	c, _ := h.attach(140, 40)
	first := strings.TrimSpace(h.paneOpt(agentPane, "#{session_name}"))
	h.mustEngine("switch-client", "-t", first)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	session := func() string { return strings.TrimSpace(h.mustEngine("list-clients", "-F", "#{client_session}")) }
	x, y := h.rowOf(bar, "beta")
	start := time.Now()
	c.Click(0, x, y)
	time.Sleep(80 * time.Millisecond)
	c.Click(0, x, y)
	h.waitFor("the client in beta", 5*time.Second, func() bool { return session() != first })
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Errorf("the switch took %v", d)
	}
	time.Sleep(time.Second) // past the engine's double click
	if session() == first {
		t.Fatal("the second press switched back to the first project")
	}
}

// TestSidebarProjectsNamesChanges (T11.6): the sidebar's CHANGES row opens
// the file's diff, "Name this pane" names the pane (quotes are safe), and
// the Projects + opens another folder as a project and switches to it;
// clicking the first project in PROJECTS switches back.
func TestSidebarProjectsNamesChanges(t *testing.T) {
	h := newH(t, sidebarConfig)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = h.Homes.Project
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	testutil.WriteFile(t, filepath.Join(h.Homes.Project, "readme.md"), []byte("hello\n"))
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	testutil.WriteFile(t, filepath.Join(h.Homes.Project, "readme.md"), []byte("hello\nchanged line for the diff\n"))

	agentPane, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, client := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)

	// Source Control (⑂ on the rail) lists the changed file with its line
	// counts; a click shows the whole file with the change marked.
	x, y := h.rowOf(bar, "🔀")
	c.Click(0, x, y)
	x, y = h.rowOf(bar, "M  readme.md")
	if l := h.lineOf(bar, "M  readme.md"); !strings.Contains(l, "+1") {
		t.Errorf("source control row %q", l)
	}
	mark := c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "+ changed line for the diff", 5*time.Second)
	c.waitScreenAfter(h, mark, "1   hello", 5*time.Second) // the unchanged line too
	c.Write("q")                                           // less
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "🤖")
	c.Click(0, x, y) // back to the Agents view
	h.rowOf(bar, "AGENTS")
	time.Sleep(500 * time.Millisecond)

	// Name this pane from its row (the selected agent: a click opens its
	// menu): the prompt's answer becomes the name, quotes and all.
	x, y = h.rowOf(bar, "✻  Claude")
	mark = c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "Rename…", 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	c.Write("r")
	c.waitScreenAfter(h, mark, "Name for this pane:", 5*time.Second)
	c.Write(`backend "fix"; true` + "\r")
	h.waitFor("pane named", 5*time.Second, func() bool { return h.paneOpt(agentPane, "#{@imux_name}") == `backend "fix"; true` })
	h.rowOf(bar, `backend "fix"`)
	if b := h.mustEngine("display-message", "-p", "-t", agentPane, "#{T:pane-border-format}"); !strings.Contains(b, `backend "fix"; true · Claude`) {
		t.Errorf("border %q", b)
	}

	// Open a project (the folder picker): a new session for the folder, and the
	// client moves there.
	other := filepath.Join(h.Homes.Home, "blog")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	x, y = h.plusOf(bar, "PROJECTS")
	mark = c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "Open a project", 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	c.Write("~/blo") // a typed path is browsed: ~/blog is listed
	c.waitScreenAfter(h, mark, "▸ ~/blog", 5*time.Second)
	c.Write("\r")
	h.run("claude", 2)
	session := func() string {
		for _, l := range strings.Split(h.mustEngine("list-clients", "-F", "#{client_name} #{client_session}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[0] == client {
				return f[1]
			}
		}
		return ""
	}
	first := strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", agentPane, "#{session_name}"))
	h.waitFor("client in the new project", 5*time.Second, func() bool { s := session(); return s != "" && s != first })
	if !strings.HasPrefix(session(), "blog-") {
		t.Fatalf("client session %q", session())
	}
	// The new project's sidebar lists the first project; a click goes back.
	var newBar string
	for _, l := range strings.Split(h.mustEngine("list-panes", "-s", "-t", session(), "-F", "#{pane_id} #{@imux_role}"), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "sidebar" {
			newBar = f[0]
		}
	}
	if newBar == "" {
		t.Fatal("the opened project has no sidebar")
	}
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(newBar, " "+filepath.Base(h.Homes.Project)+" ")
	c.Click(0, x, y)
	h.waitFor("client back in the first project", 5*time.Second, func() bool { return session() == first })
}

// TestSidebarNeedsYou (T13.1): an agent that asks a question on a still
// screen shows "Needs you" in the sidebar, on its row and its project.
func TestSidebarNeedsYou(t *testing.T) {
	h := newH(t, sidebarConfig)
	h.control("claude", "printf ' Do you want to proceed?\\n ❯ 1. Yes\\n   2. No\\n'\n")
	_, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.waitFor("Needs you on the agent and the project", 15*time.Second, func() bool {
		return strings.Count(h.capture(bar), "Needs you") == 2
	})
}

// TestSidebarTypingIsNotWork (T46.1, T46.2, T60.4, T81.2): keys typed into
// an agent's input do not make it "working"; its progress line above the
// input (Claude Code 2.1's, with the time it has worked and no "esc to
// interrupt", D55, D76) does, and the AGENTS title counts it.
func TestSidebarTypingIsNotWork(t *testing.T) {
	h := newH(t, sidebarConfig)
	// An input line; a progress line above it once the "go" file exists.
	h.control("claude", "printf '> '\n(while [ ! -e \"$log/go\" ]; do sleep 0.1; done; i=0; while [ $i -lt 40 ]; do printf '\\033[H\\033[2J✢ Working… (%ds · ↓ 1.2k tokens)\\n> ' $i; sleep 0.2; i=$((i+1)); done) &\n")
	agentPane, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	time.Sleep(time.Second) // the watcher has met the pane
	for _, k := range []string{"fix", " the", " failing", " tests"} {
		h.mustEngine("send-keys", "-t", agentPane, "-l", k)
		for i := 0; i < 4; i++ {
			time.Sleep(150 * time.Millisecond)
			if st := h.paneOpt(agentPane, "#{@imux_state}"); st == "working" {
				t.Fatalf("typing %q made the agent working", k)
			}
		}
	}
	testutil.WriteFile(t, filepath.Join(h.Log, "go"), nil)
	h.waitFor("the agent working", 5*time.Second, func() bool { return h.paneOpt(agentPane, "#{@imux_state}") == "working" })
	h.waitFor("AGENTS counting it", 5*time.Second, func() bool { return strings.Contains(h.lineOf(bar, "AGENTS"), "1 working") })
}

// TestAgentsAtWork (T83.2, D78): Antigravity's and OpenCode's screens at
// work, as their CLIs draw them now, make their panes working; a question
// on Antigravity's screen, its status line's hint still there, is Needs you.
func TestAgentsAtWork(t *testing.T) {
	h := newH(t, sidebarConfig)
	h.control("antigravity", "i=0; while [ $i -lt 50 ]; do printf '\\033[H\\033[2J⣯  Editing files %d...\\n────\\n> \\n────\\nesc to cancel' $i; sleep 0.2; i=$((i+1)); done; "+
		"printf '\\033[H\\033[2JDo you want to proceed?\\n❯ Yes, accept this change\\n  No\\n────\\nesc to cancel'; sleep 60\n")
	h.control("opencode", "i=0; while [ $i -lt 50 ]; do printf '\\033[H\\033[2J┃ fix the tests %d\\n▀▀▀▀▀▀\\n ⣾ esc interrupt' $i; sleep 0.2; i=$((i+1)); done; sleep 60\n")
	agentPane, _ := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	ag := strings.TrimSpace(h.mustImux("split", "antigravity", "-h", "--pane", agentPane))
	h.run("antigravity", 1)
	oc := strings.TrimSpace(h.mustImux("split", "opencode", "-v", "--pane", agentPane))
	h.run("opencode", 1)
	state := func(p string) string { return h.paneOpt(p, "#{@imux_state}") }
	h.waitFor("Antigravity working", 8*time.Second, func() bool { return state(ag) == "working" })
	h.waitFor("OpenCode working", 8*time.Second, func() bool { return state(oc) == "working" })
	h.waitFor("Antigravity's question: Needs you", 20*time.Second, func() bool { return state(ag) == "blocked" })
}

// TestSidebarFold (T19.1): a click on a section title folds it in every
// sidebar (@imux_fold) and a second click unfolds it.
func TestSidebarFold(t *testing.T) {
	h := newH(t, sidebarConfig)
	_, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	x, y := h.rowOf(bar, "▾ PROJECTS")
	c.Click(0, x+2, y)
	h.waitFor("projects folded", 5*time.Second, func() bool {
		return strings.TrimSpace(h.mustEngine("show-options", "-gqv", "@imux_fold")) == "projects" && h.lineOf(bar, "▸ PROJECTS") != ""
	})
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "▸ PROJECTS")
	c.Click(0, x+2, y)
	h.waitFor("projects unfolded", 5*time.Second, func() bool {
		return strings.TrimSpace(h.mustEngine("show-options", "-gqv", "@imux_fold")) == "" && h.lineOf(bar, "▾ PROJECTS") != ""
	})
}

// TestClaudeStatusline (T19.3): with claude_statusline Claude starts with
// --settings= naming imux's status line.
func TestClaudeStatusline(t *testing.T) {
	h := newH(t, "[limits]\nclaude_statusline = true\npoll_interval = \"200ms\"\n")
	h.startSession("claude")
	argv := h.run("claude", 1)
	if len(argv) < 1 || !strings.HasPrefix(argv[0], "--settings=") {
		t.Fatalf("claude argv %q", argv)
	}
	if b := h.readFile(strings.TrimPrefix(argv[0], "--settings=")); !strings.Contains(b, "__statusline claude") {
		t.Fatalf("settings %s", b)
	}
}

// TestSidebarDragToSort (D205, T179.1): an agent's row dragged onto another
// agent of its project takes its place, kept as its pane's @imux_rank; a
// project's row dragged in PROJECTS takes the place of the one it is
// dropped on, kept in state.json by folder; a press that stays on its row
// is still a click.
func TestSidebarDragToSort(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, bar := h.startWithSidebar()
	h.run("claude", 1)
	h.mustImux("split", "codex", "-h", "--pane", agentPane)
	h.run("codex", 1)
	dir := filepath.Join(t.TempDir(), "zeta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	h.mustImux("open", "-d", dir)
	h.run("claude", 2)
	c, _ := h.attach(160, 45)
	first := strings.TrimSpace(h.paneOpt(agentPane, "#{session_name}"))
	h.mustEngine("switch-client", "-t", first)
	c.waitScreen(h, "AGENTS", 10*time.Second)

	drag := func(x, y0, y1 int) {
		c.Write(sgrMouse(0, x, y0, 'M'))
		time.Sleep(30 * time.Millisecond)
		for y := y0; y != y1; {
			if y < y1 {
				y++
			} else {
				y--
			}
			c.Write(sgrMouse(32, x, y, 'M'))
			time.Sleep(30 * time.Millisecond)
		}
		c.Write(sgrMouse(0, x, y1, 'm'))
	}
	codex := ""
	for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_agent}"), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "codex" {
			codex = f[0]
		}
	}
	x, yCodex := h.rowOf(bar, "◎  Codex")
	_, yClaude := h.rowOf(bar, "✻  Claude")
	if yCodex < yClaude {
		t.Fatalf("Codex already above Claude: %d %d", yCodex, yClaude)
	}
	drag(x, yCodex, yClaude)
	h.waitFor("Codex above Claude", 5*time.Second, func() bool {
		_, a := h.rowOf(bar, "◎  Codex")
		_, b := h.rowOf(bar, "✻  Claude")
		return a < b
	})
	h.waitFor("the ranks set", 5*time.Second, func() bool { return strings.TrimSpace(h.paneOpt(codex, "#{@imux_rank}")) == "1" })
	if got := strings.TrimSpace(h.paneOpt(agentPane, "#{@imux_rank}")); got != "2" {
		t.Errorf("claude's rank %q", got)
	}
	if got := strings.TrimSpace(h.mustEngine("list-clients", "-F", "#{client_session}")); got != first {
		t.Fatalf("the drag switched to %s", got)
	}

	// PROJECTS: zeta (after the first project by name) dragged onto it.
	_, yFirst := h.rowOf(bar, filepath.Base(h.Homes.Project))
	xb, yBeta := h.rowOf(bar, "zeta")
	if yBeta < yFirst {
		t.Fatalf("zeta already first: %d %d", yBeta, yFirst)
	}
	drag(xb, yBeta, yFirst)
	h.waitFor("zeta first", 5*time.Second, func() bool {
		_, a := h.rowOf(bar, "zeta")
		_, b := h.rowOf(bar, filepath.Base(h.Homes.Project))
		return a < b
	})
	// Saved on release (the list moves with the pointer before).
	h.waitFor("project_order saved", 5*time.Second, func() bool {
		var st struct {
			Order []string `json:"project_order"`
		}
		b, _ := os.ReadFile(filepath.Join(h.Homes.Imux, "state.json"))
		return json.Unmarshal(b, &st) == nil && len(st.Order) == 2 &&
			filepath.Base(st.Order[0]) == "zeta" && filepath.Base(st.Order[1]) == filepath.Base(h.Homes.Project)
	})
	if got := strings.TrimSpace(h.mustEngine("list-clients", "-F", "#{client_session}")); got != first {
		t.Fatalf("the drag switched to %s", got)
	}

	// A press that stays on its row: a click on release.
	_, yBeta = h.rowOf(bar, "zeta")
	c.Click(0, xb, yBeta)
	h.waitFor("the client in zeta", 5*time.Second, func() bool {
		return strings.TrimSpace(h.mustEngine("list-clients", "-F", "#{client_session}")) != first
	})
}
