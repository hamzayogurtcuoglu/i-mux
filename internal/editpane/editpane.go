// Package editpane is the editor pane of an i-mux tab (D138): it opens
// files in it, making it beside the agent the first time, and is what the
// editor in it reads the files handed over from. It talks to the engine
// only; the editor itself is editview.
package editpane

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// Engine options of editor panes (§9.4).
const (
	// OptRole is a pane's role; RoleEditor marks an editor pane (the
	// sidebar's are sidebar.RoleSidebar).
	OptRole    = "@imux_role"
	RoleEditor = "editor"
	// OptPID is the editor process of a pane, woken when a file is handed
	// over.
	OptPID = "@imux_editor_pid"
	// OptOpen is the last file handed over to a pane: a sequence number
	// and the Request as JSON.
	OptOpen = "@imux_editor_open"
	// OptEditor is a window's editor pane files go to: the one used last.
	OptEditor = "@imux_editor"
	// OptEditorLast is a project's (session's) editor pane used last:
	// files go there when they open in the Editor tab (D143).
	OptEditorLast = "@imux_editor_last"
	// OptEditorTab marks the project's Editor tab (window: "1", D143).
	OptEditorTab = "@imux_editor_tab"
	// optTabAuto is a tab's name in the tab bar (sidebar.OptTabAuto).
	optTabAuto = "@imux_tab_auto"
	// optLabel is a pane's border label: an editor's is where the file it
	// shows is (D185; its name before, D153).
	optLabel = "@imux_label"
	// OptDrag is the file a drag out of a pane carries (D144): set by the
	// editor or the sidebar when the engine follows the drag (drag-item),
	// read and cleared by `imux __drop` when it ends.
	OptDrag = "@imux_drag"
	// OptFiles are a pane's tabs (Tabs as JSON), for a restart to bring
	// them back (T131.3).
	OptFiles = "@imux_editor_files"
	// optLast is a window's agent pane the sidebar follows.
	optLast = "@imux_last"
	// optReveal makes the sidebars show a path (sidebar.OptReveal).
	optReveal = "@imux_reveal"
	// optSidebarPID is a sidebar's process (sidebar.OptPID).
	optSidebarPID = "@imux_sidebar_pid"
	// optView and optClosed are a window's sidebar view and its closed
	// panel (sidebar.OptView, sidebar.OptClosed); viewFiles is Files.
	optView   = "@imux_view"
	optClosed = "@imux_collapsed"
	viewFiles = "explorer"
	// optSidebarOff marks a window whose sidebar the user hid
	// (workspace.OptSidebarOff): the watcher gives it none.
	optSidebarOff = "@imux_sidebar_off"
)

// Request is a file to show in the editor, or with Op an operation on its
// tabs (OPEN FILES, D142).
type Request struct {
	Path    string `json:"path,omitempty"`    // absolute
	Line    int    `json:"line,omitempty"`    // from 1; 0: where it was
	Col     int    `json:"col,omitempty"`     // from 1
	Len     int    `json:"len,omitempty"`     // characters selected from Col (a search's match, D140)
	Preview bool   `json:"preview,omitempty"` // a preview tab (a click in Files)
	Pin     bool   `json:"pin,omitempty"`     // only keep path's preview tab (a double click)
	Op      string `json:"op,omitempty"`      // "": show Path; else an Op* on the tabs
	// Moved: Path comes from another editor, its unsaved edits with it
	// (given back here as a hot exit's, D144).
	Moved bool `json:"moved,omitempty"`
	// Target and Side are where a drag of Path out of the pane ended
	// (OpDrop): the pane and left, right, top, bottom or centre; for the
	// tab bar (D152) SideWindow and that tab's pane, or SideNew; "" for
	// none.
	Target string `json:"target,omitempty"`
	Side   string `json:"side,omitempty"`
	// At is the column of the editor's tab strip the file was dropped on,
	// plus one (0: none): its tab goes there (D152).
	At int `json:"at,omitempty"`
}

// Where on the tab bar a file is dropped (Request.Side, D152): on a tab, or
// outside the tabs (a new tab).
const (
	SideWindow = "window"
	SideNew    = "new"
)

// Operations on an editor's tabs (Request.Op), from OPEN FILES (D142).
const (
	OpClose       = "close"        // Path's tab, asking when it has edits
	OpCloseOthers = "close-others" // every tab but Path's
	OpCloseSaved  = "close-saved"  // the tabs without edits
	OpCloseAll    = "close-all"    // every tab
	OpSaveAll     = "save-all"     // every tab with edits
	OpDrop        = "drop"         // the drag of Path out of the pane ended, on Target's Side (D144)
)

// Ops are the operations an editor takes.
var Ops = []string{OpClose, OpCloseOthers, OpCloseSaved, OpCloseAll, OpSaveAll}

// Tabs are an editor's tabs as a restart brings them back: its files and
// the one shown.
type Tabs struct {
	Files  []TabFile `json:"files"`
	Active int       `json:"active,omitempty"`
}

