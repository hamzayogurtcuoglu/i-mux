package textedit

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// A step is what one undo takes back: changes made in order, and where the
// cursor and the selection were before and after.
type step struct {
	id      int
	changes []change
	before  [2]Pos // cursor, anchor
	after   [2]Pos
	kind    kind
}

// A change put new in place of old at at.
type change struct {
	at       Pos
	old, new string
}

// kind is what a step was, for the next edit to join it: typing joins
// typing right after it, a word at a time; Backspace joins Backspace.
type kind int

const (
	kindOther kind = iota
	kindType
	kindBack
	kindDel
)

// edit is a step being made.
type edit struct {
	b *Buffer
	s *step
}

// begin starts a step of kind k.
func (b *Buffer) begin(k kind) *edit {
	return &edit{b: b, s: &step{kind: k, before: [2]Pos{b.cur, b.anchor}}}
}

// replace puts text in place of [from, to), recording it, and returns where
// it ends.
func (e *edit) replace(from, to Pos, text string) Pos {
	from, to = Ordered(e.b.clamp(from), e.b.clamp(to))
	old := e.b.TextOf(from, to)
	if old == text {
		return End(from, text)
	}
	end := e.b.replace(from, to, text)
	e.s.changes = append(e.s.changes, change{at: from, old: old, new: text})
	return end
}

// done ends the step with the cursor at cur and the anchor at anchor. A
// step that changed nothing only moves them.
func (e *edit) done(cur, anchor Pos) {
	b := e.b
	b.cur, b.anchor, b.want = b.clamp(cur), b.clamp(anchor), -1
	if len(e.s.changes) == 0 {
		b.join = nil
		return
	}
	b.nextID++
	e.s.id = b.nextID
	e.s.after = [2]Pos{b.cur, b.anchor}
	b.undo = append(b.undo, e.s)
	b.redo = nil
	b.join = e.s
	if e.s.kind == kindOther {
		b.join = nil
	}
}

// joinable is the last step when the next edit of kind k at the cursor may
// join it: the same kind, nothing selected, the cursor where that step
// left it, and not the step the text was saved at.
func (b *Buffer) joinable(k kind) *step {
	s := b.join
	if s == nil || s.kind != k || len(b.undo) == 0 || b.undo[len(b.undo)-1] != s || s.id == b.saved {
		return nil
	}
	if b.cur != b.anchor || s.after[0] != b.cur {
		return nil
	}
	return s
}

// Dirty reports whether the text differs from the one last read or saved
// (undoing back to it makes it clean again).
func (b *Buffer) Dirty() bool { return b.state() != b.saved }

// MarkSaved records the text as the one on disk.
func (b *Buffer) MarkSaved() {
	b.saved = b.state()
	b.join = nil
}

// state is the id of the step the text is at (0: none).
func (b *Buffer) state() int {
	if len(b.undo) == 0 {
		return 0
	}
	return b.undo[len(b.undo)-1].id
}

// CanUndo reports whether there is a step to undo.
func (b *Buffer) CanUndo() bool { return len(b.undo) > 0 }

// Undo takes the last step back; false when there is none.
func (b *Buffer) Undo() bool {
	if len(b.undo) == 0 {
		return false
	}
	s := b.undo[len(b.undo)-1]
	b.undo = b.undo[:len(b.undo)-1]
	for i := len(s.changes) - 1; i >= 0; i-- {
		c := s.changes[i]
		b.replace(c.at, End(c.at, c.new), c.old)
	}
	b.cur, b.anchor = b.clamp(s.before[0]), b.clamp(s.before[1])
	b.redo = append(b.redo, s)
	b.want, b.join = -1, nil
	return true
}

// Redo makes the last undone step again; false when there is none.
func (b *Buffer) Redo() bool {
	if len(b.redo) == 0 {
		return false
	}
	s := b.redo[len(b.redo)-1]
	b.redo = b.redo[:len(b.redo)-1]
	for _, c := range s.changes {
		b.replace(c.at, End(c.at, c.old), c.new)
	}
	b.cur, b.anchor = b.clamp(s.after[0]), b.clamp(s.after[1])
	b.undo = append(b.undo, s)
	b.want, b.join = -1, nil
	return true
}

