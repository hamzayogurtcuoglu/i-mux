package editview

import (
	"strconv"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// What a held button drags.
const (
	dragNone = iota
	dragText
	dragLines
	dragBar
	dragTab // a file's tab along the strip (D144)
)

// clickState counts quick presses on one cell: a double click selects a
// word, a triple click the line.
type clickState struct {
	at    time.Time
	x, y  int
	count int
}

// multiClick is how quick the presses of a double click are.
const multiClick = 400 * time.Millisecond

// Mouse does what a mouse report asks.
func (e *Editor) Mouse(m mouse) {
	lay := e.lay
	if e.ask == nil && e.menuMouse(m) {
		return
	}
	if m.motion && m.button == 3 {
		e.hover(m.x, m.y)
		return
	}
	if m.wheel != 0 || m.wheelX != 0 {
		e.wheel(m)
		return
	}
	if m.release {
		if d, side := e.dragDoc, e.dropZone.side; e.drag == dragTab && d != nil && side != "" && side != "centre" {
			e.endDrag()
			e.moveOut(d, "", side, 0) // its own editor split (D144)
			return
		}
		e.endDrag()
		return
	}
	if m.motion {
		e.dragTo(m.x, m.y)
		return
	}
	// A press starts afresh: what a drag out of the pane left (its zone,
	// the engine following it) goes (D144).
	e.endDrag()
	if e.ask != nil {
		if m.button == 0 {
			for _, h := range e.askHits {
				if h.has(m.x, m.y) {
					i, _ := strconv.Atoi(h.what)
					e.answer(i)
				}
			}
		}
		return
	}
	count := 1
	if m.button == 0 {
		now := e.now()
		if e.click.count > 0 && now.Sub(e.click.at) < multiClick && m.x == e.click.x && m.y == e.click.y {
			count = min(e.click.count+1, 3)
		}
		e.click = clickState{at: now, x: m.x, y: m.y, count: count}
	}
	switch {
	case m.y == 0:
		e.tabClick(m, count)
	case m.y == lay.statusY:
		if m.button == 0 && e.posHit.has(m.x, m.y) {
			e.openJump()
		}
	case m.y >= lay.textY && m.y < lay.textY+lay.textH:
		if e.overlayClick(m) {
			return
		}
		switch m.button {
		case 0:
			e.textClick(m, count)
		case 2:
			e.textRightClick(m)
		}
	}
}

// textRightClick opens the text's menu; outside the selection, the cursor
// goes to the click first, as VS Code's does.
func (e *Editor) textRightClick(m mouse) {
	d := e.doc()
	if d == nil || d.Problem != "" || m.x < e.lay.textX || m.x >= e.lay.barX {
		return
	}
	b := d.Buf
	p := e.posAt(d, m.x, m.y)
	from, to, ok := b.Selection()
	if !ok || p.Before(from) || to.Before(p) {
		b.SetCursor(p, false)
	}
	d.wantX = -1
	e.toText()
	e.openMenu(m.x, m.y+1, e.textMenu())
}

// hover follows the pointer over the tabs: the one under it shows ×.
func (e *Editor) hover(x, y int) {
	e.hoverTab = -1
	if y == 0 {
		for _, h := range e.tabHits {
			if x >= h.x0 && x < h.x1 {
				e.hoverTab = h.i
			}
		}
	}
}

// wheel scrolls: three lines a turn, sideways with Shift or Alt (D183: the
// terminals of Windows and VS Code never send a wheel turned with Shift);
// over the tabs, the tabs.
func (e *Editor) wheel(m mouse) {
	d := e.doc()
	if d == nil {
		return
	}
	if m.y == 0 {
		e.tabLeft += 8 * (m.wheel + m.wheelX)
		return
	}
	side := m.shift || m.alt
	switch {
	case e.wrap && (m.wheelX != 0 || side):
		// Nothing to the side: every row fits.
	case m.wheelX != 0:
		d.Left = max(d.Left+6*m.wheelX, 0)
	case side:
		d.Left = max(d.Left+6*m.wheel, 0)
	default:
		e.scroll(d, 3*m.wheel)
	}
	e.clampScroll(d)
}

// tabClick: a press on a tab shows it (a second one keeps a preview), on
// its × closes it; the middle button closes it.
func (e *Editor) tabClick(m mouse, count int) {
	for _, h := range e.tabHits {
		if m.x < h.x0 || m.x >= h.x1 {
			continue
		}
		switch {
		case m.button == 1:
			e.Close(h.i)
		case m.button == 2:
			e.openMenu(m.x, m.y+1, e.tabMenu(h.i))
		case m.button != 0:
		case h.close >= 0 && m.x == h.close:
			e.Close(h.i)
		default:
			e.Show(h.i)
			if count >= 2 {
				e.pin()
			}
			// A drag from here moves the tab (D144).
			e.drag, e.dragDoc = dragTab, e.docs[h.i]
		}
		return
	}
}

// overlayClick is a press on Find or Go to Line; it reports whether one
// took it.
func (e *Editor) overlayClick(m mouse) bool {
	if e.jump != nil && e.jumpHit.has(m.x, m.y) {
		return true
	}
	if e.find == nil {
		return false
	}
	for _, h := range e.findHits {
		if !h.has(m.x, m.y) {
			continue
		}
		f := e.find
		if m.button != 0 {
			return true
		}
		switch h.what {
		case "field":
			f.focused, f.inWith = true, false
		case "with":
			f.focused, f.inWith = true, true
		case "swap":
			f.replacing = !f.replacing
			f.focused, f.inWith = true, f.replacing
		case "replace":
			e.replaceOne()
		case "replace-all":
			e.replaceAll()
		case "case":
			f.opts.Case = !f.opts.Case
			f.stale = true
			e.findFirst()
		case "word":
			f.opts.Word = !f.opts.Word
			f.stale = true
			e.findFirst()
		case "regex":
			f.opts.Regex = !f.opts.Regex
			f.stale = true
			e.findFirst()
		case "prev":
			e.findNext(false)
		case "next":
			e.findNext(true)
		case "close":
			e.find = nil
		}
		return true
	}
	// Elsewhere on the box's row, left of it: the text.
	return false
}

// textClick: a press in the text places the cursor (Shift: selects to it);
// a double click selects a word, a triple click the line; on a line number
// the line; on the bar, scrolls there.
func (e *Editor) textClick(m mouse, count int) {
	d := e.doc()
	if d == nil || d.Problem != "" {
		return
	}
	lay := e.lay
	e.jump = nil
	if e.find != nil {
		e.find.focused = false
	}
	d.wantX = -1
	b := d.Buf
	if m.x >= lay.barX {
		if b.Lines() > lay.textH {
			d.Top, d.TopSeg = sidebar.ScrollTo(b.Lines(), lay.textH, m.y-lay.textY), 0
			e.drag = dragBar
		}
		return
	}
	r, _ := e.rowAt(d, m.y)
	line := r.line
	if m.x < lay.textX {
		// The line numbers: whole lines.
		if m.shift {
			anchor := b.Anchor()
			b.SelectLines(anchor.Line, line)
		} else {
			b.SelectLines(line, line)
		}
		e.drag, e.dragFrom, e.dragUnit = dragLines, textedit.Pos{Line: min(line, b.Lines()-1)}, 3
		return
	}
	p := e.posAt(d, m.x, m.y)
	switch count {
	case 2:
		from, to := b.WordAt(p)
		b.Select(from, to)
		e.dragFrom, e.dragUnit = from, 2
	case 3:
		b.SelectLines(p.Line, p.Line)
		e.dragFrom, e.dragUnit = textedit.Pos{Line: p.Line}, 3
	default:
		b.SetCursor(p, m.shift)
		if !m.shift {
			e.dragFrom = p
		} else {
			e.dragFrom = b.Anchor()
		}
		e.dragUnit = 1
	}
	e.drag = dragText
}

// posAt is the place in the text at screen cell (x, y).
func (e *Editor) posAt(d *Doc, x, y int) textedit.Pos {
	lay := e.lay
	b := d.Buf
	r, ok := e.rowAt(d, y)
	if !ok || r.line >= b.Lines() {
		last := b.Lines() - 1
		return textedit.Pos{Line: last, Col: len(b.Line(last))}
	}
	if y < lay.textY {
		return textedit.Pos{Line: r.line}
	}
	return e.colIn(d, r, x-lay.textX, true)
}

// dragTo follows a drag: the selection grows to the pointer, by words or
// lines after a double or triple click; past the top or bottom the text
// scrolls.
func (e *Editor) dragTo(x, y int) {
	d := e.doc()
	if d == nil || e.drag == dragNone {
		return
	}
	if e.drag == dragTab {
		e.dragTabTo(x, y)
		return
	}
	lay := e.lay
	b := d.Buf
	if e.drag == dragBar {
		d.Top, d.TopSeg = sidebar.ScrollTo(b.Lines(), lay.textH, min(max(y-lay.textY, 0), lay.textH-1)), 0
		e.clampScroll(d)
		return
	}
	switch {
	case y < lay.textY:
		e.scroll(d, -1)
		y = lay.textY
	case y >= lay.textY+lay.textH:
		e.scroll(d, 1)
		y = lay.textY + lay.textH - 1
	}
	x = max(x, lay.textX)
	p := e.posAt(d, x, y)
	switch {
	case e.drag == dragLines || e.dragUnit == 3:
		b.SelectLines(e.dragFrom.Line, p.Line)
	case e.dragUnit == 2:
		from, to := b.WordAt(p)
		af, at := b.WordAt(e.dragFrom)
		if p.Before(e.dragFrom) {
			b.Select(at, from)
		} else {
			b.Select(af, to)
		}
	default:
		b.Select(e.dragFrom, p)
	}
	e.reveal(d, false)
}

// dragTabTo follows a tab dragged along the strip (D144): it takes the
// place where the pointer would be over it, so tabs of other widths do not
// swap back and forth; on the strip's ‹ or › it moves on a place and the
// strip follows.
func (e *Editor) dragTabTo(x, y int) {
	i := e.indexOf(e.dragDoc)
	if i < 0 {
		return
	}
	if y != 0 {
		e.dragOff(x, y)
		return
	}
	e.dropZone = zone{}
	if len(e.tabW) != len(e.docs) {
		return
	}
	if e.tabOff > 0 {
		switch {
		case x < e.tabOff:
			e.moveTab(i, i-1)
			return
		case x >= e.w-1:
			e.moveTab(i, i+1)
			return
		}
	}
	p := x - e.tabOff + e.tabLeft // the column on the whole strip
	var others []int
	for k, w := range e.tabW {
		if k != i {
			others = append(others, w)
		}
	}
	over := func(j int) bool { // the pointer is over the tab were it at place j
		at := 0
		for _, w := range others[:j] {
			at += w
		}
		return p >= at && p < at+e.tabW[i]
	}
	if over(i) {
		return
	}
	for j := range e.docs {
		if j != i && over(j) {
			e.moveTab(i, j)
			return
		}
	}
}

// moveTab puts tab i at place j (Move Editor Left / Right, a tab dragged);
// the tab shown stays the one shown.
func (e *Editor) moveTab(i, j int) {
	if i == j || i < 0 || j < 0 || i >= len(e.docs) || j >= len(e.docs) {
		return
	}
	shown, d := e.doc(), e.docs[i]
	if len(e.tabW) == len(e.docs) {
		// The widths in the new order: more reports of a drag may come
		// before the next frame.
		w := e.tabW[i]
		e.tabW = append(e.tabW[:i], e.tabW[i+1:]...)
		e.tabW = append(e.tabW[:j], append([]int{w}, e.tabW[j:]...)...)
	}
	e.docs = append(e.docs[:i], e.docs[i+1:]...)
	e.docs = append(e.docs[:j], append([]*Doc{d}, e.docs[j:]...)...)
	e.cur = e.indexOf(shown)
}

// dropPlace is where in the tabs a file dropped on column at-1 of the strip
// goes (D152), as the strip was last drawn: before the tab under it, after
// it on its right half, after the last one past them, before the first one
// left of them; -1 for no column (at 0) or no tab drawn.
func (e *Editor) dropPlace(at int) int {
	if at <= 0 || len(e.tabHits) == 0 {
		return -1
	}
	x := at - 1
	first, last := e.tabHits[0], e.tabHits[len(e.tabHits)-1]
	p := -1
	switch {
	case x < first.x0:
		p = first.i
	case x >= last.x1:
		p = last.i + 1
	}
	for _, h := range e.tabHits {
		if x >= h.x0 && x < h.x1 {
			p = h.i
			if 2*(x-h.x0) >= h.x1-h.x0 {
				p++
			}
		}
	}
	return min(p, len(e.docs)) // drawn before a tab closed
}

// zone is where a tab dragged off the strip would go over its own editor
// (D144): side left, right, top, bottom or centre ("" none), and the cells
// that show it.
type zone struct {
	side       string
	x, y, w, h int
}

// dragOff follows a tab dragged off the strip: the first time, the engine
// is asked to follow it out of the pane; over this editor, the zone where
// it would go: the half by the nearest edge (within a third of the width
// or height, as the engine's pane drag), or the whole editor for its
// centre.
func (e *Editor) dragOff(x, y int) {
	if !e.dragOut && e.host != nil {
		e.dragOut = e.host.DragOut(e.dragDoc.Path)
	}
	h := e.h - 1 // under the strip
	if x <= 0 || x >= e.w-1 || y < 1 || y >= h || h < 2 {
		// The outermost cells: on the way out of the pane, where the
		// engine shows the zone from here.
		e.dropZone = zone{}
		return
	}
	fx, fy := (float64(x)+0.5)/float64(e.w), (float64(y-1)+0.5)/float64(h)
	side, d := "left", fx
	for _, c := range []struct {
		s string
		d float64
	}{{"right", 1 - fx}, {"top", fy}, {"bottom", 1 - fy}} {
		if c.d < d {
			side, d = c.s, c.d
		}
	}
	z := zone{side: side, x: 0, y: 1, w: e.w, h: h}
	switch {
	case d >= 1.0/3:
		z.side = "centre"
	case side == "left":
		z.w = (e.w + 1) / 2
	case side == "right":
		z.w = (e.w + 1) / 2
		z.x = e.w - z.w
	case side == "top":
		z.h = (h + 1) / 2
	case side == "bottom":
		z.h = (h + 1) / 2
		z.y = 1 + h - z.h
	}
	e.dropZone = z
}

// drawZone draws the drop zone over rows: its cells' text on the
// selection's background, as the engine draws a pane's.
func (e *Editor) drawZone(rows []string) {
	z := e.dropZone
	if e.drag != dragTab || z.side == "" {
		return
	}
	for r := z.y; r < z.y+z.h && r < len(rows); r++ {
		row := rows[r]
		rows[r] = sidebar.Cut(row, 0, z.x) + reset + st.selBg + sidebar.Plain(sidebar.Cut(row, z.x, z.w)) + reset +
			sidebar.Cut(row, z.x+z.w, max(e.w-z.x-z.w, 0))
	}
}