// TabFile is a tab's file and where its cursor was.
type TabFile struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"` // from 1
	Col     int    `json:"col,omitempty"`  // from 1
	Preview bool   `json:"preview,omitempty"`
	Dirty   bool   `json:"dirty,omitempty"` // unsaved edits (OPEN FILES' ●, D142)
}

// View is what OPEN FILES shows of t (D142): the files in their order, the
// one shown, previews and edits; not where the cursors are.
func (t Tabs) View() string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(t.Active))
	for _, f := range t.Files {
		b.WriteByte(0)
		b.WriteString(f.Path)
		if f.Preview {
			b.WriteString("\x01p")
		}
		if f.Dirty {
			b.WriteString("\x01d")
		}
	}
	return b.String()
}

// String is t as OptFiles holds it.
func (t Tabs) String() string {
	b, err := json.Marshal(t)
	if err != nil {
		return ""
	}
	return string(b)
}

// ParseTabs reads OptFiles's value (false when it holds no tabs).
func ParseTabs(v string) (Tabs, bool) {
	var t Tabs
	if json.Unmarshal([]byte(strings.TrimSpace(v)), &t) != nil || len(t.Files) == 0 {
		return Tabs{}, false
	}
	return t, true
}

// There keeps the tabs whose files are still there; the one shown stays
// the same file when it is.
func (t Tabs) There() Tabs {
	var out Tabs
	for i, f := range t.Files {
		if f.Path == "" || !filepath.IsAbs(f.Path) {
			continue
		}
		if fi, err := os.Stat(f.Path); err != nil || fi.IsDir() {
			continue
		}
		if i == t.Active {
			out.Active = len(out.Files)
		}
		out.Files = append(out.Files, f)
	}
	return out
}

// Title is the name of the file shown ("" with none), as Title gives it.
func (t Tabs) Title() string {
	if t.Active < 0 || t.Active >= len(t.Files) {
		return ""
	}
	return Title(t.Files[t.Active].Path)
}

// Title is what names an editor showing path (D153): its Editor tab's name
// in the tab bar (its border label is where the file is, D185). It is the
// file's name, a # doubled:
// the engine draws both through a format, where ## is one # and #[ starts
// a style.
func Title(path string) string {
	if path == "" {
		return ""
	}
	return strings.ReplaceAll(filepath.Base(path), "#", "##")
}

// Requests are the tabs' files to open, in order.
func (t Tabs) Requests() []Request {
	rs := make([]Request, 0, len(t.Files))
	for _, f := range t.Files {
		rs = append(rs, Request{Path: f.Path, Line: f.Line, Col: f.Col, Preview: f.Preview})
	}
	return rs
}

// Target is where a file is opened: a pane of the window (the agent the
// sidebar follows, the sidebar, or the editor), the project and the client.
type Target struct {
	Pane   string
	Root   string
	Client string
	// Tab opens files in the project's Editor tab (D143), not beside the
	// agent.
	Tab bool
	// Sidebar is the width of the sidebar a new Editor tab gets (0: none).
	Sidebar int
}

// Width is how much of the pane it is made from the editor takes.
const Width = "55%"

// narrow is the width under which the editor goes above the agent rather
// than beside it.
const narrow = 100

// Open shows req's file in the editor pane of t's window: as a tab of the
// one there, else in a new pane between the sidebar and the agent. self
// is imux. The pane gets the focus.
func Open(ctx context.Context, eng *engine.Client, self string, t Target, req Request) error {
	if t.Pane == "" {
		return errors.New("no pane")
	}
	if t.Tab {
		return openInTab(ctx, eng, self, t, req)
	}
	ed, err := find(ctx, eng, t.Pane)
	if err != nil {
		return err
	}
	if ed.pane != "" {
		return handOver(ctx, eng, ed, req)
	}
	return make1(ctx, eng, self, t, ed, req)
}

// window is what Open needs of a window: its editor pane, where to make
// one from, and how wide that is.
type window struct {
	id    string
	pane  string // the editor pane ("": none)
	pid   int    // its process
	from  string // the pane a new editor is made from
	width int    // its width
}

