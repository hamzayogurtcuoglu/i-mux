package search

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// Options are the Search view's toggles and its files to include and
// exclude (D140).
type Options struct {
	Case    bool   // Match Case (Aa)
	Word    bool   // Match Whole Word (ab)
	Regex   bool   // Use Regular Expression (.*): Go's RE2, on one line
	Include string // files to include: VS Code's globs, separated by commas
	Exclude string // files to exclude
}

// Matcher finds a query's matches in a line, and says which files to look
// in.
type Matcher struct {
	re      *regexp.Regexp
	regex   bool // the query is a regular expression (else literal: a file can be checked whole first)
	word    bool
	include []*regexp.Regexp
	exclude []*regexp.Regexp
}

// GlobError is files to include or exclude that are no globs.
type GlobError struct {
	Pattern string
	Err     error
}

func (e *GlobError) Error() string { return e.Pattern + ": " + e.Err.Error() }

// Compile makes the matcher of query with o; an invalid regular expression
// or glob is an error.
func Compile(query string, o Options) (*Matcher, error) {
	expr := query
	if !o.Regex {
		expr = regexp.QuoteMeta(query)
	}
	if !o.Case {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, err
	}
	m := &Matcher{re: re, regex: o.Regex, word: o.Word}
	if m.include, err = globs(o.Include); err != nil {
		return nil, err
	}
	if m.exclude, err = globs(o.Exclude); err != nil {
		return nil, err
	}
	return m, nil
}

// Wants reports whether path (relative, with "/") is searched: in the
// files to include (all when there are none) and not in those to exclude.
func (m *Matcher) Wants(path string) bool {
	in := len(m.include) == 0
	for _, g := range m.include {
		if g.MatchString(path) {
			in = true
			break
		}
	}
	if !in {
		return false
	}
	for _, g := range m.exclude {
		if g.MatchString(path) {
			return false
		}
	}
	return true
}

// Span is a match in a line: runes [From, To).
type Span struct{ From, To int }

// Line is every match in line, in order; an empty match is none.
func (m *Matcher) Line(line string) []Span { return m.spans(line, -1) }

// spans are the first n matches in line (n < 0: all), their runes counted
// on from the match before.
func (m *Matcher) spans(line string, n int) []Span {
	var out []Span
	at, runes := 0, 0
	for _, loc := range m.locs(line, n) {
		runes += utf8.RuneCountInString(line[at:loc[0]])
		from := runes
		runes += utf8.RuneCountInString(line[loc[0]:loc[1]])
		at = loc[1]
		out = append(out, Span{from, runes})
	}
	return out
}

// locs are the byte ranges of the first n matches in line (n < 0: all),
// with their groups (for a replacement): Go's FindAllStringSubmatchIndex
// less empty matches and, with Match Whole Word, those inside a word.
func (m *Matcher) locs(line string, n int) [][]int {
	limit := -1
	if n >= 0 && !m.word {
		limit = n + 1 // an empty match may be among them
	}
	all := m.re.FindAllStringSubmatchIndex(line, limit)
	out := all[:0]
	for _, loc := range all {
		if loc[0] == loc[1] || m.word && !wholeWord(line, loc[0], loc[1]) {
			continue
		}
		if out = append(out, loc); n >= 0 && len(out) >= n {
			break
		}
	}
	return out
}

// isWord reports a word's character: a letter, a digit or "_".
func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// wholeWord reports whether line[from:to] starts and ends where a word
// does: the characters on each side of its ends are not both word
// characters.
func wholeWord(line string, from, to int) bool {
	if from > 0 {
		before, _ := utf8.DecodeLastRuneInString(line[:from])
		first, _ := utf8.DecodeRuneInString(line[from:])
		if isWord(before) && isWord(first) {
			return false
		}
	}
	if to < len(line) {
		last, _ := utf8.DecodeLastRuneInString(line[:to])
		after, _ := utf8.DecodeRuneInString(line[to:])
		if isWord(last) && isWord(after) {
			return false
		}
	}
	return true
}

// bom is UTF-8's byte order mark, left out of a file's first line.
var bom = []byte{0xEF, 0xBB, 0xBF}

// text reads a file to search or replace in: a regular text file under
// MaxFileBytes (no NUL in its first 8 KB), its BOM cut off and reported.
func text(path string) (data []byte, hasBOM bool, ok bool) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > MaxFileBytes {
		return nil, false, false
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) > MaxFileBytes || bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 {
		return nil, false, false
	}
	if bytes.HasPrefix(b, bom) {
		return b[len(bom):], true, true
	}
	return b, false, true
}

// lines calls f with each line of data (from 1, without its "\n" or
// "\r\n") and its byte offset, until f returns false.
func lines(data []byte, f func(n, at int, line []byte) bool) {
	for n, at := 1, 0; at < len(data) || at == 0 && len(data) == 0; n++ {
		end := bytes.IndexByte(data[at:], '\n')
		next := len(data)
		if end >= 0 {
			end += at
			next = end + 1
		} else {
			end = len(data)
		}
		line := data[at:end]
		if l := len(line); l > 0 && line[l-1] == '\r' {
			line = line[:l-1]
		}
		if !f(n, at, line) || next >= len(data) {
			return
		}
		at = next
	}
}

