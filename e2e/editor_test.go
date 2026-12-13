//go:build e2e

package e2e

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestEditorPane (T131.1, D138): with no editor chosen ($EDITOR is not
// one), a click on a file in Files opens i-mux's editor in a pane between
// the sidebar and the agent, focused, as a preview tab that the next click
// replaces; typing keeps the tab and Ctrl+S writes the file; a second file
// is a second tab; an agent's change to an open file shows at once; Ctrl+W
// on the last tab closes the pane and the agent gets its room back.
func TestEditorPane(t *testing.T) {
	h := newH(t, sidebarConfig)
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "")
	notes := filepath.Join(h.Homes.Project, "notes.txt")
	mainGo := filepath.Join(h.Homes.Project, "main.go")
	testutil.WriteFile(t, notes, []byte("hello bravo\n"))
	testutil.WriteFile(t, mainGo, []byte("package main\n"))
	agent, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(160, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.openView(c, bar, "📁", "explorer")
	time.Sleep(500 * time.Millisecond)
	num := func(pane, f string) int {
		n, _ := strconv.Atoi(h.paneOpt(pane, f))
		return n
	}
	agentW := num(agent, "#{pane_width}")

	x, y := h.rowOf(bar, "notes.txt")
	c.Click(0, x, y)
	ed := ""
	h.waitFor("the editor pane", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_role}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "editor" {
				ed = f[0]
			}
		}
		return ed != ""
	})
	tabs := func() string { return strings.SplitN(h.screen(ed), "\n", 2)[0] }
	h.waitFor("notes.txt in the editor", 10*time.Second, func() bool {
		s := h.screen(ed)
		return strings.Contains(tabs(), "notes.txt") && strings.Contains(s, "hello bravo") && strings.Contains(s, "Ln 1, Col 1")
	})
	if l := num(ed, "#{pane_left}"); l <= num(bar, "#{pane_left}") || l >= num(agent, "#{pane_left}") {
		t.Errorf("the editor is not between the sidebar and the agent: %d, %d, %d", num(bar, "#{pane_left}"), l, num(agent, "#{pane_left}"))
	}
	if h.paneOpt(ed, "#{pane_active}") != "1" {
		t.Error("the editor pane did not get the focus")
	}
	if strings.Contains(h.lineOf(bar, "AGENTS"), "2") {
		t.Errorf("the editor counts as an agent: %q", h.lineOf(bar, "AGENTS"))
	}
	// A double click selects a word: the engine passes the presses on, and
	// its late double click does not count as a third (D36).
	time.Sleep(500 * time.Millisecond)
	status := func() string {
		rows := strings.Split(strings.TrimRight(h.screen(ed), "\n"), "\n")
		return rows[len(rows)-1]
	}
	// The text's first row is the pane's second, under its tabs (no path
	// row in a pane, D185), under the screen's tab bar; "bravo" starts 6
	// columns into it, after the line numbers.
	wx, wy := num(ed, "#{pane_left}")+1+6+6+2, num(ed, "#{pane_top}")+1+1+1
	c.Click(0, wx, wy)
	time.Sleep(60 * time.Millisecond)
	c.Click(0, wx, wy)
	h.waitFor("a word selected", 5*time.Second, func() bool { return strings.Contains(status(), "(5 selected)") })
	time.Sleep(600 * time.Millisecond) // past the engine's double click
	if !strings.Contains(status(), "(5 selected)") {
		t.Errorf("the double click became a triple: %q", status())
	}

	// A preview: the next click takes its place.
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "main.go")
	c.Click(0, x, y)
	h.waitFor("main.go in the preview's place", 5*time.Second, func() bool {
		return strings.Contains(tabs(), "main.go") && !strings.Contains(tabs(), "notes.txt")
	})

	// Typing keeps the tab; Ctrl+S writes the file.
	c.Write("// hi\r")
	time.Sleep(200 * time.Millisecond)
	c.Write("\x13")
	h.waitFor("main.go saved", 5*time.Second, func() bool { return h.readFile(mainGo) == "// hi\npackage main\n" })
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "notes.txt")
	c.Click(0, x, y)
	h.waitFor("two tabs", 5*time.Second, func() bool {
		return strings.Contains(tabs(), "main.go") && strings.Contains(tabs(), "notes.txt")
	})
	// The tabs are recorded on the pane, for a restart (T131.3).
	h.waitFor("the tabs recorded", 5*time.Second, func() bool {
		v := h.paneOpt(ed, "#{@imux_editor_files}")
		return strings.Contains(v, "main.go") && strings.Contains(v, "notes.txt")
	})

	// An agent writes the open file: it shows at once.
	testutil.WriteFile(t, notes, []byte("changed by an agent\n"))
	h.waitFor("the agent's change shown", 5*time.Second, func() bool {
		return strings.Contains(h.screen(ed), "changed by an agent")
	})

	// Ctrl+W closes the tabs; with the last, the pane goes.
	c.Write("\x17")
	time.Sleep(200 * time.Millisecond)
	c.Write("\x17")
	h.waitFor("the editor pane gone", 5*time.Second, func() bool {
		return !strings.Contains(h.mustEngine("list-panes", "-a", "-F", "#{@imux_role}"), "editor")
	})
	h.waitFor("the agent's room back", 5*time.Second, func() bool { return num(agent, "#{pane_width}") == agentW })
}

