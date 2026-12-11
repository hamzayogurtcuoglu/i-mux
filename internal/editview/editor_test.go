package editview

import (
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/cellwidth"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/syntax"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// fakeHost records what the editor asks of the engine.
type fakeHost struct {
	reqs      []editpane.Request
	revealed  []string
	buffer    string
	inFiles   []string
	tabs      []editpane.Tabs
	published []editpane.Tabs
	raised    int
	dragged   []string // DragOut's files
	noDrag    bool     // DragOut fails: the engine does not follow
	moved     []string // MoveTo's "path pane side"
	movedAt   []int    // MoveTo's at
	moveErr   error
	labels    []string // SetLabel's
}

func (h *fakeHost) SetLabel(l string) { h.labels = append(h.labels, l) }

func (h *fakeHost) Requests() []editpane.Request {
	r := h.reqs
	h.reqs = nil
	return r
}
func (h *fakeHost) Reveal(p string)       { h.revealed = append(h.revealed, p) }
func (h *fakeHost) SetBuffer(text string) { h.buffer = text }
func (h *fakeHost) Buffer() string        { return h.buffer }
func (h *fakeHost) Focus()                {}
func (h *fakeHost) Close()                {}
func (h *fakeHost) ShowInFiles(p string)  { h.inFiles = append(h.inFiles, p) }
func (h *fakeHost) SetTabs(t editpane.Tabs) {
	h.tabs = append(h.tabs, t)
}
func (h *fakeHost) Publish(t editpane.Tabs) { h.published = append(h.published, t) }
func (h *fakeHost) Raise()                  { h.raised++ }
func (h *fakeHost) DragOut(p string) bool {
	h.dragged = append(h.dragged, p)
	return !h.noDrag
}

func (h *fakeHost) MoveTo(p, _, pane, side string, at int) error {
	h.moved = append(h.moved, p+" "+pane+" "+side)
	h.movedAt = append(h.movedAt, at)
	return h.moveErr
}

// deadPID is no process's: pids are never this big.
const deadPID = 99999991

// fakeClip is a clipboard in memory.
type fakeClip struct{ text string }

func (c *fakeClip) Copy(text string)       { c.text = text }
func (c *fakeClip) Paste() (string, error) { return c.text, nil }

// testEditor is an editor of a temporary project with files.
func testEditor(t *testing.T, files map[string]string) (*Editor, string, *fakeHost) {
	t.Helper()
	testutil.Isolate(t)
	root := t.TempDir()
	for name, text := range files {
		testutil.WriteFile(t, filepath.Join(root, name), []byte(text))
	}
	h := &fakeHost{}
	e := New(root, h, &fakeClip{})
	e.Icons = sidebar.IconsEmoji
	e.Resize(80, 20)
	return e, root, h
}

func key(k string) event {
	ev := event{kind: evKey, key: k}
	if len([]rune(k)) == 1 {
		ev.text = k
	}
	return ev
}

func typeText(e *Editor, s string) {
	for _, r := range s {
		e.Key(event{kind: evKey, key: string(r), text: string(r)})
	}
}

// touch gives path a time of its own, so a change is seen whatever the
// file system's clock grain.
func touch(t *testing.T, path, text string, at time.Time) {
	t.Helper()
	testutil.WriteFile(t, path, []byte(text))
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// TestPreviewTabs (D138): a click in Files opens a preview that the next
// one replaces; an edit, a pin or an open that is not a preview keeps it.
func TestPreviewTabs(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"a.go": "a\n", "b.go": "b\n", "c.go": "c\n"})
	e.Open(editpane.Request{Path: "a.go", Preview: true})
	e.Open(editpane.Request{Path: filepath.Join(root, "b.go"), Preview: true})
	if len(e.docs) != 1 || filepath.Base(e.doc().Path) != "b.go" || !e.doc().Preview {
		t.Fatalf("a preview did not replace the preview: %d tabs, %s", len(e.docs), e.doc().Path)
	}
	typeText(e, "x")
	e.Open(editpane.Request{Path: "c.go", Preview: true})
	if len(e.docs) != 2 || e.docs[0].Preview {
		t.Fatalf("an edited preview was replaced: %d tabs", len(e.docs))
	}
	e.Open(editpane.Request{Path: "c.go", Pin: true})
	if e.doc().Preview {
		t.Error("a pin left the preview")
	}
	e.Open(editpane.Request{Path: "a.go", Preview: true})
	e.Open(editpane.Request{Path: "a.go", Line: 1})
	if len(e.docs) != 3 || e.doc().Preview {
		t.Errorf("an open of the preview's file did not keep it: %d tabs", len(e.docs))
	}
	if len(h.revealed) == 0 || h.revealed[len(h.revealed)-1] != filepath.Join(root, "a.go") {
		t.Errorf("Files was not shown the file: %v", h.revealed)
	}
	// A double click whose preview request was taken over by its pin: the
	// file opens, kept.
	e.Open(editpane.Request{Path: "c2.go", Pin: true})
	if len(e.docs) != 4 || e.doc().Preview || filepath.Base(e.doc().Path) != "c2.go" {
		t.Errorf("a pin of a file with no tab: %d tabs, preview %v", len(e.docs), e.doc().Preview)
	}
}

