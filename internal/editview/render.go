package editview

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/cellwidth"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/syntax"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// layout is where the editor draws what.
type layout struct {
	crumbY  int // the file's path (-1: no room)
	textY   int // the text's first row
	textH   int // its rows
	statusY int // the status bar (-1: no room)
	digits  int // the line numbers' width
	textX   int // the text's first column (after the line numbers)
	textW   int // its columns
	barX    int // the scroll bar's column
}

// layout is the editor's layout at its size, for the open tab.
func (e *Editor) layout() layout {
	l := layout{crumbY: -1, statusY: -1, textY: 1}
	if e.h >= 6 {
		l.crumbY, l.textY = 1, 2
	}
	bottom := e.h
	if e.h >= 4 {
		l.statusY, bottom = e.h-1, e.h-1
	}
	l.textH = max(bottom-l.textY, 0)
	l.digits = 3
	if d := e.doc(); d != nil {
		l.digits = max(len(strconv.Itoa(d.Buf.Lines())), 3)
	}
	l.textX = 1 + l.digits + 2
	if e.w < 40 {
		l.textX = l.digits + 1
	}
	l.barX = e.w - 1
	l.textW = max(e.w-l.textX-1, 1)
	return l
}

// hit is a place on the screen that does something when clicked.
type hit struct {
	y, x0, x1 int // row y, columns [x0, x1)
	what      string
}

func (h hit) has(x, y int) bool { return y == h.y && x >= h.x0 && x < h.x1 }

// tabHit is where tab i is on the strip, and its ×.
type tabHit struct {
	i, x0, x1, close int // close: the ×'s column (-1: none)
}

// Frame draws the editor: its rows, each w columns wide, and where the
// cursor shows (show false: hidden).
func (e *Editor) Frame() (rows []string, cx, cy int, show bool) {
	e.lay = e.layout()
	lay := e.lay
	rows = make([]string, e.h)
	e.findHits, e.askHits, e.jumpHit, e.posHit = nil, nil, hit{}, hit{}
	rows[0] = e.tabStrip()
	d := e.doc()
	if lay.crumbY >= 0 {
		rows[lay.crumbY] = e.crumbs(d)
	}
	if d != nil {
		e.clampScroll(d)
		if e.find != nil {
			e.refreshFind()
		}
		marks := e.gitMarks(d)
		r, more := row{d.Top, d.TopSeg}, d.Top < d.Buf.Lines()
		for i := 0; i < lay.textH; i++ {
			if !more {
				r = row{d.Buf.Lines(), 0}
			}
			rows[lay.textY+i] = e.textRow(d, r, marks, i)
			if more {
				r, more = e.next(d, r)
			}
		}
		cx, cy, show = e.cursorAt(d)
	} else {
		for i := 0; i < lay.textH; i++ {
			rows[lay.textY+i] = st.base + strings.Repeat(" ", e.w) + reset
		}
	}
	if lay.statusY >= 0 {
		rows[lay.statusY] = e.statusBar(d)
	}
	if e.find != nil && lay.textH > 0 {
		x, y, fshow := e.findBox(rows)
		if e.find.focused {
			cx, cy, show = x, y, e.focused && fshow
		}
	}
	if e.jump != nil && lay.textH > 0 {
		x := e.jumpBox(rows)
		cx, cy, show = x, lay.textY, e.focused
	}
	if e.drag == dragTab && e.dropZone.side != "" {
		e.drawZone(rows)
		show = false
	}
	if e.menu != nil {
		e.menuBox(rows)
		show = false
	}
	if e.ask != nil {
		e.dialogBox(rows)
		show = false
	}
	return rows, cx, cy, show
}

// cursorAt is where the cursor shows on the screen, and whether it does.
func (e *Editor) cursorAt(d *Doc) (cx, cy int, show bool) {
	lay := e.lay
	c := d.Buf.Cursor()
	right := lay.textX + lay.textW
	if !e.wrap {
		cx = lay.textX + d.Buf.ScreenCol(c.Line, c.Col) - d.Left
		cy = lay.textY + c.Line - d.Top
	} else {
		cr := e.rowOf(d, c)
		n := e.rowsDown(d, row{d.Top, d.TopSeg}, cr, lay.textH)
		_, _, left, _, _ := e.span(d, cr)
		cx = lay.textX + d.Buf.ScreenCol(c.Line, c.Col) - left
		cy = lay.textY + n
		if n < 0 {
			cy = -1
		}
		right++ // a full row's end: over the scroll bar
	}
	show = e.focused && d.Problem == "" && cy >= lay.textY && cy < lay.textY+lay.textH && cx >= lay.textX && cx < right
	return cx, cy, show
}

