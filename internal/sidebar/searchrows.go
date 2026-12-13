package sidebar

import (
	"path"
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/search"
)

// The Search view drawn (§9.3 "Search in the side panel", D140).

// renderSearch is the Search view: the title with its buttons, the boxes,
// the message (and Replace All's question), then the results, which
// scroll.
func renderSearch(m Model, w, h int) ([]Line, ListView) {
	f := m.Search
	ic := m.icons()
	do := func(sec string) Action { return Action{Kind: ActSearchDo, Section: sec} }
	tipped := func(c Cell, label string) Cell {
		c.Tip = label
		return c
	}
	fold := tipped(button(ic.Collapse, muted, do("collapse")), i18n.T("search.collapse_all"))
	if f.allFolded() {
		fold = tipped(button(ic.Expand, muted, do("expand")), i18n.T("search.expand_all"))
	}
	btns := []Cell{
		tipped(button(ic.Refresh, muted, do("refresh")), i18n.T("search.refresh")),
		tipped(button(ic.Clear, muted, do("clear")), i18n.T("search.clear")),
		fold,
	}
	text, style := " "+i18n.T("search.view_title"), title
	if m.Tip != "" {
		text, style = " "+m.Tip, tipStyle
	}
	head := []Line{buttons(w, Cell{Text: style + fit(text, max(w-width(btns), 0)) + reset}, btns...)}
	head = append(head, f.boxRows(w, ic)...)
	head = append(head, f.messageRows(w, ic)...)
	if f.Confirm {
		head = append(head, f.confirmRows(w)...)
	}

	rows := f.rows()
	n := len(rows)
	if h > 0 {
		n = max(h-len(head), 0)
	}
	top := 0
	if n > 0 && len(rows) > n {
		top = min(max(m.Scroll, 0), len(rows)-n)
	}
	lw := w
	if len(rows) > n {
		lw = w - 1 // the scroll bar's column
	}
	preview := f.previewer()
	// A line's runes once for its rows: a minified file's one long line
	// may have every row.
	cache := map[[2]int][]rune{}
	runesOf := func(i int) []rune {
		k := [2]int{f.first(i), f.Results[i].Line}
		if rs, ok := cache[k]; ok {
			return rs
		}
		rs := []rune(f.Results[i].Text)
		for j, r := range rs {
			if printable(r) != r {
				rs[j] = ' '
			}
		}
		cache[k] = rs
		return rs
	}
	var vis []Line
	for _, r := range rows[top:min(top+n, len(rows))] {
		if r.i < 0 {
			vis = append(vis, f.fileRow(r, lw, ic, m.Icons))
		} else {
			vis = append(vis, f.matchRow(r, lw, ic, preview, runesOf(r.i)))
		}
	}
	return windowed(head, vis, len(rows), top, n, w)
}

// windowed puts the rows shown of a list of total rows (from top, n at a
// time) under head, with the scroll bar when they do not all fit, and
// says which part of it shows (as withList does for a list drawn whole).
func windowed(head, vis []Line, total, top, n, w int) ([]Line, ListView) {
	lv := ListView{Start: len(head), Len: total}
	if n <= 0 || total <= n {
		return append(head, vis...), lv
	}
	lv.N, lv.Top = n, top
	bar := ScrollBar(total, top, n)
	for i, l := range vis {
		cells := l.Cells
		if len(cells) == 0 {
			cells = []Cell{{X: 0, W: w - 1, Text: l.Text, Action: l.Action}}
		}
		cells = append(append([]Cell{}, cells...), Cell{X: w - 1, W: 1, Text: bar[i], Action: Action{Kind: ActScroll, Section: strconv.Itoa(ScrollTo(total, n, i))}})
		vis[i] = Line{Text: compose(cells, w), Action: l.Action, Cells: cells}
	}
	return append(head, vis...), lv
}