// Type types text at the cursor, over the selection. A character typed
// right after typing joins its step, until a word starts: Undo takes back
// a word at a time, as VS Code's does.
func (b *Buffer) Type(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if text == "" {
		return
	}
	if s := b.joinable(kindType); s != nil && utf8.RuneCountInString(text) == 1 && !strings.Contains(text, "\n") {
		last := s.changes[len(s.changes)-1]
		prev, _ := utf8.DecodeLastRuneInString(last.new)
		r, _ := utf8.DecodeRuneInString(text)
		wordStarts := unicode.IsSpace(prev) && !unicode.IsSpace(r)
		if !wordStarts && End(last.at, last.new) == b.cur {
			end := b.replace(b.cur, b.cur, text)
			s.changes[len(s.changes)-1].new += text
			b.cur, b.anchor, b.want = end, end, -1
			s.after = [2]Pos{end, end}
			return
		}
	}
	k := kindType
	if strings.Contains(text, "\n") || utf8.RuneCountInString(text) > 1 {
		k = kindOther
	}
	e := b.begin(k)
	from, to, _ := b.Selection()
	end := e.replace(from, to, text)
	e.done(end, end)
}

// Insert puts text in place of the selection as a step of its own (a
// paste); the cursor goes after it.
func (b *Buffer) Insert(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	e := b.begin(kindOther)
	from, to, _ := b.Selection()
	end := e.replace(from, to, text)
	e.done(end, end)
}

// Newline breaks the line at the cursor (over the selection). The new line
// gets the indentation of the one it came from, and one level more after a
// character of IndentAfter; between a bracket and its closer, the closer
// goes to a line of its own. A line of blanks before the cursor is left
// empty, as VS Code trims what it indented.
func (b *Buffer) Newline() {
	from, to, _ := b.Selection()
	line := b.lines[from.Line]
	indent := leading(line)
	if from.Col < len(indent) {
		indent = indent[:from.Col]
	}
	before := strings.TrimRight(string(line[:from.Col]), " \t")
	start := from
	if before == "" {
		start.Col = 0 // a line of blanks: left empty
	}
	extra, closer := "", rune(0)
	if before != "" {
		last, _ := utf8.DecodeLastRuneInString(before)
		if strings.ContainsRune(b.IndentAfter, last) {
			extra = b.Indent.Unit()
			closer = closing(last)
		}
	}
	rest := strings.TrimLeft(string(b.lines[to.Line][to.Col:]), " \t")
	text := "\n" + string(indent) + extra
	e := b.begin(kindOther)
	if closer != 0 && strings.HasPrefix(rest, string(closer)) {
		end := e.replace(start, to, text+"\n"+string(indent))
		cur := Pos{end.Line - 1, len(indent) + utf8.RuneCountInString(extra)}
		e.done(cur, cur)
		return
	}
	end := e.replace(start, to, text)
	e.done(end, end)
}

// closing is the bracket that closes r (0 for none).
func closing(r rune) rune {
	switch r {
	case '{':
		return '}'
	case '(':
		return ')'
	case '[':
		return ']'
	}
	return 0
}

// leading is the blanks a line starts with.
func leading(l []rune) []rune {
	i := 0
	for i < len(l) && (l[i] == ' ' || l[i] == '\t') {
		i++
	}
	return l[:i]
}

