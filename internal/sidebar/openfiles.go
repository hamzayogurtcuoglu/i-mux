package sidebar

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// OPEN FILES (D142, §9.3 "Open files in the sidebar"): the files open in the
// project's editor panes, under AGENTS, as VS Code's Open Editors.

// SecOpenFiles is OPEN FILES' name in the fold state (@imux_fold).
const SecOpenFiles = "open-files"

// OpenGroup is an editor pane and the files open in it.
type OpenGroup struct {
	Pane   string     // the editor pane
	Tab    string     // its tab's name, when it is in another tab than the sidebar's
	Files  []OpenFile // in the order of its tabs
	Active int        // the one it shows
}

// OpenFile is a file open in an editor pane.
type OpenFile struct {
	Path    string // absolute
	Preview bool   // a preview tab: its name in italics
	Dirty   bool   // unsaved edits: ●
}

// openFilesMin is how many files OPEN FILES keeps showing, above "+N
// more…", when the panel is short.
const openFilesMin = 3

// Statuses and sections of the section's actions.
const (
	openPreview   = "preview" // ActEditorShow: the file's tab is a preview
	openDirty     = "dirty"   // ActEditorClose: the file has edits (the editor asks)
	openElsewhere = "tab"     // ActEditorShow, ActEditorFocus (Section): the editor is in another tab
)

// openKey is a file row's key (Model.HotFile): its editor pane and path.
func openKey(pane, path string) string { return pane + "\x00" + path }

// openGroup reads an editor pane's tabs as it records them
// (@imux_editor_files); false when it has none.
func openGroup(pane, files string) (OpenGroup, bool) {
	t, ok := editpane.ParseTabs(files)
	if !ok {
		return OpenGroup{}, false
	}
	g := OpenGroup{Pane: pane, Active: t.Active}
	for _, f := range t.Files {
		g.Files = append(g.Files, OpenFile{Path: f.Path, Preview: f.Preview, Dirty: f.Dirty})
	}
	return g, true
}

// openCount is how many files the groups have open.
func openCount(gs []OpenGroup) int {
	n := 0
	for _, g := range gs {
		n += len(g.Files)
	}
	return n
}

// openFilesRows is OPEN FILES, nil while no file is open: its title, a row
// per editor pane when there are two or more, and a row per file. limit
// caps the rows under the title (-1: no cap); the files past it go into
// "+N more…", whose menu lists them.
func openFilesRows(m Model, w, limit int) []Line {
	n := openCount(m.OpenFiles)
	if n == 0 {
		return nil
	}
	folded := m.Fold[SecOpenFiles]
	out := []Line{openFilesTitle(m, w, folded, n)}
	if folded {
		return out
	}
	type row struct {
		line  Line
		files int
	}
	var body []row
	grouped := len(m.OpenFiles) > 1
	for i, g := range m.OpenFiles {
		if grouped {
			body = append(body, row{line: openGroupRow(g, i, w)})
		}
		for k := range g.Files {
			body = append(body, row{line: openFileRow(m, g, k, w), files: 1})
		}
	}
	if limit < 0 || len(body) <= limit {
		for _, r := range body {
			out = append(out, r.line)
		}
		return out
	}
	keep := max(limit-1, 1)
	for keep > 0 && body[keep-1].files == 0 {
		keep-- // a group's row is not left without its files
	}
	more := 0
	for _, r := range body[keep:] {
		more += r.files
	}
	for _, r := range body[:keep] {
		out = append(out, r.line)
	}
	return append(out, Line{Text: muted + fit("   "+i18n.T("sidebar.open_more", more), w) + reset, Action: Action{Kind: ActEditorMore}})
}