// pad is s (w0 columns wide) padded with spaces to w columns.
func pad(s string, w0, w int) string {
	if w0 >= w {
		return s
	}
	return s + strings.Repeat(" ", w-w0)
}

// fitText is plain text cut to w columns, with … where it was cut.
func fitText(s string, w int) (string, int) {
	if w <= 0 {
		return "", 0
	}
	if n := cellwidth.String(s); n <= w {
		return s, n
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		cw := cellwidth.Rune(r)
		if used+cw > w-1 {
			break
		}
		b.WriteRune(r)
		used += cw
	}
	return b.String() + "…", used + 1
}

// fitLeft is plain text cut to w columns from its start: …its end.
func fitLeft(s string, w int) (string, int) {
	if n := cellwidth.String(s); n <= w || w <= 1 {
		return s, n
	}
	r := []rune(s)
	used, i := 0, len(r)
	for i > 0 && used+cellwidth.Rune(r[i-1]) <= w-1 {
		used += cellwidth.Rune(r[i-1])
		i--
	}
	return "…" + string(r[i:]), used + 1
}

// tabStrip draws the tabs: an icon, the name, ● for edits or × to close;
// the open tab on the text's background, a preview in italics. Tabs that
// do not fit scroll, the open one in sight.
func (e *Editor) tabStrip() string {
	type cell struct {
		text       string
		w, closeAt int
	}
	names := map[string]int{}
	for _, d := range e.docs {
		names[filepath.Base(d.Path)]++
	}
	var cells []cell
	total := 0
	for i, d := range e.docs {
		open := i == e.cur
		base := st.tab
		if open {
			base = st.tabOpen
		}
		name := filepath.Base(d.Path)
		icon, iw := sidebar.FileIcon(name, e.Icons)
		style := base
		if d.Preview {
			style += italic
		}
		if d.Gone {
			style += "\x1b[9m" // struck through: deleted on disk
		}
		if d.Problem != "" || d.Changed {
			style += st.warn
		}
		var sb strings.Builder
		sb.WriteString(base + " " + icon + base + " " + style + name + reset + base)
		w := 1 + iw + 1 + cellwidth.String(name)
		if names[name] > 1 {
			dir := filepath.Base(filepath.Dir(d.Path))
			sb.WriteString(" " + st.tabMark + dir + base)
			w += 1 + cellwidth.String(dir)
		}
		mark, closeAt := " ", -1
		hover := i == e.hoverTab
		switch {
		case d.Dirty() && !hover:
			mark = "●"
			closeAt = w + 1
		case open || hover:
			mark = "×"
			closeAt = w + 1
		}
		sb.WriteString(" " + st.tabMark + mark + base + " ")
		w += 3
		cells = append(cells, cell{sb.String() + reset, w, closeAt})
		total += w
	}
	// The open tab in sight.
	avail := e.w
	x0 := 0
	for i := 0; i < e.cur && i < len(cells); i++ {
		x0 += cells[i].w
	}
	if e.cur < len(cells) {
		x1 := x0 + cells[e.cur].w
		if total > avail {
			avail = e.w - 2 // room for ‹ and ›
		}
		if x0 < e.tabLeft {
			e.tabLeft = x0
		}
		if x1 > e.tabLeft+avail {
			e.tabLeft = x1 - avail
		}
	}
	e.tabLeft = min(max(e.tabLeft, 0), max(total-avail, 0))
	if total <= e.w {
		e.tabLeft = 0
		avail = e.w
	}
	var full strings.Builder
	e.tabHits = e.tabHits[:0]
	e.tabW = e.tabW[:0]
	x := 0
	off := 0
	if total > e.w {
		off = 1 // ‹ takes the first column
	}
	e.tabOff = off
	for i, c := range cells {
		e.tabW = append(e.tabW, c.w)
		full.WriteString(c.text)
		h := tabHit{i: i, x0: x - e.tabLeft + off, x1: x + c.w - e.tabLeft + off, close: -1}
		if c.closeAt >= 0 {
			h.close = x + c.closeAt - e.tabLeft + off
		}
		h.x0, h.x1 = max(h.x0, off), min(h.x1, off+avail)
		if h.x1 > h.x0 {
			e.tabHits = append(e.tabHits, h)
		}
		x += c.w
	}
	row := sidebar.Cut(full.String()+st.strip, e.tabLeft, avail) + reset
	if total > e.w {
		left, right := " ", " "
		if e.tabLeft > 0 {
			left = "‹"
		}
		if e.tabLeft+avail < total {
			right = "›"
		}
		row = st.strip + st.tabMark + left + reset + row + st.strip + st.tabMark + right + reset
	}
	return st.strip + row + st.strip + reset
}

