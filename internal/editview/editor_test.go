package editview

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/cellwidth"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/syntax"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// fakeHost records what the editor asks of the engine.
type fakeHost struct {
	reqs     []editpane.Request
	revealed []string
	buffer   string
}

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
