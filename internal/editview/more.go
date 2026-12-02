package editview

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/cellwidth"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/syntax"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// More of VS Code's editing (T131.3): brackets and quotes in pairs, line
// comments and lines, Replace, and the tabs' and the text's menus.

// brackets are the pairs typing closes.
const brackets = "()[]{}"

// closeBefore are what a pair may be closed before (VS Code's
// autoCloseBefore), besides a blank and the line's end.
const closeBefore = ";:.,=}])>"

// typeKey types one character with VS Code's pairs: an opening bracket or
// a quote gets its closer, or surrounds the selection; a closer typed where
// it already is steps over it.
func (e *Editor) typeKey(d *Doc, text string) {
	b := d.Buf
	r := []rune(text)
	if len(r) != 1 || d.Lang.ID == "plaintext" || d.Lang.ID == "" {
		b.Type(text)
		return
	}
	c := r[0]
	_, _, sel := b.Selection()
	if i := strings.IndexRune(brackets, c); i >= 0 {
		if i%2 == 1 { // a closer
			if !b.StepOver(c) {
				b.Type(text)
			}
			return
		}
		closer := string(rune(brackets[i+1]))
		if sel || closes(b.Next()) {
			b.Pair(text, closer)
			return
		}
		b.Type(text)
		return
	}
	if strings.ContainsRune(d.Lang.quotes(), c) {
		switch {
		case sel:
			b.Pair(text, text)
		case b.StepOver(c):
		case !textedit.IsWord(b.Prev()) && b.Prev() != c && closes(b.Next()) && !e.inStringOrComment(d):
			b.Pair(text, text)
		default:
			b.Type(text)
		}
		return
	}
	b.Type(text)
}

// closes reports whether a pair may be closed before r.
func closes(r rune) bool {
	return r == 0 || unicode.IsSpace(r) || strings.ContainsRune(closeBefore, r)
}

// inStringOrComment reports whether the cursor is in a string or a
// comment, by the tab's colors (no colors: no): a string open up to the
// cursor counts, one closed right before it does not.
func (e *Editor) inStringOrComment(d *Doc) bool {
	c := d.Buf.Cursor()
	if d.hl == nil || c.Col == 0 {
		return false
	}
	kinds := d.hl.line(d.Buf, c.Line)
	if c.Col > len(kinds) {
		return false
	}
	str := func(k syntax.Kind) bool { return k == syntax.String || k == syntax.Escape }
	switch k := kinds[c.Col-1]; {
	case k == syntax.Comment:
		return true
	case !str(k):
		return false
	case c.Col < len(kinds) && str(kinds[c.Col]):
		return true // it goes on after the cursor
	}
	l := d.Buf.Line(c.Line)
	s := c.Col - 1
	for s > 0 && str(kinds[s-1]) {
		s--
	}
	q := l[c.Col-1]
	closed := s < c.Col-1 && kinds[c.Col-1] == syntax.String && q == l[s] && strings.ContainsRune("\"'`", q)
	return !closed
}

// pairsFor are the pairs Backspace deletes together in d.
func pairsFor(d *Doc) string {
	if d.Lang.ID == "plaintext" || d.Lang.ID == "" {
		return ""
	}
	p := brackets
	for _, q := range d.Lang.quotes() {
		p += string(q) + string(q)
	}
	return p
}

// lineKey is a key on whole lines: comments, moving, copying, deleting;
// it reports whether it was one.
func (e *Editor) lineKey(d *Doc, key string) bool {
	b := d.Buf
	v := b.Version()
	switch key {
	case "ctrl+/":
		b.ToggleComment(d.Lang.Comment, d.Lang.block())
	case "alt+up":
		b.MoveLines(-1)
	case "alt+down":
		b.MoveLines(1)
	case "alt+shift+up":
		b.CopyLines(-1)
	case "alt+shift+down":
		b.CopyLines(1)
	case "ctrl+shift+k":
		b.DeleteLines()
	default:
		return false
	}
	if b.Version() != v {
		e.edited(d)
	}
	e.reveal(d, false)
	return true
}

// --- Replace -----------------------------------------------------------

// openReplace opens Find with its replacement row (Ctrl+H, Ctrl+R): typing
// goes to the replacement when the query is there already.
func (e *Editor) openReplace() {
	e.openFind()
	if f := e.find; f != nil {
		f.replacing = true
		f.inWith = f.String() != ""
		f.with.all, f.with.pos = len(f.with.text) > 0, len(f.with.text)
	}
}