// crumbs draws the open file's folders and name (VS Code's breadcrumbs).
func (e *Editor) crumbs(d *Doc) string {
	if d == nil {
		return st.base + strings.Repeat(" ", e.w) + reset
	}
	rel := filepath.ToSlash(e.rel(d.Path))
	parts := strings.Split(rel, "/")
	name := parts[len(parts)-1]
	dirs := strings.Join(parts[:len(parts)-1], " › ")
	icon, iw := sidebar.FileIcon(name, e.Icons)
	room := e.w - 2 - iw - 1 - cellwidth.String(name)
	text, used := "", 0
	if dirs != "" && room > 4 {
		var w int
		text, w = fitLeft(dirs+" › ", room)
		used = w
	}
	nameText, nw := fitText(name, e.w-2-iw-1-used)
	row := st.crumb + " " + text + icon + st.crumb + " " + st.crumbLast + nameText
	return pad(row+st.crumb, 1+used+iw+1+nw, e.w) + reset
}

// textRow draws row r of d on screen row y: its line's number on its
// first row and the gutter's change, its text with the selection, Find's
// matches and the cursor's line, and the scroll bar's cell. Without word
// wrap a row is the whole line from d.Left on.
func (e *Editor) textRow(d *Doc, r row, changes []byte, y int) string {
	lay := e.lay
	if d.Problem != "" {
		return e.problemRow(d, y)
	}
	var sb strings.Builder
	b := d.Buf
	line := r.line
	cur := b.Cursor()
	from, to, hasSel := b.Selection()
	onCursor := line == cur.Line && !hasSel
	lineBg := st.bg
	if onCursor {
		lineBg = st.curLineBg
	}
	// The line number.
	if line >= b.Lines() {
		sb.WriteString(st.base + strings.Repeat(" ", lay.textX+lay.textW))
		sb.WriteString(e.barCell(d, y))
		return sb.String() + reset
	}
	partFrom, partTo, left, first, last := e.span(d, r)
	num := strconv.Itoa(line + 1)
	if !first {
		num = ""
	}
	g := st.gutter
	if line == cur.Line {
		g = st.gutterCur
	}
	wide := lay.textX >= 1+lay.digits+2
	lead := lay.textX - 2 - len(num)
	if !wide {
		lead = lay.textX - 1 - len(num)
	}
	lead = max(lead, 0)
	sb.WriteString(st.bg + g + strings.Repeat(" ", lead) + num)
	gap := lay.textX - lead - len(num)
	if wide && gap >= 2 {
		mark := byte(0)
		if line < len(changes) {
			mark = changes[line]
		}
		sb.WriteString(gutterMark(mark, first, last) + st.bg + g)
		gap--
	}
	sb.WriteString(strings.Repeat(" ", gap))
	// The text.
	runes := b.Line(line)
	tab := b.TabWidth()
	selFrom, selTo, selNL := -1, -1, false
	if hasSel && line >= from.Line && line <= to.Line {
		selFrom, selTo = 0, len(runes)
		if line == from.Line {
			selFrom = from.Col
		}
		if line == to.Line {
			selTo = to.Col
		} else {
			selNL = true
		}
	}
	var marks []textedit.Match
	curMatch := textedit.Match{Line: -1}
	if f := e.find; f != nil && f.doc == d {
		marks = matchesOn(f.matches, line)
		if f.at >= 0 && f.at < len(f.matches) {
			curMatch = f.matches[f.at]
		}
	}
	colors := e.colors(d, line)
	style := ""
	put := func(s, text string) {
		if s != style {
			sb.WriteString(s)
			style = s
		}
		sb.WriteString(text)
	}
	right := left + lay.textW
	// A row of a wrapped line starts at its first rune, on its column;
	// without word wrap, the line's start.
	start, x, used := 0, 0, 0
	if e.wrap {
		start, x = partFrom, left
	}
	for i := start; i < len(runes) && i < partTo; i++ {
		r := runes[i]
		w := textedit.Cells(r, x, tab)
		if x >= right {
			break
		}
		if w == 0 {
			if x > left && used > 0 {
				sb.WriteRune(r) // a mark on the character before it
			}
			continue
		}
		if x+w <= left {
			x += w
			continue
		}
		bg := lineBg
		switch {
		case i >= selFrom && i < selTo:
			bg = st.selBg
		case curMatch.Line == line && i >= curMatch.From && i < curMatch.To:
			bg = st.curMatchBg
		case inMatch(marks, i):
			bg = st.matchBg
		}
		fg := st.code
		if i < len(colors) && colors[i] != syntax.Plain {
			fg = st.syn[colors[i]]
		}
		vis := w
		switch {
		case x < left:
			vis = x + w - left
			put(bg+fg, strings.Repeat(" ", vis))
		case x+w > right:
			vis = right - x
			put(bg+fg, strings.Repeat(" ", vis))
		case r == '\t':
			put(bg+fg, strings.Repeat(" ", w))
		case r < 0x20:
			put(bg+st.faint, string(rune(0x2400+r)))
		case r == 0x7f:
			put(bg+st.faint, "␡")
		default:
			put(bg+fg, string(r))
		}
		used += vis
		x += w
	}
	if selNL && last && x >= left && x < right && used < lay.textW {
		put(st.selBg, " ") // the line break is selected too
		used++
	}
	put(lineBg+st.code, strings.Repeat(" ", max(lay.textW-used, 0)))
	sb.WriteString(e.barCell(d, y))
	return sb.String() + reset
}