// TestSaveKeepsTheFile: a BOM, CRLF lines and a missing last line break
// stay as they were; a link is followed; the mode is kept.
func TestSaveKeepsTheFile(t *testing.T) {
	e, root, _ := testEditor(t, nil)
	p := filepath.Join(root, "w.txt")
	testutil.WriteFile(t, p, []byte("\xEF\xBB\xBFone\r\ntwo"))
	e.Open(editpane.Request{Path: p})
	d := e.doc()
	if !d.BOM || !d.CRLF || d.Buf.Lines() != 2 {
		t.Fatalf("read: bom %v crlf %v lines %d", d.BOM, d.CRLF, d.Buf.Lines())
	}
	e.Key(key("ctrl+end"))
	typeText(e, "!")
	e.Key(key("ctrl+s"))
	if got, _ := os.ReadFile(p); string(got) != "\xEF\xBB\xBFone\r\ntwo!" {
		t.Errorf("saved %q", got)
	}
	if d.Dirty() || e.msgKind != msgOK {
		t.Errorf("after saving: dirty %v, message %q", d.Dirty(), e.msg)
	}
	if runtime.GOOS == "windows" {
		return // links and modes are Unix's here
	}
	target := filepath.Join(root, "real.sh")
	testutil.WriteFile(t, target, []byte("echo hi\n"))
	if err := os.Chmod(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.sh")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	e.Open(editpane.Request{Path: link})
	typeText(e, "#")
	e.Save()
	got, _ := os.ReadFile(target)
	fi, _ := os.Stat(target)
	li, _ := os.Lstat(link)
	if string(got) != "#echo hi\n" || fi.Mode().Perm() != 0o755 || li.Mode()&os.ModeSymlink == 0 {
		t.Errorf("through a link: %q, mode %v, link kept %v", got, fi.Mode().Perm(), li.Mode()&os.ModeSymlink != 0)
	}
}

// TestAnAgentChangesTheFile (D138): a tab without edits takes the new text
// at once, its cursor kept; one with edits keeps them, and saving asks.
func TestAnAgentChangesTheFile(t *testing.T) {
	e, root, _ := testEditor(t, map[string]string{"m.go": "one\ntwo\nthree\n"})
	p := filepath.Join(root, "m.go")
	e.Open(editpane.Request{Path: p, Line: 2, Col: 2})
	base := time.Now().Add(-time.Hour)
	touch(t, p, "one\nTWO\nthree\nfour\n", base)
	if !e.Check() || e.doc().Buf.Text() != "one\nTWO\nthree\nfour\n" || e.doc().Dirty() {
		t.Fatalf("not reloaded: %q", e.doc().Buf.Text())
	}
	if c := e.doc().Buf.Cursor(); c != (textedit.Pos{Line: 1, Col: 1}) {
		t.Errorf("cursor moved to %v", c)
	}
	typeText(e, "x")
	touch(t, p, "agent\n", base.Add(time.Minute))
	e.Check()
	d := e.doc()
	if !d.Changed || !d.Dirty() || !strings.Contains(d.Buf.Text(), "x") {
		t.Fatalf("edits not kept: changed %v dirty %v", d.Changed, d.Dirty())
	}
	e.Key(key("ctrl+s"))
	if e.ask == nil || e.ask.title != "The file changed on disk" {
		t.Fatalf("saving over a change did not ask: %+v", e.ask)
	}
	e.Key(key("o")) // Overwrite
	if got, _ := os.ReadFile(p); !strings.Contains(string(got), "x") || d.Dirty() || d.Changed {
		t.Errorf("not overwritten: %q", got)
	}
	// Deleted on disk: the tab says so; saving writes it again.
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	e.Check()
	if !d.Gone {
		t.Error("a deleted file is not marked")
	}
	e.Save()
	if _, err := os.Stat(p); err != nil || d.Gone {
		t.Errorf("not written again: %v", err)
	}
}

// TestCloseAsksAndHotExit (D138): closing a tab with edits asks; edits left
// when the pane goes come back in the next editor, and Don't Save drops
// them.
func TestCloseAsksAndHotExit(t *testing.T) {
	e, root, _ := testEditor(t, map[string]string{"n.txt": "keep\n"})
	p := filepath.Join(root, "n.txt")
	e.Open(editpane.Request{Path: p})
	typeText(e, "unsaved ")
	e.Key(key("ctrl+w"))
	if e.ask == nil || len(e.ask.answers) != 3 {
		t.Fatal("closing a tab with edits did not ask")
	}
	e.Key(key("esc")) // Cancel
	if e.Done() || e.ask != nil {
		t.Fatal("Cancel closed it")
	}
	e.backups.pid = deadPID // an editor that is gone
	e.Keep()                // as its pane went
	e2 := New(root, nil, nil)
	e2.Resize(80, 20)
	e2.Open(editpane.Request{Path: p})
	d := e2.doc()
	if d.Buf.Text() != "unsaved keep\n" || !d.Dirty() || e2.msg == "" {
		t.Fatalf("not given back: %q dirty %v msg %q", d.Buf.Text(), d.Dirty(), e2.msg)
	}
	d.Buf.Undo()
	if d.Buf.Text() != "keep\n" {
		t.Errorf("undo does not go back to the file: %q", d.Buf.Text())
	}
	d.Buf.Redo()
	e2.Key(key("ctrl+q"))
	if e2.ask == nil {
		t.Fatal("Ctrl+Q with edits did not ask")
	}
	e2.Key(key("n")) // Don't Save
	if !e2.Done() {
		t.Error("not done after the last tab closed")
	}
	if got, _ := os.ReadFile(p); string(got) != "keep\n" {
		t.Errorf("Don't Save wrote: %q", got)
	}
	e3 := New(root, nil, nil)
	e3.Open(editpane.Request{Path: p})
	if e3.doc().Dirty() {
		t.Error("Don't Save left the edits to give back")
	}
}

// TestFilesNotShown: binary and huge files open as a tab that says why,
// and nothing edits or saves them.
func TestFilesNotShown(t *testing.T) {
	e, root, _ := testEditor(t, map[string]string{"b.bin": "a\x00b", "latin.txt": "caf\xe9"})
	for _, name := range []string{"b.bin", "latin.txt"} {
		e.Open(editpane.Request{Path: name})
		d := e.doc()
		if d.Problem == "" {
			t.Errorf("%s shown", name)
		}
		typeText(e, "x")
		e.Save()
		if got, _ := os.ReadFile(filepath.Join(root, name)); strings.Contains(string(got), "x") {
			t.Errorf("%s edited", name)
		}
	}
	e.Open(editpane.Request{Path: "new/file.txt"})
	typeText(e, "hi")
	e.Save()
	if got, _ := os.ReadFile(filepath.Join(root, "new", "file.txt")); string(got) != "hi" {
		t.Errorf("a new file: %q", got)
	}
}

// TestClipboard: a line copied without a selection pastes above the
// cursor's line; the system clipboard wins, the engine's buffer follows.
func TestClipboard(t *testing.T) {
	e, _, h := testEditor(t, map[string]string{"c.txt": "one\ntwo\n"})
	e.Open(editpane.Request{Path: "c.txt"})
	e.Key(key("ctrl+c"))
	if h.buffer != "one\n" {
		t.Errorf("engine buffer %q", h.buffer)
	}
	e.Key(key("down"))
	e.Key(key("ctrl+v"))
	if got := e.doc().Buf.Text(); got != "one\none\ntwo\n" {
		t.Errorf("line paste: %q", got)
	}
	e.clip.(*fakeClip).text = "Z"
	e.Key(key("ctrl+v"))
	if got := e.doc().Buf.Text(); got != "one\none\nZtwo\n" {
		t.Errorf("system paste: %q", got)
	}
	e.Paste("a\r\nb")
	if got := e.doc().Buf.Text(); got != "one\none\nZa\nbtwo\n" {
		t.Errorf("terminal paste: %q", got)
	}
}

// TestFindAndJump: Ctrl+F takes the word at the cursor and finds as one
// types; Enter goes on, around the end; Ctrl+G goes to a line.
func TestFindAndJump(t *testing.T) {
	e, _, _ := testEditor(t, map[string]string{"f.txt": "alpha beta\nbeta\ngamma Beta\n"})
	e.Open(editpane.Request{Path: "f.txt"})
	e.Key(key("ctrl+right"))
	e.Key(key("ctrl+right")) // in "beta"
	e.Key(key("ctrl+f"))
	if e.find == nil || e.find.String() != "beta" {
		t.Fatalf("find term %v", e.find)
	}
	e.Key(key("enter"))
	if got := e.find.count(); got != "2 of 3" {
		t.Errorf("count %q", got)
	}
	e.Key(key("alt+c")) // match case
	if len(e.find.matches) != 2 {
		t.Errorf("case: %d matches", len(e.find.matches))
	}
	e.Key(key("esc"))
	if e.find != nil {
		t.Error("Esc left Find open")
	}
	e.Key(key("ctrl+g"))
	typeText(e, "3:7")
	e.Key(key("enter"))
	if c := e.doc().Buf.Cursor(); c != (textedit.Pos{Line: 2, Col: 6}) || e.jump != nil {
		t.Errorf("go to 3:7: %v", c)
	}
}

// TestFrameFits: every row is exactly as wide as the editor, whatever is
// shown over the text, and the cursor is on the text.
func TestFrameFits(t *testing.T) {
	long := strings.Repeat("wide 漢字 and\ttabs ", 20)
	e, _, _ := testEditor(t, map[string]string{"x.go": "package x\n" + long + "\n", "y.md": "# y\n", "a-very-long-file-name-that-fits-nowhere-at-all.txt": "z\n"})
	e.Open(editpane.Request{Path: "a-very-long-file-name-that-fits-nowhere-at-all.txt"})
	typeText(e, "q") // its question, at Ctrl+W, has a word wider than the box
	e.Open(editpane.Request{Path: "y.md"})
	for _, w := range []int{30, 61, 120} {
		e.Resize(w, 12)
		e.Open(editpane.Request{Path: "x.go", Line: 2, Col: 30})
		check := func(what string) {
			rows, cx, cy, show := e.Frame()
			for i, r := range rows {
				if got := cellwidth.String(sidebar.Plain(r)); got != w {
					t.Errorf("%s, %d wide: row %d is %d wide: %q", what, w, i, got, sidebar.Plain(r))
				}
			}
			if what == "text" && (!show || cy != e.lay.textY+1 || cx < e.lay.textX) {
				t.Errorf("%d wide: cursor at %d,%d shown %v", w, cx, cy, show)
			}
		}
		check("text")
		e.Key(key("ctrl+f"))
		typeText(e, "and")
		check("find")
		e.Key(key("esc"))
		typeText(e, "z")
		e.Key(key("ctrl+w"))
		check("dialog")
		e.Key(key("esc"))
		e.Key(key("ctrl+z"))
		if e.doc().Dirty() {
			t.Fatal("undo left edits")
		}
		e.Open(editpane.Request{Path: "a-very-long-file-name-that-fits-nowhere-at-all.txt"})
		e.Key(key("ctrl+w"))
		if e.ask == nil {
			t.Fatal("no question for the long name")
		}
		check("a long name's question")
		e.Key(key("esc"))
	}
}

// TestMouse: a click places the cursor, Shift+click selects, a double click
// takes a word, a drag selects; a click on a tab shows it, on its × closes
// it.
// TestWheelSideways (D183): Alt+wheel scrolls sideways as Shift+wheel and a
// sideways wheel do, six columns a notch; the plain wheel scrolls lines;
// with word wrap nothing is to the side and Alt+wheel scrolls no lines;
// over the tabs any wheel scrolls the tabs.
func TestWheelSideways(t *testing.T) {
	long := strings.Repeat("x", 400) + "\n"
	e, _, _ := testEditor(t, map[string]string{"a.txt": strings.Repeat(long, 80)})
	e.Open(editpane.Request{Path: "a.txt"})
	e.Frame()
	x, y := e.lay.textX+2, e.lay.textY+2
	d := e.doc()
	turn := func(m mouse) (left, top int) {
		m.x, m.y, m.button = x, y, 3
		e.Mouse(m)
		return d.Left, d.Top
	}
	if l, _ := turn(mouse{wheel: 1, alt: true}); l != 6 {
		t.Errorf("Alt+wheel: left %d", l)
	}
	if l, _ := turn(mouse{wheel: 1, shift: true}); l != 12 {
		t.Errorf("Shift+wheel: left %d", l)
	}
	if l, _ := turn(mouse{wheelX: 1}); l != 18 {
		t.Errorf("sideways wheel: left %d", l)
	}
	if l, _ := turn(mouse{wheel: -1, alt: true}); l != 12 {
		t.Errorf("Alt+wheel back: left %d", l)
	}
	if l, top := turn(mouse{wheel: 1}); l != 12 || top != 3 {
		t.Errorf("plain wheel: left %d, top %d", l, top)
	}
	e.wrap = true
	e.clampScroll(d)
	before := d.Top
	if l, top := turn(mouse{wheel: 1, alt: true}); l != 0 || top != before {
		t.Errorf("Alt+wheel with wrap: left %d, top %d → %d", l, before, top)
	}
	e.wrap = false
	tabs, left := e.tabLeft, d.Left
	e.Mouse(mouse{x: x, y: 0, button: 3, wheel: 1, alt: true})
	if e.tabLeft != tabs+8 || d.Left != left {
		t.Errorf("Alt+wheel over the tabs: tabs %d → %d, left %d → %d", tabs, e.tabLeft, left, d.Left)
	}
}

func TestMouse(t *testing.T) {
	e, _, _ := testEditor(t, map[string]string{"a.txt": "hello world\nsecond line\n", "b.txt": "b\n"})
	e.Open(editpane.Request{Path: "b.txt"})
	e.Open(editpane.Request{Path: "a.txt"})
	e.Frame()
	lay := e.lay
	click := func(x, y int, shift bool) {
		e.Mouse(mouse{x: x, y: y, shift: shift})
		e.Mouse(mouse{x: x, y: y, release: true})
	}
	click(lay.textX+6, lay.textY, false)
	if c := e.doc().Buf.Cursor(); c != (textedit.Pos{Col: 6}) {
		t.Errorf("click: %v", c)
	}
	e.click = clickState{} // not a double click
	click(lay.textX+3, lay.textY+1, true)
	if got := e.doc().Buf.Selected(); got != "world\nsec" {
		t.Errorf("shift+click selected %q", got)
	}
	e.click = clickState{}
	click(lay.textX+1, lay.textY, false)
	click(lay.textX+1, lay.textY, false)
	if got := e.doc().Buf.Selected(); got != "hello" {
		t.Errorf("double click selected %q", got)
	}
	e.click = clickState{}
	e.Mouse(mouse{x: lay.textX, y: lay.textY + 1})
	e.Mouse(mouse{x: lay.textX + 6, y: lay.textY + 1, motion: true})
	e.Mouse(mouse{x: lay.textX + 6, y: lay.textY + 1, release: true})
	if got := e.doc().Buf.Selected(); got != "second" {
		t.Errorf("drag selected %q", got)
	}
	e.Frame()
	first := e.tabHits[0]
	click(first.x0+1, 0, false)
	if filepath.Base(e.doc().Path) != "b.txt" {
		t.Errorf("tab click showed %s", e.doc().Path)
	}
	e.Frame()
	if c := e.tabHits[0].close; c < 0 {
		t.Fatal("the open tab has no ×")
	} else {
		e.click = clickState{}
		click(c, 0, false)
	}
	if len(e.docs) != 1 {
		t.Errorf("× did not close: %d tabs", len(e.docs))
	}
}

// TestTwoEditorsKeepTheirOwnEdits (D138): two editors of one file keep
// their unsaved edits apart; one saving drops only its own.
func TestTwoEditorsKeepTheirOwnEdits(t *testing.T) {
	e1, root, _ := testEditor(t, map[string]string{"s.txt": "base\n"})
	p := filepath.Join(root, "s.txt")
	e1.Open(editpane.Request{Path: p}) // this process: an editor that runs
	typeText(e1, "A")
	e1.Keep()
	e2 := New(root, nil, nil)
	e2.backups.pid = deadPID + 1
	e2.Resize(80, 20)
	e2.Open(editpane.Request{Path: p})
	if e2.doc().Dirty() {
		t.Fatal("the second editor took the first one's edits, which still runs")
	}
	typeText(e2, "B")
	e2.Keep()
	e2.Save()
	if _, err := os.Stat(e1.backups.file(p)); err != nil {
		t.Errorf("the first editor's edits went with the second's save: %v", err)
	}
	// Undone back to the file's text: nothing to keep.
	e1.Key(key("ctrl+z"))
	e1.Keep()
	if _, err := os.Stat(e1.backups.file(p)); err == nil {
		t.Error("edits undone are still kept")
	}
}

// TestSavingOverANewerFileAsks: edits given back that are older than the
// file, and a new file an agent made meanwhile, ask before saving over it;
// F3 on a tab that shows no text does nothing.
func TestSavingOverANewerFileAsks(t *testing.T) {
	e, root, _ := testEditor(t, map[string]string{"o.txt": "old\n"})
	p := filepath.Join(root, "o.txt")
	gone := New(root, nil, nil)
	gone.backups.pid = deadPID
	gone.Resize(80, 20)
	gone.Open(editpane.Request{Path: p})
	typeText(gone, "mine ")
	gone.Keep()
	touch(t, p, "newer\n", time.Now().Add(time.Hour))
	e.Open(editpane.Request{Path: p})
	if !e.doc().Changed || e.doc().Buf.Text() != "mine old\n" {
		t.Fatalf("given back: changed %v, %q", e.doc().Changed, e.doc().Buf.Text())
	}
	e.Key(key("ctrl+s"))
	if e.ask == nil {
		t.Fatal("saved older edits over a newer file without asking")
	}
	e.Key(key("esc"))
	n := filepath.Join(root, "made.txt")
	e.Open(editpane.Request{Path: n})
	typeText(e, "x")
	testutil.WriteFile(t, n, []byte("an agent's\n"))
	e.Save()
	if e.ask == nil {
		t.Error("saved over a file an agent made without asking")
	}
	e.Key(key("esc"))
	testutil.WriteFile(t, filepath.Join(root, "img.bin"), []byte("\x00\x01"))
	e.Open(editpane.Request{Path: "img.bin"})
	e.Key(key("f3"))
	e.Key(key("shift+f3"))
}

// TestSaveThroughALinkToNothing: a link whose target is not there yet
// stays a link; saving makes its target.
func TestSaveThroughALinkToNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links are Unix's here")
	}
	e, root, _ := testEditor(t, nil)
	link := filepath.Join(root, "NOTES.md")
	if err := os.Symlink("TARGET.md", link); err != nil {
		t.Fatal(err)
	}
	e.Open(editpane.Request{Path: link})
	typeText(e, "rules")
	e.Save()
	got, err := os.ReadFile(filepath.Join(root, "TARGET.md"))
	li, _ := os.Lstat(link)
	if err != nil || string(got) != "rules" || li.Mode()&os.ModeSymlink == 0 {
		t.Errorf("target %q %v, link kept %v", got, err, li.Mode()&os.ModeSymlink != 0)
	}
}

