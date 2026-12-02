package textedit

import (
	"strings"
	"unicode"
)

// separators are the characters that end a word, as VS Code's
// editor.wordSeparators.
const separators = "`~!@#$%^&*()-=+[{]}\\|;:'\",.<>/?"

// class is what r is to words: a blank (0), a separator (1) or part of a
// word (2).
func class(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case strings.ContainsRune(separators, r):
		return 1
	}
	return 2
}

// IsWord reports whether r is part of a word.
func IsWord(r rune) bool { return class(r) == 2 }

// move puts the cursor at p: with sel the selection grows to it, without
// it what was selected is not any more. keep keeps the screen column ↑ and
// ↓ go back to.
func (b *Buffer) move(p Pos, sel, keep bool) {
	b.cur = b.clamp(p)
	if !sel {
		b.anchor = b.cur
	}
	if !keep {
		b.want = -1
	}
	b.join = nil
}

// Left moves one character left; without sel, a selection collapses to its
// start instead.
func (b *Buffer) Left(sel bool) {
	if from, _, ok := b.Selection(); ok && !sel {
		b.move(from, false, false)
		return
	}
	c := b.cur
	switch {
	case c.Col > 0:
		c.Col--
		for c.Col > 0 && zeroWidth(b.lines[c.Line][c.Col]) {
			c.Col--
		}
	case c.Line > 0:
		c = Pos{c.Line - 1, len(b.lines[c.Line-1])}
	}
	b.move(c, sel, false)
}

// Right moves one character right; without sel, a selection collapses to
// its end instead.
func (b *Buffer) Right(sel bool) {
	if _, to, ok := b.Selection(); ok && !sel {
		b.move(to, false, false)
		return
	}
	c := b.cur
	l := b.lines[c.Line]
	switch {
	case c.Col < len(l):
		c.Col++
		for c.Col < len(l) && zeroWidth(l[c.Col]) {
			c.Col++
		}
	case c.Line < len(b.lines)-1:
		c = Pos{c.Line + 1, 0}
	}
	b.move(c, sel, false)
}

// zeroWidth reports a rune drawn on the one before it (a combining mark, a
// joiner, a variation selector): the cursor never stops before it.
func zeroWidth(r rune) bool { return Cells(r, 0, 4) == 0 }

// Up moves one line up, to the screen column it came from; on the first
// line, to its start.
func (b *Buffer) Up(sel bool) { b.vertical(-1, sel) }

// Down moves one line down; on the last line, to its end.
func (b *Buffer) Down(sel bool) { b.vertical(1, sel) }

// PageUp moves n lines up.
func (b *Buffer) PageUp(n int, sel bool) { b.vertical(-max(n, 1), sel) }

// PageDown moves n lines down.
func (b *Buffer) PageDown(n int, sel bool) { b.vertical(max(n, 1), sel) }

func (b *Buffer) vertical(d int, sel bool) {
	c := b.cur
	if b.want < 0 {
		b.want = b.ScreenCol(c.Line, c.Col)
	}
	want := b.want
	line := c.Line + d
	switch {
	case line < 0:
		b.move(Pos{0, 0}, sel, false)
		return
	case line >= len(b.lines):
		last := len(b.lines) - 1
		b.move(Pos{last, len(b.lines[last])}, sel, false)
		return
	}
	b.move(Pos{line, b.ColAt(line, want, false)}, sel, true)
	b.want = want
}

// Home goes to the line's first character that is not a blank, or, there
// already, to its start (VS Code's).
func (b *Buffer) Home(sel bool) {
	c := b.cur
	first := len(leading(b.lines[c.Line]))
	if c.Col == first {
		first = 0
	}
	b.move(Pos{c.Line, first}, sel, false)
}

// End goes to the end of the line.
func (b *Buffer) End(sel bool) {
	b.move(Pos{b.cur.Line, len(b.lines[b.cur.Line])}, sel, false)
}

// Top goes to the start of the text.
func (b *Buffer) Top(sel bool) { b.move(Pos{}, sel, false) }

// Bottom goes to the end of the text.
func (b *Buffer) Bottom(sel bool) {
	last := len(b.lines) - 1
	b.move(Pos{last, len(b.lines[last])}, sel, false)
}