// find reads the window of pane: its editor pane (the one used last, else
// the first), and the agent pane a new one is made beside.
func find(ctx context.Context, eng *engine.Client, pane string) (window, error) {
	out, err := eng.Run(ctx,
		engine.DelimCmd("win"), engine.Cmd{"display-message", "-p", "-t", pane, "#{window_id}\t#{" + OptEditor + "}\t#{" + optLast + "}"},
		engine.DelimCmd("panes"), engine.Cmd{"list-panes", "-t", pane, "-F", "#{pane_id}\t#{" + OptRole + "}\t#{" + OptPID + "}\t#{pane_dead}\t#{pane_width}"})
	if err != nil {
		return window{}, err
	}
	sec := engine.Sections(out)
	var w window
	last, used := "", ""
	if r := engine.Rows(sec["win"], 3); len(r) > 0 {
		w.id, used, last = r[0][0], strings.TrimSpace(r[0][1]), strings.TrimSpace(r[0][2])
	}
	type row struct {
		id, role string
		pid      int
		width    int
	}
	var panes []row
	for _, f := range engine.Rows(sec["panes"], 5) {
		if f[3] == "1" {
			continue
		}
		pid, _ := strconv.Atoi(strings.TrimSpace(f[2]))
		wd, _ := strconv.Atoi(strings.TrimSpace(f[4]))
		panes = append(panes, row{f[0], f[1], pid, wd})
	}
	for _, p := range panes {
		if p.role == RoleEditor && (w.pane == "" || p.id == used) {
			w.pane, w.pid = p.id, p.pid
		}
	}
	// A new editor goes beside the pane asked from when it is an agent's
	// or a terminal's; from the sidebar, beside the agent it follows.
	pick := func(id string) bool {
		for _, p := range panes {
			if p.id == id && p.role != RoleEditor && p.role != "sidebar" {
				w.from, w.width = p.id, p.width
				return true
			}
		}
		return false
	}
	if !pick(pane) && !pick(last) {
		for _, p := range panes {
			if pick(p.id) {
				break
			}
		}
	}
	return w, nil
}

// handOver gives req to the editor pane of w and shows it, focused; first
// run before, in the same engine call.
func handOver(ctx context.Context, eng *engine.Client, w window, req Request, first ...engine.Cmd) error {
	v, err := openValue(req)
	if err != nil {
		return err
	}
	if _, err := eng.Run(ctx, append(append([]engine.Cmd{}, first...),
		engine.Cmd{"set-option", "-p", "-t", w.pane, OptOpen, v},
		engine.Cmd{"select-window", "-t", w.pane},
		engine.Cmd{"select-pane", "-t", w.pane})...); err != nil {
		return err
	}
	if w.pid > 0 {
		_ = sysx.Wake(w.pid)
	}
	return nil
}

// openValue is OptOpen's value for req: a new sequence number and req.
func openValue(req Request) (string, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(time.Now().UnixNano(), 10) + " " + string(data), nil
}

// Send hands req to the editor of pane, an editor pane (OPEN FILES, D142):
// a file to show or an operation on its tabs. focus brings the pane into
// sight (its tab of i-mux shown, a zoom undone) with the focus. first run
// before, in the same engine call (the client's mark when the pane is in
// another tab: engine.MovedCmds).
func Send(ctx context.Context, eng *engine.Client, pane string, req Request, focus bool, first ...engine.Cmd) error {
	v, err := openValue(req)
	if err != nil {
		return err
	}
	cmds := append(append([]engine.Cmd{}, first...),
		engine.Cmd{"set-option", "-p", "-t", pane, OptOpen, v},
		engine.Cmd{"display-message", "-p", "-t", pane, "#{" + OptPID + "}"})
	if focus {
		cmds = append(cmds, engine.Cmd{"select-window", "-t", pane}, engine.Cmd{"select-pane", "-t", pane})
	}
	out, err := eng.Run(ctx, cmds...)
	if err != nil {
		return err
	}
	if pid, err := strconv.Atoi(strings.TrimSpace(out)); err == nil && pid > 1 {
		_ = sysx.Wake(pid)
	}
	return nil
}

// DropCommand is the command the engine runs when a drag out of a pane ends
// (drag-item, D144): imux __drop with the pane the drag left, the pane and
// side dropped on (empty for none), the cell dropped on in that pane and the
// tab dropped on (D152), and the client.
func DropCommand(self string) string {
	return engine.RunShell(self, "__drop", "--from=#{pane_id}", "--pane=#{drop_pane}", "--side=#{drop_side}",
		"--x=#{drop_x}", "--y=#{drop_y}", "--window=#{drop_window}", "--client=#{client_name}")
}

// DragOut asks the engine to follow the drag of path out of pane (D144:
// i-mux-core's drag-item), the file in the pane's OptDrag. false: it does
// not (the drag is over, or an engine without drag-item).
func DragOut(ctx context.Context, eng *engine.Client, self, pane, path string) bool {
	_, err := eng.Run(ctx,
		engine.Cmd{"set-option", "-p", "-t", pane, OptDrag, path},
		engine.Cmd{"drag-item", "-t", pane, DropCommand(self)})
	return err == nil
}

// SplitAt opens req's file in a new editor pane on side (left, right, top,
// bottom) of pane, as VS Code splits its editor (D144); the new pane gets
// the focus and its tab is shown.
func SplitAt(ctx context.Context, eng *engine.Client, self string, t Target, pane, side string, req Request) error {
	split := engine.Cmd{"split-window", "-l", "50%", "-t", pane}
	switch side {
	case "left":
		split = append(split, "-h", "-b")
	case "right":
		split = append(split, "-h")
	case "top":
		split = append(split, "-v", "-b")
	case "bottom":
		split = append(split, "-v")
	default:
		return errors.New("no side: " + side)
	}
	return makePane(ctx, eng, self, t, split, req, engine.Cmd{"select-window"})
}

