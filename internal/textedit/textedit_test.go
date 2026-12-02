package textedit

import (
	"strings"
	"testing"
)

// show is the text with | at the cursor and ^ at the anchor (when they
// differ).
func show(b *Buffer) string {
	var sb strings.Builder
	for i := 0; i < b.Lines(); i++ {
		if i > 0 {
			sb.WriteByte('\n')
		}
		l := b.Line(i)
		for c := 0; c <= len(l); c++ {
			p := Pos{i, c}
			if p == b.Anchor() && p != b.Cursor() {
				sb.WriteByte('^')
			}
			if p == b.Cursor() {
				sb.WriteByte('|')
			}
			if c < len(l) {
				sb.WriteRune(l[c])
			}
		}
	}
	return sb.String()
}

// at is a buffer of text with the cursor where | is (and the anchor at ^).
func at(text string) *Buffer {
	var cur, anc Pos
	hasAnc := false
	var clean strings.Builder
	line, col := 0, 0
	for _, r := range text {
		switch r {
		case '|':
			cur = Pos{line, col}
			continue
		case '^':
			anc, hasAnc = Pos{line, col}, true
			continue
		case '\n':
			line, col = line+1, -1
		}
		clean.WriteRune(r)
		col++
	}
	b := New(clean.String())
	if !hasAnc {
		anc = cur
	}
	b.Select(anc, cur)
	return b
}

func want(t *testing.T, b *Buffer, exp string) {
	t.Helper()
	if got := show(b); got != exp {
		t.Errorf("got\n%s\nwant\n%s", got, exp)
	}
}

func TestTextRoundTrip(t *testing.T) {
	for _, s := range []string{"", "a", "a\n", "a\nb\n\n", "ğüşİ\twide 漢字 🙂"} {
		if got := New(s).Text(); got != s {
			t.Errorf("Text(%q) = %q", s, got)
		}
	}
	if got := End(Pos{1, 2}, "ab\ncdé"); got != (Pos{2, 3}) {
		t.Errorf("End = %v", got)
	}
}

// TestUndoAWordAtATime: typing joins one step until a word starts; Undo
// and Redo walk them; undoing back to the saved text is clean again.
func TestUndoAWordAtATime(t *testing.T) {
	b := at("|")
	for _, r := range "hello big world" {
		b.Type(string(r))
	}
	want(t, b, "hello big world|")
	if !b.Dirty() {
		t.Fatal("not dirty after typing")
	}
	b.Undo()
	want(t, b, "hello big |")
	b.Undo()
	want(t, b, "hello |")
	b.Redo()
	want(t, b, "hello big |")
	b.MarkSaved()
	b.Type("x")
	if !b.Dirty() {
		t.Fatal("typing after a save is not dirty")
	}
	b.Undo()
	want(t, b, "hello big |")
	if b.Dirty() {
		t.Error("undone back to the saved text but dirty")
	}
	// A typed character never joins the step it was saved at.
	b.Undo()
	want(t, b, "hello |")
	if !b.Dirty() {
		t.Error("undone past the save but clean")
	}
	// Moving breaks the typing.
	b = at("|")
	b.Type("a")
	b.Left(false)
	b.Right(false)
	b.Type("b")
	b.Undo()
	want(t, b, "a|")
}

func TestBackspaceAndDelete(t *testing.T) {
	b := at("abc|d")
	b.Backspace()
	b.Backspace()
	want(t, b, "a|d")
	b.Undo() // both, one step
	want(t, b, "abc|d")
	b = at("ab\n|cd")
	b.Backspace()
	want(t, b, "ab|cd")
	b = at("ab|\ncd")
	b.Delete()
	b.Delete()
	want(t, b, "ab|d")
	b.Undo()
	want(t, b, "ab|\ncd")
	// In an indentation of spaces, back to the level before.
	b = at("      |x")
	b.Backspace()
	want(t, b, "    |x")
	b = at("^ab|c")
	b.Backspace()
	want(t, b, "|c")
	b = at("|")
	b.Backspace()
	b.Delete()
	want(t, b, "|")
	if b.CanUndo() {
		t.Error("nothing was deleted, but there is a step")
	}
}

