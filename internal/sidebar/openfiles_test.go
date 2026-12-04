package sidebar

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitinfo"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// openModel is model() with files open in two editor panes: %5 in this tab
// (main.go with edits, README.md a preview and shown) and %6 in the tab
// "Codex".
func openModel() Model {
	m := model()
	m.Icons = IconsEmoji
	m.OpenFiles = []OpenGroup{
		{Pane: "%5", Active: 1, Files: []OpenFile{
			{Path: filepath.Join(m.CWD, "cmd", "api", "main.go"), Dirty: true},
			{Path: filepath.Join(m.CWD, "README.md"), Preview: true},
		}},
		{Pane: "%6", Tab: "Codex", Files: []OpenFile{{Path: filepath.Join(string(filepath.Separator)+"srv", "notes.txt")}}},
	}
	m.OpenCur = "%5"
	return m
}

// actionIn is the first action of l (its own or a cell's) of kind k.
func actionIn(l Line, k ActionKind) Action {
	for _, a := range append([]Action{l.Action}, cellActions(l)...) {
		if a.Kind == k {
			return a
		}
	}
	return Action{}
}

// lineOf is the first line of sc whose text has sub.
func lineOf(sc Screen, sub string) (int, Line) {
	for i, l := range sc.Lines {
		if strings.Contains(Plain(l.Text), sub) {
			return i, l
		}
	}
	return -1, Line{}
}

// TestOpenFilesSection (D142): under AGENTS, a row per editor when there
// are two or more, each file's name and folder, ● with edits and × under
// the pointer, the file shown by the current editor on the selection's
// background, a preview in italics; folded, the count; with no file open,
// no section; every row as wide as the panel.
func TestOpenFilesSection(t *testing.T) {
	i18n.SetLocale("en")
	m := openModel()
	sc := Render(m, 43, 0, NoItem)
	text := screenText(sc)
	t.Logf("\n%s", text)
	if a, o := strings.Index(text, "AGENTS"), strings.Index(text, "OPEN FILES"); a < 0 || o < a {
		t.Fatal("no OPEN FILES under AGENTS")
	}
	for _, want := range []string{"Editor 1", "Editor 2 · Codex", "notes.txt " + string(filepath.Separator) + "srv"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q", want)
		}
	}
	for _, l := range sc.Lines {
		if w := DisplayWidth(Plain(l.Text)); w != 43 {
			t.Errorf("%d columns: %q", w, Plain(l.Text))
		}
	}
	_, main := lineOf(sc, "main.go")
	if p := strings.TrimRight(Plain(main.Text), " "); !strings.Contains(p, "main.go "+filepath.Join("cmd", "api")) || !strings.HasSuffix(p, "●") {
		t.Errorf("a file with edits: %q", p)
	}
	if a := actionIn(main, ActEditorShow); a.Pane != "%5" || a.Status != "" {
		t.Errorf("its click: %+v", a)
	}
	_, readme := lineOf(sc, "README.md")
	if !strings.Contains(readme.Text, italic) || !strings.Contains(readme.Text, selectBg) {
		t.Errorf("the preview shown: %q", readme.Text)
	}
	if a := actionIn(readme, ActEditorShow); a.Status != openPreview {
		t.Errorf("a preview's click: %+v", a)
	}
	if _, at := lineOf(sc, "Editor 2"); actionIn(at, ActEditorFocus).Pane != "%6" {
		t.Errorf("a group's row: %q", Plain(at.Text))
	}
	_, title := lineOf(sc, "OPEN FILES")
	if a := title.ActionAt(40); a.Kind != ActEditorAll || a.Section != editpane.OpCloseAll {
		t.Errorf("the title's last button: %+v", a)
	}

	m.HotFile = openKey("%5", m.OpenFiles[0].Files[0].Path)
	_, main = lineOf(Render(m, 43, 0, NoItem), "main.go")
	if c := main.Cells[len(main.Cells)-1]; c.Action.Kind != ActEditorClose || c.Action.Status != openDirty || !strings.Contains(Plain(c.Text), "×") {
		t.Errorf("under the pointer: %+v %q", c.Action, Plain(c.Text))
	}
	_, readme = lineOf(Render(m, 43, 0, NoItem), "README.md")
	if strings.Contains(Plain(readme.Text), "×") || readme.Cells[len(readme.Cells)-1].Action.Kind != ActNone {
		t.Errorf("× on a row away from the pointer: %q", Plain(readme.Text))
	}

	m.Fold = map[string]bool{SecOpenFiles: true}
	sc = Render(m, 43, 0, NoItem)
	if _, l := lineOf(sc, "OPEN FILES"); !strings.Contains(strings.Join(strings.Fields(Plain(l.Text)), " "), "OPEN FILES 3") || strings.Contains(screenText(sc), "main.go") {
		t.Errorf("folded: %q", screenText(sc))
	}
	m.OpenFiles = nil
	if strings.Contains(screenText(Render(m, 43, 0, NoItem)), "OPEN FILES") {
		t.Error("a section with no file open")
	}
}