// problemRow is row r of a tab whose file is not shown: why, in the middle.
func (e *Editor) problemRow(d *Doc, r int) string {
	lay := e.lay
	lines := []string{"", d.Problem, "", i18n.T("editor.problem_hint")}
	mid := lay.textH/2 - len(lines)/2
	text, w := "", 0
	if k := r - mid; k >= 0 && k < len(lines) {
		text, w = fitText(lines[k], e.w-4)
	}
	style := st.base + st.faint
	if r-mid == 1 {
		style = st.base + st.warn
	}
	lead := max((e.w-w)/2, 0)
	return style + strings.Repeat(" ", lead) + text + strings.Repeat(" ", max(e.w-lead-w, 0)) + reset
}

// colors are the kinds of line's runes for their colors (T131.2); nil
// for a file without colors. The last line's are kept: the rows of a
// wrapped line ask for them one after the other.
func (e *Editor) colors(d *Doc, line int) []syntax.Kind {
	if d.hl == nil {
		return nil
	}
	k := lineKinds{doc: d, line: line, version: d.Buf.Version()}
	if e.lastKinds.doc == k.doc && e.lastKinds.line == k.line && e.lastKinds.version == k.version {
		return e.lastKinds.kinds
	}
	k.kinds = d.hl.line(d.Buf, line)
	e.lastKinds = k
	return k.kinds
}

// lineKinds are a line's colors as last worked out.
type lineKinds struct {
	doc     *Doc
	line    int
	version int
	kinds   []syntax.Kind
}

// matchesOn are the matches on line (ms are in order).
func matchesOn(ms []textedit.Match, line int) []textedit.Match {
	lo, hi := 0, len(ms)
	for lo < hi {
		m := (lo + hi) / 2
		if ms[m].Line < line {
			lo = m + 1
		} else {
			hi = m
		}
	}
	end := lo
	for end < len(ms) && ms[end].Line == line {
		end++
	}
	return ms[lo:end]
}

func inMatch(ms []textedit.Match, i int) bool {
	for _, m := range ms {
		if i >= m.From && i < m.To {
			return true
		}
	}
	return false
}