func TestWords(t *testing.T) {
	b := at("|foo.bar(baz)  qux")
	b.WordRight(false)
	want(t, b, "foo|.bar(baz)  qux")
	b.WordRight(false)
	want(t, b, "foo.|bar(baz)  qux")
	b.End(false)
	b.WordLeft(false)
	want(t, b, "foo.bar(baz)  |qux")
	b.WordLeft(true)
	want(t, b, "foo.bar(baz|)  ^qux")
	b = at("a b|c d")
	b.DeleteWordLeft()
	want(t, b, "a |c d")
	b.DeleteWordRight()
	want(t, b, "a | d")
	b = at("x\n|y")
	b.WordLeft(false)
	want(t, b, "x|\ny")
	from, to := at("").WordAt(Pos{})
	if from != to {
		t.Error("WordAt on an empty line")
	}
	b = at("say hello, world")
	from, to = b.WordAt(Pos{0, 6})
	if got := b.TextOf(from, to); got != "hello" {
		t.Errorf("WordAt = %q", got)
	}
	from, to = b.WordAt(Pos{0, 9}) // on the comma, just after the word
	if got := b.TextOf(from, to); got != "hello" {
		t.Errorf("WordAt after a word = %q", got)
	}
}

func TestUpDownKeepColumn(t *testing.T) {
	b := at("abcdef|\nab\nabcdefgh")
	b.Down(false)
	want(t, b, "abcdef\nab|\nabcdefgh")
	b.Down(false)
	want(t, b, "abcdef\nab\nabcdef|gh")
	b.Down(false)
	want(t, b, "abcdef\nab\nabcdefgh|")
	b = at("ab|c\nx")
	b.Up(false)
	want(t, b, "|abc\nx")
	// Tabs and wide characters count as their screen columns.
	b = at("\tx|\n漢字yz\nabcdef")
	b.Down(false)
	want(t, b, "\tx\n漢字y|z\nabcdef")
	b.Down(true)
	want(t, b, "\tx\n漢字y^z\nabcde|f")
}

func TestHomeEnd(t *testing.T) {
	b := at("    fo|o")
	b.Home(false)
	want(t, b, "    |foo")
	b.Home(false)
	want(t, b, "|    foo")
	b.Home(false)
	want(t, b, "    |foo")
	b.End(true)
	want(t, b, "    ^foo|")
	b.Left(false) // collapses to the start
	want(t, b, "    |foo")
	b.Bottom(false)
	b.Top(true)
	want(t, b, "|    foo^")
}

func TestScreenColumns(t *testing.T) {
	l := []rune("\ta漢b")
	for col, x := range []int{0, 4, 5, 7, 8} {
		if got := ScreenCol(l, col, 4); got != x {
			t.Errorf("ScreenCol(%d) = %d, want %d", col, got, x)
		}
	}
	for _, c := range []struct {
		x     int
		round bool
		col   int
	}{{0, false, 0}, {3, false, 0}, {3, true, 1}, {1, true, 0}, {5, false, 2}, {6, true, 3}, {6, false, 2}, {20, false, 4}} {
		if got := ColAt(l, c.x, 4, c.round); got != c.col {
			t.Errorf("ColAt(%d, %v) = %d, want %d", c.x, c.round, got, c.col)
		}
	}
	// A combining mark is never stood before.
	b := at("e\u0301|x")
	b.Left(false)
	want(t, b, "|e\u0301x")
	b.Right(false)
	want(t, b, "e\u0301|x")
}

func TestNewlineIndents(t *testing.T) {
	b := at("    if x {|")
	b.Newline()
	want(t, b, "    if x {\n        |")
	b = at("func() {|}")
	b.Newline()
	want(t, b, "func() {\n    |\n}")
	b.Undo()
	want(t, b, "func() {|}")
	b = at("  foo|bar")
	b.Newline()
	want(t, b, "  foo\n  |bar")
	b = at("    |")
	b.Newline()
	want(t, b, "\n    |")
	b = at("x:|")
	b.Newline()
	want(t, b, "x:\n|")
	b.IndentAfter = "{([:"
	b = at("def f():|")
	b.IndentAfter = "{([:"
	b.Indent = Indent{Width: 4}
	b.Newline()
	want(t, b, "def f():\n    |")
	b = at("\tif {|")
	b.Indent = Indent{Tabs: true, Width: 4}
	b.Newline()
	want(t, b, "\tif {\n\t\t|")
}

func TestTabAndOutdent(t *testing.T) {
	b := at("ab|c")
	b.Tab()
	want(t, b, "ab  |c")
	b = at("a\n^b\n\nc|d")
	b.Tab()
	want(t, b, "a\n^    b\n\n    c|d")
	b.Outdent()
	want(t, b, "a\n^b\n\nc|d")
	b.Undo()
	b.Undo()
	want(t, b, "a\n^b\n\nc|d")
	// The last line is left when the selection only reaches its start.
	b = at("^a\n|b")
	b.Tab()
	want(t, b, "^    a\n|b")
	b = at("\t\tx|")
	b.Indent = Indent{Tabs: true, Width: 4}
	b.Outdent()
	want(t, b, "\tx|")
	b.Tab()
	want(t, b, "\tx\t|")
	b = at("  |  x")
	b.Outdent()
	want(t, b, "|x")
	b = at("      |x")
	b.Outdent()
	want(t, b, "  |x")
}