// OpenIn shows req's file in the tab of t.Pane, a file dropped on that tab
// of the tab bar (D152): in its editor, else in a new one beside its agent
// as Open makes the first; the tab comes up with the editor focused.
func OpenIn(ctx context.Context, eng *engine.Client, self string, t Target, req Request) error {
	if t.Pane == "" {
		return errors.New("no pane")
	}
	ed, err := find(ctx, eng, t.Pane)
	if err != nil {
		return err
	}
	if ed.pane != "" {
		return handOver(ctx, eng, ed, req)
	}
	return make1(ctx, eng, self, t, ed, req, engine.Cmd{"select-window"})
}

// NewTab shows req's file in a new tab at the end of the tab bar of t.Pane's
// project, a file dropped on the bar outside its tabs (D152): an Editor tab
// (D143) with the editor at full width, its sidebar as wide as the one of
// t.Pane's tab (none when that has none, hidden as there), the view of that
// tab kept.
func NewTab(ctx context.Context, eng *engine.Client, self string, t Target, req Request) error {
	if t.Pane == "" {
		return errors.New("no pane")
	}
	out, err := eng.Run(ctx,
		engine.DelimCmd("me"), engine.Cmd{"display-message", "-p", "-t", t.Pane, "#{session_id}\t#{" + optSidebarOff + "}"},
		engine.DelimCmd("panes"), engine.Cmd{"list-panes", "-t", t.Pane, "-F", "#{" + OptRole + "}\t#{pane_width}"})
	if err != nil {
		return err
	}
	sec := engine.Sections(out)
	me := engine.Rows(sec["me"], 2)
	if len(me) == 0 {
		return errors.New("no pane: " + t.Pane)
	}
	t.Sidebar = 0
	for _, r := range engine.Rows(sec["panes"], 2) {
		if r[0] == "sidebar" {
			t.Sidebar, _ = strconv.Atoi(strings.TrimSpace(r[1]))
		}
	}
	create := engine.Cmd{"new-window", "-a", "-t", strings.TrimSpace(me[0][0]) + ":{end}", "-P", "-F", "#{pane_id}"}
	pane, err := makeTab(ctx, eng, self, t, create, editorArgs(self, t.Root, req), Title(req.Path), Label(t.Root, req.Path, 0), "")
	if err == nil && t.Sidebar == 0 && strings.TrimSpace(me[0][1]) == "1" {
		// Its sidebar hidden as in the tab it came from: the watcher, which
		// brings a killed sidebar back, leaves it so.
		_, err = eng.Run(ctx, engine.Cmd{"set-option", "-w", "-t", pane, optSidebarOff, "1"})
	}
	return err
}

// make1 makes the editor pane with req's file: before the agent pane (left
// of it, or above it when it is narrow); more run after it in the same
// engine call.
func make1(ctx context.Context, eng *engine.Client, self string, t Target, w window, req Request, more ...engine.Cmd) error {
	split := engine.Cmd{"split-window", "-h", "-b", "-l", Width, "-t", w.from}
	switch {
	case w.from == "":
		// Only the sidebar is there: right of it.
		split = engine.Cmd{"split-window", "-h", "-l", Width, "-t", t.Pane}
	case w.width > 0 && w.width < narrow:
		split = engine.Cmd{"split-window", "-v", "-b", "-l", Width, "-t", w.from}
	}
	return makePane(ctx, eng, self, t, split, req, more...)
}

// makePane runs split, a split-window, with the editor and req's file in
// the new pane, and gives the pane its options (and more) in the same
// engine call.
func makePane(ctx context.Context, eng *engine.Client, self string, t Target, split engine.Cmd, req Request, more ...engine.Cmd) error {
	_, err := run(ctx, eng, t, split, editorArgs(self, t.Root, req), Label(t.Root, req.Path, 0), more...)
	return err
}

// editorArgs is the editor's command line with req's file.
func editorArgs(self, root string, req Request) []string {
	args := []string{self, "__editor", "--root", root}
	if req.Line > 0 {
		args = append(args, "--line", strconv.Itoa(req.Line))
		if req.Col > 0 {
			args = append(args, "--col", strconv.Itoa(req.Col))
		}
		if req.Len > 0 {
			args = append(args, "--len", strconv.Itoa(req.Len))
		}
	}
	if req.Preview {
		args = append(args, "--preview")
	}
	return append(args, "--", req.Path)
}