// TestOpenFilesRoom (D142): in a short panel OPEN FILES gives up rows after
// the blank rows and the other projects' agents, keeping openFilesMin and
// "+N more…", whose count makes up the rest.
func TestOpenFilesRoom(t *testing.T) {
	i18n.SetLocale("en")
	m := openModel()
	var files []OpenFile
	for i := range 12 {
		files = append(files, OpenFile{Path: filepath.Join(m.CWD, fmt.Sprintf("f%02d.go", i))})
	}
	m.OpenFiles = []OpenGroup{{Pane: "%5", Files: files}}
	lines, _ := renderAgents(m, 43-railW, 0)
	full := len(lines) // the rail's rows aside
	for _, h := range []int{full - 6, full - 12} {
		sc := Render(m, 43, h, NoItem)
		text := screenText(sc)
		if len(sc.Lines) != h || !strings.Contains(text, "History") {
			t.Fatalf("height %d: %d lines\n%s", h, len(sc.Lines), text)
		}
		shown := strings.Count(text, ".go")
		_, more := lineOf(sc, "more…")
		if shown < openFilesMin || actionIn(more, ActEditorMore).Kind != ActEditorMore || !strings.Contains(Plain(more.Text), fmt.Sprintf("+%d more…", 12-shown)) {
			t.Errorf("height %d: %d files and %q\n%s", h, shown, Plain(more.Text), text)
		}
	}
}

// spawnRunner records engine calls and the commands started without
// waiting (menus), which never run.
type spawnRunner struct{ cmdRunner }

func (r *spawnRunner) Spawn(_ string, args []string) error {
	r.calls = append(r.calls, strings.Join(args, " "))
	return nil
}

// openSidebar is a sidebar on the Agents view of openModel, its engine
// calls and menus recorded.
func openSidebar(t *testing.T) (*sidebar, *spawnRunner) {
	t.Helper()
	i18n.SetLocale("en")
	r := &spawnRunner{}
	s := &sidebar{
		t: &engine.Client{Bin: "imux-core", Runner: r}, o: Options{Source: &Source{Cfg: config.Default()}, Self: "/opt/imux", Pane: "%0", Out: &bytes.Buffer{}},
		sel: NoItem, noTip: NoItem, win: Window{Width: 43, Height: 0, Client: "/dev/pts/3"},
		model: openModel(),
	}
	return s, r
}