func TestCopyCutPaste(t *testing.T) {
	b := at("one\ntw|o\nthree")
	text, line := b.Copy()
	if text != "two\n" || !line {
		t.Fatalf("Copy = %q, %v", text, line)
	}
	b.Paste(text, line)
	want(t, b, "one\ntwo\ntw|o\nthree")
	text, line = b.Cut()
	want(t, b, "one\ntwo\nth|ree")
	if text != "two\n" || !line {
		t.Fatalf("Cut = %q, %v", text, line)
	}
	b = at("a\nla|st")
	b.Cut()
	want(t, b, "a|")
	b = at("x^yz|w")
	text, line = b.Cut()
	want(t, b, "x|w")
	if text != "yz" || line {
		t.Errorf("Cut = %q, %v", text, line)
	}
	b.Paste("1\r\n2", false)
	want(t, b, "x1\n2|w")
}

func TestReplaceAll(t *testing.T) {
	b := at("abc\nde|f")
	b.MarkSaved()
	b.ReplaceAll("new\ntext\nhere")
	b.MarkSaved()
	want(t, b, "new\nte|xt\nhere")
	if b.Dirty() {
		t.Error("dirty after a reload")
	}
	b.Undo()
	want(t, b, "abc\nde|f")
	if !b.Dirty() {
		t.Error("undoing a reload is not dirty")
	}
}

func TestSelectLines(t *testing.T) {
	b := at("a|\nb\nc")
	b.ExpandLine()
	want(t, b, "^a\n|b\nc")
	b.ExpandLine()
	want(t, b, "^a\nb\n|c")
	b.ExpandLine()
	want(t, b, "^a\nb\nc|")
	b.SelectLines(2, 1)
	want(t, b, "a\n|b\nc^")
	b.SelectAll()
	want(t, b, "^a\nb\nc|")
}

func TestFind(t *testing.T) {
	b := New("Foo foo food\nİstanbul istanbul\nx.y")
	ms, _ := b.Find("foo", FindOptions{})
	if len(ms) != 3 {
		t.Errorf("foo: %v", ms)
	}
	ms, _ = b.Find("foo", FindOptions{Case: true, Word: true})
	if len(ms) != 1 || ms[0] != (Match{0, 4, 7}) {
		t.Errorf("foo, case, word: %v", ms)
	}
	ms, _ = b.Find("istanbul", FindOptions{})
	if len(ms) != 2 || ms[0] != (Match{1, 0, 8}) {
		t.Errorf("istanbul: %v", ms)
	}
	ms, _ = b.Find(`f\w+`, FindOptions{Regex: true, Case: true})
	if len(ms) != 2 || ms[1] != (Match{0, 8, 12}) {
		t.Errorf("regex: %v", ms)
	}
	if _, err := b.Find("(", FindOptions{Regex: true}); err == nil {
		t.Error("a bad regular expression is no error")
	}
	ms, _ = b.Find(".", FindOptions{})
	if len(ms) != 1 || ms[0] != (Match{2, 1, 2}) {
		t.Errorf("a dot, not a regex: %v", ms)
	}
	if i := Next(ms, Pos{2, 2}); i != 0 {
		t.Errorf("Next around = %d", i)
	}
	all, _ := b.Find("o", FindOptions{})
	if i := Prev(all, Pos{0, 2}); all[i] != (Match{0, 1, 2}) {
		t.Errorf("Prev = %v", all[i])
	}
	if got := at("say hel|lo").SearchTerm(); got != "hello" {
		t.Errorf("SearchTerm = %q", got)
	}
}

func TestDetectIndent(t *testing.T) {
	def := Indent{Width: 4}
	for _, c := range []struct {
		text string
		want Indent
	}{
		{"a\n  b\n    c\n  d\n", Indent{Width: 2}},
		{"a\n\tb\n\t\tc\n", Indent{Tabs: true, Width: 4}},
		{"a\nb\n", def},
		{"x\n    y\n        z\n", Indent{Width: 4}},
	} {
		if got := DetectIndent(c.text, def); got != c.want {
			t.Errorf("DetectIndent(%q) = %+v, want %+v", c.text, got, c.want)
		}
	}
}