// TestOpenFiles (T135.1, D142): files opened from Files are listed under
// OPEN FILES at once, ● on the one with edits; a click on a row shows its
// file in the editor, which gets the focus; × under the pointer closes a
// saved file at once; the row's menu closes the saved ones; × on a file
// with edits makes the editor ask, in sight; with the last file the section
// goes.
func TestOpenFiles(t *testing.T) {
	h := newH(t, sidebarConfig)
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "")
	for name, text := range map[string]string{"notes.txt": "hello\n", "main.go": "package main\n", "other.txt": "other\n"} {
		testutil.WriteFile(t, filepath.Join(h.Homes.Project, name), []byte(text))
	}
	agent, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(160, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.openView(c, bar, "📁", "explorer")
	time.Sleep(500 * time.Millisecond)

	x, y := h.rowOf(bar, "notes.txt")
	c.Click(0, x, y)
	ed := ""
	h.waitFor("the editor pane", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_role}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "editor" {
				ed = f[0]
			}
		}
		return ed != "" && strings.Contains(h.screen(ed), "hello")
	})
	c.Write("x") // an edit: notes.txt has edits, and is kept
	files := func() string { return h.paneOpt(ed, "#{@imux_editor_files}") }
	tab := func(name string) (editpane.TabFile, int) {
		t, _ := editpane.ParseTabs(files())
		for i, f := range t.Files {
			if filepath.Base(f.Path) == name {
				return f, i
			}
		}
		return editpane.TabFile{}, -1
	}
	h.waitFor("notes.txt edited", 5*time.Second, func() bool { f, _ := tab("notes.txt"); return f.Dirty })
	time.Sleep(500 * time.Millisecond) // past the double click
	x, y = h.rowOf(bar, "main.go")
	c.Click(0, x, y)
	time.Sleep(60 * time.Millisecond)
	c.Click(0, x, y) // a double click keeps it
	h.waitFor("main.go kept", 5*time.Second, func() bool { f, i := tab("main.go"); return i >= 0 && !f.Preview })
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "other.txt")
	c.Click(0, x, y)
	h.waitFor("other.txt opened", 5*time.Second, func() bool { _, i := tab("other.txt"); return i >= 0 })
	h.openView(c, bar, "🤖", "agents")
	h.waitFor("OPEN FILES", 10*time.Second, func() bool {
		return strings.Contains(h.screen(bar), "OPEN FILES") && strings.HasSuffix(strings.TrimRight(h.lineOf(bar, "notes.txt"), " "), "●") &&
			strings.Contains(h.screen(bar), "other.txt")
	})

	// A click shows notes.txt in the editor, which gets the focus.
	h.mustEngine("select-pane", "-t", agent)
	x, y = h.rowOf(bar, "notes.txt")
	c.Click(0, x, y)
	h.waitFor("notes.txt shown", 5*time.Second, func() bool {
		t, _ := editpane.ParseTabs(files())
		_, i := tab("notes.txt")
		return t.Active == i && h.paneOpt(ed, "#{pane_active}") == "1"
	})

	// × under the pointer closes a saved file at once.
	left, _ := strconv.Atoi(h.paneOpt(bar, "#{pane_left}"))
	width, _ := strconv.Atoi(h.paneOpt(bar, "#{pane_width}"))
	closeOf := func(name string) {
		t.Helper()
		_, y := h.rowOf(bar, name)
		x := left + width - 1
		h.waitFor("× on "+name, 5*time.Second, func() bool {
			c.Write(sgrMouse(35, x, y, 'M')) // the pointer moves there
			return strings.Contains(h.lineOf(bar, name), "×")
		})
		c.Click(0, x, y)
	}
	closeOf("other.txt")
	h.waitFor("other.txt closed", 5*time.Second, func() bool {
		_, i := tab("other.txt")
		return i < 0 && !strings.Contains(h.screen(bar), "other.txt")
	})

	// The row's menu: Close Saved closes main.go, notes.txt stays.
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "main.go")
	c.Click(2, x, y)
	c.waitScreen(h, "Close Saved", 5*time.Second)
	c.Write("s")
	h.waitFor("main.go closed", 5*time.Second, func() bool {
		_, m := tab("main.go")
		_, n := tab("notes.txt")
		return m < 0 && n >= 0
	})

	// × on a file with edits: the editor asks, in sight; Don't Save closes
	// it, the last, and the section goes with it.
	h.mustEngine("select-pane", "-t", agent)
	closeOf("notes.txt")
	h.waitFor("the editor asks, focused", 5*time.Second, func() bool {
		return strings.Contains(h.screen(ed), "Unsaved changes") && h.paneOpt(ed, "#{pane_active}") == "1"
	})
	c.Write("n")
	h.waitFor("OPEN FILES gone", 10*time.Second, func() bool {
		return !strings.Contains(h.mustEngine("list-panes", "-a", "-F", "#{@imux_role}"), "editor") && !strings.Contains(h.screen(bar), "OPEN FILES")
	})
	if got := h.readFile(filepath.Join(h.Homes.Project, "notes.txt")); got != "hello\n" {
		t.Errorf("Don't Save wrote notes.txt: %q", got)
	}
}