// boxRows are the boxes: the query with › (Toggle Replace) on its left and
// Aa ab .* on its right (on a row of their own when the panel is narrow),
// the replacement with Replace All, the files to include and exclude.
func (f SearchState) boxRows(w int, ic Icons) []Line {
	do := func(sec string) Action { return Action{Kind: ActSearchDo, Section: sec} }
	chev := button(ic.fold(!f.Replace), muted, do("replace"))
	chev.Tip = i18n.T("search.toggle_replace")
	toggle := func(on bool, label, sec, tip string) Cell {
		style := muted
		if on {
			style = buttonStyle
		}
		return Cell{W: 3, Text: " " + style + label + reset, Action: do(sec), Tip: i18n.T(tip)}
	}
	toggles := []Cell{
		toggle(f.Case, "Aa", "case", "search.case"),
		toggle(f.Word, "ab", "word", "search.word"),
		toggle(f.Regex, ".*", "regex", "search.regex"),
	}
	lead := chev.W
	fw := w - lead - width(toggles) - 1
	inline := fw >= 12
	if !inline {
		fw = max(w-lead-1, 3)
	}
	row := func(cells ...Cell) Line { return Line{Text: compose(cells, w), Cells: cells} }
	place := func(x int, cells []Cell) []Cell {
		out := make([]Cell, len(cells))
		for i, c := range cells {
			c.X = x
			x += c.W
			out[i] = c
		}
		return out
	}
	q := f.field(boxQuery, lead, fw, i18n.T("search.placeholder"))
	var out []Line
	if inline {
		out = append(out, row(append([]Cell{chev, q}, place(lead+fw, toggles)...)...))
	} else {
		out = append(out, row(chev, q), row(place(lead, toggles)...))
	}
	if f.Replace {
		all := button(ic.ReplaceAll, cyan, do("replace-all"))
		all.Tip, all.X = i18n.T("search.replace_all"), lead+fw
		with := f.field(boxWith, lead, fw, i18n.T("search.replace_placeholder"))
		if all.X+all.W > w {
			out = append(out, row(with))
		} else {
			out = append(out, row(with, all))
		}
	}
	if f.Details {
		out = append(out,
			row(f.field(boxInclude, lead, max(w-lead-1, 3), i18n.T("search.include"))),
			row(f.field(boxExclude, lead, max(w-lead-1, 3), i18n.T("search.exclude"))))
	}
	return out
}

// field draws box b at column x, fw columns wide: its text (from the rune
// that keeps the cursor in sight), or the placeholder while it is empty,
// on the boxes' background, the cursor drawn while it has it. A click on
// it puts the cursor there: its action's Section is the box, its first
// rune shown and the sidebar's column its text starts at.
func (f SearchState) field(b, x, fw int, placeholder string) Cell {
	return fieldCell(f.Box[b], f.Focus == b, f.Focus == b && !f.Away, x, fw, placeholder, func(start int) Action {
		return Action{Kind: ActSearchBox, Section: strconv.Itoa(b) + ":" + strconv.Itoa(start) + ":" + strconv.Itoa(railW+x+1)}
	})
}

// fieldCell draws box fl at column x, fw columns wide (focus: it has the
// cursor; show: the cursor is drawn); act is a click's action, given the
// first rune shown.
func fieldCell(fl Field, focus, show bool, x, fw int, placeholder string, act func(start int) Action) Cell {
	bg := boxBg
	if focus {
		bg = boxFocusBg
	}
	tw := max(fw-2, 1)
	start := 0
	if show {
		start = fieldStart(fl.Text, fl.Cursor, tw)
	}
	var sb strings.Builder
	used := 0
	if len(fl.Text) == 0 {
		if show {
			sb.WriteString(rev + " " + revOff)
			used++
		}
		if tw-used > 0 {
			sb.WriteString(faint + fit(placeholder, tw-used) + fgDefault)
		}
		used = tw
	} else {
		for i := start; i < len(fl.Text); i++ {
			r := fl.Text[i]
			cw := runeWidth(r)
			if used+cw > tw {
				break
			}
			ch := string(r)
			switch {
			case show && i == fl.Cursor && !fl.All:
				ch = rev + ch + revOff
			case fl.All && focus:
				ch = selectBg + ch + bg
			}
			sb.WriteString(ch)
			used += cw
		}
		if show && (fl.Cursor >= len(fl.Text) || fl.All) && used < tw {
			sb.WriteString(rev + " " + revOff)
			used++
		}
	}
	sb.WriteString(strings.Repeat(" ", max(tw-used, 0)))
	return Cell{X: x, W: fw, Text: bg + " " + sb.String() + bg + " " + reset, Action: act(start)}
}

