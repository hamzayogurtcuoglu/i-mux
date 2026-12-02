package editview

import (
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
)

// finder is the Find box (Ctrl+F): its query and toggles, and the matches
// in the open tab.
type finder struct {
	field
	opts    textedit.FindOptions
	matches []textedit.Match
	at      int  // the match gone to (-1: none)
	bad     bool // the query is no regular expression
	stale   bool // the text, the tab or the query changed: look again
	focused bool // typing goes to the box
	doc     *Doc
	from    textedit.Pos // where finding as one types starts

	// Replace (T131.3): its row shows, its text, and whether typing goes
	// to it rather than to the query.
	replacing bool
	with      field
	inWith    bool
}

// field is a line of text being typed, with its cursor.
type field struct {
	text []rune
	pos  int
	all  bool // all of it is selected: typing replaces it
}

func (f *field) String() string { return string(f.text) }

// insert types s at the cursor (over all of it when it is selected).
func (f *field) insert(s string) {
	if f.all {
		f.text, f.pos, f.all = nil, 0, false
	}
	r := []rune(s)
	f.text = append(f.text[:f.pos], append(r, f.text[f.pos:]...)...)
	f.pos += len(r)
}

// edit applies an editing key; it reports whether it was one.
func (f *field) edit(ev event) bool {
	switch ev.key {
	case "backspace":
		if f.all {
			f.text, f.pos, f.all = nil, 0, false
		} else if f.pos > 0 {
			f.text = append(f.text[:f.pos-1], f.text[f.pos:]...)
			f.pos--
		}
	case "delete":
		if f.all {
			f.text, f.pos, f.all = nil, 0, false
		} else if f.pos < len(f.text) {
			f.text = append(f.text[:f.pos], f.text[f.pos+1:]...)
		}
	case "ctrl+backspace", "alt+backspace", "ctrl+w":
		if f.all {
			f.text, f.pos, f.all = nil, 0, false
			break
		}
		i := f.pos
		for i > 0 && f.text[i-1] == ' ' {
			i--
		}
		for i > 0 && f.text[i-1] != ' ' {
			i--
		}
		f.text = append(f.text[:i], f.text[f.pos:]...)
		f.pos = i
	case "left":
		f.pos, f.all = max(f.pos-1, 0), false
	case "right":
		f.pos, f.all = min(f.pos+1, len(f.text)), false
	case "home":
		f.pos, f.all = 0, false
	case "end":
		f.pos, f.all = len(f.text), false
	case "ctrl+a":
		f.all, f.pos = true, len(f.text)
	default:
		if ev.text == "" {
			return false
		}
		f.insert(ev.text)
	}
	return true
}

// openFind opens Find (or goes back to it) with the selection or the word
// at the cursor in it, all of it selected.
func (e *Editor) openFind() {
	d := e.doc()
	if d == nil || d.Problem != "" {
		return
	}
	if e.find == nil {
		e.find = &finder{at: -1}
	}
	f := e.find
	if term := d.Buf.SearchTerm(); term != "" {
		f.text = []rune(term)
	}
	f.pos, f.all, f.focused, f.stale, f.inWith = len(f.text), len(f.text) > 0, true, true, false
	from, _, _ := d.Buf.Selection()
	f.from = from
	e.jump = nil
	e.refreshFind()
}

// refreshFind finds the query in the open tab again when something
// changed.
func (e *Editor) refreshFind() {
	f, d := e.find, e.doc()
	if f == nil || d == nil {
		return
	}
	if !f.stale && f.doc == d {
		return
	}
	f.stale, f.doc, f.bad = false, d, false
	ms, err := d.Buf.Find(f.String(), f.opts)
	if err != nil {
		f.bad = true
	}
	f.matches = ms
	f.at = -1
	if from, to, ok := d.Buf.Selection(); ok {
		for i, m := range ms {
			if m.Start() == from && m.Stop() == to {
				f.at = i
			}
		}
	}
}

// findFirst goes to the first match from where finding started (as the
// query is typed).
func (e *Editor) findFirst() {
	e.refreshFind()
	f, d := e.find, e.doc()
	if f == nil || d == nil || len(f.matches) == 0 {
		return
	}
	e.goMatch(d, textedit.Next(f.matches, f.from))
}