// TestColors (T131.2): code is drawn in its kinds' colors, and an edit
// that opens a block comment colors the lines below it too, until undone.
func TestColors(t *testing.T) {
	e, _, _ := testEditor(t, map[string]string{"c.go": "package c\n\nfunc f() {}\nvar x = 1\n", "n.txt": "func f\n"})
	e.Open(editpane.Request{Path: "c.go"})
	row := func(i int) string {
		rows, _, _, _ := e.Frame()
		return rows[e.lay.textY+i]
	}
	storage, comment := st.syn[syntax.Storage], st.syn[syntax.Comment]
	if !strings.Contains(row(2), storage+"func") || !strings.Contains(row(3), storage+"var") {
		t.Fatalf("func and var not colored: %q", row(2))
	}
	e.Key(key("down"))
	typeText(e, "/*")
	if !strings.Contains(row(2), comment+"func") || !strings.Contains(row(3), comment+"var") {
		t.Errorf("an open block comment does not color the lines below: %q", row(3))
	}
	e.Key(key("ctrl+z"))
	if !strings.Contains(row(3), storage+"var") {
		t.Errorf("undone, the comment still colors: %q", row(3))
	}
	e.Open(editpane.Request{Path: "n.txt"})
	if strings.Contains(row(0), storage) {
		t.Error("plain text colored")
	}
}