// barCell is the scroll bar's cell on text row r: the thumb where the part
// shown is, the track elsewhere, nothing when everything shows.
func (e *Editor) barCell(d *Doc, r int) string {
	view := e.lay.textH
	total := d.Buf.Lines()
	if view <= 0 || total <= view {
		return st.base + " "
	}
	thumb := max(1, (view*view+total/2)/total)
	last := total - view
	top := min(max(d.Top, 0), last)
	pos := (top*(view-thumb) + last/2) / last
	if r >= pos && r < pos+thumb {
		return st.bg + st.barThumb + "┃"
	}
	return st.bg + st.barTrack + "│"
}

// statusBar draws the message on the left, and on the right where the
// cursor is, the indentation, the encoding, the line ends and the
// language.
func (e *Editor) statusBar(d *Doc) string {
	var items []string
	if d != nil && d.Problem == "" {
		items = append(items, position(d))
		if d.Buf.Indent.Tabs {
			items = append(items, i18n.T("editor.tab_size", d.Buf.TabWidth()))
		} else {
			items = append(items, i18n.T("editor.spaces", d.Buf.TabWidth()))
		}
		enc := "UTF-8"
		if d.BOM {
			enc = i18n.T("editor.utf8_bom")
		}
		items = append(items, enc)
		if d.CRLF {
			items = append(items, "CRLF")
		} else {
			items = append(items, "LF")
		}
		items = append(items, d.Lang.Name)
	}
	// The message gets what the right side leaves it, at least half; then
	// what does not fit goes from the right side, the position last.
	left, lw := "", 0
	if e.msg != "" {
		icon, color := "", st.status
		switch e.msgKind {
		case msgOK:
			icon, color = "✓ ", st.ok
		case msgWarn:
			icon, color = "⚠ ", st.warn
		}
		text, w := fitText(icon+e.msg, max(e.w-2-cellwidth.String(strings.Join(items, "   "))-3, e.w/2))
		left, lw = color+text+st.status, w
	}
	room := e.w - 2 - lw - 2
	for len(items) > 1 && cellwidth.String(strings.Join(items, "   ")) > room {
		items = items[:len(items)-1]
	}
	right := strings.Join(items, "   ")
	rw := cellwidth.String(right)
	if rw > room {
		right, rw = fitText(right, max(room, 0))
	}
	gap := max(e.w-1-lw-rw-1, 1)
	if len(items) > 0 {
		pw := cellwidth.String(items[0])
		x0 := 1 + lw + gap
		e.posHit = hit{y: e.lay.statusY, x0: x0, x1: x0 + pw, what: "position"}
	}
	row := st.status + " " + left + strings.Repeat(" ", gap) + right + " "
	return pad(row, 1+lw+gap+rw+1, e.w) + reset
}

