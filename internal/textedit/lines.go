package textedit

import (
	"strings"
	"unicode/utf8"
)

// What VS Code's editing adds to typing (T131.3): comments, moving and
// copying lines, brackets in pairs, replacing many matches at once. Each
// is one step to undo.

// Version counts the changes to the text: a value seen before means the
// same text, for what is worked out from it (the gutter's changes).
func (b *Buffer) Version() int { return b.version }

// selLines are the lines the selection spans (the cursor's when nothing
// is selected): a last line the selection only reaches the start of is
// left out.
func (b *Buffer) selLines() (first, last int) {
	from, to := Ordered(b.anchor, b.cur)
	first, last = from.Line, to.Line
	if last > first && to.Col == 0 {
		last--
	}
	return first, last
}

// ToggleComment comments the selected lines out with line (VS Code's
// Toggle Line Comment), at the least indentation of those that are not
// blank, or takes it away when every such line has it. A language without
// line comments wraps each line in block ("/*", "*/").
func (b *Buffer) ToggleComment(line string, block [2]string) {
	first, last := b.selLines()
	open, close := line, ""
	if open == "" {
		open, close = block[0], block[1]
	}
	if open == "" {
		return
	}
	indent, all, any := -1, true, false
	for i := first; i <= last; i++ {
		l := b.lines[i]
		ind := len(leading(l))
		if ind == len(l) {
			continue // a blank line
		}
		any = true
		if indent < 0 || ind < indent {
			indent = ind
		}
		rest := string(l[ind:])
		if !strings.HasPrefix(rest, open) || close != "" && !strings.HasSuffix(strings.TrimRight(rest, " \t"), close) {
			all = false
		}
	}
	if !any {
		return
	}
	cur, anchor := b.cur, b.anchor
	shift := func(p *Pos, line, at, n int) {
		if p.Line == line && p.Col >= at {
			p.Col = max(p.Col+n, at)
		}
	}
	e := b.begin(kindOther)
	for i := first; i <= last; i++ {
		l := b.lines[i]
		ind := len(leading(l))
		if ind == len(l) {
			continue
		}
		if all {
			// Off: the comment's opening (and a blank after it), its closing.
			n := utf8.RuneCountInString(open)
			if ind+n < len(l) && l[ind+n] == ' ' {
				n++
			}
			if close != "" {
				end := len(l)
				for end > 0 && (l[end-1] == ' ' || l[end-1] == '\t') {
					end--
				}
				c := utf8.RuneCountInString(close)
				from := end - c
				if from > ind && l[from-1] == ' ' {
					from--
				}
				e.replace(Pos{i, from}, Pos{i, end}, "")
			}
			e.replace(Pos{i, ind}, Pos{i, ind + n}, "")
			shift(&cur, i, ind, -n)
			shift(&anchor, i, ind, -n)
			continue
		}
		if close != "" {
			e.replace(Pos{i, len(l)}, Pos{i, len(l)}, " "+close)
		}
		e.replace(Pos{i, indent}, Pos{i, indent}, open+" ")
		n := utf8.RuneCountInString(open) + 1
		shift(&cur, i, indent, n)
		shift(&anchor, i, indent, n)
	}
	e.done(cur, anchor)
}

// MoveLines moves the selected lines one line up (d -1) or down (d 1),
// the selection with them.
func (b *Buffer) MoveLines(d int) {
	first, last := b.selLines()
	if d < 0 && first == 0 || d > 0 && last == len(b.lines)-1 {
		return
	}
	block := b.TextOf(Pos{first, 0}, Pos{last, len(b.lines[last])})
	cur, anchor := b.cur, b.anchor
	cur.Line += d
	anchor.Line += d
	e := b.begin(kindOther)
	if d < 0 {
		above := string(b.lines[first-1])
		e.replace(Pos{first - 1, 0}, Pos{last, len(b.lines[last])}, block+"\n"+above)
	} else {
		below := string(b.lines[last+1])
		e.replace(Pos{first, 0}, Pos{last + 1, len(b.lines[last+1])}, below+"\n"+block)
	}
	// A selection of whole lines ends at the start of the line after them;
	// moved down to the text's end, there is none: it ends at the end.
	end := Pos{len(b.lines) - 1, len(b.lines[len(b.lines)-1])}
	for _, p := range []*Pos{&cur, &anchor} {
		if p.Line >= len(b.lines) {
			*p = end
		}
	}
	e.done(cur, anchor)
}

