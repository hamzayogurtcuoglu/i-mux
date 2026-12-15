// Package links finds the link under a click in a pane's captured lines
// (D206): the cell's OSC 8 link, else a URL written in the text, joined
// across a line break where a program broke it.
package links

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/cellwidth"
)

// MaxLen is the longest link opened.
const MaxLen = 8192

// maxIndent is how far a broken URL's next part may be indented (an agent
// indents its wrapped lines by a few columns).
const maxIndent = 4

// col is one column of a captured line: its text ("" for the second
// column of a wide character) and its OSC 8 link.
type col struct {
	ch   string
	link string
}

// parse is a line captured with -e as columns: escape sequences are
// dropped, OSC 8 links kept on the columns they cover.
func parse(s string) []col {
	var out []col
	link := ""
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == 0x1b && i+1 < len(rs) {
			switch rs[i+1] {
			case '[': // CSI: to its final byte
				j := i + 2
				for j < len(rs) && (rs[j] < 0x40 || rs[j] > 0x7e) {
					j++
				}
				i = j
				continue
			case ']': // OSC: to BEL or ST
				j, body := i+2, []rune{}
				for j < len(rs) && rs[j] != 0x07 && (rs[j] != 0x1b || j+1 >= len(rs) || rs[j+1] != '\\') {
					body = append(body, rs[j])
					j++
				}
				if j < len(rs) && rs[j] == 0x1b {
					j++
				}
				i = j
				if b := string(body); strings.HasPrefix(b, "8;") {
					// OSC 8 ; params ; URI
					if _, uri, ok := strings.Cut(b[2:], ";"); ok {
						link = uri
					}
				}
				continue
			default:
				i++ // a two-byte escape
				continue
			}
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		w := cellwidth.Rune(r)
		if w == 0 {
			if n := len(out); n > 0 {
				out[n-1].ch += string(r) // a combining mark: on the column before
			}
			continue
		}
		out = append(out, col{ch: string(r), link: link})
		if w == 2 {
			out = append(out, col{link: link})
		}
	}
	return out
}

// text is the columns' text, and the byte offset each column starts at.
func text(cols []col) (string, []int) {
	var b strings.Builder
	at := make([]int, len(cols)+1)
	for i, c := range cols {
		at[i] = b.Len()
		b.WriteString(c.ch)
	}
	at[len(cols)] = b.Len()
	return b.String(), at
}