// findBox draws the Find box over the text's first row, at its right: ⇄,
// the query, Aa ab .*, the count, ↑ ↓ ×; with Replace, the replacement and
// ↪ ⇉ on the row below. It returns where the cursor goes in the field
// typed in, and whether it shows.
func (e *Editor) findBox(rows []string) (int, int, bool) {
	f := e.find
	lay := e.lay
	toggle := func(on bool, label string) (string, int) {
		if on {
			return st.buttonOn + label + st.panel, cellwidth.String(label)
		}
		return st.panel + st.panelDim + label + st.panel, cellwidth.String(label)
	}
	count := f.count()
	countW := max(cellwidth.String(count), 10)
	// The box: " ⇄ field Aa ab .* count ↑ ↓ × "; narrow, the count, the
	// toggles and ⇄ go.
	swap, toggles, counted := true, true, true
	fieldW := min(max(e.w/3, 12), 32)
	width := func() int {
		n := 1 + fieldW + 1 + 6
		if swap {
			n += 2
		}
		if toggles {
			n += 9
		}
		if counted {
			n += 1 + countW + 1
		}
		return n
	}
	for width() > e.w-1 && (fieldW > 2 || counted || toggles || swap) {
		switch {
		case fieldW > 12:
			fieldW--
		case counted:
			counted = false
		case toggles:
			toggles = false
		case swap:
			swap = false
		default:
			fieldW--
		}
	}
	boxW := min(width(), e.w)
	x0 := max(e.w-1-boxW, 0)
	put := func(y int, box string) {
		rows[y] = sidebar.Cut(rows[y], 0, x0) + box + reset + sidebar.Cut(rows[y], x0+boxW, max(e.w-x0-boxW, 0)) + reset
		e.findHits = append(e.findHits, hit{y: y, x0: x0, x1: x0 + boxW, what: "box"})
	}
	var sb strings.Builder
	sb.WriteString(st.panel + " ")
	x := x0 + 1
	if swap {
		s, w := toggle(f.replacing, "⇄")
		sb.WriteString(s + " ")
		e.findHits = append(e.findHits, hit{y: lay.textY, x0: x, x1: x + w, what: "swap"})
		x += w + 1
	}
	fieldX := x
	style := st.field
	if f.bad {
		style += st.warn
	}
	text, cur := fieldCells(&f.field, fieldW, style)
	sb.WriteString(text + st.panel + " ")
	cursorX, cursorY := fieldX+cur, lay.textY
	e.findHits = append(e.findHits, hit{y: lay.textY, x0: fieldX, x1: fieldX + fieldW, what: "field"})
	x = fieldX + fieldW + 1
	if toggles {
		for _, t := range []struct {
			on    bool
			label string
			what  string
		}{{f.opts.Case, "Aa", "case"}, {f.opts.Word, "ab", "word"}, {f.opts.Regex, ".*", "regex"}} {
			s, w := toggle(t.on, t.label)
			sb.WriteString(s + " ")
			e.findHits = append(e.findHits, hit{y: lay.textY, x0: x, x1: x + w, what: t.what})
			x += w + 1
		}
	}
	if counted {
		cs := st.panel + st.panelDim
		if f.bad || (len(f.matches) == 0 && f.String() != "") {
			cs = st.panel + st.warn
		}
		sb.WriteString(" " + cs + pad(count, cellwidth.String(count), countW) + st.panel + " ")
		x += 1 + countW + 1
	}
	for _, b := range []struct{ label, what string }{{"↑", "prev"}, {"↓", "next"}, {"×", "close"}} {
		sb.WriteString(b.label + " ")
		e.findHits = append(e.findHits, hit{y: lay.textY, x0: x, x1: x + 1, what: b.what})
		x += 2
	}
	// The hits so far come before the box's own: put adds it after them.
	put(lay.textY, sb.String())
	if f.replacing && lay.textH > 1 {
		y := lay.textY + 1
		var rb strings.Builder
		rb.WriteString(st.panel + strings.Repeat(" ", fieldX-x0))
		text, cur := fieldCells(&f.with, fieldW, st.field)
		rb.WriteString(text + st.panel + " ")
		e.findHits = append(e.findHits, hit{y: y, x0: fieldX, x1: fieldX + fieldW, what: "with"})
		bx := fieldX + fieldW + 1
		for _, b := range []struct{ label, what string }{{"↪", "replace"}, {"⇉", "replace-all"}} {
			rb.WriteString(b.label + " ")
			e.findHits = append(e.findHits, hit{y: y, x0: bx, x1: bx + 1, what: b.what})
			bx += 2
		}
		rb.WriteString(strings.Repeat(" ", max(x0+boxW-bx, 0)))
		put(y, rb.String())
		if f.inWith {
			cursorX, cursorY = fieldX+cur, y
		}
	}
	return cursorX, cursorY, true
}

// fieldCells draws a field w columns wide in style, its end in sight
// when it is longer, and says where its cursor is in it.
func fieldCells(fl *field, w int, style string) (string, int) {
	text := fl.String()
	full := cellwidth.String(text)
	shown, tw := text, full
	if tw > w-1 {
		shown, tw = fitLeft(text, w-1)
	}
	fs := style
	if fl.all && text != "" {
		fs = style + "\x1b[7m"
	}
	cur := min(cellwidth.String(string(fl.text[:fl.pos])), w-1)
	if tw < full {
		cur = tw
	}
	return fs + shown + reset + style + strings.Repeat(" ", max(w-tw, 0)), cur
}