// WordLeft goes to the start of the word before the cursor.
func (b *Buffer) WordLeft(sel bool) { b.move(b.wordLeft(b.cur), sel, false) }

// WordRight goes to the end of the word after the cursor.
func (b *Buffer) WordRight(sel bool) { b.move(b.wordRight(b.cur), sel, false) }

// wordLeft is the start of the word before p: blanks are skipped, then a
// run of word characters or of separators; at a line's start, the end of
// the line above.
func (b *Buffer) wordLeft(p Pos) Pos {
	if p.Col == 0 {
		if p.Line == 0 {
			return p
		}
		return Pos{p.Line - 1, len(b.lines[p.Line-1])}
	}
	l := b.lines[p.Line]
	i := p.Col
	for i > 0 && class(l[i-1]) == 0 {
		i--
	}
	if i > 0 {
		k := class(l[i-1])
		for i > 0 && class(l[i-1]) == k {
			i--
		}
	}
	return Pos{p.Line, i}
}

// wordRight is the end of the word after p: blanks are skipped, then a run
// of word characters or of separators; at a line's end, the start of the
// line below.
func (b *Buffer) wordRight(p Pos) Pos {
	l := b.lines[p.Line]
	if p.Col >= len(l) {
		if p.Line == len(b.lines)-1 {
			return p
		}
		return Pos{p.Line + 1, 0}
	}
	i := p.Col
	for i < len(l) && class(l[i]) == 0 {
		i++
	}
	if i < len(l) {
		k := class(l[i])
		for i < len(l) && class(l[i]) == k {
			i++
		}
	}
	return Pos{p.Line, i}
}

// WordAt is the run of word characters (or of separators, or of blanks)
// around p: what a double click selects.
func (b *Buffer) WordAt(p Pos) (from, to Pos) {
	p = b.clamp(p)
	l := b.lines[p.Line]
	if len(l) == 0 {
		return p, p
	}
	i := p.Col
	if i >= len(l) {
		i = len(l) - 1
	}
	k := class(l[i])
	if k != 2 && i > 0 && class(l[i-1]) == 2 && p.Col == i {
		// Just after a word, on its separator: the word, as VS Code.
		i--
		k = 2
	}
	s, e := i, i+1
	for s > 0 && class(l[s-1]) == k {
		s--
	}
	for e < len(l) && class(l[e]) == k {
		e++
	}
	return Pos{p.Line, s}, Pos{p.Line, e}
}

// SelectAll selects the whole text, the cursor at its end.
func (b *Buffer) SelectAll() {
	last := len(b.lines) - 1
	b.anchor = Pos{}
	b.cur = Pos{last, len(b.lines[last])}
	b.want, b.join = -1, nil
}

// SelectLines selects lines from to to whole, with the line break after
// the last (the end of the text for the last line).
func (b *Buffer) SelectLines(from, to int) {
	from = min(max(from, 0), len(b.lines)-1)
	to = min(max(to, 0), len(b.lines)-1)
	if to < from {
		end := Pos{from + 1, 0}
		if from == len(b.lines)-1 {
			end = Pos{from, len(b.lines[from])}
		}
		b.anchor, b.cur = end, Pos{to, 0}
		b.want, b.join = -1, nil
		return
	}
	end := Pos{to + 1, 0}
	if to == len(b.lines)-1 {
		end = Pos{to, len(b.lines[to])}
	}
	b.anchor, b.cur = Pos{from, 0}, end
	b.want, b.join = -1, nil
}

// ExpandLine selects the cursor's line (Ctrl+L), and each time again the
// next line too.
func (b *Buffer) ExpandLine() {
	from, to, ok := b.Selection()
	whole := to.Col == 0 || to.Line == len(b.lines)-1 && to.Col == len(b.lines[to.Line])
	if !ok || from.Col != 0 || !whole {
		b.SelectLines(b.cur.Line, b.cur.Line)
		return
	}
	last := to.Line
	if to.Col == 0 {
		last = to.Line - 1
	}
	b.SelectLines(from.Line, min(last+1, len(b.lines)-1))
}