// replacer is what each match is replaced with: the replacement, with $1 …
// of a regular expression's groups, and \n and \t, as VS Code's.
func (e *Editor) replacer(d *Doc) func(m textedit.Match) string {
	f := e.find
	repl := f.with.String()
	if !f.opts.Regex {
		return func(textedit.Match) string { return repl }
	}
	repl = unescape(repl)
	expr := f.String()
	if !f.opts.Case {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return func(textedit.Match) string { return repl }
	}
	tmpl := template(repl, re.NumSubexp())
	at, line := -1, ""
	var locs [][]int
	return func(m textedit.Match) string {
		runes := d.Buf.Line(m.Line)
		if m.Line != at {
			at, line = m.Line, string(runes)
			locs = re.FindAllStringSubmatchIndex(line, -1)
		}
		from := len(string(runes[:m.From]))
		to := from + len(string(runes[m.From:m.To]))
		for _, loc := range locs {
			if loc[0] == from && loc[1] == to {
				return string(re.ExpandString(nil, tmpl, line, loc))
			}
		}
		return repl
	}
}

// template is a replacement in VS Code's syntax ($1, $12, $&, $<name>,
// $$) as Go's regexp expands it: "$1px" is group 1 and "px" there, where
// Go would read a group named "1px". A $ that names nothing stays.
func template(s string, groups int) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '$' || i+1 == len(s) {
			if s[i] == '$' {
				b.WriteString("$$")
			} else {
				b.WriteByte(s[i])
			}
			continue
		}
		c := s[i+1]
		switch {
		case c == '$':
			b.WriteString("$$")
			i++
		case c == '&':
			b.WriteString("${0}")
			i++
		case c >= '0' && c <= '9':
			n, w := int(c-'0'), 1
			if i+2 < len(s) && s[i+2] >= '0' && s[i+2] <= '9' {
				if nn := n*10 + int(s[i+2]-'0'); nn <= groups {
					n, w = nn, 2
				}
			}
			b.WriteString("${" + strconv.Itoa(n) + "}")
			i += w
		case c == '<' && strings.IndexByte(s[i+2:], '>') > 0:
			j := strings.IndexByte(s[i+2:], '>')
			b.WriteString("${" + s[i+2:i+2+j] + "}")
			i += 2 + j
		default:
			b.WriteString("$$")
		}
	}
	return b.String()
}

// unescape turns a regular expression replacement's \n, \t and \\ into
// what they stand for.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// replaceOne replaces the match gone to (it is selected), then goes to the
// next one; with none gone to, it goes to the next one first.
func (e *Editor) replaceOne() {
	e.refreshFind()
	f, d := e.find, e.doc()
	if f == nil || d == nil || len(f.matches) == 0 {
		return
	}
	from, to, _ := d.Buf.Selection()
	if f.at < 0 || f.at >= len(f.matches) || f.matches[f.at].Start() != from || f.matches[f.at].Stop() != to {
		f.at = -1
		e.findNext(true)
		return
	}
	m := f.matches[f.at]
	text := e.replacer(d)(m)
	d.Buf.ReplaceMatches([]textedit.Match{m}, []string{text})
	e.edited(d)
	e.refreshFind()
	if len(f.matches) > 0 {
		e.goMatch(d, textedit.Next(f.matches, textedit.End(m.Start(), text)))
	} else {
		e.reveal(d, false)
	}
}

// replaceAll replaces every match, as one step to undo.
func (e *Editor) replaceAll() {
	e.refreshFind()
	f, d := e.find, e.doc()
	if f == nil || d == nil || len(f.matches) == 0 {
		return
	}
	with := e.replacer(d)
	texts := make([]string, len(f.matches))
	for i, m := range f.matches {
		texts[i] = with(m)
	}
	n := len(f.matches)
	d.Buf.ReplaceMatches(f.matches, texts)
	e.edited(d)
	e.reveal(d, false)
	if n == 1 {
		e.say(msgOK, i18n.T("editor.replaced_one"))
	} else {
		e.say(msgOK, i18n.T("editor.replaced", n))
	}
}

// --- Menus ---------------------------------------------------------------