// TestOpenFilesActions (D142): a click shows the file in its editor, which
// comes into sight; × closes it there without moving the focus; the title's
// buttons go to every editor; a right-click opens the row's menu, whose
// items run __editor-op on that editor with the file in the menu's slot;
// Delete closes the selected file; the pointer shows a row's ×.
func TestOpenFilesActions(t *testing.T) {
	s, r := openSidebar(t)
	ctx := context.Background()
	readme := s.model.OpenFiles[0].Files[1].Path
	js, _ := json.Marshal(readme) // as the request holds it (backslashes on Windows)
	s.do(ctx, Action{Kind: ActEditorShow, Pane: "%5", Path: readme, Status: openPreview})
	got := strings.Join(r.calls, "\n")
	for _, want := range []string{"set-option -p -t %5 " + editpane.OptOpen, `"path":` + string(js) + `,"preview":true`, "select-window -t %5", "select-pane -t %5"} {
		if !strings.Contains(got, want) {
			t.Errorf("show: %q lacks %q", got, want)
		}
	}
	r.calls = nil
	s.do(ctx, Action{Kind: ActEditorClose, Pane: "%5", Path: readme})
	if got = strings.Join(r.calls, "\n"); !strings.Contains(got, `"op":"close"`) || strings.Contains(got, "select-") {
		t.Errorf("close: %q", got)
	}
	r.calls = nil
	s.do(ctx, Action{Kind: ActEditorAll, Section: editpane.OpSaveAll})
	if got = strings.Join(r.calls, "\n"); strings.Count(got, `"op":"save-all"`) != 2 || !strings.Contains(got, "-t %5") || !strings.Contains(got, "-t %6") {
		t.Errorf("Save All: %q", got)
	}

	s.draw()
	y, _ := lineOf(s.screen, "README.md")
	r.calls = nil
	s.handle(ctx, Event{Kind: EvRightClick, X: 10, Y: y + 1})
	got = strings.Join(r.calls, "\n")
	for _, want := range []string{"display-menu", "__editor-op close --pane %5 --from %0 --slot ", "__editor-op reveal", "_file " + readme, "Close Saved"} {
		if !strings.Contains(got, want) {
			t.Errorf("menu: %q lacks %q", got, want)
		}
	}
	r.calls = nil
	for i, c := range s.screen.Lines[y].Cells {
		if c.Action.Kind == ActEditorShow {
			s.sel = Item{Row: y, Cell: i}
		}
	}
	s.handle(ctx, Event{Kind: EvKey, Key: "delete"})
	if got = strings.Join(r.calls, "\n"); !strings.Contains(got, `"op":"close"`) || !strings.Contains(got, string(js)) {
		t.Errorf("Delete: %q", got)
	}
	// The pointer comes from the right straight onto where the × goes: it
	// shows, and takes the click.
	s.sel = NoItem
	s.hover(s.win.Width+1, y+1)
	s.hover(s.win.Width-1, y+1)
	c := s.screen.Lines[y].Cells[len(s.screen.Lines[y].Cells)-1]
	if c.Action.Kind != ActEditorClose || c.Action.Path != readme || s.screen.HoverAt(s.win.Width-1, y+1, s.win.Width).Row != y {
		t.Errorf("no × under the pointer: %q", Plain(s.screen.Lines[y].Text))
	}
}

// TestOpenFilesMarkTheClient (D142, D53): a click that shows an editor in
// another tab marks the client before the switch, in the same engine call,
// so the rest of a double click stays there; one in this tab does not.
func TestOpenFilesMarkTheClient(t *testing.T) {
	ctx := context.Background()
	mark := "set-option -g @imux_moved /dev/pts/3 ; run-shell -b -C -d 0.5 set-option -gu @imux_moved ; "
	for _, c := range []struct {
		a    Action
		want string // "" for no mark
	}{
		{Action{Kind: ActEditorShow, Pane: "%6", Path: "/srv/notes.txt", Section: openElsewhere}, mark + "set-option -p -t %6 " + editpane.OptOpen},
		{Action{Kind: ActEditorFocus, Pane: "%6", Section: openElsewhere}, mark + "select-window -t %6 ; select-pane -t %6"},
		{Action{Kind: ActEditorShow, Pane: "%5", Path: "/srv/a.go"}, ""},
		{Action{Kind: ActEditorFocus, Pane: "%5"}, ""},
	} {
		s, r := openSidebar(t)
		s.do(ctx, c.a)
		got := strings.Join(r.calls, "\n")
		if c.want == "" && strings.Contains(got, "@imux_moved") || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.a, got, c.want)
		}
	}
	_, l := lineOf(Render(openModel(), 43, 0, NoItem), "notes.txt")
	if a := actionIn(l, ActEditorShow); a.Section != openElsewhere {
		t.Errorf("a file of another tab's editor: %+v", a)
	}
}