// findNext goes to the next match (forward) or the previous one, around
// the ends.
func (e *Editor) findNext(forward bool) {
	e.refreshFind()
	f, d := e.find, e.doc()
	if f == nil || d == nil {
		return
	}
	if len(f.matches) == 0 {
		if f.String() != "" {
			e.say(msgInfo, i18n.T("editor.no_results"))
		}
		return
	}
	from, to, _ := d.Buf.Selection()
	i := 0
	switch {
	case f.at >= 0 && forward:
		i = (f.at + 1) % len(f.matches)
	case f.at >= 0:
		i = (f.at - 1 + len(f.matches)) % len(f.matches)
	case forward:
		i = textedit.Next(f.matches, to)
	default:
		i = textedit.Prev(f.matches, from)
	}
	e.goMatch(d, i)
}

// goMatch selects match i and shows it.
func (e *Editor) goMatch(d *Doc, i int) {
	f := e.find
	m := f.matches[i]
	d.Buf.Select(m.Start(), m.Stop())
	f.at = i
	e.reveal(d, true)
}

// findKey is a key typed in the Find box; false for one it leaves to the
// text.
func (e *Editor) findKey(ev event) bool {
	f := e.find
	switch ev.key {
	case "esc":
		e.find = nil
		return true
	case "enter":
		if f.inWith {
			e.replaceOne()
		} else {
			e.findNext(true)
		}
		return true
	case "down":
		e.findNext(true)
		return true
	case "shift+enter", "up":
		e.findNext(false)
		return true
	case "alt+enter", "ctrl+alt+enter":
		if f.replacing {
			e.replaceAll()
		}
		return true
	case "tab", "shift+tab":
		if f.replacing {
			f.inWith = !f.inWith
		} else {
			f.focused = false
		}
		return true
	case "alt+c":
		f.opts.Case = !f.opts.Case
	case "alt+w":
		f.opts.Word = !f.opts.Word
	case "alt+r":
		f.opts.Regex = !f.opts.Regex
	default:
		if f.inWith {
			if !f.with.edit(ev) {
				return strings.HasPrefix(ev.key, "ctrl+") || strings.HasPrefix(ev.key, "alt+")
			}
			return true
		}
		before := f.String()
		if !f.edit(ev) {
			return strings.HasPrefix(ev.key, "ctrl+") || strings.HasPrefix(ev.key, "alt+")
		}
		if f.String() == before {
			return true
		}
	}
	f.stale = true
	e.findFirst()
	return true
}

// count is "3 of 12" (or "No results") for the Find box.
func (f *finder) count() string {
	switch {
	case f.String() == "":
		return ""
	case f.bad:
		return i18n.T("editor.find_bad")
	case len(f.matches) == 0:
		return i18n.T("editor.no_results")
	case f.at < 0 && len(f.matches) == 1:
		return i18n.T("editor.find_one")
	case f.at < 0:
		return i18n.T("editor.find_count", len(f.matches))
	}
	return i18n.T("editor.find_at", f.at+1, len(f.matches))
}

// jumper is Go to Line (Ctrl+G).
type jumper struct {
	field
	bad bool
}

func (j *jumper) typed(s string) {
	j.insert(strings.TrimSpace(s))
	j.bad = false
}

// openJump opens Go to Line.
func (e *Editor) openJump() {
	if d := e.doc(); d == nil || d.Problem != "" {
		return
	}
	e.jump = &jumper{}
	if e.find != nil {
		e.find.focused = false
	}
}

// jumpKey is a key typed in Go to Line.
func (e *Editor) jumpKey(ev event) {
	j := e.jump
	switch ev.key {
	case "esc":
		e.jump = nil
	case "enter":
		line, col, err := parseJump(j.String())
		if err != nil {
			j.bad = true
			return
		}
		e.jump = nil
		if d := e.doc(); d != nil {
			e.goTo(d, min(line, d.Buf.Lines()), col, 0)
		}
	default:
		if ev.text != "" && !strings.ContainsAny(ev.text, "0123456789:") {
			return
		}
		j.edit(ev)
		j.bad = false
	}
}