// menu is a box of choices at the pointer: a tab's menu, the text's.
type menu struct {
	x, y  int // its top left corner on the screen
	w, h  int
	items []menuItem
	sel   int // the item under the pointer or chosen with ↑ ↓ (-1: none)
}

// menuItem is one choice (a line between groups when label is "").
type menuItem struct {
	label string
	keys  string // its key, shown at the right
	do    func()
}

// openMenu opens a menu with its corner at screen cell (x, y), inside the
// editor.
func (e *Editor) openMenu(x, y int, items []menuItem) {
	e.menu = &menu{x: x, y: y, items: items, sel: -1}
	e.jump = nil
	e.placeMenu()
}

// placeMenu sizes the open menu and keeps it inside the editor.
func (e *Editor) placeMenu() {
	m := e.menu
	lw, kw := 0, 0
	for _, it := range m.items {
		lw = max(lw, cellwidth.String(it.label))
		kw = max(kw, cellwidth.String(it.keys))
	}
	inner := lw
	if kw > 0 {
		inner += 3 + kw
	}
	m.w = min(inner+4, e.w)
	m.h = len(m.items) + 2
	m.x = min(max(m.x, 0), max(e.w-m.w, 0))
	m.y = min(max(m.y, 0), max(e.h-m.h, 0))
}

// tabMenu is tab i's menu (a right-click on it).
func (e *Editor) tabMenu(i int) []menuItem {
	d := e.docs[i]
	// closing closes the tabs but those keep keeps, d shown.
	closing := func(keep func(k int, o *Doc) bool) func() {
		return func() {
			at := e.indexOf(d)
			var ds []*Doc
			for k, o := range e.docs {
				if !keep(k, o) {
					ds = append(ds, o)
				}
			}
			e.Show(at)
			e.closeTabs(ds)
		}
	}
	copyText := func(text string) func() {
		return func() {
			e.copyOut(text, false)
			e.say(msgOK, i18n.T("editor.copied", text))
		}
	}
	items := []menuItem{
		{label: i18n.T("editor.menu_close"), keys: "Ctrl+W", do: func() { e.Close(e.indexOf(d)) }},
		{label: i18n.T("editor.menu_close_others"), do: closing(func(_ int, o *Doc) bool { return o == d })},
		{label: i18n.T("editor.menu_close_right"), do: closing(func(k int, _ *Doc) bool { return k <= e.indexOf(d) })},
		{label: i18n.T("editor.menu_close_saved"), do: closing(func(_ int, o *Doc) bool { return o.Dirty() })},
		{label: i18n.T("editor.menu_close_all"), keys: "Ctrl+Q", do: e.Quit},
		{},
		{label: i18n.T("editor.menu_copy_path"), do: copyText(d.Path)},
		{label: i18n.T("editor.menu_copy_rel"), do: copyText(filepath.ToSlash(e.rel(d.Path)))},
	}
	if e.host != nil {
		items = append(items, menuItem{label: i18n.T("editor.menu_reveal"), do: func() { e.host.ShowInFiles(d.Path) }})
	}
	return items
}

// textMenu is the text's menu (a right-click in it, Shift+F10): each item
// acts on the text, wherever the focus was.
func (e *Editor) textMenu() []menuItem {
	on := func(f func(d *Doc)) func() {
		return func() {
			if d := e.doc(); d != nil && d.Problem == "" {
				f(d)
			}
		}
	}
	return []menuItem{
		{label: i18n.T("editor.menu_cut"), keys: "Ctrl+X", do: on(e.cut)},
		{label: i18n.T("editor.menu_copy"), keys: "Ctrl+C", do: on(e.copy)},
		{label: i18n.T("editor.menu_paste"), keys: "Ctrl+V", do: on(e.paste)},
		{},
		{label: i18n.T("editor.menu_select_all"), keys: "Ctrl+A", do: on(func(d *Doc) { d.Buf.SelectAll() })},
		{},
		{label: i18n.T("editor.menu_find"), keys: "Ctrl+F", do: e.openFind},
		{label: i18n.T("editor.menu_replace"), keys: "Ctrl+R", do: e.openReplace},
		{label: i18n.T("editor.menu_goto"), keys: "Ctrl+G", do: e.openJump},
		{},
		{label: i18n.T("editor.menu_comment"), keys: "Ctrl+/", do: on(func(d *Doc) { e.lineKey(d, "ctrl+/") })},
	}
}

