package editview

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// Host is the engine around an editor pane (nil when the editor runs in a
// popup): files handed over, Files' selection, the engine's buffer.
type Host interface {
	// Requests are the files handed over since the last call.
	Requests() []editpane.Request
	// Reveal makes Files show and select path.
	Reveal(path string)
	// SetBuffer puts text in the engine's buffer and the terminal's
	// clipboard (OSC 52).
	SetBuffer(text string)
	// Buffer is the engine's buffer ("" when it has none).
	Buffer() string
	// Focus makes this pane the one files go to.
	Focus()
	// Close says the pane takes no more files.
	Close()
	// ShowInFiles turns the sidebar to Files with path selected (Reveal
	// in Files).
	ShowInFiles(path string)
	// SetTabs records the tabs on the pane, for a restart to bring them
	// back.
	SetTabs(t editpane.Tabs)
	// Publish records the tabs on the pane and wakes the project's
	// sidebars, whose OPEN FILES show them (D142).
	Publish(t editpane.Tabs)
	// SetLabel sets the pane's border label: where the file shown is
	// (D185).
	SetLabel(label string)
	// Raise brings the pane into sight with the focus (a question about an
	// operation from OPEN FILES, D142).
	Raise()
	// DragOut asks the engine to follow the drag of path out of the pane
	// (D144); false: it does not, the drag is over.
	DragOut(path string) bool
	// MoveTo shows path, a file leaving this editor, in pane ("" this one):
	// on side "centre" in that editor (its tab at column at-1 of its strip
	// when at > 0), on a side in a new editor there (D144); on a tab of the
	// tab bar in that tab, outside them in a new tab (D152).
	MoveTo(path, root, pane, side string, at int) error
}

// Clipboard is the computer's clipboard.
type Clipboard interface {
	Copy(text string)
	Paste() (string, error)
}

// message kinds on the status bar.
const (
	msgInfo = iota
	msgOK
	msgWarn
)

// msgFor is how long a message stays on the status bar.
const msgFor = 4 * time.Second

// Editor is i-mux's editor: its tabs and what is shown around them.
type Editor struct {
	Root  string // the project: paths are shown from here
	Icons string // the tabs' icons: "nerd" or "emoji"

	docs    []*Doc
	cur     int
	w, h    int
	focused bool
	host    Host
	clip    Clipboard
	now     func() time.Time
	backups *backups

	msg     string
	msgKind int
	msgAt   time.Time

	find    *finder
	jump    *jumper
	ask     *dialog
	menu    *menu
	closing map[*Doc]bool // tabs closing one after the other (Ctrl+Q, Close Others…), asking for each with edits
	done    bool          // no tab is left: the editor ends
	wrap    bool          // long lines go on in the rows below (Alt+Z)

	// staged reads a file as staged in git, for the gutter's changes (nil:
	// none); read in the background, the texts wait in gitDone.
	staged  func(path string) (string, bool)
	syncGit bool // tests: read at once, not in the background
	gitMu   sync.Mutex
	gitDone []gitBase
	tabs    string // the tabs as last recorded on the pane (SetTabs)
	view    string // what OPEN FILES was last shown of them (Publish, D142)
	label   string // the pane's border label as last set (SetLabel, D185)

	lastKinds lineKinds // the colors of the line drawn last

	copied   copied
	click    clickState
	drag     int
	dragFrom textedit.Pos
	dragUnit int
	dragDoc  *Doc // the tab dragged along the strip (dragTab)
	dragOut  bool // the engine follows it out of the pane (D144)
	dropZone zone // where it would go over this editor, off the strip
	hoverTab int
	tabLeft  int
	tabOff   int   // the strip's first column of tabs: 1 behind ‹ when they do not fit
	tabW     []int // each tab's width on the whole strip, as last drawn

	// What the last frame drew where, for the mouse.
	lay      layout
	tabHits  []tabHit
	findHits []hit
	askHits  []hit
	jumpHit  hit
	posHit   hit
}