// TestEveryLanguageHasColors: each language the editor names is colored.
func TestEveryLanguageHasColors(t *testing.T) {
	for _, l := range langs {
		if l.lang.ID != "plaintext" && syntax.For(l.lang.ID) == nil {
			t.Errorf("%s (%s) has no colors", l.lang.Name, l.lang.ID)
		}
	}
}

// TestPairs (T131.3): brackets and quotes close as they are typed, a closer
// steps over the one there, Backspace deletes a pair, a selection is
// surrounded; not before a word, after one, in a string, or in plain text.
func TestPairs(t *testing.T) {
	e, _, _ := testEditor(t, map[string]string{"p.go": "x\n", "n.txt": "\n"})
	e.Open(editpane.Request{Path: "p.go"})
	b := e.doc().Buf
	line := func() string { return string(b.Line(b.Cursor().Line)) }
	typeText(e, "(")
	if line() != "(x" {
		t.Errorf("a bracket before a word closed: %q", line())
	}
	e.Key(key("end"))
	typeText(e, ` = f(y)`)
	if line() != "(x = f(y)" || b.Cursor().Col != 9 {
		t.Errorf("typed over the closer: %q at %d", line(), b.Cursor().Col)
	}
	typeText(e, ` + "a`)
	if line() != `(x = f(y) + "a"` {
		t.Errorf("a quote did not close: %q", line())
	}
	typeText(e, `"`)
	typeText(e, ` it's [`)
	if line() != `(x = f(y) + "a" it's []` {
		t.Errorf("after a quote's step and a word's quote: %q", line())
	}
	e.Key(key("backspace"))
	if line() != `(x = f(y) + "a" it's ` {
		t.Errorf("backspace left half of a pair: %q", line())
	}
	b.Select(textedit.Pos{Col: 1}, textedit.Pos{Col: 2})
	typeText(e, "[")
	if line() != `([x] = f(y) + "a" it's ` || b.Selected() != "x" {
		t.Errorf("a selection was not surrounded: %q, %q selected", line(), b.Selected())
	}
	e.Key(key("ctrl+end"))
	typeText(e, `s := "open `)
	typeText(e, `"`)
	if line() != `s := "open "` {
		t.Errorf("a quote closing a string got a pair: %q", line())
	}
	e.Open(editpane.Request{Path: "n.txt"})
	typeText(e, `("`)
	if got := string(e.doc().Buf.Line(0)); got != `("` {
		t.Errorf("plain text got pairs: %q", got)
	}
}

// TestLineKeys (T131.3): Ctrl+/ comments the line out and back, Alt+↓ and
// Alt+↑ move it, Shift+Alt+↓ copies it, Ctrl+Shift+K deletes it; each is
// one step to undo.
func TestLineKeys(t *testing.T) {
	const text = "a = 1\nb = 2\nc = 3\n"
	e, _, _ := testEditor(t, map[string]string{"l.py": text})
	e.Open(editpane.Request{Path: "l.py"})
	b := e.doc().Buf
	steps := []struct{ key, want string }{
		{"ctrl+/", "# a = 1\nb = 2\nc = 3\n"},
		{"ctrl+/", text},
		{"alt+down", "b = 2\na = 1\nc = 3\n"},
		{"alt+shift+down", "b = 2\na = 1\na = 1\nc = 3\n"},
		{"ctrl+shift+k", "b = 2\na = 1\nc = 3\n"},
		{"alt+up", "b = 2\nc = 3\na = 1\n"},
	}
	for _, s := range steps {
		e.Key(key(s.key))
		if got := b.Text(); got != s.want {
			t.Fatalf("%s: %q, want %q", s.key, got, s.want)
		}
	}
	for range steps {
		e.Key(key("ctrl+z"))
	}
	if b.Text() != text || e.doc().Dirty() {
		t.Errorf("undone: %q", b.Text())
	}
}

// TestReplace (T131.3): Ctrl+R opens Replace with the word at the cursor;
// Enter goes to a match, then replaces it and goes on; Alt+Enter replaces
// the rest as one step; a regular expression's groups go in with $1.
func TestReplace(t *testing.T) {
	e, _, _ := testEditor(t, map[string]string{"r.txt": "cat dog cat\ncat\n", "q.txt": "a@b c@d\n", "c.css": "a { width: 10; height: 20; }\n"})
	e.Open(editpane.Request{Path: "r.txt"})
	b := e.doc().Buf
	e.Key(key("ctrl+r"))
	f := e.find
	if f == nil || !f.replacing || f.String() != "cat" || !f.inWith {
		t.Fatalf("Replace: %+v", f)
	}
	typeText(e, "cow")
	e.Key(key("enter"))
	if b.Text() != "cat dog cat\ncat\n" || b.Selected() != "cat" {
		t.Fatalf("the first Enter replaced before going to a match: %q", b.Text())
	}
	e.Key(key("enter"))
	if b.Text() != "cow dog cat\ncat\n" || b.Cursor() != (textedit.Pos{Col: 11}) {
		t.Fatalf("Enter on a match: %q, cursor %v", b.Text(), b.Cursor())
	}
	rows, _, _, _ := e.Frame()
	if !strings.Contains(sidebar.Plain(rows[e.lay.textY+1]), "cow") {
		t.Errorf("no replacement row: %q", sidebar.Plain(rows[e.lay.textY+1]))
	}
	e.Key(key("alt+enter"))
	if b.Text() != "cow dog cow\ncow\n" || !strings.Contains(e.msg, "2") {
		t.Fatalf("Alt+Enter: %q, %q", b.Text(), e.msg)
	}
	e.Key(key("esc"))
	e.Key(key("ctrl+z"))
	if b.Text() != "cow dog cat\ncat\n" {
		t.Errorf("one undo of Replace All: %q", b.Text())
	}

	e.Open(editpane.Request{Path: "q.txt"})
	e.Key(key("ctrl+r"))
	e.Key(key("tab")) // to the query
	typeText(e, `(\w)@(\w)`)
	e.Key(key("alt+r"))
	e.Key(key("tab"))
	typeText(e, `$2@$1\t`)
	e.Key(key("alt+enter"))
	if got := e.doc().Buf.Text(); got != "b@a\t d@c\t\n" {
		t.Errorf("groups: %q", got)
	}
	e.Paste("x\r\ny") // a terminal's paste: one line in the field
	if got := e.find.with.String(); !strings.HasSuffix(got, "x y") {
		t.Errorf("pasted into the replacement: %q", got)
	}
	// VS Code's $1 before letters (Go would read a group "1px").
	e.Open(editpane.Request{Path: "c.css"})
	e.Key(key("ctrl+r"))
	e.Key(key("tab"))
	typeText(e, `(\d+);`)
	e.Key(key("tab"))
	typeText(e, "$1px;")
	e.Key(key("alt+enter"))
	if got := e.doc().Buf.Text(); got != "a { width: 10px; height: 20px; }\n" {
		t.Errorf("$1px: %q", got)
	}
}