// openFilesTitle is OPEN FILES' title: a click folds the section; Save All
// and Close All on the right, their labels in the title while the pointer
// is on them (D63); folded, how many files are open.
func openFilesTitle(m Model, w int, folded bool, n int) Line {
	ic := m.icons()
	tip := func(c Cell, label string) Cell {
		c.Tip = label
		return c
	}
	btns := []Cell{
		tip(button(ic.SaveAll, muted, Action{Kind: ActEditorAll, Section: editpane.OpSaveAll}), i18n.T("sidebar.save_all")),
		tip(button(ic.CloseAll, muted, Action{Kind: ActEditorAll, Section: editpane.OpCloseAll}), i18n.T("editor.menu_close_all")),
	}
	if w-width(btns) < 12 {
		btns = nil
	}
	text, style := i18n.T("sidebar.open_files"), title
	if m.Tip != "" && btns != nil {
		text, style = m.Tip, tipStyle
	}
	right, rw := "", 0
	if folded {
		c := strconv.Itoa(n)
		right, rw = muted+c+reset+" ", runes(c)+1
	}
	tw := w - width(btns)
	main := Cell{
		Text:   " " + muted + ic.fold(folded) + reset + " " + style + fit(text, max(tw-3-rw, 1)) + reset + right,
		Action: Action{Kind: ActFold, Section: SecOpenFiles},
	}
	return buttons(w, main, btns...)
}

// openGroupRow is an editor pane's row, when there are two or more:
// "Editor 2", and its tab's name when it is in another tab; a click
// focuses it.
func openGroupRow(g OpenGroup, i, w int) Line {
	text := i18n.T("sidebar.open_group", i+1)
	if g.Tab != "" {
		text += " · " + g.Tab
	}
	a := Action{Kind: ActEditorFocus, Pane: g.Pane}
	if g.Tab != "" {
		a.Section = openElsewhere
	}
	return Line{Text: " " + muted + fit(text, max(w-2, 1)) + reset + " ", Action: a}
}

// openFileRow is file i of g: its icon, its name (in italics for a
// preview) and its folder dimmed; ● at the right while it has edits, ×
// under the pointer. The file the current editor shows is on the
// selection's background.
func openFileRow(m Model, g OpenGroup, i, w int) Line {
	f := g.Files[i]
	ic := m.icons()
	name := filepath.Base(f.Path)
	icon, iw := iconOf(name, false, false).draw(m.Icons)
	shut := Action{Kind: ActEditorClose, Pane: g.Pane, Path: f.Path}
	if f.Dirty {
		shut.Status = openDirty
	}
	right := button(ic.Dismiss, muted, shut)
	switch {
	case openKey(g.Pane, f.Path) == m.HotFile:
	case f.Dirty:
		right.Text = " ●" + strings.Repeat(" ", right.W-2)
	default:
		right = Cell{W: right.W, Text: strings.Repeat(" ", right.W)}
	}
	show := Action{Kind: ActEditorShow, Pane: g.Pane, Path: f.Path}
	if g.Tab != "" {
		show.Section = openElsewhere
	}
	style := ""
	if f.Preview {
		show.Status, style = openPreview, italic
	}
	const lead = "   "
	room := w - right.W - len(lead) - iw - 1 // the name, a blank and the folder
	nw := min(runes(name), max(room, 1))
	text := lead + icon + " " + style + fit(name, nw) + reset
	if dir := openDir(m.CWD, f.Path); dir != "" && room-nw >= 4 {
		text += " " + muted + fit(dir, room-nw-1) + reset
	} else {
		text += strings.Repeat(" ", max(room-nw, 0))
	}
	main := Cell{Text: text, Action: show}
	if g.Pane == m.OpenCur && i == g.Active {
		main.Text, right.Text = onBg(main.Text, selectBg), onBg(right.Text, selectBg)
	}
	return buttons(w, main, right)
}

// openDir is the folder OPEN FILES shows for path: from the project, from
// home outside it; "" at the project's top.
func openDir(root, path string) string {
	dir := filepath.Dir(path)
	if root != "" {
		if r, err := filepath.Rel(root, dir); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			if r == "." {
				return ""
			}
			return r
		}
	}
	return paths.Shorten(dir)
}