// copied is the editor's last copy: a line copied without a selection
// pastes above the cursor's line.
type copied struct {
	text string
	line bool
}

// New is an editor of the project at root.
func New(root string, host Host, clip Clipboard) *Editor {
	return &Editor{Root: root, host: host, clip: clip, now: time.Now, hoverTab: -1, focused: true, backups: newBackups()}
}

// Done reports whether the editor has closed its last tab.
func (e *Editor) Done() bool { return e.done }

// doc is the open tab's file (nil when none is open).
func (e *Editor) doc() *Doc {
	if e.cur < 0 || e.cur >= len(e.docs) {
		return nil
	}
	return e.docs[e.cur]
}

// say puts a message on the status bar.
func (e *Editor) say(kind int, msg string) {
	e.msg, e.msgKind, e.msgAt = msg, kind, e.now()
}

// Resize sets the editor's size.
func (e *Editor) Resize(w, h int) {
	e.w, e.h = max(w, 1), max(h, 1)
	if d := e.doc(); d != nil {
		e.reveal(d, false)
	}
}

// Open shows req's file: in its tab when it has one, else in a new tab
// after the open one. A preview takes the place of the preview tab there
// is, as VS Code's single click does; Pin keeps a preview tab.
func (e *Editor) Open(req editpane.Request) {
	path := req.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(e.Root, path)
	}
	path = filepath.Clean(path)
	place := e.dropPlace(req.At)
	if i := e.tabOf(path); i >= 0 {
		if place >= 0 && place != i && place != i+1 {
			// Dropped on the strip (D152): its tab goes there.
			if place > i {
				place--
			}
			e.moveTab(i, place)
			i = place
		}
		e.cur = i
		d := e.docs[i]
		switch {
		case req.Moved && !d.Dirty():
			e.restore(d) // the edits of the editor it came from (D144)
		case req.Moved:
			// It has its own: the moved ones are kept for later, given back
			// as a hot exit's the next time the file opens.
			e.say(msgWarn, i18n.T("editor.moved_kept", filepath.Base(path)))
		}
		if !req.Preview || req.Pin {
			d.Preview = false
		}
		if !req.Pin {
			e.goTo(d, req.Line, req.Col, req.Len)
		}
		e.shown()
		return
	}
	if req.Pin {
		// The preview it would keep did not come (a double click's first
		// request was taken over by its second): open the file, kept.
		req.Preview = false
	}
	d := openDoc(path)
	d.Preview = req.Preview
	e.restore(d)
	e.loadBase(d)
	at := len(e.docs)
	switch {
	case place >= 0:
		at = place
	case e.cur >= 0 && e.cur < len(e.docs):
		at = e.cur + 1
	}
	if req.Preview {
		for i, o := range e.docs {
			if o.Preview && !o.Dirty() {
				e.docs[i] = d // in the preview's place
				e.cur = i
				e.goTo(d, req.Line, req.Col, req.Len)
				e.shown()
				return
			}
		}
	}
	e.docs = append(e.docs[:at], append([]*Doc{d}, e.docs[at:]...)...)
	e.cur = at
	e.goTo(d, req.Line, req.Col, req.Len)
	e.shown()
}