// TestMenus (T131.3): a right-click on a tab opens its menu: Copy Relative
// Path, Close Others (asking for a tab with edits), Reveal in Files; one in
// the text opens the text's; Esc and a press outside close a menu; Shift+F10
// opens it at the cursor.
func TestMenus(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"a.go": "a\n", "b.go": "b\n", "c.go": "c\n"})
	for _, n := range []string{"a.go", "b.go", "c.go"} {
		e.Open(editpane.Request{Path: n})
	}
	e.Show(0)
	typeText(e, "x")
	rightClickTab := func(i int) {
		t.Helper()
		e.Frame()
		e.Mouse(mouse{x: e.tabHits[i].x0 + 1, y: 0, button: 2})
		e.Mouse(mouse{x: e.tabHits[i].x0 + 1, y: 0, button: 2, release: true})
		if e.menu == nil {
			t.Fatal("no tab menu")
		}
	}
	choose := func(label string) {
		t.Helper()
		e.Frame()
		for i, it := range e.menu.items {
			if it.label == i18n.T(label) {
				y := e.menu.y + 1 + i
				e.Mouse(mouse{x: e.menu.x + 2, y: y, motion: true, button: 3})
				if e.menu.sel != i {
					t.Errorf("the pointer did not mark %s", label)
				}
				e.Mouse(mouse{x: e.menu.x + 2, y: y})
				return
			}
		}
		t.Fatalf("no %s in the menu", label)
	}
	rightClickTab(1)
	choose("editor.menu_copy_rel")
	if e.menu != nil || h.buffer != "b.go" {
		t.Errorf("Copy Relative Path: %q", h.buffer)
	}
	rightClickTab(1)
	choose("editor.menu_close_others")
	if e.ask == nil || len(e.docs) != 3 {
		t.Fatalf("Close Others did not ask first: %d tabs, asked %v", len(e.docs), e.ask != nil)
	}
	e.Key(key("n")) // Don't Save
	if len(e.docs) != 1 || filepath.Base(e.doc().Path) != "b.go" {
		t.Fatalf("after Close Others: %d tabs, %s", len(e.docs), e.doc().Path)
	}
	rightClickTab(0)
	choose("editor.menu_reveal")
	if len(h.inFiles) != 1 || h.inFiles[0] != filepath.Join(root, "b.go") {
		t.Errorf("Reveal in Files: %v", h.inFiles)
	}

	e.Key(key("ctrl+f")) // Find has the focus: the text's menu acts on the text
	e.Mouse(mouse{x: e.lay.textX, y: e.lay.textY, button: 2})
	if e.menu == nil || e.find.focused {
		t.Fatal("no text menu, or Find kept the focus")
	}
	choose("editor.menu_copy")
	if strings.TrimSpace(h.buffer) != "b" {
		t.Errorf("Copy from the menu: %q", h.buffer)
	}
	e.Key(key("esc"))
	e.Mouse(mouse{x: e.lay.textX, y: e.lay.textY, button: 2})
	if e.menu == nil {
		t.Fatal("no text menu")
	}
	e.Key(key("esc"))
	e.Mouse(mouse{x: e.lay.textX, y: e.lay.textY, button: 2})
	e.Mouse(mouse{x: e.w - 1, y: e.lay.statusY})
	if e.menu != nil {
		t.Error("a press outside left the menu")
	}
	e.Key(key("shift+f10"))
	if e.menu == nil {
		t.Fatal("Shift+F10 opened no menu")
	}
	rows, _, _, _ := e.Frame()
	for i, r := range rows {
		if got := cellwidth.String(sidebar.Plain(r)); got != e.w {
			t.Errorf("row %d is %d wide with the menu", i, got)
		}
	}
	e.Key(key("end"))
	e.Key(key("enter"))
	if got := string(e.doc().Buf.Line(0)); got != "// b" {
		t.Errorf("Toggle Line Comment from the menu: %q", got)
	}
}

// TestWordWrap (T131.3): Alt+Z wraps long lines after a blank, the line's
// number on its first row only; ↓ goes by rows; a click on a row places
// the cursor in it; every row fits.
func TestWordWrap(t *testing.T) {
	for _, c := range []struct {
		line string
		w    int
		want []int
	}{
		{"hello world foo", 6, []int{0, 6, 12}},
		{"abcdefghij", 4, []int{0, 4, 8}},
		{"\tab", 4, []int{0, 1}},
		{"short", 10, []int{0}},
	} {
		if got, _ := segments([]rune(c.line), c.w, 4); !slices.Equal(got, c.want) {
			t.Errorf("segments(%q, %d) = %v, want %v", c.line, c.w, got, c.want)
		}
	}
	long := strings.Repeat("lorem ipsum dolor ", 6)
	e, _, _ := testEditor(t, map[string]string{"w.txt": long + "\nnext\n"})
	e.Resize(40, 12)
	e.Open(editpane.Request{Path: "w.txt"})
	e.Key(key("alt+z"))
	d := e.doc()
	segs := e.segs(d, 0)
	if len(segs) < 3 {
		t.Fatalf("no wrap: %v", segs)
	}
	rows, _, _, _ := e.Frame()
	lay := e.lay
	runes := []rune(long)
	for i := range segs {
		r := sidebar.Plain(rows[lay.textY+i])
		if got := cellwidth.String(r); got != e.w {
			t.Errorf("row %d is %d wide", i, got)
		}
		to := len(runes)
		if i+1 < len(segs) {
			to = segs[i+1]
		}
		text := strings.TrimRight(string([]rune(r)[lay.textX:lay.textX+lay.textW]), " ")
		if want := strings.TrimRight(string(runes[segs[i]:to]), " "); text != want {
			t.Errorf("row %d: %q, want %q", i, text, want)
		}
		if num := strings.TrimSpace(string([]rune(r)[:lay.textX])); (i == 0) != (num == "1") {
			t.Errorf("row %d's number: %q", i, num)
		}
	}
	if r := sidebar.Plain(rows[lay.textY+len(segs)]); !strings.Contains(r, "next") {
		t.Errorf("the next line is not after the rows: %q", r)
	}
	e.Key(key("down"))
	if c := d.Buf.Cursor(); c != (textedit.Pos{Col: segs[1]}) {
		t.Errorf("↓ by a row: %v", c)
	}
	if _, cy, show := e.cursorAt(d); !show || cy != lay.textY+1 {
		t.Errorf("cursor on row %d, shown %v", cy, show)
	}
	e.Mouse(mouse{x: lay.textX + 2, y: lay.textY + 2})
	if c := d.Buf.Cursor(); c != (textedit.Pos{Col: segs[2] + 2}) {
		t.Errorf("a click on the third row: %v", c)
	}
	e.Key(key("up"))
	e.Key(key("ctrl+g"))
	typeText(e, "1")
	e.Key(key("enter"))
	e.Key(key("down"))
	if c := d.Buf.Cursor(); c != (textedit.Pos{Col: segs[1]}) {
		t.Errorf("↓ after Go to Line kept the column from before: %v", c)
	}
	e.Key(key("alt+z"))
	if e.wrap || len(e.segs(d, 0)) != 1 {
		t.Error("Alt+Z did not turn it off")
	}
}

// TestGutter (T131.3): the lines that differ from the staged text are
// marked as added, changed, or where lines were removed; the diff is a
// way from one text to the other; a file not staged has no marks.
func TestGutter(t *testing.T) {
	base := []string{"a", "b", "c", "d", "e", "f"}
	if got, want := lineMarks(base, textedit.New("a\nB\nc\nd\nX\ne")), []byte{0, gitChanged, 0, 0, gitAdded, gitRemoved}; !slices.Equal(got, want) {
		t.Errorf("marks %v, want %v", got, want)
	}
	if got := lineMarks([]string{"x", "a"}, textedit.New("a")); !slices.Equal(got, []byte{gitRemovedAbove}) {
		t.Errorf("removed at the top: %v", got)
	}
	if got := lineMarks(base, textedit.New("a\nb\nc\nd\ne\nf")); !slices.Equal(got, make([]byte, 6)) {
		t.Errorf("the same text marked: %v", got)
	}
	// Each diff of random texts turns one into the other.
	rnd := rand.New(rand.NewPCG(1, 2))
	for n := 0; n < 300; n++ {
		a, b := make([]int, rnd.IntN(12)), make([]int, rnd.IntN(12))
		for i := range a {
			a[i] = rnd.IntN(4)
		}
		for i := range b {
			b[i] = rnd.IntN(4)
		}
		hs, ok := diffLines(a, b, maxEdits)
		if !ok {
			t.Fatal("no diff")
		}
		var out []int
		ai := 0
		for _, h := range hs {
			out = append(append(out, a[ai:h.as]...), b[h.bs:h.bs+h.bl]...)
			ai = h.as + h.al
		}
		if out = append(out, a[ai:]...); !slices.Equal(out, b) {
			t.Fatalf("%v → %v: hunks %+v make %v", a, b, hs, out)
		}
	}

	e, _, _ := testEditor(t, map[string]string{"g.go": "one\ntwo\n", "n.go": "new\n"})
	e.syncGit = true
	e.staged = func(path string) (string, bool) {
		if filepath.Base(path) == "g.go" {
			return "one\ntwo\n", true
		}
		return "", false
	}
	e.Open(editpane.Request{Path: "g.go"})
	if !e.Tick() || e.doc().git.base == nil {
		t.Fatal("the staged text did not come")
	}
	mark := func(line int) string {
		rows, _, _, _ := e.Frame()
		r := []rune(sidebar.Plain(rows[e.lay.textY+line]))
		return string(r[e.lay.textX-2])
	}
	if mark(0) != " " {
		t.Errorf("a mark before an edit: %q", mark(0))
	}
	typeText(e, "x")
	rows, _, _, _ := e.Frame()
	if mark(0) != "▎" || !strings.Contains(rows[e.lay.textY], st.gitChanged+"▎") {
		t.Errorf("an edited line is not marked changed: %q", sidebar.Plain(rows[e.lay.textY]))
	}
	e.Open(editpane.Request{Path: "n.go"})
	e.Tick()
	typeText(e, "x")
	if mark(0) != " " {
		t.Error("a file not staged has marks")
	}
}