// TestEditorTab (T135.2, D143): with editor_open = "tab", a file opened
// from Files goes to an Editor tab of the project's own: the editor at full
// width beside its sidebar (on Files, as the opener's), the tab shown and
// named after the file, as the editor's label is (D153), and no "No agents"
// pane; a file opened from the agent's tab goes
// to the same editor and shows its tab again; the editor moved into the
// agent's tab (D141) stays the project's editor, and its tab closes.
func TestEditorTab(t *testing.T) {
	h := newH(t, "editor_open = \"tab\"\n"+sidebarConfig)
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "")
	for name, text := range map[string]string{"notes.txt": "hello\n", "main.go": "package main\n"} {
		testutil.WriteFile(t, filepath.Join(h.Homes.Project, name), []byte(text))
	}
	agent, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(160, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.openView(c, bar, "📁", "explorer")
	time.Sleep(500 * time.Millisecond)

	x, y := h.rowOf(bar, "notes.txt")
	c.Click(0, x, y)
	editors := func() []string {
		var out []string
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_role}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "editor" {
				out = append(out, f[0])
			}
		}
		return out
	}
	ed := ""
	h.waitFor("the editor pane", 10*time.Second, func() bool {
		if e := editors(); len(e) == 1 {
			ed = e[0]
		}
		return ed != "" && strings.Contains(h.screen(ed), "hello")
	})
	edWin, agentWin := h.paneOpt(ed, "#{window_id}"), h.paneOpt(agent, "#{window_id}")
	if edWin == agentWin || h.paneOpt(ed, "#{@imux_editor_tab}") != "1" {
		t.Fatalf("not in a tab of its own: %s, %s", edWin, agentWin)
	}
	roles := func() string {
		return strings.TrimSpace(h.mustEngine("list-panes", "-t", edWin, "-F", "#{@imux_role}"))
	}
	h.waitFor("the Editor tab shown, named, with its sidebar on Files", 10*time.Second, func() bool {
		return roles() == "sidebar\neditor" && h.paneOpt(ed, "#{window_active}") == "1" &&
			h.paneOpt(ed, "#{@imux_tab_auto}") == "notes.txt" && h.paneOpt(ed, "#{@imux_label}") == "proj" &&
			h.paneOpt(ed, "#{@imux_view}") == "explorer"
	})
	// The tab names the file; the border says where it is, not its name
	// again (D185).
	if border := h.paneOpt(ed, "#{T:pane-border-format}"); !strings.Contains(border, "proj") || strings.Contains(border, "notes.txt") {
		t.Errorf("the editor's border %q", border)
	}
	num := func(pane, f string) int {
		n, _ := strconv.Atoi(h.paneOpt(pane, f))
		return n
	}
	sideW := 0
	for _, l := range strings.Split(h.mustEngine("list-panes", "-t", edWin, "-F", "#{@imux_role} #{pane_width}"), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[0] == "sidebar" {
			sideW, _ = strconv.Atoi(f[1])
		}
	}
	if num(ed, "#{pane_width}")+sideW+1 != num(ed, "#{window_width}") {
		t.Errorf("the editor is not at full width: %d + %d of %d", num(ed, "#{pane_width}"), sideW, num(ed, "#{window_width}"))
	}

	// From the agent's tab: the same editor, its tab shown again.
	h.mustEngine("select-window", "-t", agentWin)
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "main.go")
	c.Click(0, x, y)
	h.waitFor("main.go in the Editor tab", 10*time.Second, func() bool {
		return strings.Contains(h.paneOpt(ed, "#{@imux_editor_files}"), "main.go") && h.paneOpt(ed, "#{window_active}") == "1"
	})
	if e := editors(); len(e) != 1 {
		t.Errorf("editors %v, want the one", e)
	}
	time.Sleep(time.Second) // a sidebar's refresh: still no "No agents" pane
	if r := roles(); r != "sidebar\neditor" {
		t.Errorf("the Editor tab's panes: %q", r)
	}
	h.waitFor("the tab named after main.go, the label where it is", 10*time.Second, func() bool {
		return h.paneOpt(ed, "#{@imux_tab_auto}") == "main.go" && h.paneOpt(ed, "#{@imux_label}") == "proj"
	})

	// Moved into the agent's tab, the editor stays the project's; its tab
	// closes.
	h.mustEngine("join-pane", "-h", "-s", ed, "-t", agent)
	h.waitFor("the Editor tab closed", 10*time.Second, func() bool {
		return !strings.Contains(h.mustEngine("list-windows", "-a", "-F", "#{window_id}"), edWin)
	})
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "notes.txt")
	c.Click(0, x, y)
	h.waitFor("notes.txt shown in the moved editor", 10*time.Second, func() bool {
		v := h.paneOpt(ed, "#{@imux_editor_files}")
		t, _ := editpane.ParseTabs(v)
		return len(t.Files) > 0 && strings.HasSuffix(t.Files[t.Active].Path, "notes.txt")
	})
	if n := len(strings.Fields(h.mustEngine("list-windows", "-a", "-F", "#{window_id}"))); n != 1 || len(editors()) != 1 {
		t.Errorf("%d tabs and editors %v after the move, want one tab and the editor", n, editors())
	}
}