// fieldStart is the first rune a box tw columns wide shows: the start,
// or as far on as keeps the cursor in its last column but one.
func fieldStart(text []rune, cursor, tw int) int {
	cursor = min(max(cursor, 0), len(text))
	start, used := cursor, 0
	for start > 0 && used+runeWidth(text[start-1]) <= tw-1 {
		used += runeWidth(text[start-1])
		start--
	}
	return start
}

// messageRows are the message under the boxes, wrapped, with ⋯ (Toggle
// Search Details) at the right of its first row.
func (f SearchState) messageRows(w int, ic Icons) []Line {
	color := muted
	if f.Details {
		color = cyan
	}
	details := button(ic.More, color, Action{Kind: ActSearchDo, Section: "details"})
	details.Tip = i18n.T("search.details")
	text, style := f.message()
	room := max(w-details.W, 2)
	parts := []string{text}
	if DisplayWidth(text) > room-1 {
		parts = wrapWords(text, room-1)
	}
	out := []Line{buttons(w, Cell{Text: style + fit(" "+parts[0], room) + reset}, details)}
	for _, p := range parts[1:] {
		out = append(out, Line{Text: style + fit(" "+p, w) + reset})
	}
	return out
}

// message is what the message row says, and its color.
func (f SearchState) message() (string, string) {
	switch {
	case f.Err != "":
		return f.Err, yellow
	case f.Replacing:
		return i18n.T("search.replacing"), muted
	case f.Msg != "" && f.Warn:
		return f.Msg, yellow
	case f.Msg != "":
		return f.Msg, green
	case f.Busy:
		return i18n.T("search.searching"), muted
	case f.Query() == "":
		return "", muted
	case len(f.Results) == 0:
		return i18n.T("search.none"), muted
	}
	results := plural(len(f.Results), "search.result_one", "search.result_many")
	if f.Cut {
		results = i18n.T("search.result_more", len(f.Results))
	}
	return i18n.T("search.found", results, plural(f.files(), "search.file_one", "search.file_many")), muted
}

// confirmRows ask before Replace All: the question, then Replace and
// Cancel.
func (f SearchState) confirmRows(w int) []Line {
	q := i18n.T("search.confirm",
		plural(len(f.Results), "search.occ_one", "search.occ_many"),
		plural(f.files(), "search.file_one", "search.file_many"),
		f.Box[boxWith].String())
	var out []Line
	for _, l := range wrapWords(q, max(w-2, 4)) {
		out = append(out, Line{Text: yellow + fit(" "+l, w) + reset})
	}
	half := w / 2
	yes := wideButton(i18n.T("search.confirm_yes"), half, Action{Kind: ActSearchDo, Section: "confirm"})
	label := i18n.T("search.confirm_no")
	if DisplayWidth(label) > w-half-2 {
		label = fit(label, max(w-half-2, 1))
	}
	pad := max(w-half-2-DisplayWidth(label), 0)
	no := Cell{
		X: half, W: w - half,
		Text:   " " + boxFocusBg + strings.Repeat(" ", pad/2) + label + strings.Repeat(" ", pad-pad/2) + reset + " ",
		Action: Action{Kind: ActSearchDo, Section: "cancel"},
	}
	return append(out, Line{Text: compose([]Cell{yes, no}, w), Cells: []Cell{yes, no}})
}

// searchRow is a row of the results: a file's (i -1: its results are
// [first, first+n)) or a match's (result i).
type searchRow struct {
	path     string
	first, n int
	i        int
}