// TestTabsRecorded (T131.3): the editor records its tabs on the pane when
// they change: each file with its cursor, the one shown.
func TestTabsRecorded(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"a.go": "1\n2\n3\n", "b.go": "b\n"})
	e.Open(editpane.Request{Path: "a.go", Line: 3})
	e.Open(editpane.Request{Path: "b.go", Preview: true})
	e.recordTabs()
	e.recordTabs()
	want := editpane.Tabs{Active: 1, Files: []editpane.TabFile{
		{Path: filepath.Join(root, "a.go"), Line: 3, Col: 1},
		{Path: filepath.Join(root, "b.go"), Line: 1, Col: 1, Preview: true},
	}}
	if len(h.tabs) != 1 || h.tabs[0].String() != want.String() {
		t.Fatalf("recorded %+v", h.tabs)
	}
	e.Show(0)
	e.recordTabs()
	if len(h.tabs) != 2 || h.tabs[1].Active != 0 {
		t.Errorf("a tab shown was not recorded: %+v", h.tabs)
	}
}

// TestPublishForOpenFiles (D142): what OPEN FILES shows is recorded at
// once, with the edits, and only when it changed (not when the cursor
// moves).
func TestPublishForOpenFiles(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"a.go": "1\n2\n", "b.go": "b\n"})
	e.Open(editpane.Request{Path: "a.go"})
	e.Open(editpane.Request{Path: "b.go", Preview: true})
	e.publish()
	e.publish()
	if len(h.published) != 1 || len(h.published[0].Files) != 2 || !h.published[0].Files[1].Preview {
		t.Fatalf("published %+v", h.published)
	}
	e.Key(key("down"))
	e.publish()
	if len(h.published) != 1 {
		t.Errorf("a cursor's move woke the sidebars: %d", len(h.published))
	}
	typeText(e, "x")
	e.publish()
	if len(h.published) != 2 {
		t.Fatalf("an edit was not published: %d", len(h.published))
	}
	if f := h.published[1].Files[1]; !f.Dirty || f.Preview || f.Path != filepath.Join(root, "b.go") {
		t.Errorf("the edited file: %+v", f)
	}
	e.Save()
	e.publish()
	if len(h.published) != 3 || h.published[2].Files[1].Dirty {
		t.Errorf("a save was not published: %+v", h.published)
	}
}

// TestOperationsFromOpenFiles (D142): OPEN FILES closes and saves through
// the requests; one that has to ask brings the editor into sight, and one
// that comes while it asks waits.
func TestOperationsFromOpenFiles(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"a.go": "a\n", "b.go": "b\n", "c.go": "c\n", "d.go": "d\n"})
	abs := func(n string) string { return filepath.Join(root, n) }
	for _, n := range []string{"a.go", "b.go", "c.go", "d.go"} {
		e.Open(editpane.Request{Path: n})
	}
	e.Show(1)
	typeText(e, "edit ")
	e.Do(editpane.Request{Op: editpane.OpClose, Path: abs("a.go")})
	if len(e.docs) != 3 || e.ask != nil || h.raised != 0 {
		t.Fatalf("closing a saved file: %d tabs, asked %v, raised %d", len(e.docs), e.ask != nil, h.raised)
	}
	e.Do(editpane.Request{Op: editpane.OpClose, Path: abs("b.go")})
	if e.ask == nil || h.raised != 1 {
		t.Fatalf("closing a file with edits: asked %v, raised %d", e.ask != nil, h.raised)
	}
	e.Do(editpane.Request{Op: editpane.OpCloseAll})
	if len(e.docs) != 3 || h.raised != 2 {
		t.Fatalf("an operation while asking was not held: %d tabs, raised %d", len(e.docs), h.raised)
	}
	e.Key(key("esc")) // Cancel
	e.Do(editpane.Request{Op: editpane.OpCloseSaved})
	if len(e.docs) != 1 || filepath.Base(e.doc().Path) != "b.go" {
		t.Fatalf("Close Saved left %d tabs", len(e.docs))
	}
	for _, n := range []string{"c.go", "d.go"} {
		e.Open(editpane.Request{Path: n})
		typeText(e, n+" ")
	}
	touch(t, abs("d.go"), "an agent's\n", time.Now().Add(time.Hour))
	e.Do(editpane.Request{Op: editpane.OpSaveAll})
	for n, want := range map[string]string{"b.go": "edit b\n", "c.go": "c.go c\n", "d.go": "an agent's\n"} {
		if got, _ := os.ReadFile(abs(n)); string(got) != want {
			t.Errorf("Save All: %s is %q", n, got)
		}
	}
	if e.ask == nil || filepath.Base(e.doc().Path) != "d.go" || h.raised != 3 {
		t.Fatalf("Save All over a newer file: asked %v, shown %s, raised %d", e.ask != nil, e.doc().Path, h.raised)
	}
	e.Key(key("esc"))
	e.Do(editpane.Request{Op: editpane.OpCloseOthers, Path: abs("c.go")})
	if e.ask == nil || filepath.Base(e.doc().Path) != "d.go" {
		t.Fatalf("Close Others with edits did not ask: %d tabs", len(e.docs))
	}
	e.Key(key("n")) // Don't Save d.go
	if len(e.docs) != 1 || filepath.Base(e.doc().Path) != "c.go" {
		t.Fatalf("Close Others left %d tabs", len(e.docs))
	}
	e.Do(editpane.Request{Op: editpane.OpCloseAll})
	if !e.Done() {
		t.Error("Close All left tabs")
	}
}