// TestDropFiles (T135.4, T135.5, D144): a file's tab dragged out of the
// editor onto the agent types its path there (no Enter), the file staying
// open; dragged onto the agent's right side it opens in a new editor there
// and leaves the editor it came from (which closes with its last file); a
// file of Files dragged onto the agent is typed there and opens nowhere.
func TestDropFiles(t *testing.T) {
	h := newH(t, sidebarConfig)
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "")
	for name, text := range map[string]string{"notes.txt": "hello\n", "other.txt": "other\n"} {
		testutil.WriteFile(t, filepath.Join(h.Homes.Project, name), []byte(text))
	}
	agent, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(160, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.openView(c, bar, "📁", "explorer")
	time.Sleep(500 * time.Millisecond)
	x, y := h.rowOf(bar, "notes.txt")
	c.Click(0, x, y)
	editors := func() []string {
		var out []string
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_role}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "editor" {
				out = append(out, f[0])
			}
		}
		return out
	}
	ed := ""
	h.waitFor("the editor pane", 10*time.Second, func() bool {
		if e := editors(); len(e) == 1 {
			ed = e[0]
		}
		return ed != "" && strings.Contains(h.screen(ed), "hello")
	})
	num := func(pane, f string) int {
		n, _ := strconv.Atoi(h.paneOpt(pane, f))
		return n
	}
	// drag presses at x0, y0, moves a few rows down (the editor asks the
	// engine to follow), then to x1, y1, and lets go there.
	drag := func(x0, y0, x1, y1 int) {
		c.Write(sgrMouse(0, x0, y0, 'M'))
		time.Sleep(50 * time.Millisecond)
		c.Write(sgrMouse(32, x0+1, y0+4, 'M'))
		time.Sleep(300 * time.Millisecond)
		c.Write(sgrMouse(32, x1, y1, 'M'))
		time.Sleep(100 * time.Millisecond)
		c.Write(sgrMouse(32, x1+1, y1, 'M'))
		time.Sleep(100 * time.Millisecond)
		c.Write(sgrMouse(0, x1+1, y1, 'm'))
	}
	tab := func(pane string) (int, int) { return num(pane, "#{pane_left}") + 4, num(pane, "#{pane_top}") + 2 }
	middle := func(pane string) (int, int) {
		return num(pane, "#{pane_left}") + num(pane, "#{pane_width}")/2, num(pane, "#{pane_top}") + 2 + num(pane, "#{pane_height}")/2
	}

	// Onto the agent's middle: the path typed there; the file stays open.
	time.Sleep(600 * time.Millisecond) // past the editor's first clicks (sidebar.PopupGuard)
	x0, y0 := tab(ed)
	x1, y1 := middle(agent)
	drag(x0, y0, x1, y1)
	h.waitFor("the path typed into the agent", 10*time.Second, func() bool {
		joined, _ := h.engine("capture-pane", "-p", "-J", "-t", agent) // a long path wraps in the agent's pane
		return strings.Contains(joined, "notes.txt")
	})
	if !strings.Contains(h.paneOpt(ed, "#{@imux_editor_files}"), "notes.txt") || h.paneOpt(agent, "#{pane_active}") != "1" {
		t.Errorf("after the drop on the agent: files %q, agent focused %s", h.paneOpt(ed, "#{@imux_editor_files}"), h.paneOpt(agent, "#{pane_active}"))
	}

	// Onto the agent's right side: a new editor there with the file; the
	// editor it left closes with its last file.
	time.Sleep(500 * time.Millisecond)
	x0, y0 = tab(ed)
	x1, y1 = num(agent, "#{pane_left}")+num(agent, "#{pane_width}")-3, num(agent, "#{pane_top}")+2+num(agent, "#{pane_height}")/2
	drag(x0, y0, x1, y1)
	var moved string
	h.waitFor("a new editor right of the agent, the old one gone", 10*time.Second, func() bool {
		e := editors()
		if len(e) != 1 || e[0] == ed {
			return false
		}
		moved = e[0]
		return strings.Contains(h.paneOpt(moved, "#{@imux_editor_files}"), "notes.txt") && num(moved, "#{pane_left}") > num(agent, "#{pane_left}")
	})

	// A file of Files onto the agent: typed there, opened nowhere.
	time.Sleep(500 * time.Millisecond)
	x0, y0 = h.rowOf(bar, "other.txt")
	x1, y1 = middle(agent)
	drag(x0, y0, x1, y1)
	h.waitFor("other.txt typed into the agent", 10*time.Second, func() bool {
		return strings.Contains(h.screen(agent), "other.txt")
	})
	time.Sleep(500 * time.Millisecond)
	if strings.Contains(h.paneOpt(moved, "#{@imux_editor_files}"), "other.txt") {
		t.Error("the dragged file of Files opened in the editor")
	}

	// Two editors side by side (T135.5): other.txt opened (in the editor
	// used last) and dropped on the agent's left side makes a second one;
	// each keeps its files, OPEN FILES groups them, and the next file goes
	// to the editor used last.
	x, y = h.rowOf(bar, "other.txt")
	c.Click(0, x, y)
	h.waitFor("other.txt in the editor", 10*time.Second, func() bool {
		return strings.Contains(h.paneOpt(moved, "#{@imux_editor_files}"), "other.txt")
	})
	time.Sleep(600 * time.Millisecond)
	strip := strings.SplitN(h.screen(moved), "\n", 2)[0]
	_, y0 = tab(moved)
	x0 = num(moved, "#{pane_left}") + 1 + sidebar.DisplayWidth(strip[:strings.Index(strip, "other.txt")])
	x1, y1 = num(agent, "#{pane_left}")+2, num(agent, "#{pane_top}")+2+num(agent, "#{pane_height}")/2
	drag(x0, y0, x1, y1)
	var second string
	h.waitFor("a second editor", 10*time.Second, func() bool {
		for _, e := range editors() {
			if e != moved {
				second = e
			}
		}
		return second != "" && strings.Contains(h.paneOpt(second, "#{@imux_editor_files}"), "other.txt") &&
			!strings.Contains(h.paneOpt(moved, "#{@imux_editor_files}"), "other.txt") &&
			strings.Contains(h.paneOpt(moved, "#{@imux_editor_files}"), "notes.txt")
	})
	h.openView(c, bar, "🤖", "agents")
	h.waitFor("OPEN FILES grouped by editor", 10*time.Second, func() bool {
		s := h.screen(bar)
		return strings.Contains(s, "Editor 1") && strings.Contains(s, "Editor 2")
	})
	h.mustEngine("select-pane", "-t", second)
	time.Sleep(300 * time.Millisecond)
	h.openView(c, bar, "📁", "explorer")
	time.Sleep(500 * time.Millisecond)
	x, y = h.rowOf(bar, "notes.txt")
	c.Click(0, x, y)
	h.waitFor("notes.txt in the editor used last", 10*time.Second, func() bool {
		return strings.Contains(h.paneOpt(second, "#{@imux_editor_files}"), "notes.txt")
	})
}