// CopyLines copies the selected lines above them (d -1: the selection on
// the upper copy) or below them (d 1: on the lower copy).
func (b *Buffer) CopyLines(d int) {
	first, last := b.selLines()
	block := b.TextOf(Pos{first, 0}, Pos{last, len(b.lines[last])})
	cur, anchor := b.cur, b.anchor
	e := b.begin(kindOther)
	if d < 0 {
		e.replace(Pos{first, 0}, Pos{first, 0}, block+"\n")
	} else {
		end := Pos{last, len(b.lines[last])}
		e.replace(end, end, "\n"+block)
		n := last - first + 1
		cur.Line += n
		anchor.Line += n
	}
	e.done(cur, anchor)
}

// DeleteLines deletes the selected lines (VS Code's Ctrl+Shift+K); the
// cursor stays on its line's place, in the line that comes up.
func (b *Buffer) DeleteLines() {
	first, last := b.selLines()
	col := b.cur.Col
	from, to := Pos{first, 0}, Pos{last + 1, 0}
	if last == len(b.lines)-1 {
		to = Pos{last, len(b.lines[last])}
		if first > 0 {
			from = Pos{first - 1, len(b.lines[first-1])}
		}
	}
	e := b.begin(kindOther)
	e.replace(from, to, "")
	line := min(first, len(b.lines)-1)
	p := b.clamp(Pos{line, col})
	e.done(p, p)
}

// Pair types open and close around the selection (it stays selected,
// inside), or, without one, both with the cursor between them.
func (b *Buffer) Pair(open, close string) {
	from, to, ok := b.Selection()
	e := b.begin(kindOther)
	if ok {
		inner := b.TextOf(from, to)
		e.replace(from, to, open+inner+close)
		start := End(from, open)
		end := End(start, inner)
		if b.cur.Before(b.anchor) {
			e.done(start, end)
		} else {
			e.done(end, start)
		}
		return
	}
	e.replace(from, from, open+close)
	p := End(from, open)
	e.done(p, p)
}

// Next is the character after the cursor (0 at the line's end).
func (b *Buffer) Next() rune {
	l := b.lines[b.cur.Line]
	if b.cur.Col < len(l) {
		return l[b.cur.Col]
	}
	return 0
}

// Prev is the character before the cursor (0 at the line's start).
func (b *Buffer) Prev() rune {
	if b.cur.Col > 0 {
		return b.lines[b.cur.Line][b.cur.Col-1]
	}
	return 0
}

// StepOver moves the cursor past the next character when it is r and
// nothing is selected (a closer typed where it already is); it reports
// whether it did.
func (b *Buffer) StepOver(r rune) bool {
	if b.cur != b.anchor || b.Next() != r {
		return false
	}
	p := Pos{b.cur.Line, b.cur.Col + 1}
	b.cur, b.anchor, b.want, b.join = p, p, -1, nil
	return true
}

// DeletePair deletes the characters on both sides of the cursor when they
// are an opener and its closer of pairs ("()[]{}\"\"”"); it reports
// whether it did.
func (b *Buffer) DeletePair(pairs string) bool {
	if b.cur != b.anchor {
		return false
	}
	prev, next := b.Prev(), b.Next()
	r := []rune(pairs)
	for i := 0; i+1 < len(r); i += 2 {
		if prev == r[i] && next == r[i+1] {
			c := b.cur
			e := b.begin(kindOther)
			e.replace(Pos{c.Line, c.Col - 1}, Pos{c.Line, c.Col + 1}, "")
			p := Pos{c.Line, c.Col - 1}
			e.done(p, p)
			return true
		}
	}
	return false
}

// ReplaceMatches puts texts[i] in place of ms[i], all as one step (Replace
// All); ms are in order and do not overlap. The cursor goes to the first
// replacement's start, which the later ones do not move.
func (b *Buffer) ReplaceMatches(ms []Match, texts []string) {
	if len(ms) == 0 || len(ms) != len(texts) {
		return
	}
	e := b.begin(kindOther)
	for i := len(ms) - 1; i >= 0; i-- {
		e.replace(ms[i].Start(), ms[i].Stop(), texts[i])
	}
	p := b.clamp(ms[0].Start())
	e.done(p, p)
}