// rows are the results' rows: each file, then its matches unless it is
// folded.
func (f SearchState) rows() []searchRow {
	var out []searchRow
	rs := f.Results
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && rs[j].Path == rs[i].Path {
			j++
		}
		out = append(out, searchRow{path: rs[i].Path, first: i, n: j - i, i: -1})
		if !f.Folded[rs[i].Path] {
			for k := i; k < j; k++ {
				out = append(out, searchRow{path: rs[i].Path, i: k})
			}
		}
		i = j
	}
	return out
}

// fileRow draws a file's row: its fold arrow, icon, name and folder (dim),
// its count at the right; under the pointer, Replace All (while the
// replace box shows) and Dismiss instead of the count.
func (f SearchState) fileRow(r searchRow, w int, ic Icons, theme string) Line {
	key := fileKey(f.Gen, r.path)
	open := Action{Kind: ActSearchFold, Path: r.path, Status: key}
	var btns []Cell
	if f.Hot == key {
		if f.Replace {
			b := button(ic.ReplaceAll, muted, Action{Kind: ActSearchDo, Section: "replace-file", Path: r.path, Status: key})
			b.Tip = i18n.T("search.replace_all")
			btns = append(btns, b)
		}
		b := button(ic.Dismiss, muted, Action{Kind: ActSearchDo, Section: "dismiss-file", Path: r.path, Status: key})
		b.Tip = i18n.T("search.dismiss")
		btns = append(btns, b)
	} else {
		count := " " + strconv.Itoa(r.n) + " "
		btns = []Cell{{W: DisplayWidth(count) + 1, Text: boxFocusBg + white + count + reset + " ", Action: open}}
	}
	room := max(w-width(btns), 0)
	name, dir := path.Base(r.path), path.Dir(r.path)
	if dir == "." {
		dir = ""
	}
	arrow := ic.fold(f.Folded[r.path])
	icon, iw := iconOf(name, false, false).draw(theme)
	lead := 1 + DisplayWidth(arrow) + 1 + iw + 1
	text := " " + muted + arrow + reset + " " + icon + reset + " "
	nw := min(DisplayWidth(name), max(room-lead, 0))
	text += white + fit(name, nw) + reset
	used := lead + nw
	if dir != "" && room-used-2 >= 4 {
		text += "  " + faint + fit(dir, room-used-2) + reset
		used = room
	}
	text += strings.Repeat(" ", max(room-used, 0))
	if room < lead {
		text = strings.Repeat(" ", room)
	}
	return buttons(w, Cell{Text: text, Action: open}, btns...)
}

// matchIndent is a match row's left margin: under its file's name.
const matchIndent = 4

// matchRow draws a match's row: its line from a little before the match,
// the match highlighted (struck through, and the replacement after it,
// while the replace box has text); under the pointer, Replace (while the
// replace box shows) and Dismiss at its right.
func (f SearchState) matchRow(r searchRow, w int, ic Icons, preview func(search.Match) string, line []rune) Line {
	mt := f.Results[r.i]
	key := matchKey(f.Gen, r.i)
	open := Action{
		Kind: ActSearchOpen, Path: mt.Path, Status: key,
		Section: strconv.Itoa(mt.Line) + ":" + strconv.Itoa(mt.Col) + ":" + strconv.Itoa(mt.Len),
	}
	var btns []Cell
	if f.Hot == key {
		if f.Replace {
			b := button(ic.Replace, muted, Action{Kind: ActSearchDo, Section: "replace-one", Status: key})
			b.Tip = i18n.T("search.replace_one")
			btns = append(btns, b)
		}
		b := button(ic.Dismiss, muted, Action{Kind: ActSearchDo, Section: "dismiss", Status: key})
		b.Tip = i18n.T("search.dismiss")
		btns = append(btns, b)
	}
	room := max(w-width(btns), 0)
	text := strings.Repeat(" ", min(matchIndent, room)) + matchText(line, mt.Col, mt.Len, room-matchIndent-1, preview(mt))
	used := min(matchIndent, room) + max(room-matchIndent-1, 0)
	text += strings.Repeat(" ", max(room-used, 0))
	return buttons(w, Cell{Text: text, Action: open}, btns...)
}