// Backspace deletes the selection, else the character before the cursor
// (in an indentation of spaces, back to the level before), else joins the
// line to the one above.
func (b *Buffer) Backspace() {
	if from, to, ok := b.Selection(); ok {
		b.cut(from, to)
		return
	}
	c := b.cur
	if c.Col == 0 && c.Line == 0 {
		return
	}
	from := Pos{c.Line, c.Col - 1}
	if c.Col == 0 {
		from = Pos{c.Line - 1, len(b.lines[c.Line-1])}
	} else if !b.Indent.Tabs {
		l := b.lines[c.Line]
		if ind := leading(l); c.Col <= len(ind) && !strings.ContainsRune(string(ind[:c.Col]), '\t') {
			w := b.Indent.width()
			stop := (c.Col - 1) / w * w
			from.Col = stop
		}
	}
	if s := b.joinable(kindBack); s != nil {
		last := &s.changes[len(s.changes)-1]
		if last.at == c && last.new == "" {
			old := b.TextOf(from, c)
			b.replace(from, c, "")
			last.at, last.old = from, old+last.old
			b.cur, b.anchor, b.want = from, from, -1
			s.after = [2]Pos{from, from}
			return
		}
	}
	e := b.begin(kindBack)
	e.replace(from, c, "")
	e.done(from, from)
}

// Delete deletes the selection, else the character after the cursor, else
// joins the next line to this one.
func (b *Buffer) Delete() {
	if from, to, ok := b.Selection(); ok {
		b.cut(from, to)
		return
	}
	c := b.cur
	to := Pos{c.Line, c.Col + 1}
	if c.Col >= len(b.lines[c.Line]) {
		if c.Line == len(b.lines)-1 {
			return
		}
		to = Pos{c.Line + 1, 0}
	}
	if s := b.joinable(kindDel); s != nil {
		last := &s.changes[len(s.changes)-1]
		if last.at == c && last.new == "" {
			last.old += b.TextOf(c, to)
			b.replace(c, to, "")
			s.after = [2]Pos{c, c}
			return
		}
	}
	e := b.begin(kindDel)
	e.replace(c, to, "")
	e.done(c, c)
}

// DeleteWordLeft deletes the selection, else back to the start of the word
// before the cursor.
func (b *Buffer) DeleteWordLeft() {
	if from, to, ok := b.Selection(); ok {
		b.cut(from, to)
		return
	}
	from := b.wordLeft(b.cur)
	e := b.begin(kindOther)
	e.replace(from, b.cur, "")
	e.done(from, from)
}

// DeleteWordRight deletes the selection, else up to the end of the word
// after the cursor.
func (b *Buffer) DeleteWordRight() {
	if from, to, ok := b.Selection(); ok {
		b.cut(from, to)
		return
	}
	c := b.cur
	e := b.begin(kindOther)
	e.replace(c, b.wordRight(c), "")
	e.done(c, c)
}

// cut deletes [from, to) as a step of its own.
func (b *Buffer) cut(from, to Pos) {
	e := b.begin(kindOther)
	e.replace(from, to, "")
	e.done(from, from)
}

// Tab indents: the selected lines when the selection spans lines, else one
// level at the cursor (a tab, or spaces to the next level).
func (b *Buffer) Tab() {
	if from, to, ok := b.Selection(); ok && from.Line != to.Line {
		b.indentLines(1)
		return
	}
	unit := "\t"
	if !b.Indent.Tabs {
		from, _, _ := b.Selection()
		w := b.Indent.width()
		x := b.ScreenCol(from.Line, from.Col)
		unit = strings.Repeat(" ", w-x%w)
	}
	b.Insert(unit)
}

// Outdent takes one level of indentation off the selected lines (the
// cursor's line when nothing spans lines).
func (b *Buffer) Outdent() { b.indentLines(-1) }

// indentLines adds (d 1) or removes (d -1) a level on the selection's
// lines: the last one only when the selection reaches into it. Empty lines
// get none.
func (b *Buffer) indentLines(d int) {
	from, to := Ordered(b.anchor, b.cur)
	last := to.Line
	if to.Line > from.Line && to.Col == 0 {
		last--
	}
	cur, anchor := b.cur, b.anchor
	shift := func(p *Pos, line, n int) {
		if p.Line == line && (n > 0 && p.Col > 0 || n < 0) {
			p.Col = max(p.Col+n, 0)
		}
	}
	e := b.begin(kindOther)
	for i := from.Line; i <= last; i++ {
		l := b.lines[i]
		if d > 0 {
			if len(l) == 0 {
				continue
			}
			unit := b.Indent.Unit()
			e.replace(Pos{i, 0}, Pos{i, 0}, unit)
			n := utf8.RuneCountInString(unit)
			shift(&cur, i, n)
			shift(&anchor, i, n)
			continue
		}
		n := 0
		switch {
		case len(l) > 0 && l[0] == '\t':
			n = 1
		default:
			for n < len(l) && n < b.Indent.width() && l[n] == ' ' {
				n++
			}
			if n < len(l) && n < b.Indent.width() && l[n] == '\t' {
				n++
			}
		}
		if n == 0 {
			continue
		}
		e.replace(Pos{i, 0}, Pos{i, n}, "")
		shift(&cur, i, -n)
		shift(&anchor, i, -n)
	}
	e.done(cur, anchor)
}