// editors are the editor panes, in the engine's order.
func (h *H) editors() []string {
	h.t.Helper()
	var out []string
	for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_role}"), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "editor" {
			out = append(out, f[0])
		}
	}
	return out
}

// stripAt is the 1-based client cell of the tab named name on the tab strip
// of editor pane ed, its first line: plus off columns into the tab.
func (h *H) stripAt(ed, name string, off int) (x, y int) {
	h.t.Helper()
	strip := ""
	h.waitFor(name+" on the strip of "+ed, 10*time.Second, func() bool {
		strip = strings.SplitN(h.screen(ed), "\n", 2)[0]
		return strings.Contains(strip, name)
	})
	left, _ := strconv.Atoi(h.paneOpt(ed, "#{pane_left}"))
	top, _ := strconv.Atoi(h.paneOpt(ed, "#{pane_top}"))
	return left + 1 + sidebar.DisplayWidth(strip[:strings.Index(strip, name)]) + off, top + 2
}

// dragFile presses at x0, y0 (a file's tab or row), moves a few rows down,
// where the editor or the sidebar asks the engine to follow the drag, then
// to x1, y1, and lets go there.
func (c *Client) dragFile(x0, y0, x1, y1 int) {
	c.Write(sgrMouse(0, x0, y0, 'M'))
	time.Sleep(50 * time.Millisecond)
	c.Write(sgrMouse(32, x0+1, y0+4, 'M'))
	time.Sleep(300 * time.Millisecond)
	c.Write(sgrMouse(32, x1, y1, 'M'))
	time.Sleep(100 * time.Millisecond)
	c.Write(sgrMouse(32, x1+1, y1, 'M'))
	time.Sleep(100 * time.Millisecond)
	c.Write(sgrMouse(0, x1+1, y1, 'm'))
}

