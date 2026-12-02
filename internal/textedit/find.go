package textedit

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FindOptions are Find's toggles (VS Code's Aa, ab and .*).
type FindOptions struct {
	Case  bool // match case
	Word  bool // whole words only
	Regex bool // the query is a regular expression (Go's RE2)
}

// Match is a match of Find on one line: runes [From, To).
type Match struct{ Line, From, To int }

// Start is where the match starts.
func (m Match) Start() Pos { return Pos{m.Line, m.From} }

// Stop is where it ends.
func (m Match) Stop() Pos { return Pos{m.Line, m.To} }

// MaxMatches bounds what Find returns.
const MaxMatches = 20000

// Find is every match of query in the text, in order; a match does not
// cross lines. An invalid regular expression is an error.
func (b *Buffer) Find(query string, o FindOptions) ([]Match, error) {
	if query == "" {
		return nil, nil
	}
	var re *regexp.Regexp
	if o.Regex {
		expr := query
		if !o.Case {
			expr = "(?i)" + expr
		}
		var err error
		if re, err = regexp.Compile(expr); err != nil {
			return nil, err
		}
	}
	q := []rune(query)
	if !o.Case {
		q = lower(q)
	}
	var out []Match
	for i, l := range b.lines {
		if o.Regex {
			s := string(l)
			for _, loc := range re.FindAllStringIndex(s, -1) {
				if loc[0] == loc[1] {
					continue // nothing to show for an empty match
				}
				from := utf8.RuneCountInString(s[:loc[0]])
				to := from + utf8.RuneCountInString(s[loc[0]:loc[1]])
				if o.Word && !wholeWord(l, from, to) {
					continue
				}
				if out = append(out, Match{i, from, to}); len(out) >= MaxMatches {
					return out, nil
				}
			}
			continue
		}
		hay := l
		if !o.Case {
			hay = lower(l)
		}
		for at := 0; at+len(q) <= len(hay); {
			k := index(hay[at:], q)
			if k < 0 {
				break
			}
			from := at + k
			to := from + len(q)
			if !o.Word || wholeWord(l, from, to) {
				if out = append(out, Match{i, from, to}); len(out) >= MaxMatches {
					return out, nil
				}
				at = to
				continue
			}
			at = from + 1
		}
	}
	return out, nil
}

// lower is r in lower case, a rune for a rune (so columns stay columns).
func lower(r []rune) []rune {
	out := make([]rune, len(r))
	for i, c := range r {
		out[i] = unicode.ToLower(c)
	}
	return out
}

// index is where q first is in s (-1: not there).
func index(s, q []rune) int {
	if len(q) == 0 {
		return 0
	}
outer:
	for i := 0; i+len(q) <= len(s); i++ {
		if s[i] != q[0] {
			continue
		}
		for k := 1; k < len(q); k++ {
			if s[i+k] != q[k] {
				continue outer
			}
		}
		return i
	}
	return -1
}

// wholeWord reports whether [from, to) of l is not inside a longer word.
func wholeWord(l []rune, from, to int) bool {
	if from > 0 && IsWord(l[from-1]) && IsWord(l[from]) {
		return false
	}
	if to < len(l) && IsWord(l[to]) && IsWord(l[to-1]) {
		return false
	}
	return true
}

// Next is the index of the first match at or after p (around to the first
// when none is), -1 when there is none.
func Next(ms []Match, p Pos) int {
	for i, m := range ms {
		if !m.Start().Before(p) {
			return i
		}
	}
	if len(ms) == 0 {
		return -1
	}
	return 0
}

// Prev is the index of the last match that starts before p (around to the
// last), -1 when there is none.
func Prev(ms []Match, p Pos) int {
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].Start().Before(p) {
			return i
		}
	}
	return len(ms) - 1
}

// SearchTerm is what Find starts with: the selection when it is on one
// line, else the word at the cursor.
func (b *Buffer) SearchTerm() string {
	if from, to, ok := b.Selection(); ok {
		if from.Line != to.Line {
			return ""
		}
		return b.TextOf(from, to)
	}
	from, to := b.WordAt(b.cur)
	if s := b.TextOf(from, to); strings.TrimSpace(s) != "" && IsWord([]rune(s)[0]) {
		return s
	}
	return ""
}