var urlRE = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"'` + "`" + `]+`)

// urlChar reports a character a URL may have (one broken over lines goes on with them).
func urlChar(r rune) bool {
	return r > ' ' && r < 0x7f && !strings.ContainsRune(`<>"'`+"`", r) || r > 0x7f && !unicode.IsSpace(r)
}

// trimmed is the columns without the spaces at their end.
func trimmed(cols []col) []col {
	n := len(cols)
	for n > 0 && strings.TrimSpace(cols[n-1].ch) == "" {
		n--
	}
	return cols[:n]
}

// indent is the columns of spaces a line starts with.
func indent(cols []col) int {
	i := 0
	for i < len(cols) && cols[i].ch == " " {
		i++
	}
	return i
}

// breaks reports whether row i-1's text goes on, broken, on row i: it ends
// within maxIndent+1 columns of the pane's width with a URL (or a broken
// URL's part) running to its end, and row i goes on with URL characters,
// indented maxIndent columns at most.
func breaks(rows [][]col, i, width int) bool {
	if i <= 0 || i >= len(rows) {
		return false
	}
	a, b := trimmed(rows[i-1]), rows[i]
	if len(a) == 0 || len(a) < width-maxIndent-1 || !urlTail(rows, i-1, width) {
		return false
	}
	in := indent(b)
	if in > maxIndent || in >= len(b) {
		return false
	}
	r := []rune(b[in].ch)
	return len(r) > 0 && urlChar(r[0])
}

// urlTail reports whether row i ends with a URL running to its end: one
// that starts there, or the part of one broken from the row above (the
// whole row, after its indent, URL characters).
func urlTail(rows [][]col, i, width int) bool {
	a := trimmed(rows[i])
	s, _ := text(a)
	if loc := urlRE.FindAllStringIndex(s, -1); len(loc) > 0 && loc[len(loc)-1][1] == len(s) {
		return true
	}
	rest, _ := text(a[min(indent(a), len(a)):])
	for _, r := range rest {
		if !urlChar(r) {
			return false
		}
	}
	return rest != "" && breaks(rows, i, width)
}

// At is the link under column x of row (0-based) of lines, captured with
// -e from a pane width columns wide: the OSC 8 link of that cell, else the
// URL written there (joined across a line break where a program broke it).
// Only http and https links are given; ok is false when there is none.
func At(lines []string, row, x, width int) (string, bool) {
	if row < 0 || row >= len(lines) || x < 0 {
		return "", false
	}
	rows := make([][]col, len(lines))
	for i, l := range lines {
		rows[i] = parse(l)
	}
	if x < len(rows[row]) && rows[row][x].link != "" {
		return Safe(rows[row][x].link)
	}
	if x >= len(trimmed(rows[row])) {
		return "", false
	}
	// The logical line the click is on: the rows a URL breaks across.
	first, last := row, row
	for first > 0 && breaks(rows, first, width) {
		first--
	}
	for last+1 < len(rows) && breaks(rows, last+1, width) {
		last++
	}
	var b strings.Builder
	click := -1
	for r := first; r <= last; r++ {
		cols := trimmed(rows[r])
		start := 0
		if r > first {
			start = indent(cols)
		}
		s, at := text(cols[start:])
		if r == row {
			if x < start {
				return "", false
			}
			click = b.Len() + at[x-start]
		}
		b.WriteString(s)
	}
	s := b.String()
	for _, m := range urlRE.FindAllStringIndex(s, -1) {
		u := trimEnd(s[m[0]:m[1]])
		if click >= m[0] && click < m[0]+len(u) {
			return Safe(u)
		}
	}
	return "", false
}

// trimEnd drops what ends a sentence after a URL: punctuation, and closing
// brackets it does not open.
func trimEnd(u string) string {
	for u != "" {
		last := u[len(u)-1]
		switch {
		case strings.IndexByte(".,;:!?*_~", last) >= 0:
			u = u[:len(u)-1]
		case last == ')' && strings.Count(u, "(") < strings.Count(u, ")"),
			last == ']' && strings.Count(u, "[") < strings.Count(u, "]"),
			last == '}' && strings.Count(u, "{") < strings.Count(u, "}"):
			u = u[:len(u)-1]
		default:
			return u
		}
	}
	return u
}

// Safe is u when it is a link to open: http or https with a host, no
// spaces or control characters, at most MaxLen bytes; "www." gets https.
// Other schemes (file:, javascript:, a program's own) never open: a page or
// a program's output could use them to start something.
func Safe(u string) (string, bool) {
	u = strings.TrimSpace(u)
	if len(u) > MaxLen || u == "" {
		return "", false
	}
	for _, r := range u {
		if r <= ' ' || r == 0x7f {
			return "", false
		}
	}
	if len(u) >= 4 && strings.EqualFold(u[:4], "www.") {
		u = "https://" + u
	}
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return "", false
	}
	switch strings.ToLower(p.Scheme) {
	case "http", "https":
		return unquoted.Replace(u), true
	}
	return "", false
}

// unquoted percent-encodes the characters a URL never has unencoded (RFC 3986) and that a
// command line could read as quotes or operators (an OSC 8 link may carry them): the URL
// reaches the browser unchanged, and explorer.exe, open or xdg-open never sees them.
var unquoted = strings.NewReplacer(`"`, "%22", "<", "%3C", ">", "%3E", `\`, "%5C", "^", "%5E",
	"`", "%60", "{", "%7B", "|", "%7C", "}", "%7D")
