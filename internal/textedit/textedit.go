// Package textedit is the text of i-mux's editor (D138): its lines, the
// cursor and the selection, edits and their undo, words, indentation and
// find. It knows nothing of terminals or files: the editor (editview) reads
// a file into a Buffer and draws it.
package textedit

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/cellwidth"
)

// Pos is a place in the text: a line and a column, both from 0; the column
// counts runes.
type Pos struct{ Line, Col int }

// Before reports whether p comes before q.
func (p Pos) Before(q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col }

// Ordered returns a and b, the first one first.
func Ordered(a, b Pos) (Pos, Pos) {
	if b.Before(a) {
		return b, a
	}
	return a, b
}

// Indent is how a text is indented: with tabs, or Width spaces a level.
// Width is also how wide a tab is drawn.
type Indent struct {
	Tabs  bool
	Width int
}

// Unit is one level of indentation.
func (in Indent) Unit() string {
	if in.Tabs {
		return "\t"
	}
	return strings.Repeat(" ", in.width())
}

func (in Indent) width() int {
	if in.Width <= 0 {
		return 4
	}
	return in.Width
}

// Buffer is a text being edited: its lines, the cursor and the selection,
// and the steps that can be undone and redone.
type Buffer struct {
	lines  [][]rune
	cur    Pos // where typing goes
	anchor Pos // the selection's other end; the cursor's own place: none
	want   int // the screen column ↑ and ↓ keep; -1: the cursor's

	// Indent is how the text is indented (Tab, Shift+Tab, Enter).
	Indent Indent
	// IndentAfter are the characters that, last on a line, make Enter
	// indent the next line one more level ("{([" in code, ":" too in
	// Python and YAML, "" in prose).
	IndentAfter string

	undo, redo []*step
	nextID     int
	saved      int   // the id of the step the text was saved at (0: as read)
	join       *step // the last step, while the next typing may join it
	changed    int   // the first line changed since Changed was last asked (-1: none)
	version    int   // changes made (Version)
}

// New is a buffer holding text (lines end in "\n" alone).
func New(text string) *Buffer {
	b := &Buffer{want: -1, Indent: Indent{Width: 4}, IndentAfter: "{(["}
	b.SetText(text)
	return b
}

// SetText replaces the whole text, as read from a file: the cursor goes to
// the top, and nothing is left to undo.
func (b *Buffer) SetText(text string) {
	parts := strings.Split(text, "\n")
	b.lines = make([][]rune, len(parts))
	for i, p := range parts {
		b.lines[i] = []rune(p)
	}
	b.cur, b.anchor, b.want = Pos{}, Pos{}, -1
	b.undo, b.redo, b.join = nil, nil, nil
	b.saved, b.changed = 0, 0
	b.version++
}

// Changed is the first line whose text changed since the last call (-1:
// none), for what is worked out per line (colors) to start over from there.
func (b *Buffer) Changed() int {
	c := b.changed
	b.changed = -1
	return c
}