// TestMergeEditors (T140.2, D152): a tab split off into a second editor and
// dropped back on the first editor's tab strip, on the left half of a tab,
// joins that editor before that tab: one editor again, the second closed
// with its last file.
func TestMergeEditors(t *testing.T) {
	h := newH(t, sidebarConfig)
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "")
	for name, text := range map[string]string{"notes.txt": "hello\n", "main.go": "package main\n"} {
		testutil.WriteFile(t, filepath.Join(h.Homes.Project, name), []byte(text))
	}
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(160, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.mustImux("__edit", "--pane", agent, filepath.Join(h.Homes.Project, "notes.txt"))
	h.mustImux("__edit", "--pane", agent, filepath.Join(h.Homes.Project, "main.go"))
	ed := ""
	h.waitFor("an editor with both files", 10*time.Second, func() bool {
		if e := h.editors(); len(e) == 1 {
			ed = e[0]
		}
		return ed != "" && strings.Contains(h.paneOpt(ed, "#{@imux_editor_files}"), "main.go")
	})
	if h.paneOpt(ed, "#{pane-drop-header}") != "1" {
		t.Errorf("the editor's strip is no drop header: %q", h.paneOpt(ed, "#{pane-drop-header}"))
	}
	num := func(pane, f string) int {
		n, _ := strconv.Atoi(h.paneOpt(pane, f))
		return n
	}
	// main.go split off to the right of its editor.
	time.Sleep(600 * time.Millisecond) // past the editor's first clicks (sidebar.PopupGuard)
	x0, y0 := h.stripAt(ed, "main.go", 0)
	c.dragFile(x0, y0, num(ed, "#{pane_left}")+num(ed, "#{pane_width}")-4, num(ed, "#{pane_top}")+2+num(ed, "#{pane_height}")/2)
	second := ""
	h.waitFor("a second editor with main.go", 10*time.Second, func() bool {
		for _, e := range h.editors() {
			if e != ed {
				second = e
			}
		}
		return second != "" && strings.Contains(h.paneOpt(second, "#{@imux_editor_files}"), "main.go") &&
			!strings.Contains(h.paneOpt(ed, "#{@imux_editor_files}"), "main.go")
	})
	// Back onto the first one's strip, on notes.txt's left half.
	time.Sleep(600 * time.Millisecond)
	x0, y0 = h.stripAt(second, "main.go", 0)
	x1, y1 := h.stripAt(ed, "notes.txt", 0)
	c.dragFile(x0, y0, x1-1, y1)
	h.waitFor("one editor, main.go before notes.txt", 10*time.Second, func() bool {
		tabs, ok := editpane.ParseTabs(h.paneOpt(ed, "#{@imux_editor_files}"))
		e := h.editors()
		return ok && len(e) == 1 && e[0] == ed && len(tabs.Files) == 2 &&
			filepath.Base(tabs.Files[0].Path) == "main.go" && filepath.Base(tabs.Files[1].Path) == "notes.txt"
	})
}