// Do does what req asks: an operation on the tabs (OPEN FILES, D142), else
// shows its file as Open does. An operation that has to ask brings the pane
// into sight; one that comes while the editor asks waits for the answer.
func (e *Editor) Do(req editpane.Request) {
	if req.Op == "" {
		e.Open(req)
		return
	}
	if req.Op == editpane.OpDrop {
		// A drag out of the pane ended (D144): over (unless another drag
		// began meanwhile), and the file moves when it was dropped on an
		// editor or a pane's side.
		if e.dragDoc == nil || sysx.PathKey(e.dragDoc.Path) == sysx.PathKey(filepath.Clean(req.Path)) {
			e.endDrag()
		}
		if i := e.tabOf(filepath.Clean(req.Path)); i >= 0 && req.Side != "" && (req.Target != "" || req.Side == editpane.SideNew) && e.ask == nil {
			e.moveOut(e.docs[i], req.Target, req.Side, req.At)
		}
		return
	}
	if e.ask != nil {
		e.raise()
		return
	}
	at := -1
	if req.Path != "" {
		path := req.Path
		if !filepath.IsAbs(path) {
			path = filepath.Join(e.Root, path)
		}
		at = e.tabOf(filepath.Clean(path))
	}
	var keep func(o *Doc) bool // the tabs an operation that closes keeps
	switch req.Op {
	case editpane.OpClose:
		e.Close(at)
	case editpane.OpCloseOthers:
		if at < 0 {
			return
		}
		d := e.docs[at]
		e.Show(at)
		keep = func(o *Doc) bool { return o == d }
	case editpane.OpCloseSaved:
		keep = func(o *Doc) bool { return o.Dirty() }
	case editpane.OpCloseAll:
		keep = func(*Doc) bool { return false }
	case editpane.OpSaveAll:
		e.saveAll()
	}
	if keep != nil {
		var ds []*Doc
		for _, o := range e.docs {
			if !keep(o) {
				ds = append(ds, o)
			}
		}
		e.closeTabs(ds)
	}
	if e.ask != nil {
		e.raise()
	}
}

// endDrag forgets a tab's drag.
func (e *Editor) endDrag() {
	e.drag, e.dragDoc, e.dragOut, e.dropZone = dragNone, nil, false, zone{}
}

// moveOut moves d's file to pane ("" this one, D144): on its centre into
// that editor (at column at-1 of its strip when at > 0, D152), on a side
// into a new editor there; on a tab of the tab bar into that tab, outside
// them into a new tab (D152). Its unsaved edits go with it (written for the
// other editor to give back, as a hot exit's), and its tab here closes
// without asking.
func (e *Editor) moveOut(d *Doc, pane, side string, at int) {
	if e.host == nil || pane == "" && side == "centre" {
		return
	}
	moved := d.Dirty()
	if moved {
		if err := e.backups.handOver(d); err != nil {
			// Nowhere to put the edits: the tab stays, with them.
			e.say(msgWarn, i18n.T("editor.move_failed", filepath.Base(d.Path), firstLine(err.Error())))
			return
		}
	}
	if err := e.host.MoveTo(d.Path, e.Root, pane, side, at); err != nil {
		if moved {
			e.backups.takeBack(d)
		}
		e.say(msgWarn, i18n.T("editor.move_failed", filepath.Base(d.Path), firstLine(err.Error())))
		return
	}
	d.Buf.MarkSaved() // the edits went with it: nothing to ask or keep here
	e.closeNow(e.indexOf(d))
}

// raise brings the pane into sight with the focus.
func (e *Editor) raise() {
	if e.host != nil {
		e.host.Raise()
	}
}

// saveAll saves every tab with edits (Save All, D142). The first file
// changed on disk since its tab read it is shown and asks, as Ctrl+S does;
// any other keeps its edits.
func (e *Editor) saveAll() {
	var conflict *Doc
	n := 0
	for _, d := range e.docs {
		if !d.Dirty() {
			continue
		}
		if d.overDisk() {
			if conflict == nil {
				conflict = d
			}
			continue
		}
		if e.saveNow(d) {
			n++
		}
	}
	if n > 1 {
		e.say(msgOK, i18n.T("editor.saved_n", n))
	}
	if conflict != nil {
		e.Show(e.indexOf(conflict))
		e.askConflict(conflict, false)
	}
}

// tabOf is the tab of path (-1: none).
func (e *Editor) tabOf(path string) int {
	k := sysx.PathKey(path)
	for i, d := range e.docs {
		if sysx.PathKey(d.Path) == k {
			return i
		}
	}
	return -1
}