// Text is the whole text, its lines joined with "\n".
func (b *Buffer) Text() string {
	n := len(b.lines) - 1
	for _, l := range b.lines {
		n += len(l)
	}
	var sb strings.Builder
	sb.Grow(n)
	for i, l := range b.lines {
		if i > 0 {
			sb.WriteByte('\n')
		}
		for _, r := range l {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// Lines is how many lines the text has (at least one).
func (b *Buffer) Lines() int { return len(b.lines) }

// Line is line i's runes; the caller must not change them.
func (b *Buffer) Line(i int) []rune {
	if i < 0 || i >= len(b.lines) {
		return nil
	}
	return b.lines[i]
}

// Cursor is where typing goes.
func (b *Buffer) Cursor() Pos { return b.cur }

// Anchor is the selection's other end (the cursor itself: nothing selected).
func (b *Buffer) Anchor() Pos { return b.anchor }

// Selection is what is selected, from its first place to its last; ok is
// false when nothing is.
func (b *Buffer) Selection() (from, to Pos, ok bool) {
	from, to = Ordered(b.anchor, b.cur)
	return from, to, from != to
}

// Selected is the selected text ("" when nothing is).
func (b *Buffer) Selected() string {
	from, to, ok := b.Selection()
	if !ok {
		return ""
	}
	return b.TextOf(from, to)
}

// SetCursor puts the cursor at p, selecting from the anchor when extend.
func (b *Buffer) SetCursor(p Pos, extend bool) {
	b.cur = b.clamp(p)
	if !extend {
		b.anchor = b.cur
	}
	b.want, b.join = -1, nil
}

// Select selects from anchor to cursor.
func (b *Buffer) Select(anchor, cursor Pos) {
	b.anchor, b.cur = b.clamp(anchor), b.clamp(cursor)
	b.want, b.join = -1, nil
}

// clamp is p moved into the text.
func (b *Buffer) clamp(p Pos) Pos {
	p.Line = min(max(p.Line, 0), len(b.lines)-1)
	p.Col = min(max(p.Col, 0), len(b.lines[p.Line]))
	return p
}

// Clamp is p moved into the text.
func (b *Buffer) Clamp(p Pos) Pos { return b.clamp(p) }

// TextOf is the text from a up to b.
func (b *Buffer) TextOf(from, to Pos) string {
	from, to = Ordered(b.clamp(from), b.clamp(to))
	if from.Line == to.Line {
		return string(b.lines[from.Line][from.Col:to.Col])
	}
	var sb strings.Builder
	sb.WriteString(string(b.lines[from.Line][from.Col:]))
	for i := from.Line + 1; i < to.Line; i++ {
		sb.WriteByte('\n')
		sb.WriteString(string(b.lines[i]))
	}
	sb.WriteByte('\n')
	sb.WriteString(string(b.lines[to.Line][:to.Col]))
	return sb.String()
}

// End is where text inserted at p ends.
func End(p Pos, text string) Pos {
	n := strings.Count(text, "\n")
	if n == 0 {
		return Pos{p.Line, p.Col + utf8.RuneCountInString(text)}
	}
	return Pos{p.Line + n, utf8.RuneCountInString(text[strings.LastIndexByte(text, '\n')+1:])}
}

// replace puts text in place of [from, to) and returns where it ends. It
// records nothing: steps do.
func (b *Buffer) replace(from, to Pos, text string) Pos {
	from, to = Ordered(b.clamp(from), b.clamp(to))
	if b.changed < 0 || from.Line < b.changed {
		b.changed = from.Line
	}
	b.version++
	head := b.lines[from.Line][:from.Col]
	tail := b.lines[to.Line][to.Col:]
	parts := strings.Split(text, "\n")
	n := len(parts)
	repl := make([][]rune, n)
	for i, p := range parts {
		r := []rune(p)
		if i == 0 {
			r = join(head, r)
		}
		if i == n-1 {
			r = join(r, tail)
		}
		repl[i] = r
	}
	end := Pos{from.Line + n - 1, len(repl[n-1]) - len(tail)}
	if to.Line-from.Line+1 == n {
		copy(b.lines[from.Line:], repl)
	} else {
		b.lines = slices.Replace(b.lines, from.Line, to.Line+1, repl...)
	}
	return end
}

// join is a new slice of the runes of parts, sharing none of their arrays.
func join(parts ...[]rune) []rune {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]rune, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// ScreenCol is the screen column (from 0) where column col of line starts:
// tabs go to the next multiple of the indent width, wide characters take
// two columns, combining marks none.
func (b *Buffer) ScreenCol(line, col int) int {
	return ScreenCol(b.Line(line), col, b.Indent.width())
}

// ColAt is the column of line at screen column x: the character drawn
// there, or the nearer edge of it when round (a click between letters).
func (b *Buffer) ColAt(line, x int, round bool) int {
	return ColAt(b.Line(line), x, b.Indent.width(), round)
}

// TabWidth is how many columns a tab takes on screen.
func (b *Buffer) TabWidth() int { return b.Indent.width() }

// ScreenCol is the screen column where rune col of l starts, with tabs
// tab wide.
func ScreenCol(l []rune, col, tab int) int {
	x := 0
	for i := 0; i < col && i < len(l); i++ {
		x += Cells(l[i], x, tab)
	}
	return x
}

// ColAt is the rune of l at screen column x (len(l) past its end); round
// takes the next one when x is in the right half of a character.
func ColAt(l []rune, x, tab int, round bool) int {
	at := 0
	for i, r := range l {
		w := Cells(r, at, tab)
		if x < at+w {
			if round && x-at >= (w+1)/2 {
				return i + 1
			}
			return i
		}
		at += w
	}
	return len(l)
}

// Cells is how many columns r takes when it starts at column x, tabs tab
// wide.
func Cells(r rune, x, tab int) int {
	if r == '\t' {
		if tab <= 0 {
			tab = 4
		}
		return tab - x%tab
	}
	return cellwidth.Rune(r)
}

// Width is how many screen columns line i takes.
func (b *Buffer) Width(i int) int {
	l := b.Line(i)
	return ScreenCol(l, len(l), b.Indent.width())
}