// jumpBox draws Go to Line over the text's first row, in the middle, and
// returns where the cursor goes.
func (e *Editor) jumpBox(rows []string) int {
	j := e.jump
	d := e.doc()
	n := 1
	if d != nil {
		n = d.Buf.Lines()
	}
	label := " " + i18n.T("editor.goto_line", n) + " "
	lw := cellwidth.String(label)
	fieldW := 12
	boxW := lw + fieldW + 1
	x0 := max((e.w-boxW)/2, 0)
	fs := st.field
	if j.bad {
		fs += st.warn
	}
	text := j.String()
	box := st.panel + label + fs + pad(text, utf8.RuneCountInString(text), fieldW) + st.panel + " " + reset
	e.jumpHit = hit{y: e.lay.textY, x0: x0, x1: x0 + boxW, what: "jump"}
	under := rows[e.lay.textY]
	rows[e.lay.textY] = sidebar.Cut(under, 0, x0) + box + sidebar.Cut(under, x0+boxW, max(e.w-x0-boxW, 0)) + reset
	return x0 + lw + min(j.pos, fieldW-1)
}

// dialogBox draws the question in a box over the text, in the middle.
func (e *Editor) dialogBox(rows []string) {
	a := e.ask
	boxW := min(max(e.w-4, 20), 64)
	inner := boxW - 4
	var lines []string
	for _, t := range a.text {
		for _, l := range sidebar.WrapWords(t, inner-1) {
			l, _ = fitText(l, inner-1) // a word longer than the box
			lines = append(lines, l)
		}
	}
	// The answers, the first one the default; narrow, the longest label is
	// cut until they fit.
	labels := make([]string, len(a.answers))
	for i, an := range a.answers {
		labels[i] = an.label
	}
	gap := 2
	btnsW := func() int {
		n := gap * (len(labels) - 1)
		for _, l := range labels {
			n += cellwidth.String(l) + 2
		}
		return n
	}
	if btnsW() > inner {
		gap = 1
	}
	for btnsW() > inner {
		longest := 0
		for i, l := range labels {
			if cellwidth.String(l) > cellwidth.String(labels[longest]) {
				longest = i
			}
		}
		lw := cellwidth.String(labels[longest])
		if lw <= 1 {
			break
		}
		labels[longest], _ = fitText(labels[longest], lw-1)
	}
	bw := btnsW()
	btns := make([]string, len(labels))
	for i, l := range labels {
		btns[i] = " " + l + " "
	}
	boxH := 2 + 1 + len(lines) + 1 + 1 + 1
	y0 := max((e.h-boxH)/2, 0)
	x0 := max((e.w-boxW)/2, 0)
	put := func(y int, s string) {
		if y < 0 || y >= len(rows) {
			return
		}
		rows[y] = sidebar.Cut(rows[y], 0, x0) + s + reset + sidebar.Cut(rows[y], x0+boxW, max(e.w-x0-boxW, 0)) + reset
	}
	title, tw := fitText(a.title, boxW-6)
	put(y0, st.panel+st.panelDim+"╭─ "+st.panel+bold+title+reset+st.panel+st.panelDim+" "+strings.Repeat("─", max(boxW-5-tw, 0))+"╮")
	side := func(text string, w int) string {
		return st.panel + st.panelDim + "│" + st.panel + " " + pad(text, w, boxW-3) + st.panelDim + "│"
	}
	y := y0 + 1
	put(y, side("", 0))
	for _, l := range lines {
		y++
		put(y, side(" "+l, 1+cellwidth.String(l)))
	}
	y++
	put(y, side("", 0))
	y++
	// The buttons, right-aligned.
	var sb strings.Builder
	x := x0 + 2 + max(inner-bw, 0)
	sb.WriteString(strings.Repeat(" ", max(inner-bw, 0)))
	e.askHits = e.askHits[:0]
	for i, b := range btns {
		if i > 0 {
			sb.WriteString(st.panel + strings.Repeat(" ", gap))
			x += gap
		}
		style := st.button
		if i == 0 {
			style = st.buttonOn
		}
		w := cellwidth.String(b)
		sb.WriteString(style + b + reset)
		e.askHits = append(e.askHits, hit{y: y, x0: x, x1: x + w, what: strconv.Itoa(i)})
		x += w
	}
	put(y, st.panel+st.panelDim+"│"+st.panel+" "+sb.String()+st.panel+" "+st.panelDim+"│")
	y++
	put(y, side("", 0))
	put(y+1, st.panel+st.panelDim+"╰"+strings.Repeat("─", boxW-2)+"╯")
}