// openInTab shows req's file in the project's editor (D143): the one used
// last, else the Editor tab's, else any; with none, in a new Editor tab.
// Its tab is shown; when that is another tab, the client is marked first
// (D53), so the rest of a double click stays there.
func openInTab(ctx context.Context, eng *engine.Client, self string, t Target, req Request) error {
	ed, from, err := projectEditor(ctx, eng, t.Pane)
	if err != nil {
		return err
	}
	var mark []engine.Cmd
	if t.Client != "" && ed.id != from {
		mark = engine.MovedCmds(t.Client)
	}
	if ed.pane != "" {
		return handOver(ctx, eng, ed, req, mark...)
	}
	create := engine.Cmd{"new-window", "-a", "-t", from, "-P", "-F", "#{pane_id}"}
	_, err = makeTab(ctx, eng, self, t, create, editorArgs(self, t.Root, req), Title(req.Path), Label(t.Root, req.Path, 0), "", mark...)
	return err
}

// projectEditor is the project's editor for the Editor tab's mode (D143):
// the editor pane used last in pane's session, else the Editor tab's, else
// any (pane "" for none); and the window of pane.
func projectEditor(ctx context.Context, eng *engine.Client, pane string) (window, string, error) {
	out, err := eng.Run(ctx,
		engine.DelimCmd("me"), engine.Cmd{"display-message", "-p", "-t", pane, "#{window_id}\t#{" + OptEditorLast + "}"},
		engine.DelimCmd("panes"), engine.Cmd{"list-panes", "-s", "-t", pane, "-F", "#{pane_id}\t#{" + OptRole + "}\t#{" + OptPID + "}\t#{pane_dead}\t#{window_id}\t#{" + OptEditorTab + "}"})
	if err != nil {
		return window{}, "", err
	}
	sec := engine.Sections(out)
	from, last := "", ""
	if r := engine.Rows(sec["me"], 2); len(r) > 0 {
		from, last = r[0][0], strings.TrimSpace(r[0][1])
	}
	rows := engine.Rows(sec["panes"], 6)
	var w window
	pick := func(ok func(r []string) bool) bool {
		for _, r := range rows {
			if r[1] == RoleEditor && r[3] != "1" && ok(r) {
				w.pane, w.id = r[0], r[4]
				w.pid, _ = strconv.Atoi(strings.TrimSpace(r[2]))
				return true
			}
		}
		return false
	}
	_ = pick(func(r []string) bool { return r[0] == last }) ||
		pick(func(r []string) bool { return r[5] == "1" }) ||
		pick(func([]string) bool { return true })
	return w, from, nil
}

// makeTab makes the project's Editor tab (D143) with create, a new-window
// that prints its pane, running the editor of args at full width: its pane
// options, the window marked and named after title (the file it shows,
// D153), the view and panel of t's window kept (Files stays Files), and
// files (OptFiles, a restore's) in the same engine call, so the editor
// finds them when it starts; then the sidebar, t.Sidebar wide, without the
// focus. first run before create. It returns the editor pane.
func makeTab(ctx context.Context, eng *engine.Client, self string, t Target, create engine.Cmd, args []string, title, label, files string, first ...engine.Cmd) (string, error) {
	view, closed := "", ""
	if t.Pane != "" {
		if out, err := eng.Run(ctx, engine.Cmd{"display-message", "-p", "-t", t.Pane, "#{" + optView + "}\t#{" + optClosed + "}"}); err == nil {
			if r := engine.Rows(out, 2); len(r) > 0 {
				view, closed = strings.TrimSpace(r[0][0]), strings.TrimSpace(r[0][1])
			}
		}
	}
	if t.Root != "" {
		create = append(create, "-c", engine.EscapeFormat(t.Root))
	}
	create = append(create, engine.Program(args...)...)
	// No -d: the options that follow go to the new pane and window, the
	// current ones.
	opt := func(c ...string) engine.Cmd { return append(engine.Cmd{"set-option", "-p"}, c...) }
	wopt := func(c ...string) engine.Cmd { return append(engine.Cmd{"set-option", "-w"}, c...) }
	cmds := append(append([]engine.Cmd{}, first...), create,
		opt(OptRole, RoleEditor), opt("remain-on-exit", "off"), opt("@imux_cwd", t.Root), opt(optLabel, label),
		wopt(OptEditorTab, "1"), wopt(optTabAuto, title))
	if files != "" {
		cmds = append(cmds, opt(OptFiles, files))
	}
	if view != "" {
		cmds = append(cmds, wopt(optView, view))
	}
	if closed != "" {
		cmds = append(cmds, wopt(optClosed, closed))
	}
	out, err := eng.Run(ctx, cmds...)
	if err != nil {
		return "", err
	}
	pane := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
	if !strings.HasPrefix(pane, "%") {
		return "", errors.New("no editor pane made: " + pane)
	}
	if t.Sidebar > 0 {
		out, err := eng.Run(ctx, append(engine.Cmd{"split-window", "-h", "-b", "-f", "-d", "-l", strconv.Itoa(t.Sidebar), "-t", pane, "-P", "-F", "#{pane_id}"}, engine.Program(self, "__sidebar")...))
		if bar := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]); err == nil && strings.HasPrefix(bar, "%") {
			// Its role at once: the watcher adds no second sidebar meanwhile.
			_, _ = eng.Run(ctx, engine.Cmd{"set-option", "-p", "-t", bar, OptRole, "sidebar"})
		}
	}
	return pane, nil
}