// toText gives the text the focus: a menu of the text acts there.
func (e *Editor) toText() {
	e.jump = nil
	if e.find != nil {
		e.find.focused = false
	}
}

// openTextMenu opens the text's menu at the cursor (Shift+F10, the menu
// key).
func (e *Editor) openTextMenu() {
	d := e.doc()
	if d == nil || d.Problem != "" {
		return
	}
	e.toText()
	e.lay = e.layout()
	e.clampScroll(d)
	cx, cy, show := e.cursorAt(d)
	if !show {
		cx, cy = e.lay.textX, e.lay.textY
	}
	e.openMenu(cx, cy+1, e.textMenu())
}

// menuKey is a key while a menu is open.
func (e *Editor) menuKey(ev event) {
	m := e.menu
	move := func(step int) {
		n := len(m.items)
		if m.sel < 0 && step < 0 {
			m.sel = 0
		}
		for k := 0; k < n; k++ {
			m.sel = ((m.sel+step)%n + n) % n
			if m.items[m.sel].label != "" {
				return
			}
		}
	}
	switch ev.key {
	case "esc", "ctrl+c", "shift+f10", "menu":
		e.menu = nil
	case "down", "tab":
		move(1)
	case "up", "shift+tab":
		move(-1)
	case "home":
		m.sel = -1
		move(1)
	case "end":
		m.sel = 0
		move(-1)
	case "enter", " ":
		e.choose(m.sel)
	}
}

// choose takes item i of the open menu.
func (e *Editor) choose(i int) {
	m := e.menu
	e.menu = nil
	if m == nil || i < 0 || i >= len(m.items) || m.items[i].do == nil {
		return
	}
	m.items[i].do()
}

// menuAt is the item of the open menu at screen cell (x, y): -1 on its
// border or a line, -2 outside it.
func (e *Editor) menuAt(x, y int) int {
	m := e.menu
	if x < m.x || x >= m.x+m.w || y < m.y || y >= m.y+m.h {
		return -2
	}
	i := y - m.y - 1
	if i < 0 || i >= len(m.items) || m.items[i].label == "" {
		return -1
	}
	return i
}

// menuMouse is a mouse report while a menu is open: the pointer marks an
// item, a press takes it, a press outside closes the menu and goes on to
// what is there. It reports whether the menu took the report.
func (e *Editor) menuMouse(ms mouse) bool {
	if e.menu == nil {
		return false
	}
	i := e.menuAt(ms.x, ms.y)
	switch {
	case ms.motion:
		if i >= 0 {
			e.menu.sel = i
		}
		return true
	case ms.release, ms.wheel != 0, ms.wheelX != 0:
		return true
	case i >= 0:
		e.choose(i)
		return true
	case i == -1:
		return true
	}
	e.menu = nil
	return false
}

// menuBox draws the open menu over rows.
func (e *Editor) menuBox(rows []string) {
	e.placeMenu()
	m := e.menu
	put := func(y int, s string) {
		if y < 0 || y >= len(rows) {
			return
		}
		rows[y] = sidebar.Cut(rows[y], 0, m.x) + s + reset + sidebar.Cut(rows[y], m.x+m.w, max(e.w-m.x-m.w, 0)) + reset
	}
	border := st.panel + st.panelDim
	inner := max(m.w-2, 0)
	put(m.y, border+"╭"+strings.Repeat("─", inner)+"╮")
	for i, it := range m.items {
		if it.label == "" {
			put(m.y+1+i, border+"├"+strings.Repeat("─", inner)+"┤")
			continue
		}
		style, dim := st.panel, st.panel+st.panelDim
		if i == m.sel {
			style, dim = st.buttonOn, st.buttonOn
		}
		room := max(m.w-4, 0)
		keys := it.keys
		kw := cellwidth.String(keys)
		if kw+3 > room {
			keys, kw = "", 0
		}
		lroom := room
		if kw > 0 {
			lroom -= kw + 3
		}
		label, lw := fitText(it.label, lroom)
		gap := max(room-lw-kw, 0)
		put(m.y+1+i, border+"│"+style+" "+label+strings.Repeat(" ", gap)+dim+keys+style+" "+border+"│")
	}
	put(m.y+m.h-1, border+"╰"+strings.Repeat("─", inner)+"╯")
}