// previewer is what a match's row shows its replacement as ("": none):
// while the replace box shows and has text, each match's own ($1 … with
// a regular expression).
func (f SearchState) previewer() func(search.Match) string {
	with := f.Box[boxWith].String()
	if !f.Replace || with == "" {
		return func(search.Match) string { return "" }
	}
	m, err := search.Compile(f.Query(), f.options())
	if err != nil {
		return func(search.Match) string { return with }
	}
	at := m.Replacer(with)
	return func(mt search.Match) string { return at(mt.Text, mt.Col, mt.Len) }
}

// first is the index of the first result of result i's file: with the
// line, what names a line of the results.
func (f SearchState) first(i int) int {
	for i > 0 && f.Results[i-1].Path == f.Results[i].Path {
		i--
	}
	return i
}

// printable is r as a row draws it: a control character (C0, DEL, C1) a
// space, as the terminal would act on it.
func printable(r rune) rune {
	if r < ' ' || r == 0x7f || r >= 0x80 && r < 0xa0 {
		return ' '
	}
	return r
}

// matchText is a match's line (its runes, controls already spaces) in
// exactly w columns: a little before the match at [col, col+n) (blanks at
// the line's start left out), the match on the search's color (struck
// through, and repl after it, when repl is not ""), what comes after; cut
// with "…". Only a row's worth of a long line is looked at.
func matchText(line []rune, col, n, w int, repl string) string {
	if w <= 0 {
		return ""
	}
	col = min(max(col, 0), len(line))
	end := min(col+max(n, 0), len(line))
	start := 0
	for start < col && line[start] == ' ' {
		start++
	}
	// Keep the match in sight: a third of the row at most before it.
	keep := max(w/3, 6)
	before := line[start:col]
	cut := len(before) > keep
	if cut {
		before = before[len(before)-keep:]
	}
	if cut || runesWidth(before) > keep {
		used, k := 0, len(before)
		for k > 0 && used+runeWidth(before[k-1]) <= keep-1 {
			used += runeWidth(before[k-1])
			k--
		}
		before = append([]rune{'…'}, before[k:]...)
	}
	match, after := line[col:end], line[end:]
	more := false
	if len(match) > w {
		match, more = match[:w], true
	}
	if len(after) > w {
		after, more = after[:w], true
	}
	repl = strings.Map(printable, strings.NewReplacer("\r\n", "↵", "\n", "↵").Replace(repl))
	if r := []rune(repl); len(r) > w {
		repl, more = string(r[:w]), true
	}
	type piece struct {
		style string
		text  []rune
	}
	pieces := []piece{{"", before}, {searchHit, match}}
	if repl != "" {
		pieces[1].style = searchDel
		pieces = append(pieces, piece{searchIns, []rune(repl)})
	}
	pieces = append(pieces, piece{"", after})
	total := 0
	for _, p := range pieces {
		total += runesWidth(p.text)
	}
	more = more || total > w
	limit := w
	if more {
		limit = w - 1 // the last column says more is left
	}
	var sb strings.Builder
	used := 0
	for _, p := range pieces {
		sb.WriteString(p.style)
		for _, r := range p.text {
			cw := runeWidth(r)
			if used+cw > limit {
				break
			}
			sb.WriteRune(r)
			used += cw
		}
		if p.style != "" {
			sb.WriteString(reset)
		}
	}
	if more {
		return sb.String() + strings.Repeat(" ", max(w-1-used, 0)) + muted + "…" + reset
	}
	return sb.String() + strings.Repeat(" ", max(w-used, 0))
}

// runesWidth is the columns rs take.
func runesWidth(rs []rune) int {
	n := 0
	for _, r := range rs {
		n += runeWidth(r)
	}
	return n
}