// TestTabDrag (D144): a tab dragged along the strip takes the place where
// the pointer would be over it, so a wide tab and a narrow one do not swap
// back and forth; past the strip's ‹ › it moves on a place; the tab shown
// stays the one shown; Ctrl+Shift+PgUp / PgDn move it a place; the order
// is what OPEN FILES is told.
func TestTabDrag(t *testing.T) {
	e, _, h := testEditor(t, map[string]string{"a.go": "a\n", "a-much-longer-name.go": "b\n", "c.go": "c\n"})
	for _, n := range []string{"a.go", "a-much-longer-name.go", "c.go"} {
		e.Open(editpane.Request{Path: n})
	}
	names := func() string {
		var out []string
		for _, d := range e.docs {
			out = append(out, filepath.Base(d.Path))
		}
		return strings.Join(out, " ")
	}
	at := func(i int) (int, int) { // tab i's first and last columns
		e.Frame()
		for _, hit := range e.tabHits {
			if hit.i == i {
				return hit.x0, hit.x1 - 1
			}
		}
		t.Fatalf("no tab %d", i)
		return 0, 0
	}
	x0, _ := at(0)
	e.Mouse(mouse{x: x0 + 1, y: 0})
	_, end := at(2)
	e.Mouse(mouse{x: end, y: 0, motion: true})
	e.Frame()
	if got := names(); got != "a-much-longer-name.go c.go a.go" || filepath.Base(e.doc().Path) != "a.go" {
		t.Fatalf("dragged to the end: %s, shown %s", got, e.doc().Path)
	}
	// The wide tab dragged a little onto the narrow one before it: it
	// moves once the pointer is where it would be, and stays.
	e.Mouse(mouse{x: end, y: 0, release: true})
	e.click = clickState{}
	x0, x1 := at(0)
	e.Mouse(mouse{x: x1, y: 0})
	_, c1 := at(1)
	for _, x := range []int{c1, c1 - 1, c1, c1 - 1} {
		e.Mouse(mouse{x: x, y: 0, motion: true})
		e.Frame()
	}
	if got := names(); got != "c.go a-much-longer-name.go a.go" {
		t.Errorf("the wide tab over the narrow one: %s", got)
	}
	e.Mouse(mouse{x: c1, y: 0, release: true})
	_ = x0

	e.Key(key("ctrl+shift+pgdown"))
	e.Key(key("ctrl+shift+pgdown"))
	if got := names(); got != "c.go a.go a-much-longer-name.go" || filepath.Base(e.doc().Path) != "a-much-longer-name.go" {
		t.Errorf("Move Editor Right: %s", got)
	}
	e.Key(key("ctrl+shift+pgup"))
	if got := names(); got != "c.go a-much-longer-name.go a.go" {
		t.Errorf("Move Editor Left: %s", got)
	}
	e.publish()
	if p := h.published[len(h.published)-1]; filepath.Base(p.Files[0].Path) != "c.go" || p.Active != 1 {
		t.Errorf("published %+v", p)
	}
	// The narrow a.go dragged onto the wide tab's end does not swap (the
	// pointer would not be over it); on its start it does, once.
	e.click = clickState{}
	ax, _ := at(2)
	e.Mouse(mouse{x: ax + 1, y: 0})
	w0, w1 := at(1)
	e.Mouse(mouse{x: w1, y: 0, motion: true})
	e.Frame()
	if got := names(); got != "c.go a-much-longer-name.go a.go" {
		t.Errorf("a narrow tab over a wide one's end: %s", got)
	}
	e.Mouse(mouse{x: w0 + 1, y: 0, motion: true})
	e.Frame()
	e.Mouse(mouse{x: w0 + 2, y: 0, motion: true})
	if got := names(); got != "c.go a.go a-much-longer-name.go" {
		t.Errorf("a narrow tab over a wide one's start: %s", got)
	}
	e.Mouse(mouse{x: w0 + 2, y: 0, release: true})

	// Reports that come before the next frame: the widths follow the move.
	e.click = clickState{}
	cx, _ := at(0)
	e.Mouse(mouse{x: cx + 1, y: 0})
	_, last := at(2)
	e.Mouse(mouse{x: last, y: 0, motion: true})
	e.Mouse(mouse{x: last - 1, y: 0, motion: true})
	e.Mouse(mouse{x: last, y: 0, release: true})
	if got := names(); got != "a.go a-much-longer-name.go c.go" {
		t.Errorf("two reports in one frame: %s", got)
	}
	e.Key(key("ctrl+shift+pgup"))
	e.Key(key("ctrl+shift+pgup"))

	// More tabs than fit: past ‹ the tab moves a place to the left.
	e.Resize(30, 10)
	e.Show(2)
	e.Frame()
	if e.tabOff != 1 {
		t.Fatalf("the tabs fit in 30 columns: %v", e.tabW)
	}
	x0, _ = at(2)
	e.click = clickState{}
	e.Mouse(mouse{x: max(x0, 1) + 1, y: 0})
	e.Mouse(mouse{x: 0, y: 0, motion: true})
	if got := names(); got != "c.go a-much-longer-name.go a.go" {
		t.Errorf("past ‹: %s", got)
	}
}

// TestDragTabOut (D144): a tab dragged off the strip asks the engine once
// to follow it out of the pane; over the editor the zone where it would go
// is drawn (a side's half, or the whole editor); a release on a side moves
// the file into a new editor there, its unsaved edits handed over and its
// tab here closed without asking; on the centre nothing moves; the drop
// the engine reports moves it too, and ends the drag in any case.
func TestDragTabOut(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"a.go": "a\n", "b.go": "b\n", "c.go": "c\n"})
	for _, n := range []string{"a.go", "b.go", "c.go"} {
		e.Open(editpane.Request{Path: n})
	}
	e.Frame()
	tabAt := func(name string) int {
		for _, hit := range e.tabHits {
			if filepath.Base(e.docs[hit.i].Path) == name {
				return hit.x0 + 1
			}
		}
		t.Fatalf("no tab %s", name)
		return 0
	}
	press := func(name string) {
		e.click = clickState{}
		e.Mouse(mouse{x: tabAt(name), y: 0})
	}
	press("b.go")
	typeText(e, "edited ")
	press("b.go")
	e.Mouse(mouse{x: 40, y: 10, motion: true})
	e.Mouse(mouse{x: 41, y: 10, motion: true})
	if len(h.dragged) != 1 || h.dragged[0] != filepath.Join(root, "b.go") {
		t.Fatalf("the engine asked %v, want b.go once", h.dragged)
	}
	if e.dropZone.side != "centre" {
		t.Errorf("the middle's zone: %+v", e.dropZone)
	}
	e.Mouse(mouse{x: 78, y: 10, motion: true})
	rows, _, _, _ := e.Frame()
	if e.dropZone.side != "right" || e.dropZone.x != 40 || e.dropZone.w != 40 || !strings.Contains(rows[10], st.selBg) {
		t.Fatalf("the right side's zone: %+v", e.dropZone)
	}
	e.Mouse(mouse{x: 78, y: 10, release: true})
	if len(h.moved) != 1 || h.moved[0] != filepath.Join(root, "b.go")+"  right" || e.tabOf(filepath.Join(root, "b.go")) >= 0 || e.ask != nil {
		t.Fatalf("moved %v, %d tabs, asked %v", h.moved, len(e.docs), e.ask != nil)
	}
	other := New(root, nil, nil) // the editor it went to: the edits come back
	other.Resize(80, 20)
	other.Open(editpane.Request{Path: "b.go"})
	if got := other.doc().Buf.Text(); got != "edited b\n" || !other.doc().Dirty() {
		t.Errorf("handed over: %q dirty %v", got, other.doc().Dirty())
	}

	// The centre moves nothing; the engine's drop on another editor does.
	press("c.go")
	e.Mouse(mouse{x: 40, y: 10, motion: true})
	e.Mouse(mouse{x: 40, y: 10, release: true})
	if len(h.moved) != 1 || e.tabOf(filepath.Join(root, "c.go")) < 0 {
		t.Fatalf("a release on the centre moved: %v", h.moved)
	}
	press("c.go")
	e.Mouse(mouse{x: 40, y: 25, motion: true}) // out of the pane: the engine's from here
	e.Do(editpane.Request{Op: editpane.OpDrop, Path: filepath.Join(root, "c.go"), Target: "%9", Side: "centre"})
	if e.drag != dragNone || len(h.moved) != 2 || h.moved[1] != filepath.Join(root, "c.go")+" %9 centre" || e.tabOf(filepath.Join(root, "c.go")) >= 0 {
		t.Fatalf("the engine's drop: drag %d, moved %v", e.drag, h.moved)
	}
	// A drop on nothing only ends the drag; one the engine would not
	// follow leaves the drag inside the pane.
	press("a.go")
	h.noDrag = true
	e.Mouse(mouse{x: 40, y: 10, motion: true})
	e.Do(editpane.Request{Op: editpane.OpDrop, Path: filepath.Join(root, "a.go")})
	if e.drag != dragNone || len(h.moved) != 2 || len(e.docs) != 1 {
		t.Errorf("a drop on nothing: drag %d, moved %v, %d tabs", e.drag, h.moved, len(e.docs))
	}
	// A move that fails keeps the tab and its edits.
	e.Open(editpane.Request{Path: "b.go"})
	typeText(e, "again ")
	h.moveErr = errors.New("gone")
	e.moveOut(e.doc(), "%9", "left", 0)
	if d := e.doc(); filepath.Base(d.Path) != "b.go" || !d.Dirty() || e.msg == "" {
		t.Errorf("a failed move: %s dirty %v, %q", d.Path, d.Dirty(), e.msg)
	}
	// Edits with nowhere to go: no move, the tab keeps them.
	h.moveErr = nil
	moves := len(h.moved)
	e.backups.dir = filepath.Join(root, "a.go", "no") // under a file: nothing can be written
	e.msg = ""
	e.moveOut(e.doc(), "%9", "left", 0)
	if d := e.doc(); len(h.moved) != moves || filepath.Base(d.Path) != "b.go" || !d.Dirty() || e.msg == "" {
		t.Errorf("a hand-over that failed moved: %v, dirty %v, %q", h.moved[moves:], d.Dirty(), e.msg)
	}
}

