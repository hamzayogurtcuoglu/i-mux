package editview

import (
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// Word wrap (Alt+Z, T131.3): a line longer than the text is wide goes on
// in the rows below, broken after a blank where there is one. A row on the
// screen is a line and one of its segments; the screen starts at segment
// TopSeg of line Top. Without word wrap every line is one segment.

// row is a row of the text: a line and its segment.
type row struct{ line, seg int }

func (r row) before(o row) bool { return r.line < o.line || r.line == o.line && r.seg < o.seg }

// segments are the runes a line's rows start at when it wraps at width w
// (the first is 0), and the screen column of each rune (xs[i]: where rune
// i starts; xs[len(l)]: the line's end). A row breaks after its last blank,
// or where it is full when it has none.
func segments(l []rune, w, tab int) (starts, xs []int) {
	xs = make([]int, len(l)+1)
	for i, r := range l {
		xs[i+1] = xs[i] + textedit.Cells(r, xs[i], tab)
	}
	starts = []int{0}
	s, brk := 0, -1
	for i := 0; i < len(l); i++ {
		if i > s && xs[i+1]-xs[s] > w {
			b := i
			if brk > s {
				b = brk
			}
			starts = append(starts, b)
			s, brk = b, -1
			i = b - 1
			continue
		}
		if l[i] == ' ' || l[i] == '\t' {
			brk = i + 1
		}
	}
	return starts, xs
}

// wrapWidth is the width lines wrap at.
func (e *Editor) wrapWidth() int { return max(e.layout().textW, 1) }

// wrapLine is where a line's rows start: their first runes and the screen
// columns of those.
type wrapLine struct{ starts, lefts []int }

// wrapCache keeps a tab's lines' rows for the text, width and tab size
// they were worked out for: a frame asks for a row's line many times, and
// a minified file is one very long line.
type wrapCache struct {
	version, width, tab int
	lines               map[int]wrapLine
}

// maxWrapped bounds the lines a wrapCache keeps.
const maxWrapped = 4096

// wrapped is line's rows in d, from the cache.
func (e *Editor) wrapped(d *Doc, line int) wrapLine {
	w, tab, v := e.wrapWidth(), d.Buf.TabWidth(), d.Buf.Version()
	c := &d.wrapc
	if c.lines == nil || c.version != v || c.width != w || c.tab != tab || len(c.lines) >= maxWrapped {
		*c = wrapCache{version: v, width: w, tab: tab, lines: map[int]wrapLine{}}
	}
	if wl, ok := c.lines[line]; ok {
		return wl
	}
	starts, xs := segments(d.Buf.Line(line), w, tab)
	wl := wrapLine{starts: starts, lefts: make([]int, len(starts))}
	for k, s := range starts {
		wl.lefts[k] = xs[s]
	}
	c.lines[line] = wl
	return wl
}

// segs are the segments of line in d (one, at 0, without word wrap).
func (e *Editor) segs(d *Doc, line int) []int {
	if !e.wrap || line < 0 || line >= d.Buf.Lines() {
		return []int{0}
	}
	return e.wrapped(d, line).starts
}

// span is row r's runes [from, to), the screen column it starts at, and
// whether it is its line's first and last row.
func (e *Editor) span(d *Doc, r row) (from, to, left int, first, last bool) {
	n := len(d.Buf.Line(r.line))
	if !e.wrap {
		return 0, n, d.Left, true, true
	}
	wl := e.wrapped(d, r.line)
	k := min(r.seg, len(wl.starts)-1)
	from, to = wl.starts[k], n
	if k+1 < len(wl.starts) {
		to = wl.starts[k+1]
	}
	return from, to, wl.lefts[k], k == 0, k == len(wl.starts)-1
}

// next is the row after r (false at the text's end).
func (e *Editor) next(d *Doc, r row) (row, bool) {
	if e.wrap && r.seg+1 < len(e.segs(d, r.line)) {
		return row{r.line, r.seg + 1}, true
	}
	if r.line+1 < d.Buf.Lines() {
		return row{r.line + 1, 0}, true
	}
	return r, false
}

// prev is the row before r (false at the text's start).
func (e *Editor) prev(d *Doc, r row) (row, bool) {
	if r.seg > 0 {
		return row{r.line, r.seg - 1}, true
	}
	if r.line > 0 {
		return row{r.line - 1, len(e.segs(d, r.line-1)) - 1}, true
	}
	return r, false
}

// rowOf is the row p is on: at a row's end, the next row's start.
func (e *Editor) rowOf(d *Doc, p textedit.Pos) row {
	s := e.segs(d, p.Line)
	k := 0
	for k+1 < len(s) && s[k+1] <= p.Col {
		k++
	}
	return row{p.Line, k}
}

// rowsDown is how many rows r is below top: -1 above it, limit when it is
// that far or further.
func (e *Editor) rowsDown(d *Doc, top, r row, limit int) int {
	if r.before(top) {
		return -1
	}
	if !e.wrap || r.line-top.line >= limit {
		return min(r.line-top.line, limit)
	}
	n := 0
	for top != r && n < limit {
		var ok bool
		if top, ok = e.next(d, top); !ok {
			break
		}
		n++
	}
	return n
}

// back is the row n rows above r, or the first.
func (e *Editor) back(d *Doc, r row, n int) row {
	if !e.wrap {
		return row{max(r.line-n, 0), 0}
	}
	for ; n > 0; n-- {
		p, ok := e.prev(d, r)
		if !ok {
			break
		}
		r = p
	}
	return r
}

// scroll moves the text n rows up the screen (down for n < 0).
func (e *Editor) scroll(d *Doc, n int) {
	if !e.wrap {
		d.Top += n
		e.clampScroll(d)
		return
	}
	r := row{d.Top, d.TopSeg}
	for ; n > 0; n-- {
		p, ok := e.next(d, r)
		if !ok {
			break
		}
		r = p
	}
	for ; n < 0; n++ {
		p, ok := e.prev(d, r)
		if !ok {
			break
		}
		r = p
	}
	d.Top, d.TopSeg = r.line, r.seg
	e.clampScroll(d)
}

// rowAt is the row on screen row y; false past the text's end (the last
// row then).
func (e *Editor) rowAt(d *Doc, y int) (row, bool) {
	r := row{d.Top, d.TopSeg}
	for i := e.lay.textY; i < y; i++ {
		p, ok := e.next(d, r)
		if !ok {
			return r, false
		}
		r = p
	}
	return r, true
}

// colIn is the place on row r at screen column x of the row (round: to
// the nearer side of a character, as a click does). On a row that goes on
// below, it stays before the row's end, which is the next row's start.
func (e *Editor) colIn(d *Doc, r row, x int, round bool) textedit.Pos {
	from, to, left, _, last := e.span(d, r)
	col := textedit.ColAt(d.Buf.Line(r.line), left+max(x, 0), d.Buf.TabWidth(), round)
	col = max(col, from)
	if !last && col >= to {
		col = max(to-1, from)
	}
	return textedit.Pos{Line: r.line, Col: min(col, to)}
}

// moveRows moves the cursor n rows down (up for n < 0) with word wrap,
// keeping its column on the screen; past the first row it goes to the
// text's start, past the last to its end.
func (e *Editor) moveRows(d *Doc, n int, sel bool) {
	b := d.Buf
	c := b.Cursor()
	r := e.rowOf(d, c)
	_, _, left, _, _ := e.span(d, r)
	if d.wantX < 0 || c != d.wantAt {
		d.wantX = b.ScreenCol(c.Line, c.Col) - left
	}
	defer func() { d.wantAt = b.Cursor() }()
	for ; n != 0; n -= sign(n) {
		var p row
		var ok bool
		if n > 0 {
			p, ok = e.next(d, r)
		} else {
			p, ok = e.prev(d, r)
		}
		if !ok {
			if n > 0 {
				b.Bottom(sel)
			} else {
				b.Top(sel)
			}
			return
		}
		r = p
	}
	b.SetCursor(e.colIn(d, r, d.wantX, false), sel)
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

// wrapKey is a key that moves by rows when lines wrap; it reports whether
// it was one.
func (e *Editor) wrapKey(d *Doc, key string, sel bool) bool {
	page := max(e.layout().textH-1, 1)
	switch key {
	case "up":
		e.moveRows(d, -1, sel)
	case "down":
		e.moveRows(d, 1, sel)
	case "pgup":
		e.moveRows(d, -page, sel)
		e.scroll(d, -page)
	case "pgdown":
		e.moveRows(d, page, sel)
		e.scroll(d, page)
	default:
		return false
	}
	return true
}

// toggleWrap turns word wrap on or off for every tab (Alt+Z).
func (e *Editor) toggleWrap() {
	e.wrap = !e.wrap
	for _, d := range e.docs {
		d.Left, d.TopSeg, d.wantX = 0, 0, -1
	}
	if d := e.doc(); d != nil {
		e.reveal(d, false)
	}
	if e.wrap {
		e.say(msgInfo, i18n.T("editor.wrap_on"))
	} else {
		e.say(msgInfo, i18n.T("editor.wrap_off"))
	}
}

// revealWrapped scrolls d so the cursor's row shows with word wrap (center:
// in the middle when it is not on the screen).
func (e *Editor) revealWrapped(d *Doc, center bool, h int) {
	d.Left = 0
	top := row{d.Top, d.TopSeg}
	cr := e.rowOf(d, d.Buf.Cursor())
	n := e.rowsDown(d, top, cr, h)
	if n >= 0 && n < h {
		return
	}
	switch {
	case center:
		top = e.back(d, cr, h/2)
	case n < 0:
		top = cr
	default:
		top = e.back(d, cr, h-1)
	}
	d.Top, d.TopSeg = top.line, top.seg
}

// clampWrapped keeps d's scroll inside the text with word wrap: the last
// row no higher than the screen's bottom.
func (e *Editor) clampWrapped(d *Doc, h int) {
	d.Left = 0
	d.Top = min(max(d.Top, 0), d.Buf.Lines()-1)
	d.TopSeg = min(max(d.TopSeg, 0), len(e.segs(d, d.Top))-1)
	last := d.Buf.Lines() - 1
	end := e.back(d, row{last, len(e.segs(d, last)) - 1}, max(h-1, 0))
	if end.before(row{d.Top, d.TopSeg}) {
		d.Top, d.TopSeg = end.line, end.seg
	}
}