// TestChanged: the first line changed since the last ask, for colors.
func TestChanged(t *testing.T) {
	b := at("a\nb\nc|")
	if c := b.Changed(); c != 0 {
		t.Errorf("a new text: %d", c)
	}
	if c := b.Changed(); c != -1 {
		t.Errorf("nothing changed: %d", c)
	}
	b.Type("x")
	b.SetCursor(Pos{Line: 1}, false)
	b.Type("y")
	if c := b.Changed(); c != 1 {
		t.Errorf("lines 1 and 2 changed: %d", c)
	}
	b.Undo()
	b.Undo()
	if c := b.Changed(); c != 1 {
		t.Errorf("undone: %d", c)
	}
}

// TestToggleComment (T131.3): the selected lines get the comment at their
// least indentation, or lose it; blank lines are left; block comments
// wrap each line.
func TestToggleComment(t *testing.T) {
	b := at("  ^a\n\n    b|\nc")
	b.ToggleComment("//", [2]string{})
	want(t, b, "  // ^a\n\n  //   b|\nc")
	b.ToggleComment("//", [2]string{})
	want(t, b, "  ^a\n\n    b|\nc")
	b = at("x|")
	b.ToggleComment("#", [2]string{})
	want(t, b, "# x|")
	b.ToggleComment("", [2]string{"/*", "*/"}) // a mixed block: comments the line
	b = at("a|: 1;")
	b.ToggleComment("", [2]string{"/*", "*/"})
	if got := b.Text(); got != "/* a: 1; */" {
		t.Errorf("block on: %q", got)
	}
	b.ToggleComment("", [2]string{"/*", "*/"})
	if got := b.Text(); got != "a: 1;" {
		t.Errorf("block off: %q", got)
	}
	b.Undo()
	b.Undo()
	if got := b.Text(); got != "a: 1;" {
		t.Errorf("undo: %q", got)
	}
}

// TestMoveCopyDeleteLines (T131.3): Alt+↑↓, Shift+Alt+↑↓, Ctrl+Shift+K.
func TestMoveCopyDeleteLines(t *testing.T) {
	b := at("a\nb|\nc")
	b.MoveLines(-1)
	want(t, b, "b|\na\nc")
	b.MoveLines(-1) // at the top
	want(t, b, "b|\na\nc")
	b.MoveLines(1)
	b.MoveLines(1)
	want(t, b, "a\nc\nb|")
	b.Undo()
	want(t, b, "a\nb|\nc")
	b = at("^a\nb|\nc")
	b.MoveLines(1)
	want(t, b, "c\n^a\nb|")
	b = at("a\nb|")
	b.CopyLines(1)
	want(t, b, "a\nb\nb|")
	b.CopyLines(-1)
	want(t, b, "a\nb\nb|\nb")
	b = at("a\nb|x\nc")
	b.DeleteLines()
	want(t, b, "a\nc|")
	b = at("a\nlast|")
	b.DeleteLines()
	want(t, b, "a|")
	// Whole lines selected (Ctrl+L, a line number's click) moved down to
	// the end, and back.
	for _, c := range []struct{ from, down, up string }{
		{"a\n^b\nc\n|d", "a\nd\n^b\nc|", "a\n^b\nc|\nd"},
		{"a\n^b\nc\n|", "a\n\n^b\nc|", "a\n^b\nc|\n"},
	} {
		b = at(c.from)
		b.MoveLines(1)
		want(t, b, c.down)
		b.MoveLines(-1)
		want(t, b, c.up)
	}
}

// TestPairs (T131.3): a pair typed, stepped over, deleted, around a
// selection.
func TestPairs(t *testing.T) {
	b := at("f|")
	b.Pair("(", ")")
	want(t, b, "f(|)")
	if !b.StepOver(')') {
		t.Error("did not step over )")
	}
	want(t, b, "f()|")
	b.Left(false)
	if !b.DeletePair("()[]") {
		t.Error("did not delete the pair")
	}
	want(t, b, "f|")
	b = at("say ^hi|")
	b.Pair(`"`, `"`)
	want(t, b, `say "^hi|"`)
	b.Undo()
	want(t, b, "say ^hi|")
}

// TestReplaceMatches: Replace All is one step.
func TestReplaceMatches(t *testing.T) {
	b := at("a b a|\na")
	ms, _ := b.Find("a", FindOptions{})
	b.ReplaceMatches(ms, []string{"xy", "xy", "z\nz"})
	if got := b.Text(); got != "xy b xy\nz\nz" {
		t.Errorf("replaced: %q", got)
	}
	b.Undo()
	want(t, b, "a b a|\na")
	v := b.Version()
	b.Type("q")
	if b.Version() == v {
		t.Error("Version did not move")
	}
}