// goTo puts the cursor at line and column (from 1; 0 leaves it) in the
// middle of the screen, with n characters from there selected (a search's
// match, D140).
func (e *Editor) goTo(d *Doc, line, col, n int) {
	if line <= 0 {
		e.reveal(d, false)
		return
	}
	at := textedit.Pos{Line: line - 1, Col: max(col-1, 0)}
	d.Buf.SetCursor(at, false)
	if n > 0 {
		at = d.Buf.Cursor() // clamped to the text
		end := d.Buf.Clamp(textedit.Pos{Line: at.Line, Col: at.Col + n})
		d.Buf.Select(at, end)
	}
	d.wantX = -1
	e.reveal(d, true)
}

// shown is called when another tab is shown: Files selects its file, Find
// looks in it.
func (e *Editor) shown() {
	if e.find != nil {
		e.find.stale = true
	}
	e.jump = nil
	d := e.doc()
	if d != nil && d.git.stale {
		e.loadBase(d)
	}
	if d != nil && e.host != nil {
		e.host.Reveal(d.Path)
	}
}

// pin keeps the open tab when it is a preview (it was edited, or its tab
// double-clicked).
func (e *Editor) pin() {
	if d := e.doc(); d != nil {
		d.Preview = false
	}
}

// Save writes the open tab's file. Over a file that changed on disk since
// the tab read it, it asks first.
func (e *Editor) Save() {
	d := e.doc()
	if d == nil || d.Problem != "" {
		return
	}
	if d.overDisk() {
		e.askConflict(d, false)
		return
	}
	e.saveNow(d)
}

// saveNow writes d's file.
func (e *Editor) saveNow(d *Doc) bool {
	if err := d.save(); err != nil {
		e.say(msgWarn, i18n.T("editor.save_failed", filepath.Base(d.Path), firstLine(err.Error())))
		return false
	}
	e.backups.drop(d.Path)
	e.say(msgOK, i18n.T("editor.saved", filepath.Base(d.Path)))
	return true
}

// reload reads the open tab's file again: its edits go (Revert File).
func (e *Editor) reload(d *Doc) {
	text, st, err := readText(d.Path)
	if err != nil {
		e.say(msgWarn, i18n.T("editor.reload_failed", firstLine(err.Error())))
		return
	}
	d.BOM, d.CRLF = text.bom, text.crlf
	d.Buf.ReplaceAll(text.text)
	d.Buf.MarkSaved()
	d.disk, d.Changed, d.Gone, d.New = st, false, false, false
	e.backups.drop(d.Path)
	if e.find != nil {
		e.find.stale = true
	}
	e.loadBase(d) // a checkout changes the file and what is staged
	e.reveal(d, false)
}

// Check looks at the open files on disk: a tab without edits takes a new
// text at once; a tab with edits is marked, and saving it will ask. It
// reports whether anything changed.
func (e *Editor) Check() bool {
	changed := false
	for _, d := range e.docs {
		if d.Problem != "" {
			continue
		}
		s := statOf(d.Path)
		if s == d.disk {
			continue
		}
		switch {
		case !s.ok && d.disk.ok:
			if !d.Gone {
				d.Gone, changed = true, true
			}
		case s.ok && !d.Dirty():
			e.reload(d)
			if d == e.doc() {
				e.say(msgInfo, i18n.T("editor.reloaded", filepath.Base(d.Path)))
			}
			changed = true
		case s.ok && !d.Changed:
			d.Changed, changed = true, true
			if d == e.doc() {
				e.say(msgWarn, i18n.T("editor.changed_kept", filepath.Base(d.Path)))
			}
		}
		if s.ok {
			d.Gone = false
		}
	}
	return changed
}