// openGroups orders the project's editor panes for OPEN FILES and picks the
// current one: the sidebar's window's editor (the one used last there),
// else the first.
func openGroups(gs []OpenGroup, used string) (string, []OpenGroup) {
	cur := ""
	for _, g := range gs {
		if g.Pane == used {
			cur = g.Pane
		}
	}
	if cur == "" && len(gs) > 0 {
		cur = gs[0].Pane
		for _, g := range gs {
			if g.Tab == "" {
				cur = g.Pane // the first in this tab
				break
			}
		}
	}
	return cur, gs
}

// hotFile is the OPEN FILES row under the pointer (openKey; "" for none):
// any of its cells, so its × shows wherever the pointer is on it.
func (s *sidebar) hotFile() string {
	if s.model.View != ViewAgents && s.model.View != "" || s.hx <= 0 || s.hy <= 0 || s.hy > len(s.screen.Lines) {
		return ""
	}
	l := s.screen.Lines[s.hy-1]
	for _, a := range append([]Action{l.Action}, cellActions(l)...) {
		if a.Kind == ActEditorShow || a.Kind == ActEditorClose {
			return openKey(a.Pane, a.Path)
		}
	}
	return ""
}

// cellActions are the actions of l's cells.
func cellActions(l Line) []Action {
	out := make([]Action, 0, len(l.Cells))
	for _, c := range l.Cells {
		out = append(out, c.Action)
	}
	return out
}

// showOpen shows file a.Path of OPEN FILES in its editor pane, a.Pane: its
// tab of i-mux in sight, the pane focused, a preview kept one; pin keeps a
// preview (a double click). A pane gone meanwhile gives the file a new
// editor pane.
func (s *sidebar) showOpen(ctx context.Context, client string, a Action, pin bool) {
	req := editpane.Request{Path: a.Path, Preview: a.Status == openPreview && !pin, Pin: pin}
	if err := editpane.Send(ctx, s.t, a.Pane, req, true, movedFor(a, client)...); err != nil {
		s.edit(ctx, client, a.Path, editpane.Request{})
	}
}

// movedFor is the client's mark (D53) for an action that shows an editor in
// another tab: the rest of a double click stays there, not with that tab's
// sidebar.
func movedFor(a Action, client string) []engine.Cmd {
	if a.Section != openElsewhere || client == "" {
		return nil
	}
	return engine.MovedCmds(client)
}

// openFileMenu is the menu of an OPEN FILES row at x, y: its items run
// `imux __editor-op` on the row's editor pane, with the file in the menu's
// own options (D124).
func (s *sidebar) openFileMenu(ctx context.Context, client string, a Action, x, y int) {
	slot := engine.NewSlot()
	engine.PruneSlots(ctx, s.t, time.Now())
	if _, err := s.t.Run(ctx,
		slot.Stamp(time.Now()),
		engine.Cmd{"set-option", "-g", slot.Name(OptFile), a.Path},
		engine.Cmd{"set-option", "-g", slot.Name(OptFileRoot), s.model.CWD}); err != nil {
		return
	}
	s.showMenu(ctx, client, filepath.Base(a.Path), x, y, OpenFileMenuItems(s.o.Self, client, a.Pane, s.o.Pane, slot))
}

// openMoreMenu lists the files OPEN FILES had no room for ("+N more…"),
// each in its own slot; a choice shows it.
func (s *sidebar) openMoreMenu(ctx context.Context, client string, x, y int) {
	shown := map[string]bool{}
	for _, l := range s.screen.Lines {
		for _, a := range append([]Action{l.Action}, cellActions(l)...) {
			if a.Kind == ActEditorShow {
				shown[openKey(a.Pane, a.Path)] = true
			}
		}
	}
	engine.PruneSlots(ctx, s.t, time.Now())
	var cmds []engine.Cmd
	var items []string
	for _, g := range s.model.OpenFiles {
		for _, f := range g.Files {
			if shown[openKey(g.Pane, f.Path)] {
				continue
			}
			slot := engine.NewSlot()
			cmds = append(cmds, slot.Stamp(time.Now()),
				engine.Cmd{"set-option", "-g", slot.Name(OptFile), f.Path},
				engine.Cmd{"set-option", "-g", slot.Name(OptFileRoot), s.model.CWD})
			label := filepath.Base(f.Path)
			if f.Dirty {
				label = "● " + label
			}
			args := append([]string{"__editor-op", "show", "--pane", g.Pane}, slot.Flag()...)
			items = append(items, engine.EscapeFormat(label), "", engine.RunShell(s.o.Self, append(args, clientArgs(client)...)...))
		}
	}
	if len(items) == 0 {
		return
	}
	if _, err := s.t.Run(ctx, cmds...); err != nil {
		return
	}
	s.showMenu(ctx, client, i18n.T("sidebar.open_files"), x, y, items)
}