// TestGatherOpenFiles (D142): the sidebar reads the project's editor
// panes, in every tab (another tab's by its name), not another project's;
// the window's editor used last is the current one.
func TestGatherOpenFiles(t *testing.T) {
	h := testutil.Isolate(t)
	c := realEngine(t)
	ctx := context.Background()
	pane := func(out string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	tabs := func(active int, files ...editpane.TabFile) string {
		return editpane.Tabs{Files: files, Active: active}.String()
	}
	a := filepath.Join(h.Project, "a.go")
	agentPane := pane(c.Run(ctx, engine.Cmd{"new-session", "-d", "-x", "160", "-y", "40", "-c", h.Project, "-P", "-F", "#{pane_id}", "sh"}))
	bar := pane(c.Run(ctx, engine.Cmd{"split-window", "-h", "-b", "-f", "-d", "-l", "30", "-t", agentPane, "-P", "-F", "#{pane_id}", "sh"}))
	ed1 := pane(c.Run(ctx, engine.Cmd{"split-window", "-h", "-d", "-t", agentPane, "-P", "-F", "#{pane_id}", "sh"}))
	ed2 := pane(c.Run(ctx, engine.Cmd{"split-window", "-h", "-d", "-t", ed1, "-P", "-F", "#{pane_id}", "sh"}))
	agent2 := pane(c.Run(ctx, engine.Cmd{"new-window", "-d", "-c", h.Project, "-P", "-F", "#{pane_id}", "sh"}))
	ed3 := pane(c.Run(ctx, engine.Cmd{"split-window", "-h", "-d", "-t", agent2, "-P", "-F", "#{pane_id}", "sh"}))
	other := pane(c.Run(ctx, engine.Cmd{"new-session", "-d", "-s", "other", "-c", h.Home, "-P", "-F", "#{pane_id}", "sh"}))
	editor := func(p string, v string) []engine.Cmd {
		return []engine.Cmd{{"set-option", "-p", "-t", p, OptRole, editpane.RoleEditor}, {"set-option", "-p", "-t", p, editpane.OptFiles, v}}
	}
	cmds := []engine.Cmd{{"set-option", "-p", "-t", bar, OptRole, RoleSidebar}, {"set-option", "-w", "-t", bar, editpane.OptEditor, ed2}, {"set-option", "-w", "-t", agent2, "@imux_tab", "Docs"}}
	cmds = append(cmds, editor(ed1, tabs(1, editpane.TabFile{Path: a, Dirty: true}, editpane.TabFile{Path: filepath.Join(h.Project, "b.go"), Preview: true}))...)
	cmds = append(cmds, editor(ed2, tabs(0, editpane.TabFile{Path: a}))...)
	cmds = append(cmds, editor(ed3, tabs(0, editpane.TabFile{Path: filepath.Join(h.Project, "c.go")}))...)
	cmds = append(cmds, editor(other, tabs(0, editpane.TabFile{Path: filepath.Join(h.Home, "x.go")}))...)
	if _, err := c.Run(ctx, cmds...); err != nil {
		t.Fatal(err)
	}
	src := &Source{
		T: c, Cfg: config.Default(), Now: func() time.Time { return testutil.FrozenTime },
		Resolve: func(*config.Config, *state.State) map[session.AgentID]agent.Resolved { return nil },
		Git:     func(context.Context, string) gitinfo.Info { return gitinfo.Info{} },
	}
	m, _, err := src.Gather(ctx, bar)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.OpenFiles) != 3 {
		t.Fatalf("groups %+v", m.OpenFiles)
	}
	g := m.OpenFiles[0]
	if g.Pane != ed1 || g.Tab != "" || g.Active != 1 || len(g.Files) != 2 || !g.Files[0].Dirty || !g.Files[1].Preview || g.Files[0].Path != a {
		t.Errorf("this tab's editor %+v", g)
	}
	if g := m.OpenFiles[2]; g.Pane != ed3 || g.Tab != "Docs" {
		t.Errorf("another tab's editor %+v", g)
	}
	if m.OpenCur != ed2 {
		t.Errorf("current editor %q, want the one used last, %s", m.OpenCur, ed2)
	}
}