// TestDragLeftovers (D144): what a drag out of the pane left (the engine
// following it, its zone) goes with the next press, so a click on a tab
// splits nothing; a drop reported late for another file does not end a
// drag begun since.
func TestDragLeftovers(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"a.go": "a\n", "b.go": "b\n"})
	e.Open(editpane.Request{Path: "a.go"})
	e.Open(editpane.Request{Path: "b.go"})
	e.Frame()
	x := e.tabHits[1].x0 + 1
	e.Mouse(mouse{x: x, y: 0})
	e.Mouse(mouse{x: 70, y: 10, motion: true}) // out by the right: the engine's from here
	e.click = clickState{}
	e.Mouse(mouse{x: e.tabHits[0].x0 + 1, y: 0}) // a click on a tab before the drop came
	e.Mouse(mouse{x: e.tabHits[0].x0 + 1, y: 0, release: true})
	if len(h.moved) != 0 || len(e.docs) != 2 {
		t.Fatalf("a click after a drag out moved %v", h.moved)
	}
	e.click = clickState{}
	e.Mouse(mouse{x: e.tabHits[0].x0 + 1, y: 0})
	e.Mouse(mouse{x: 40, y: 10, motion: true})
	e.Do(editpane.Request{Op: editpane.OpDrop, Path: filepath.Join(root, "b.go")})
	if e.drag != dragTab || filepath.Base(e.dragDoc.Path) != "a.go" {
		t.Errorf("a late drop of b.go ended a.go's drag: %d", e.drag)
	}
	// Leaving by an edge shows no zone of its own.
	e.Mouse(mouse{x: 79, y: 10, motion: true})
	if e.dropZone.side != "" {
		t.Errorf("a zone at the edge: %+v", e.dropZone)
	}
}

// TestMovedIntoAnOpenTab (D144): a file moved into an editor that has it
// open without edits takes the moved edits; one with its own keeps them.
func TestMovedIntoAnOpenTab(t *testing.T) {
	e, root, _ := testEditor(t, map[string]string{"m.go": "m\n"})
	e.Open(editpane.Request{Path: "m.go"})
	src := New(root, nil, nil)
	src.Resize(80, 20)
	src.Open(editpane.Request{Path: "m.go"})
	typeText(src, "moved ")
	src.backups.handOver(src.doc())
	e.Open(editpane.Request{Path: filepath.Join(root, "m.go"), Moved: true})
	if got := e.doc().Buf.Text(); got != "moved m\n" {
		t.Errorf("an open tab without edits: %q", got)
	}
	typeText(e, "mine ")
	src.backups.handOver(src.doc())
	e.Open(editpane.Request{Path: filepath.Join(root, "m.go"), Moved: true})
	if got := e.doc().Buf.Text(); got != "mine moved m\n" {
		t.Errorf("an open tab with its own edits: %q", got)
	}
}

// TestDropOnTheStrip (D152): a file dropped on the tab strip goes where it
// was dropped: before the tab under the pointer, after it on its right half,
// last past the tabs; a tab the editor has of the file moves there.
func TestDropOnTheStrip(t *testing.T) {
	e, root, _ := testEditor(t, map[string]string{"a.go": "a\n", "b.go": "b\n", "c.go": "c\n", "d.go": "d\n", "e.go": "e\n"})
	names := func() string {
		var n []string
		for _, d := range e.docs {
			n = append(n, filepath.Base(d.Path))
		}
		return strings.Join(n, " ")
	}
	for _, f := range []string{"a.go", "b.go", "c.go"} {
		e.Open(editpane.Request{Path: f})
	}
	e.Show(0)
	e.Frame()
	b := e.tabHits[1]
	e.Open(editpane.Request{Path: filepath.Join(root, "d.go"), Moved: true, At: b.x0 + 1})
	if got := names(); got != "a.go d.go b.go c.go" || filepath.Base(e.doc().Path) != "d.go" {
		t.Errorf("on b's left half: %s, shown %s", got, e.doc().Path)
	}
	e.Frame()
	b = e.tabHits[2]
	e.Open(editpane.Request{Path: filepath.Join(root, "e.go"), At: b.x1})
	if got := names(); got != "a.go d.go b.go e.go c.go" {
		t.Errorf("on b's right half: %s", got)
	}
	e.Frame()
	e.Open(editpane.Request{Path: filepath.Join(root, "a.go"), Moved: true, At: e.tabHits[len(e.tabHits)-1].x1 + 5})
	if got := names(); got != "d.go b.go e.go c.go a.go" || filepath.Base(e.doc().Path) != "a.go" {
		t.Errorf("an open tab dropped past the tabs: %s, shown %s", got, e.doc().Path)
	}
}

// TestDropOnTheTabBar (D152): the engine's drop of a dragged tab on the tab
// bar moves the file there, on a tab or outside them (no pane), and the
// column dropped on in another editor's strip goes with a move to its
// centre.
func TestDropOnTheTabBar(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"a.go": "a\n", "b.go": "b\n", "c.go": "c\n"})
	for _, f := range []string{"a.go", "b.go", "c.go"} {
		e.Open(editpane.Request{Path: f})
	}
	e.Do(editpane.Request{Op: editpane.OpDrop, Path: filepath.Join(root, "a.go"), Target: "%4", Side: editpane.SideWindow})
	e.Do(editpane.Request{Op: editpane.OpDrop, Path: filepath.Join(root, "b.go"), Side: editpane.SideNew})
	e.Do(editpane.Request{Op: editpane.OpDrop, Path: filepath.Join(root, "c.go"), Target: "%9", Side: "centre", At: 12})
	want := []string{filepath.Join(root, "a.go") + " %4 window", filepath.Join(root, "b.go") + "  new", filepath.Join(root, "c.go") + " %9 centre"}
	if strings.Join(h.moved, "|") != strings.Join(want, "|") || len(h.movedAt) != 3 || h.movedAt[2] != 12 || !e.Done() {
		t.Errorf("moved %q at %v, done %v", h.moved, h.movedAt, e.Done())
	}
}

// TestNamesTheFileOnce (T163.1, D185): in a pane the editor draws no path
// row (its text starts under its tabs) and its border label is where the
// file is, set once per change (another tab, another width), never the
// file's name; in a popup (no host) the row shows the same place, without
// the file's name.
func TestNamesTheFileOnce(t *testing.T) {
	e, root, h := testEditor(t, map[string]string{"internal/editview/render.go": "a\n", "cmd/main.go": "b\n"})
	project := filepath.Base(root)
	e.Open(editpane.Request{Path: filepath.Join(root, "internal", "editview", "render.go")})
	e.Open(editpane.Request{Path: filepath.Join(root, "cmd", "main.go")})
	rows, _, _, _ := e.Frame()
	if e.lay.crumbY != -1 || e.lay.textY != 1 {
		t.Errorf("in a pane: crumb row %d, text from %d", e.lay.crumbY, e.lay.textY)
	}
	if strings.Contains(sidebar.Plain(rows[1]), "›") {
		t.Errorf("a path row in a pane: %q", sidebar.Plain(rows[1]))
	}
	e.syncLabel()
	e.syncLabel() // no change: no second call
	if want := project + " › cmd"; len(h.labels) != 1 || h.labels[0] != want {
		t.Fatalf("labels %q, want [%q]", h.labels, want)
	}
	e.Show(0)
	e.syncLabel()
	if want := project + " › internal › editview"; len(h.labels) != 2 || h.labels[1] != want {
		t.Fatalf("another tab: labels %q, want %q last", h.labels, want)
	}
	e.Resize(22, 20)
	e.syncLabel()
	if got := h.labels[len(h.labels)-1]; len(h.labels) != 3 || got != "… › editview" {
		t.Fatalf("narrower: labels %q", h.labels)
	}
	for _, l := range h.labels {
		if strings.Contains(l, ".go") {
			t.Errorf("the label names the file: %q", l)
		}
	}

	// A popup: the path row, the same place, no file name.
	p := New(root, nil, &fakeClip{})
	p.Icons = sidebar.IconsEmoji
	p.Resize(80, 20)
	p.Open(editpane.Request{Path: filepath.Join(root, "internal", "editview", "render.go")})
	rows, _, _, _ = p.Frame()
	if p.lay.crumbY != 1 || p.lay.textY != 2 {
		t.Fatalf("in a popup: crumb row %d, text from %d", p.lay.crumbY, p.lay.textY)
	}
	if row := sidebar.Plain(rows[1]); !strings.Contains(row, project+" › internal › editview") || strings.Contains(row, "render.go") {
		t.Errorf("popup's path row %q", row)
	}
	if w := cellwidth.String(sidebar.Plain(rows[1])); w != 80 {
		t.Errorf("popup's path row is %d wide", w)
	}
	p.syncLabel() // no host: nothing to set
}