// showMenu opens a menu titled title at x, y of the sidebar.
func (s *sidebar) showMenu(ctx context.Context, client, title string, x, y int, items []string) {
	c := append(s.t.Menu(ctx), "-t", s.o.Pane)
	if client != "" {
		c = append(c, "-c", client)
	}
	px, py := MenuAt(x, y)
	c = append(append(c, "-T", engine.EscapeFormat(title), "-x", px, "-y", py, "--"), items...)
	_ = s.t.ShowMenu(ctx, c)
}

// OpenFileMenuItems lists an OPEN FILES row's menu as display-menu
// arguments: name, key, command; "" alone is a separator. Each command is
// `imux __editor-op` on editor pane ed with the file in slot's options;
// from is the sidebar's pane, whose view Reveal in Files turns to Files.
func OpenFileMenuItems(self, client, ed, from string, slot engine.Slot) []string {
	var items []string
	add := func(label, key, op string) {
		args := append([]string{"__editor-op", op, "--pane", ed, "--from", from}, slot.Flag()...)
		items = append(items, engine.EscapeFormat(i18n.T(label)), key, engine.RunShell(self, append(args, clientArgs(client)...)...))
	}
	add("editor.menu_close", "c", editpane.OpClose)
	add("editor.menu_close_others", "o", editpane.OpCloseOthers)
	add("editor.menu_close_saved", "s", editpane.OpCloseSaved)
	add("editor.menu_close_all", "a", editpane.OpCloseAll)
	items = append(items, "")
	add("editor.menu_copy_path", "p", "copy-path")
	add("editor.menu_copy_rel", "r", "copy-relative-path")
	items = append(items, "")
	add("editor.menu_reveal", "f", "reveal")
	return items
}

// press is a file's row pressed (Files, OPEN FILES): it opens when the
// button comes up, unless a drag carried the file out (D144); or an agent's
// or a project's row (move): it acts when the button comes up, unless a drag
// up or down moved it (moving, D205).
type press struct {
	a        Action
	x, y     int
	dragging bool
	move     Move
	moving   *moving
}

// released opens the file pressed, unless it was dragged; sets the order a
// drag of an agent or a project gave.
func (s *sidebar) released(ctx context.Context) {
	p := s.press
	s.press = nil
	if p != nil && p.moving != nil {
		s.setOrder(ctx, p.moving)
		s.draw()
		return
	}
	if p == nil || p.dragging {
		return
	}
	a := p.a
	// The loop runs it (and gathers then), at once.
	time.AfterFunc(0, func() { s.clicks <- a })
}

// dragFrom follows a drag that began on a file's row: the first motion
// away from the press asks the engine to carry the file out of the
// sidebar, and it does not open (D144).
func (s *sidebar) dragFrom(ctx context.Context, x, y int) {
	p := s.press
	if p != nil && p.move.Session != "" {
		// An agent or a project: up or down to another row moves it (D205).
		if p.moving == nil && y == p.y {
			return
		}
		if p.moving == nil {
			p.moving = s.startMove(p.move)
		}
		before := p.moving.order
		p.moving.dragTo(s.model, y)
		if !slices.Equal(before, p.moving.order) || len(before) == 0 {
			s.draw()
		}
		return
	}
	if p == nil || p.dragging || x == p.x && y == p.y {
		return
	}
	p.dragging = true
	path := p.a.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.model.CWD, path)
	}
	editpane.DragOut(ctx, s.t, s.o.Self, s.o.Pane, path)
}