// file is the matches in the file at path (relative to dir), up to limit;
// it stops when ctx ends.
func (m *Matcher) file(ctx context.Context, dir, path string, limit int) []Match {
	data, _, ok := text(filepath.Join(dir, filepath.FromSlash(path)))
	if !ok || !m.regex && !m.re.Match(data) {
		return nil // a literal query: not in the file at all
	}
	var out []Match
	lines(data, func(n, _ int, b []byte) bool {
		if n%256 == 0 && ctx.Err() != nil {
			return false
		}
		if m.regex || m.re.Match(b) {
			line := string(b)
			for _, sp := range m.spans(line, limit-len(out)) {
				out = append(out, Match{Path: path, Line: n, Col: sp.From, Len: sp.To - sp.From, Text: line})
			}
		}
		return len(out) < limit
	})
	return out
}

// Find is m's matches in files (relative to dir, with "/", in order) that
// m wants, in that order, up to limit: several files are read at a time.
// It reports whether it stopped at limit. A search whose ctx ends returns
// what it found so far.
func (m *Matcher) Find(ctx context.Context, dir string, files []string, limit int) ([]Match, bool) {
	var want []string
	for _, f := range files {
		if m.Wants(f) {
			want = append(want, f)
		}
	}
	found := make([][]Match, len(want))
	var next, total atomic.Int64
	var wg sync.WaitGroup
	for range max(1, min(runtime.NumCPU(), 8, len(want))) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A file taken is read to its end, so the files before the
			// last one taken are all there when the search stops at max.
			for ctx.Err() == nil && total.Load() < int64(limit) {
				i := int(next.Add(1) - 1)
				if i >= len(want) {
					return
				}
				found[i] = m.file(ctx, dir, want[i], limit)
				total.Add(int64(len(found[i])))
			}
		}()
	}
	wg.Wait()
	var out []Match
	for _, ms := range found {
		out = append(out, ms...)
		if len(out) >= limit {
			return out[:limit], true
		}
	}
	return out, false
}

// globs compiles files to include or exclude: VS Code's globs separated by
// commas (none: nil). "*" and "?" stay inside a folder's name, "**" goes
// through folders, "{a,b}" is either, "[ab]" one of them ("[!ab]" none);
// a pattern matches anywhere unless it starts with "./" (or "/"), and a
// folder it matches takes what is in it. Names are compared without case.
func globs(list string) ([]*regexp.Regexp, error) {
	var out []*regexp.Regexp
	for _, p := range splitGlobs(list) {
		p = strings.TrimSpace(filepath.ToSlash(p))
		anchored := false
		switch {
		case strings.HasPrefix(p, "./"):
			p, anchored = p[2:], true
		case strings.HasPrefix(p, "/"):
			p, anchored = p[1:], true
		}
		p = strings.TrimRight(p, "/")
		if p == "" || p == "." {
			continue
		}
		expr := "(?i)^"
		if !anchored && !strings.HasPrefix(p, "**") {
			expr += "(?:.*/)?"
		}
		expr += globExpr(p) + "(?:/.*)?$"
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, &GlobError{Pattern: p, Err: err}
		}
		out = append(out, re)
	}
	return out, nil
}

// splitGlobs splits list at its commas, but not at those inside {} or [].
func splitGlobs(list string) []string {
	var out []string
	depth, start, set := 0, 0, false
	for i := 0; i < len(list); i++ {
		switch c := list[i]; {
		case set:
			set = c != ']'
		case c == '[':
			set = strings.IndexByte(list[i+1:], ']') >= 0
		case c == '{':
			depth++
		case c == '}':
			depth = max(depth-1, 0)
		case c == ',' && depth == 0:
			out = append(out, list[start:i])
			start = i + 1
		}
	}
	return append(out, list[start:])
}

// EscapeGlob is p (a path, with "/") as a glob that matches only it: the
// characters globs give a meaning to, and commas, in brackets.
func EscapeGlob(p string) string {
	var b strings.Builder
	for _, r := range p {
		switch r {
		case '*', '?', '[', '{', ',':
			b.WriteString("[" + string(r) + "]")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// globExpr is glob p as a regular expression.
func globExpr(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(p[i:], "**"):
			b.WriteString(".*")
			i++
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '{':
			end := closing(p, i)
			if end < 0 {
				b.WriteString(regexp.QuoteMeta(p[i:]))
				return b.String()
			}
			var alts []string
			for _, a := range splitGlobs(p[i+1 : end]) {
				alts = append(alts, globExpr(a))
			}
			b.WriteString("(?:" + strings.Join(alts, "|") + ")")
			i = end
		case c == '[':
			end := strings.IndexByte(p[i+1:], ']')
			if end < 0 {
				b.WriteString(regexp.QuoteMeta(p[i:]))
				return b.String()
			}
			set := p[i+1 : i+1+end]
			if strings.HasPrefix(set, "!") {
				set = "^" + set[1:]
			}
			b.WriteString("[" + strings.ReplaceAll(set, `\`, `\\`) + "]")
			i += 1 + end
		default:
			_, size := utf8.DecodeRuneInString(p[i:])
			b.WriteString(regexp.QuoteMeta(p[i : i+size]))
			i += size - 1
		}
	}
	return b.String()
}

// closing is the index of the "}" that closes the "{" at p[i] (-1: none).
func closing(p string, i int) int {
	depth := 0
	for j := i; j < len(p); j++ {
		switch p[j] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return -1
}