// ReopenTab brings a restored project's Editor tab back (D143) as its last
// tab, with tabs, the editor's: a tab of session made as makeTab makes one,
// the editor reading its files from the pane's OptFiles. It returns the
// editor pane.
func ReopenTab(ctx context.Context, eng *engine.Client, self string, t Target, session string, tabs Tabs) (string, error) {
	if len(tabs.Files) == 0 {
		return "", errors.New("nothing to reopen")
	}
	create := engine.Cmd{"new-window", "-t", "=" + session + ":", "-P", "-F", "#{pane_id}"}
	return makeTab(ctx, eng, self, t, create, []string{self, "__editor", "--root", t.Root, "--restore"}, tabs.Title(), tabs.Label(t.Root), tabs.String())
}

// run runs split with the editor of args in the new pane, and gives the
// pane its options, its label (where the file it shows is, D185), and more
// in the same engine call; it returns the pane.
func run(ctx context.Context, eng *engine.Client, t Target, split engine.Cmd, args []string, label string, more ...engine.Cmd) (string, error) {
	split = append(split, "-P", "-F", "#{pane_id}")
	if t.Root != "" {
		split = append(split, "-c", engine.EscapeFormat(t.Root))
	}
	split = append(split, engine.Program(args...)...)
	// No -d: the options that follow go to the new pane, the current one.
	opt := func(c ...string) engine.Cmd { return append(engine.Cmd{"set-option", "-p"}, c...) }
	cmds := append([]engine.Cmd{
		split,
		opt(OptRole, RoleEditor),
		opt("remain-on-exit", "off"),
		opt("@imux_cwd", t.Root),
		opt(optLabel, label),
	}, more...)
	out, err := eng.Run(ctx, cmds...)
	return strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]), err
}

// Reopen brings an editor pane back in the window of t's pane with tabs
// (a restored tab of i-mux): where Open makes one, the files read by the
// editor from the pane's OptFiles. The focus stays where it was. It returns
// the editor pane ("" when the window has one already).
func Reopen(ctx context.Context, eng *engine.Client, self string, t Target, tabs Tabs) (string, error) {
	if t.Pane == "" || len(tabs.Files) == 0 {
		return "", errors.New("nothing to reopen")
	}
	w, err := find(ctx, eng, t.Pane)
	if err != nil {
		return "", err
	}
	if w.pane != "" {
		return "", nil // the window has its editor
	}
	split := engine.Cmd{"split-window", "-h", "-b", "-l", Width, "-t", w.from}
	switch {
	case w.from == "":
		split = engine.Cmd{"split-window", "-h", "-l", Width, "-t", t.Pane}
	case w.width > 0 && w.width < narrow:
		split = engine.Cmd{"split-window", "-v", "-b", "-l", Width, "-t", w.from}
	}
	args := []string{self, "__editor", "--root", t.Root, "--restore"}
	back := engine.Cmd{"select-pane", "-t", t.Pane}
	if w.from != "" {
		back = engine.Cmd{"select-pane", "-t", w.from}
	}
	return run(ctx, eng, t, split, args, tabs.Label(t.Root), engine.Cmd{"set-option", "-p", OptFiles, tabs.String()}, back)
}

// ReopenBeside brings a restored tab's next editor back right of editor
// pane ed, with tabs (two editors side by side, D144); the focus stays
// where it was. It returns the new pane.
func ReopenBeside(ctx context.Context, eng *engine.Client, self string, t Target, ed string, tabs Tabs) (string, error) {
	if ed == "" || len(tabs.Files) == 0 {
		return "", errors.New("nothing to reopen")
	}
	split := engine.Cmd{"split-window", "-h", "-l", "50%", "-t", ed}
	args := []string{self, "__editor", "--root", t.Root, "--restore"}
	return run(ctx, eng, t, split, args, tabs.Label(t.Root), engine.Cmd{"set-option", "-p", OptFiles, tabs.String()}, engine.Cmd{"last-pane"})
}

// Host is the engine as an editor pane's editor sees it: the files handed
// over to it, Files, the engine's buffer.
type Host struct {
	eng  *engine.Client
	pane string
	self string // imux, for the commands the engine runs (a drop's)
	seq  int64  // the last request taken
	ctx  context.Context
}

// NewHost is the engine around pane, the editor's own, which it marks as
// an editor pane with this process; self is imux.
func NewHost(eng *engine.Client, pane, self string) *Host {
	h := &Host{eng: eng, pane: pane, self: self, ctx: context.Background()}
	_, _ = eng.Run(h.ctx,
		engine.Cmd{"set-option", "-p", "-t", pane, OptRole, RoleEditor},
		engine.Cmd{"set-option", "-p", "-t", pane, OptPID, strconv.Itoa(os.Getpid())},
		engine.Cmd{"set-option", "-w", "-t", pane, OptEditor, pane},
		engine.Cmd{"set-option", "-t", pane, OptEditorLast, pane},
		// Its tab strip is its header: a file dropped there joins its tabs
		// (D152); quiet for an older engine.
		engine.Cmd{"set-option", "-pq", "-t", pane, engine.OptDropHeader, "1"})
	// What was handed over before the editor started is in its
	// arguments, or comes now.
	return h
}