// Close closes tab i; with edits, it asks first.
func (e *Editor) Close(i int) {
	if i < 0 || i >= len(e.docs) {
		return
	}
	if e.docs[i].Dirty() {
		e.cur = i
		e.askSave(e.docs[i])
		return
	}
	e.closeNow(i)
}

// closeNow closes tab i: the tab before it opens (the one after, for the
// first); with none left, the editor is done.
func (e *Editor) closeNow(i int) {
	if i < 0 || i >= len(e.docs) {
		return
	}
	d := e.docs[i]
	delete(e.closing, d)
	e.backups.drop(d.Path)
	e.docs = append(e.docs[:i], e.docs[i+1:]...)
	if e.cur > i || e.cur >= len(e.docs) {
		e.cur--
	}
	e.cur = max(e.cur, 0)
	if len(e.docs) == 0 {
		e.done = true
		return
	}
	e.shown()
}

// Quit closes every tab, asking for each with edits (Ctrl+Q).
func (e *Editor) Quit() { e.closeTabs(e.docs) }

// closeTabs closes ds one after the other: those without edits at once,
// each with edits after its question; Cancel stops there.
func (e *Editor) closeTabs(ds []*Doc) {
	e.closing = map[*Doc]bool{}
	for _, d := range ds {
		e.closing[d] = true
	}
	e.closeMore()
}

// closeMore closes the next tabs of closing, up to one that asks (its
// answer goes on with the rest).
func (e *Editor) closeMore() {
	for len(e.closing) > 0 {
		i := -1
		for k, d := range e.docs {
			if e.closing[d] && (i < 0 || d.Dirty() && !e.docs[i].Dirty()) {
				i = k
			}
		}
		if i < 0 {
			e.closing = nil
			return
		}
		d := e.docs[i]
		if d.Dirty() {
			e.cur = i
			e.askSave(d)
			return
		}
		delete(e.closing, d)
		e.closeNow(i)
	}
}

// Next shows the tab d after the open one, around the ends.
func (e *Editor) Next(d int) {
	if n := len(e.docs); n > 1 {
		e.cur = ((e.cur+d)%n + n) % n
		e.shown()
	}
}

// Show shows tab i.
func (e *Editor) Show(i int) {
	if i >= 0 && i < len(e.docs) && i != e.cur {
		e.cur = i
		e.shown()
	}
}

// Key does what key ev asks.
func (e *Editor) Key(ev event) {
	if e.ask != nil {
		e.askKey(ev)
		return
	}
	if e.menu != nil {
		e.menuKey(ev)
		return
	}
	switch ev.key {
	case "ctrl+r", "ctrl+h":
		e.openReplace()
		return
	case "alt+z":
		e.toggleWrap()
		return
	case "shift+f10", "menu":
		e.openTextMenu()
		return
	case "ctrl+s":
		e.Save()
		return
	case "ctrl+w", "ctrl+f4":
		e.Close(e.cur)
		return
	case "ctrl+q":
		e.Quit()
		return
	case "ctrl+pgdown", "ctrl+tab":
		e.Next(1)
		return
	case "ctrl+pgup", "ctrl+shift+tab":
		e.Next(-1)
		return
	case "ctrl+shift+pgup":
		e.moveTab(e.cur, e.cur-1) // Move Editor Left (D144)
		return
	case "ctrl+shift+pgdown":
		e.moveTab(e.cur, e.cur+1) // Move Editor Right
		return
	case "ctrl+f":
		e.openFind()
		return
	case "ctrl+g":
		e.openJump()
		return
	case "f3", "shift+f3", "ctrl+shift+g":
		if e.find == nil {
			if e.openFind(); e.find == nil {
				return // a tab with no text
			}
			e.find.focused = false
		}
		e.findNext(ev.key == "f3")
		return
	}
	if strings.HasPrefix(ev.key, "alt+") && len(ev.key) == 5 && ev.key[4] >= '1' && ev.key[4] <= '9' {
		e.Show(int(ev.key[4] - '1'))
		return
	}
	if e.jump != nil {
		e.jumpKey(ev)
		return
	}
	if e.find != nil && e.find.focused {
		if e.findKey(ev) {
			return
		}
	}
	d := e.doc()
	if d == nil || d.Problem != "" {
		return
	}
	e.textKey(d, ev)
}