// TestGatherEditorTab (D143): the project's Editor tab, a sidebar and an
// editor, is not alone: its editor is the target, there is no chat to go
// on, the tab is named for the editor and the model has the project's
// folder; without the mark, such a window is alone (D138).
func TestGatherEditorTab(t *testing.T) {
	h := testutil.Isolate(t)
	i18n.SetLocale("en")
	c := realEngine(t)
	ctx := context.Background()
	pane := func(out string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	agentPane := pane(c.Run(ctx, engine.Cmd{"new-session", "-d", "-x", "160", "-y", "40", "-c", h.Project, "-P", "-F", "#{pane_id}", "sh"}))
	ed := pane(c.Run(ctx, engine.Cmd{"new-window", "-d", "-c", h.Project, "-P", "-F", "#{pane_id}", "sh"}))
	bar := pane(c.Run(ctx, engine.Cmd{"split-window", "-h", "-b", "-f", "-d", "-l", "30", "-t", ed, "-P", "-F", "#{pane_id}", "sh"}))
	if _, err := c.Run(ctx,
		engine.Cmd{"set-option", "-p", "-t", agentPane, "@imux_agent", "claude"},
		engine.Cmd{"set-option", "-p", "-t", bar, OptRole, RoleSidebar},
		engine.Cmd{"set-option", "-p", "-t", ed, OptRole, editpane.RoleEditor},
		engine.Cmd{"set-option", "-p", "-t", ed, "@imux_cwd", h.Project},
		engine.Cmd{"set-option", "-p", "-t", ed, editpane.OptFiles, editpane.Tabs{Files: []editpane.TabFile{{Path: filepath.Join(h.Project, "a.go")}}}.String()}); err != nil {
		t.Fatal(err)
	}
	src := &Source{
		T: c, Cfg: config.Default(), Now: func() time.Time { return testutil.FrozenTime },
		Resolve: func(*config.Config, *state.State) map[session.AgentID]agent.Resolved { return nil },
		Git:     func(context.Context, string) gitinfo.Info { return gitinfo.Info{} },
	}
	if _, win, err := src.Gather(ctx, bar); err != nil || !win.Alone || win.Editor != ed {
		t.Fatalf("an editor's window without the mark: %+v %v", win, err)
	}
	if _, err := c.Run(ctx, engine.Cmd{"set-option", "-w", "-t", ed, editpane.OptEditorTab, "1"}); err != nil {
		t.Fatal(err)
	}
	m, win, err := src.Gather(ctx, bar)
	if err != nil || win.Alone || !win.EditorTab {
		t.Fatalf("the Editor tab: %+v %v", win, err)
	}
	if m.Target != ed || !m.NoAgents || m.CWD != h.Project || len(m.OpenFiles) != 1 || m.OpenCur != ed {
		t.Errorf("model: target %q, no agents %v, cwd %q, open %+v", m.Target, m.NoAgents, m.CWD, m.OpenFiles)
	}
	if got := pane(c.Run(ctx, engine.Cmd{"show-options", "-wqv", "-t", ed, OptTabAuto})); got != "a.go" {
		t.Errorf("the tab's name %q, want its file's (D153)", got)
	}
	// Split, the tab follows the editor used last; a # is doubled for the
	// engine's formats.
	ed3 := pane(c.Run(ctx, engine.Cmd{"split-window", "-h", "-d", "-t", ed, "-P", "-F", "#{pane_id}", "sh"}))
	if _, err := c.Run(ctx,
		engine.Cmd{"set-option", "-p", "-t", ed3, OptRole, editpane.RoleEditor},
		engine.Cmd{"set-option", "-p", "-t", ed3, editpane.OptFiles, editpane.Tabs{Files: []editpane.TabFile{{Path: filepath.Join(h.Project, "notes#1.md")}}}.String()},
		engine.Cmd{"set-option", "-w", "-t", ed, editpane.OptEditor, ed3}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := src.Gather(ctx, bar); err != nil {
		t.Fatal(err)
	}
	if got := pane(c.Run(ctx, engine.Cmd{"show-options", "-wqv", "-t", ed, OptTabAuto})); got != "notes##1.md" {
		t.Errorf("the tab's name %q, want the file of the editor used last", got)
	}
	if strings.Contains(screenText(Render(m, 43, 0, NoItem)), "Continue this chat in") {
		t.Error("a chat to go on in the Editor tab")
	}
	// A project left with only its Editor tab stays listed.
	notes := filepath.Join(h.Home, "notes")
	if err := os.MkdirAll(notes, 0o755); err != nil {
		t.Fatal(err)
	}
	ed2 := pane(c.Run(ctx, engine.Cmd{"new-session", "-d", "-s", "notes", "-c", notes, "-P", "-F", "#{pane_id}", "sh"}))
	if _, err := c.Run(ctx, engine.Cmd{"set-option", "-p", "-t", ed2, OptRole, editpane.RoleEditor}, engine.Cmd{"set-option", "-p", "-t", ed2, "@imux_cwd", notes}); err != nil {
		t.Fatal(err)
	}
	m, _, _ = src.Gather(ctx, bar)
	var names []string
	for _, p := range m.Projects {
		names = append(names, p.Name)
	}
	if !slices.Contains(names, "notes") {
		t.Errorf("projects %v lack the one with only an editor", names)
	}
}

// TestDragFileOut (D144): a file's row pressed and dragged asks the engine
// to carry the file (its path from the project) out of the sidebar, and it
// does not open when the button comes up.
func TestDragFileOut(t *testing.T) {
	s, r := openSidebar(t)
	ctx := context.Background()
	s.clicks = make(chan Action, 4)
	s.screen = Screen{Lines: []Line{{Text: "row", Action: Action{Kind: ActOpenFile, Path: filepath.Join("cmd", "main.go")}}}}
	s.handle(ctx, Event{Kind: EvClick, X: 5, Y: 1})
	s.handle(ctx, Event{Kind: EvDrag, X: 5, Y: 1}) // not yet away from the press
	if strings.Contains(strings.Join(r.calls, "\n"), "drag-item") {
		t.Fatal("a drag before the pointer moved")
	}
	s.handle(ctx, Event{Kind: EvDrag, X: 6, Y: 2})
	s.handle(ctx, Event{Kind: EvDrag, X: 7, Y: 3})
	got := strings.Join(r.calls, "\n")
	if strings.Count(got, "drag-item -t %0") != 1 || !strings.Contains(got, filepath.Join(s.model.CWD, "cmd", "main.go")) {
		t.Errorf("calls %q", got)
	}
	s.handle(ctx, Event{Kind: EvRelease, X: 7, Y: 3})
	select {
	case a := <-s.clicks:
		t.Errorf("a dragged file opened: %+v", a)
	case <-time.After(100 * time.Millisecond):
	}
}