// Requests are the files handed over since the last call.
func (h *Host) Requests() []Request {
	out, err := h.eng.Run(h.ctx, engine.Cmd{"show-options", "-pqv", "-t", h.pane, OptOpen})
	if err != nil {
		return nil
	}
	seq, req, ok := parse(strings.TrimSpace(out))
	if !ok || seq <= h.seq {
		return nil
	}
	first := h.seq == 0
	h.seq = seq
	if first && time.Since(time.Unix(0, seq)) > time.Minute {
		return nil // left from an editor before this one in the pane
	}
	return []Request{req}
}

// parse reads OptOpen's value.
func parse(v string) (int64, Request, bool) {
	n, js, ok := strings.Cut(v, " ")
	if !ok {
		return 0, Request{}, false
	}
	seq, err := strconv.ParseInt(n, 10, 64)
	if err != nil {
		return 0, Request{}, false
	}
	var r Request
	if json.Unmarshal([]byte(js), &r) != nil || r.Path == "" && r.Op == "" {
		return 0, Request{}, false
	}
	return seq, r, true
}

// Reveal makes the sidebars of path's project show and select it.
func (h *Host) Reveal(path string) { reveal(h.ctx, h.eng, path) }

// reveal makes the sidebars show and select path in Files.
func reveal(ctx context.Context, eng *engine.Client, path string) {
	v := strconv.FormatInt(time.Now().UnixNano(), 10) + ":reveal:" + path
	out, err := eng.Run(ctx,
		engine.Cmd{"set-option", "-g", optReveal, v},
		engine.Cmd{"list-panes", "-a", "-F", "#{" + optSidebarPID + "}"})
	if err != nil {
		return
	}
	wakeAll(out)
}

// wakeAll wakes the processes of out, a pid a line (the sidebars').
func wakeAll(out string) {
	for _, l := range strings.Split(out, "\n") {
		if pid, err := strconv.Atoi(strings.TrimSpace(l)); err == nil && pid > 1 {
			_ = sysx.Wake(pid)
		}
	}
}

// SetBuffer puts text in the engine's buffer and, through OSC 52, the
// terminal's clipboard.
func (h *Host) SetBuffer(text string) {
	_, _ = h.eng.Run(h.ctx, engine.Cmd{"set-buffer", "-w", "--", text})
}

// Buffer is the engine's buffer.
func (h *Host) Buffer() string {
	out, err := h.eng.Run(h.ctx, engine.Cmd{"show-buffer"})
	if err != nil {
		return ""
	}
	return out
}

// Focus makes the pane the one files go to: its window's, and its
// project's in the Editor tab's mode (D143).
func (h *Host) Focus() {
	_, _ = h.eng.Run(h.ctx,
		engine.Cmd{"set-option", "-w", "-t", h.pane, OptEditor, h.pane},
		engine.Cmd{"set-option", "-t", h.pane, OptEditorLast, h.pane})
}

// Close says the pane takes no more files: another editor pane, or a new
// one, takes them. Its role stays until it is gone, so it is never taken
// for an agent's.
func (h *Host) Close() {
	_, _ = h.eng.Run(h.ctx,
		engine.Cmd{"set-option", "-p", "-u", "-t", h.pane, OptPID},
		engine.Cmd{"set-option", "-p", "-t", h.pane, OptOpen, ""})
	out, err := h.eng.Run(h.ctx, engine.Cmd{"display-message", "-p", "-t", h.pane, "#{" + OptEditor + "}\t#{" + OptEditorLast + "}"})
	if err != nil {
		return
	}
	if r := engine.Rows(out, 2); len(r) > 0 {
		var unset []engine.Cmd
		if strings.TrimSpace(r[0][0]) == h.pane {
			unset = append(unset, engine.Cmd{"set-option", "-w", "-u", "-t", h.pane, OptEditor})
		}
		if strings.TrimSpace(r[0][1]) == h.pane {
			unset = append(unset, engine.Cmd{"set-option", "-u", "-t", h.pane, OptEditorLast})
		}
		if len(unset) > 0 {
			_, _ = h.eng.Run(h.ctx, unset...)
		}
	}
}

// SetTabs records the editor's tabs on its pane (OptFiles).
func (h *Host) SetTabs(t Tabs) {
	_, _ = h.eng.Run(h.ctx, engine.Cmd{"set-option", "-p", "-t", h.pane, OptFiles, t.String()})
}