// textKey is a key in the text.
func (e *Editor) textKey(d *Doc, ev event) {
	b := d.Buf
	page := max(e.lay.textH-1, 1)
	edited := false
	if e.lineKey(d, ev.key) {
		d.wantX = -1
		return
	}
	sel := strings.Contains(ev.key, "shift+")
	key := strings.Replace(ev.key, "shift+", "", 1)
	if e.wrap {
		if e.wrapKey(d, key, sel) {
			e.reveal(d, false)
			return
		}
		d.wantX = -1
	}
	switch key {
	case "left":
		b.Left(sel)
	case "right":
		b.Right(sel)
	case "up":
		b.Up(sel)
	case "down":
		b.Down(sel)
	case "ctrl+left", "alt+left", "alt+b":
		b.WordLeft(sel)
	case "ctrl+right", "alt+right", "alt+f":
		b.WordRight(sel)
	case "home":
		b.Home(sel)
	case "end":
		b.End(sel)
	case "ctrl+home":
		b.Top(sel)
	case "ctrl+end":
		b.Bottom(sel)
	case "pgup":
		b.PageUp(page, sel)
		d.Top = max(d.Top-page, 0)
	case "pgdown":
		b.PageDown(page, sel)
		d.Top += page
	case "ctrl+up":
		e.scroll(d, -1)
		return
	case "ctrl+down":
		e.scroll(d, 1)
		return
	case "ctrl+a":
		b.SelectAll()
	case "ctrl+l":
		b.ExpandLine()
	case "ctrl+d":
		from, to := b.WordAt(b.Cursor())
		b.Select(from, to)
	case "esc":
		if e.find != nil {
			e.find = nil
			return
		}
		b.SetCursor(b.Cursor(), false)
	case "enter", "ctrl+enter":
		if ev.key == "ctrl+enter" {
			b.End(false)
		}
		b.Newline()
		edited = true
	case "tab":
		if sel {
			b.Outdent()
		} else {
			b.Tab()
		}
		edited = true
	case "backspace":
		if !b.DeletePair(pairsFor(d)) {
			b.Backspace()
		}
		edited = true
	case "delete":
		if sel {
			e.cut(d) // Shift+Delete
			return
		}
		b.Delete()
		edited = true
	case "ctrl+backspace", "alt+backspace", "ctrl+alt+backspace":
		b.DeleteWordLeft()
		edited = true
	case "ctrl+delete", "alt+d":
		b.DeleteWordRight()
		edited = true
	case "ctrl+z":
		if sel {
			e.redo(d) // Ctrl+Shift+Z
			return
		}
		e.undo(d)
		return
	case "ctrl+y":
		e.redo(d)
		return
	case "ctrl+c", "ctrl+insert":
		e.copy(d)
		return
	case "ctrl+x":
		e.cut(d)
		return
	case "ctrl+v", "insert":
		if ev.key == "insert" && !sel {
			return // Insert alone: VS Code has no overwrite mode either
		}
		e.paste(d)
		return
	default:
		if ev.text == "" {
			return
		}
		e.typeKey(d, ev.text)
		edited = true
	}
	if edited {
		e.edited(d)
	}
	e.reveal(d, false)
}

// edited is called after an edit: a preview tab is kept, Find looks again.
func (e *Editor) edited(d *Doc) {
	d.Preview = false
	if e.find != nil {
		e.find.stale = true
	}
}

func (e *Editor) undo(d *Doc) {
	if d.Buf.Undo() {
		e.edited(d)
		e.reveal(d, false)
	}
}