// Copy is the selected text, or the cursor's line with its line break when
// nothing is selected (line: true), as VS Code copies.
func (b *Buffer) Copy() (text string, line bool) {
	if s := b.Selected(); s != "" {
		return s, false
	}
	return string(b.lines[b.cur.Line]) + "\n", true
}

// Cut is Copy, then deletes what it copied: the selection, or the line.
func (b *Buffer) Cut() (text string, line bool) {
	text, line = b.Copy()
	if !line {
		from, to, _ := b.Selection()
		b.cut(from, to)
		return text, false
	}
	c := b.cur
	from, to := Pos{c.Line, 0}, Pos{c.Line + 1, 0}
	if c.Line == len(b.lines)-1 {
		if c.Line == 0 {
			to = Pos{0, len(b.lines[0])}
		} else {
			from, to = Pos{c.Line - 1, len(b.lines[c.Line-1])}, Pos{c.Line, len(b.lines[c.Line])}
		}
	}
	e := b.begin(kindOther)
	e.replace(from, to, "")
	after := b.clamp(Pos{min(c.Line, len(b.lines)-1), c.Col})
	e.done(after, after)
	return text, true
}

// Paste puts text in: over the selection, or, for a line copied without a
// selection, above the cursor's line (the cursor stays on its text).
func (b *Buffer) Paste(text string, line bool) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !line || b.cur != b.anchor || !strings.HasSuffix(text, "\n") {
		b.Insert(text)
		return
	}
	c := b.cur
	e := b.begin(kindOther)
	e.replace(Pos{c.Line, 0}, Pos{c.Line, 0}, text)
	after := Pos{c.Line + strings.Count(text, "\n"), c.Col}
	e.done(after, after)
}

// ReplaceAll puts text in place of the whole text as one step (the file
// changed on disk): the cursor and the selection stay where they were, in
// the text.
func (b *Buffer) ReplaceAll(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	cur, anchor := b.cur, b.anchor
	e := b.begin(kindOther)
	e.replace(Pos{}, Pos{len(b.lines) - 1, len(b.lines[len(b.lines)-1])}, text)
	e.done(cur, anchor)
}

// DetectIndent is how text is indented: tabs when more of its indented lines
// start with a tab, else the most common step between the indentation of a
// line and the line before it (2, 4 or 8), else def.
func DetectIndent(text string, def Indent) Indent {
	tabs, spaces := 0, 0
	steps := map[int]int{}
	prev := 0
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if n++; n > 2000 {
			break
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		switch {
		case strings.HasPrefix(l, "\t"):
			tabs++
			prev = 0
			continue
		case strings.HasPrefix(l, " "):
			spaces++
		}
		w := len(l) - len(strings.TrimLeft(l, " "))
		if d := w - prev; d >= 2 && d <= 8 && w%d == 0 {
			steps[d]++
		}
		prev = w
	}
	switch {
	case tabs > spaces:
		return Indent{Tabs: true, Width: def.width()}
	case spaces == 0:
		return def
	}
	best, bestN := 0, 0
	for _, w := range []int{2, 4, 8, 3, 6} {
		if steps[w] > bestN {
			best, bestN = w, steps[w]
		}
	}
	if best == 0 {
		return Indent{Width: def.width()}
	}
	return Indent{Width: best}
}