// Publish records the editor's tabs on its pane, and wakes the sidebars of
// its project, whose OPEN FILES show the tabs (D142) and which name an
// Editor tab after its file.
func (h *Host) Publish(t Tabs) {
	cmds := []engine.Cmd{{"set-option", "-p", "-t", h.pane, OptFiles, t.String()}}
	out, err := h.eng.Run(h.ctx, append(cmds,
		engine.Cmd{"list-panes", "-s", "-t", h.pane, "-F", "#{" + optSidebarPID + "}"})...)
	if err == nil {
		wakeAll(out)
	}
}

// SetLabel sets the pane's border label, where the file shown is (D185):
// the editor sets it when that changes (another tab, another width).
func (h *Host) SetLabel(label string) {
	_, _ = h.eng.Run(h.ctx, engine.Cmd{"set-option", "-p", "-t", h.pane, optLabel, label})
}

// DragOut asks the engine to follow the drag of path out of the pane
// (D144); false: it does not, the drag is over.
func (h *Host) DragOut(path string) bool { return DragOut(h.ctx, h.eng, h.self, h.pane, path) }

// MoveTo shows path in pane ("" this one) as a file moved from this editor
// (D144): on its centre, in that editor (its edits given back there), its
// tab at column at-1 of its strip when at > 0 (D152); on a side, in a new
// editor there (root the project); on a tab of the tab bar (SideWindow), in
// that tab; outside the tabs (SideNew), in a new tab (D152).
func (h *Host) MoveTo(path, root, pane, side string, at int) error {
	if pane == "" {
		pane = h.pane
	}
	switch side {
	case "centre":
		return Send(h.ctx, h.eng, pane, Request{Path: path, Moved: true, At: at}, true)
	case SideWindow:
		return OpenIn(h.ctx, h.eng, h.self, Target{Pane: pane, Root: root}, Request{Path: path, Moved: true})
	case SideNew:
		return NewTab(h.ctx, h.eng, h.self, Target{Pane: h.pane, Root: root}, Request{Path: path, Moved: true})
	}
	return SplitAt(h.ctx, h.eng, h.self, Target{Pane: pane, Root: root}, pane, side, Request{Path: path})
}

// Raise brings the pane into sight with the focus: its tab of i-mux shown,
// a zoom undone (an editor that asks about an operation from OPEN FILES,
// D142).
func (h *Host) Raise() {
	_, _ = h.eng.Run(h.ctx, engine.Cmd{"select-window", "-t", h.pane}, engine.Cmd{"select-pane", "-t", h.pane})
}

// Tabs are the tabs recorded on the pane (false: none).
func (h *Host) Tabs() (Tabs, bool) {
	out, err := h.eng.Run(h.ctx, engine.Cmd{"show-options", "-pqv", "-t", h.pane, OptFiles})
	if err != nil {
		return Tabs{}, false
	}
	return ParseTabs(out)
}

// ShowInFiles turns the window's sidebar to Files, its panel open, and
// selects path there (Reveal in Files).
func (h *Host) ShowInFiles(path string) { ShowInFiles(h.ctx, h.eng, h.pane, path) }

// ShowInFiles turns the sidebar of pane's window to Files, its panel open,
// and selects path there (Reveal in Files: the editor's and OPEN FILES'
// menus, D142).
func ShowInFiles(ctx context.Context, eng *engine.Client, pane, path string) {
	_, _ = eng.Run(ctx,
		engine.Cmd{"set-option", "-w", "-t", pane, optView, viewFiles},
		engine.Cmd{"set-option", "-w", "-u", "-t", pane, optClosed})
	reveal(ctx, eng, path)
}

// IsEditor reports whether pane is an editor pane.
func IsEditor(ctx context.Context, eng *engine.Client, pane string) bool {
	out, err := eng.Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{" + OptRole + "}"})
	return err == nil && strings.TrimSpace(out) == RoleEditor
}

// OpenSide opens req's file in a new editor pane right of the tab's editor
// pane (VS Code's Open to the Side); without one, as Open does. Files then
// go to the pane used last.
func OpenSide(ctx context.Context, eng *engine.Client, self string, t Target, req Request) error {
	if t.Pane == "" {
		return errors.New("no pane")
	}
	if t.Tab {
		// Beside the project's editor (D143), its tab shown.
		ed, from, err := projectEditor(ctx, eng, t.Pane)
		if err != nil {
			return err
		}
		if ed.pane == "" {
			return openInTab(ctx, eng, self, t, req)
		}
		more := []engine.Cmd{{"select-window"}}
		if t.Client != "" && ed.id != from {
			more = append(engine.MovedCmds(t.Client), more...)
		}
		return makePane(ctx, eng, self, t, engine.Cmd{"split-window", "-h", "-l", "50%", "-t", ed.pane}, req, more...)
	}
	w, err := find(ctx, eng, t.Pane)
	if err != nil {
		return err
	}
	if w.pane == "" {
		return make1(ctx, eng, self, t, w, req)
	}
	return makePane(ctx, eng, self, t, engine.Cmd{"split-window", "-h", "-l", "50%", "-t", w.pane}, req)
}
