package search

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
)

// Template is a replacement in VS Code's syntax ($1, $12, $&, $<name>, $$)
// as Go's regexp expands it: "$1px" is group 1 and "px" there, where Go
// would read a group named "1px". A $ that names nothing stays a $. The
// editor's Replace uses it too (D138).
func Template(s string, groups int) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '$' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 == len(s) {
			b.WriteString("$$")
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

// Unescape turns a regular expression replacement's \n, \t and \\ into what
// they stand for, as VS Code does.
func Unescape(s string) string {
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

// Replacement is what each match becomes: with as it is, or with a
// regular expression VS Code's $1 … and \n.
func (m *Matcher) Replacement(with string) func(line string, loc []int) string {
	if !m.regex {
		return func(string, []int) string { return with }
	}
	tmpl := Template(Unescape(with), m.re.NumSubexp())
	return func(line string, loc []int) string {
		return string(m.re.ExpandString(nil, tmpl, line, loc))
	}
}

// Replacer is what the match at runes [col, col+n) of a line becomes with
// with (with itself where there is no such match), for a preview of many
// matches: the matches of the line asked for last are kept, as a long line
// has many.
func (m *Matcher) Replacer(with string) func(line string, col, n int) string {
	if !m.regex {
		return func(string, int, int) string { return with }
	}
	expand := m.Replacement(with)
	last, locs := "", [][]int(nil)
	return func(line string, col, n int) string {
		if locs == nil || line != last {
			last, locs = line, m.locs(line, -1)
		}
		from, to := byteAt(line, col), byteAt(line, col+n)
		i := sort.Search(len(locs), func(k int) bool { return locs[k][0] >= from })
		if i < len(locs) && locs[i][0] == from && locs[i][1] == to {
			return expand(line, locs[i])
		}
		return with
	}
}

// Replace replaces ms, matches of m in the file at path (relative to dir,
// with "/"), with with, against the file as it is now: a match whose line
// is no longer the line it was found in, or that is no match there any
// more, is skipped. The file is written as the editor saves it
// (fileops.WriteKeep), its BOM and line ends kept; a new line in the
// replacement gets the line's own end. It returns how many matches were
// replaced and skipped.
func (m *Matcher) Replace(dir, path string, ms []Match, with string) (done, skipped int, err error) {
	abs := filepath.Join(dir, filepath.FromSlash(path))
	data, hasBOM, ok := text(abs)
	if !ok {
		return 0, len(ms), nil
	}
	byLine := map[int][]Match{}
	for _, mt := range ms {
		byLine[mt.Line] = append(byLine[mt.Line], mt)
	}
	type edit struct {
		from, to int // bytes of data
		text     string
	}
	var edits []edit
	repl := m.Replacement(with)
	lines(data, func(n, at int, b []byte) bool {
		want, ok := byLine[n]
		if !ok {
			return true
		}
		delete(byLine, n)
		line := string(b)
		crlf := at+len(b) < len(data) && data[at+len(b)] == '\r'
		locs := m.locs(line, -1)
		for _, mt := range want {
			if mt.Text != line {
				skipped++
				continue
			}
			from := byteAt(line, mt.Col)
			to := byteAt(line, mt.Col+mt.Len)
			i := sort.Search(len(locs), func(k int) bool { return locs[k][0] >= from })
			if i == len(locs) || locs[i][0] != from || locs[i][1] != to {
				skipped++
				continue
			}
			t := repl(line, locs[i])
			if crlf {
				t = strings.ReplaceAll(t, "\n", "\r\n")
			}
			edits = append(edits, edit{at + from, at + to, t})
			done++
		}
		return len(byLine) > 0
	})
	for _, rest := range byLine {
		skipped += len(rest) // past the file's end now
	}
	if done == 0 {
		return 0, skipped, nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].from < edits[j].from })
	var out []byte
	if hasBOM {
		out = append(out, bom...)
	}
	last := 0
	for _, e := range edits {
		if e.from < last {
			done-- // overlapping (the same match twice): once is enough
			continue
		}
		out = append(append(out, data[last:e.from]...), e.text...)
		last = e.to
	}
	out = append(out, data[last:]...)
	if err := fileops.WriteKeep(abs, out); err != nil {
		return 0, len(ms), err
	}
	return done, skipped, nil
}

// byteAt is the byte offset of rune col of line (its end past its runes).
func byteAt(line string, col int) int {
	at := 0
	for n := 0; n < col && at < len(line); n++ {
		_, size := utf8.DecodeRuneInString(line[at:])
		at += size
	}
	return at
}