func (e *Editor) redo(d *Doc) {
	if d.Buf.Redo() {
		e.edited(d)
		e.reveal(d, false)
	}
}

// Paste types a terminal's own paste (a bracketed paste) where the cursor
// is.
func (e *Editor) Paste(text string) {
	if e.ask != nil {
		return
	}
	e.menu = nil
	if e.jump != nil {
		e.jump.typed(text)
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if f := e.find; f != nil && f.focused {
		if f.inWith {
			f.with.insert(oneLine(text))
			return
		}
		f.insert(oneLine(text))
		f.stale = true
		e.findFirst()
		return
	}
	d := e.doc()
	if d == nil || d.Problem != "" {
		return
	}
	line := e.copied.line && text == e.copied.text
	d.Buf.Paste(text, line)
	e.edited(d)
	e.reveal(d, false)
}

// oneLine is pasted text for a field of one line: its line breaks and
// other control characters as blanks.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

// copy copies the selection, or the line, to every clipboard there is.
func (e *Editor) copy(d *Doc) {
	text, line := d.Buf.Copy()
	e.copyOut(text, line)
}

func (e *Editor) cut(d *Doc) {
	text, line := d.Buf.Cut()
	e.copyOut(text, line)
	e.edited(d)
	e.reveal(d, false)
}

// copyOut puts text on the engine's buffer (the terminal's clipboard, OSC
// 52) and the system's clipboard, in the background.
func (e *Editor) copyOut(text string, line bool) {
	e.copied = copied{text: text, line: line}
	if e.host != nil {
		e.host.SetBuffer(text)
	}
	if e.clip != nil {
		e.clip.Copy(text)
	}
}

// paste pastes the system's clipboard, else the engine's buffer, else the
// editor's last copy.
func (e *Editor) paste(d *Doc) {
	text := ""
	if e.clip != nil {
		if t, err := e.clip.Paste(); err == nil {
			text = t
		}
	}
	if text == "" && e.host != nil {
		text = e.host.Buffer()
	}
	if text == "" {
		text = e.copied.text
	}
	if text == "" {
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	d.Buf.Paste(text, e.copied.line && text == e.copied.text)
	e.edited(d)
	e.reveal(d, false)
}

// reveal scrolls d so the cursor shows; center puts its line in the
// middle when it is not on the screen.
func (e *Editor) reveal(d *Doc, center bool) {
	lay := e.layout()
	if lay.textH <= 0 {
		return
	}
	if e.wrap {
		e.revealWrapped(d, center, lay.textH)
		e.clampScroll(d)
		return
	}
	c := d.Buf.Cursor()
	if c.Line < d.Top || c.Line >= d.Top+lay.textH {
		if center {
			d.Top = c.Line - lay.textH/2
		} else if c.Line < d.Top {
			d.Top = c.Line
		} else {
			d.Top = c.Line - lay.textH + 1
		}
	}
	x := d.Buf.ScreenCol(c.Line, c.Col)
	if w := lay.textW; w > 0 {
		margin := min(4, w/4)
		if x < d.Left+margin && d.Left > 0 {
			d.Left = max(x-margin, 0)
		} else if x >= d.Left+w-margin {
			d.Left = x - w + margin + 1
		}
	}
	e.clampScroll(d)
}

// clampScroll keeps d's scroll inside the text.
func (e *Editor) clampScroll(d *Doc) {
	lay := e.layout()
	if e.wrap {
		e.clampWrapped(d, lay.textH)
		return
	}
	d.Top = min(max(d.Top, 0), max(d.Buf.Lines()-lay.textH, 0))
	d.TopSeg = 0
	d.Left = max(d.Left, 0)
}

// Focus records that the pane got (in) or lost the focus.
func (e *Editor) Focus(in bool) {
	e.focused = in
	if !in {
		return
	}
	if e.host != nil {
		e.host.Focus()
	}
	// What is staged may have changed meanwhile (git add, a commit): read
	// it again, for the other tabs when they show.
	for _, d := range e.docs {
		d.git.stale = true
	}
	if d := e.doc(); d != nil {
		e.loadBase(d)
	}
}

// Tabs are the tabs as a restart brings them back: each file with the
// cursor's line and column, and the one shown.
func (e *Editor) Tabs() editpane.Tabs {
	t := editpane.Tabs{Active: e.cur}
	for _, d := range e.docs {
		c := d.Buf.Cursor()
		t.Files = append(t.Files, editpane.TabFile{Path: d.Path, Line: c.Line + 1, Col: c.Col + 1, Preview: d.Preview, Dirty: d.Dirty()})
	}
	return t
}

// recordTabs records the tabs on the pane when they changed; it is called
// every second.
func (e *Editor) recordTabs() {
	if e.host == nil || len(e.docs) == 0 {
		return
	}
	t := e.Tabs()
	if v := t.String(); v != e.tabs {
		e.tabs = v
		e.host.SetTabs(t)
	}
}

// publish records the tabs on the pane at once when what OPEN FILES shows
// of them changed (a file opened, closed or moved, another one shown, edits
// made or saved), which wakes the project's sidebars (D142).
func (e *Editor) publish() {
	if e.host == nil || len(e.docs) == 0 {
		return
	}
	t := e.Tabs()
	v := t.View()
	if v == e.view {
		return
	}
	e.view, e.tabs = v, t.String()
	e.host.Publish(t)
}

// syncLabel sets the pane's border label when where the file shown is, cut
// to the pane's width, changed (D185): another tab, another width. In a
// pane only: a popup has no border, its path row says it.
func (e *Editor) syncLabel() {
	d := e.doc()
	if e.host == nil || d == nil {
		return
	}
	if l := editpane.Label(e.Root, d.Path, max(e.w-labelRoom, 1)); l != e.label {
		e.label = l
		e.host.SetLabel(l)
	}
}

// labelRoom is what the border takes beside the label: its corners and
// the spaces around it.
const labelRoom = 4

// Expire clears an old message; it reports whether one went.
func (e *Editor) Expire() bool {
	if e.msg != "" && e.now().Sub(e.msgAt) > msgFor {
		e.msg = ""
		return true
	}
	return false
}

// rel is path as Files shows it: from the project, else from home.
func (e *Editor) rel(path string) string {
	if e.Root != "" {
		if r, err := filepath.Rel(e.Root, path); err == nil && !strings.HasPrefix(r, "..") {
			return r
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		if r, err := filepath.Rel(home, path); err == nil && !strings.HasPrefix(r, "..") {
			return filepath.Join("~", r)
		}
	}
	return path
}

// firstLine is the first line of s.
func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

// position is "Ln 12, Col 5" for the status bar, with what is selected.
func position(d *Doc) string {
	c := d.Buf.Cursor()
	col := d.Buf.ScreenCol(c.Line, c.Col) + 1
	s := i18n.T("editor.position", c.Line+1, col)
	if from, to, ok := d.Buf.Selection(); ok {
		n := len([]rune(d.Buf.TextOf(from, to)))
		s += " " + i18n.T("editor.selected", n)
	}
	return s
}

// parseJump reads Go to Line's "42", "42:7" or ":42".
func parseJump(s string) (line, col int, err error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), ":")
	ls, cs, hasCol := strings.Cut(s, ":")
	if ls == "" {
		ls, cs, hasCol = cs, "", false
	}
	line, err = strconv.Atoi(strings.TrimSpace(ls))
	if err != nil || line < 1 {
		return 0, 0, errors.New("not a line")
	}
	if hasCol && strings.TrimSpace(cs) != "" {
		if col, err = strconv.Atoi(strings.TrimSpace(cs)); err != nil || col < 1 {
			return 0, 0, errors.New("not a column")
		}
	}
	return line, col, nil
}