// TestDropFilesOnTabBar (T140.3, D152): an editor's tab dropped on the tab
// bar outside the tabs opens in a new tab at the end of the bar, an Editor
// tab with its sidebar, and leaves the editor it came from; a file of Files
// dropped on another tab opens in an editor beside that tab's agent, and
// that tab comes up.
func TestDropFilesOnTabBar(t *testing.T) {
	h := newH(t, sidebarConfig)
	t.Setenv("EDITOR", "vi")
	t.Setenv("VISUAL", "")
	for name, text := range map[string]string{"notes.txt": "hello\n", "other.txt": "other\n"} {
		testutil.WriteFile(t, filepath.Join(h.Homes.Project, name), []byte(text))
	}
	claude, _ := h.startWithSidebar()
	h.run("claude", 1)
	codex := strings.TrimSpace(h.mustImux("tab", "codex", "--pane", claude))
	h.run("codex", 1)
	c, client := h.attach(160, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.mustEngine("switch-client", "-c", client, "-t", ":0")
	h.mustImux("__edit", "--pane", claude, filepath.Join(h.Homes.Project, "notes.txt"))
	ed := ""
	h.waitFor("the editor beside claude", 10*time.Second, func() bool {
		if e := h.editors(); len(e) == 1 {
			ed = e[0]
		}
		return ed != "" && h.paneOpt(ed, "#{window_index}") == "0" && strings.Contains(h.screen(ed), "hello")
	})
	h.tabCol(claude, "1 Codex")

	// The editor's tab onto the bar's blank part: a new tab.
	time.Sleep(600 * time.Millisecond)
	x0, y0 := h.stripAt(ed, "notes.txt", 0)
	c.dragFile(x0, y0, 130, 1)
	moved := ""
	h.waitFor("notes.txt in a new Editor tab at the end, its first editor gone", 10*time.Second, func() bool {
		e := h.editors()
		if len(e) != 1 || e[0] == ed {
			return false
		}
		moved = e[0]
		return h.paneOpt(moved, "#{window_index}") == "2" && h.paneOpt(moved, "#{@imux_editor_tab}") == "1" &&
			strings.Contains(h.paneOpt(moved, "#{@imux_editor_files}"), "notes.txt") &&
			strings.TrimSpace(h.mustEngine("list-panes", "-t", moved, "-F", "#{@imux_role}")) == "sidebar\neditor"
	})

	// A file of Files onto codex's tab: an editor there, that tab shown.
	bar := ""
	for _, l := range strings.Split(h.mustEngine("list-panes", "-t", moved, "-F", "#{pane_id} #{@imux_role}"), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "sidebar" {
			bar = f[0]
		}
	}
	h.openView(c, bar, "📁", "explorer")
	time.Sleep(500 * time.Millisecond)
	x0, y0 = h.rowOf(bar, "other.txt")
	x1 := h.tabCol(moved, "1 Codex") + 1
	c.dragFile(x0, y0, x1, 1)
	h.waitFor("other.txt in an editor beside codex, codex's tab shown", 10*time.Second, func() bool {
		for _, e := range h.editors() {
			if h.paneOpt(e, "#{window_id}") == h.paneOpt(codex, "#{window_id}") && strings.Contains(h.paneOpt(e, "#{@imux_editor_files}"), "other.txt") {
				return h.paneOpt(codex, "#{window_active}") == "1"
			}
		}
		return false
	})
}
