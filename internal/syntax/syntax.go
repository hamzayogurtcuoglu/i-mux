// Package syntax colors code for i-mux's editor (D138, T131.2). It cuts a
// line into pieces of a kind (a comment, a string, a keyword …) knowing
// only what the line before it ended inside of: a block comment, or a
// string that goes on. Tables, not grammars: enough for what VS Code's
// themes color most, fast enough to color the lines on the screen.
package syntax

import (
	"strings"
	"sync"
	"unicode"
)

// Kind is what a piece of code is, for its color.
type Kind uint8

// Kinds of pieces.
const (
	Plain    Kind = iota
	Comment       // comments
	String        // strings and characters
	Escape        // \n and the like in a string
	Number        // numbers
	Keyword       // control: if, for, return
	Storage       // declarations: func, var, class, import
	Type          // types
	Constant      // true, false, nil; variables of shells
	Function      // a name called: name(
	Builtin       // built-in functions
	Tag           // HTML and XML tags
	Attr          // attributes; the keys of JSON, YAML, TOML; CSS properties
	Heading       // Markdown headings, sections, a diff's headers
	Meta          // preprocessor lines, decorators, front matter
	Added         // a diff's added lines
	Removed       // a diff's removed lines
	Code          // Markdown's code
	Link          // Markdown's links
)

// State is what a line ends inside of, for the next one to start in: 0 is
// nothing.
type State uint16

// Lang colors one language.
type Lang struct {
	spec  *spec
	line  func(l *Lang, line []rune, in State, out []Kind) State
	once  sync.Once
	words map[string]Kind
}

// Line sets out[i] to the kind of line[i] (out is at least as long as
// line), line starting in state in; it returns the state the next line
// starts in.
func (l *Lang) Line(line []rune, in State, out []Kind) State {
	for i := range line {
		out[i] = Plain
	}
	if l.line != nil {
		return l.line(l, line, in, out)
	}
	return l.code(line, in, out)
}

// For is the colorer of a language (the editor's language ids: "go",
// "python" …); nil for one it does not color.
func For(id string) *Lang {
	return langs[id]
}

// spec is a language that looks like C, or close enough: its comments,
// strings and words.
type spec struct {
	line    []string    // line comments
	block   [][2]string // block comments
	quotes  []quote     // strings, longer openings first
	words   string      // "k if else; s func var; t int; c true; b len": keywords, storage, types, constants, built-ins
	fold    bool        // words in any case (SQL, Batch)
	funcs   bool        // a name before ( is a function
	capType bool        // a name in capitals with small letters is a type
	at      bool        // @name is a decorator or annotation
	hash    bool        // a line starting with # is the preprocessor's
	dollar  bool        // $name and ${…} are variables
	keys    bool        // a string before : is a key (JSON)
	lead    bool        // only a line's first word is a keyword (Dockerfile)
	ident   string      // more characters of names ("$" in JavaScript, "-" in CSS)
	bang    bool        // name! is a macro (Rust)
	hashCmt bool        // # starts a comment only at a line's start or after a blank (shells)

	lineR  [][]rune
	blockR [][2][]rune
}

// quote is a string's delimiters.
type quote struct {
	open, close string
	multi       bool // it may go on past the line's end
	esc         bool // backslash escapes
	short       bool // a character: closed within a few runes, else not a string (Rust's 'a)
	openR       []rune
	closeR      []rune
}

// lookup is word's kind among the language's words.
func (l *Lang) lookup(word string) Kind {
	l.once.Do(func() {
		l.words = map[string]Kind{}
		if l.spec == nil {
			return
		}
		for _, group := range strings.Split(l.spec.words, ";") {
			f := strings.Fields(group)
			if len(f) == 0 {
				continue
			}
			k := Plain
			switch f[0] {
			case "k":
				k = Keyword
			case "s":
				k = Storage
			case "t":
				k = Type
			case "c":
				k = Constant
			case "b":
				k = Builtin
			}
			for _, w := range f[1:] {
				if l.spec.fold {
					w = strings.ToLower(w)
				}
				l.words[w] = k
			}
		}
	})
	if l.spec != nil && l.spec.fold {
		word = strings.ToLower(word)
	}
	return l.words[word]
}

// newLang is a C-like language of s.
func newLang(s *spec) *Lang {
	for _, c := range s.line {
		s.lineR = append(s.lineR, []rune(c))
	}
	for _, b := range s.block {
		s.blockR = append(s.blockR, [2][]rune{[]rune(b[0]), []rune(b[1])})
	}
	for i := range s.quotes {
		s.quotes[i].openR, s.quotes[i].closeR = []rune(s.quotes[i].open), []rune(s.quotes[i].close)
	}
	return &Lang{spec: s}
}

// States of the C-like languages: in block comment k (1+k), in string k
// (stringState+k).
const stringState = 64

// code colors a line of a C-like language.
func (l *Lang) code(line []rune, in State, out []Kind) State {
	s := l.spec
	n := len(line)
	i := 0
	switch {
	case in >= 1 && int(in) <= len(s.blockR):
		end := index(line, s.blockR[in-1][1], 0)
		if end < 0 {
			fill(out, 0, n, Comment)
			return in
		}
		i = end + len(s.blockR[in-1][1])
		fill(out, 0, i, Comment)
	case in >= stringState && int(in-stringState) < len(s.quotes):
		q := s.quotes[in-stringState]
		end, closed := l.str(line, 0, q, out, false)
		if !closed {
			return in
		}
		i = end
	}
	if s.hash && i == 0 {
		if j := firstNonBlank(line); j < n && line[j] == '#' {
			fill(out, j, n, Meta)
			return 0
		}
	}
	first := true
	for i < n {
		r := line[i]
		if k, ok := at(line, i, s.blockR); ok {
			open, close := s.blockR[k][0], s.blockR[k][1]
			end := index(line, close, i+len(open))
			if end < 0 {
				fill(out, i, n, Comment)
				return State(1 + k)
			}
			fill(out, i, end+len(close), Comment)
			i = end + len(close)
			continue
		}
		if _, ok := atAny(line, i, s.lineR); ok && (!s.hashCmt || r != '#' || i == 0 || unicode.IsSpace(line[i-1])) {
			fill(out, i, n, Comment)
			return 0
		}
		if k := l.quoteAt(line, i); k >= 0 {
			q := s.quotes[k]
			end, closed := l.str(line, i, q, out, true)
			if !closed && q.multi {
				return State(stringState + k)
			}
			if s.keys && nextNonBlank(line, end) == ':' {
				fill(out, i, end, Attr)
			}
			i = end
			first = false
			continue
		}
		switch {
		case s.at && r == '@' && i+1 < n && isIdentStart(line[i+1]):
			j := identEnd(line, i+1, s.ident)
			fill(out, i, j, Meta)
			i = j
			continue
		case s.dollar && r == '$' && i+1 < n && (line[i+1] == '{' || line[i+1] == '('):
			close := []rune("}")
			if line[i+1] == '(' {
				close = []rune(")")
			}
			j := index(line, close, i+2)
			if j < 0 {
				j = n - 1
			}
			fill(out, i, j+1, Constant)
			i = j + 1
			continue
		case s.dollar && r == '$' && i+1 < n && (isIdentStart(line[i+1]) || unicode.IsDigit(line[i+1])):
			j := identEnd(line, i+1, "")
			fill(out, i, j, Constant)
			i = j
			continue
		case isDigit(r) || r == '.' && i+1 < n && isDigit(line[i+1]):
			if i > 0 && isIdent(line[i-1], s.ident) {
				i++
				continue
			}
			j := numberEnd(line, i)
			fill(out, i, j, Number)
			i = j
			first = false
			continue
		case isIdentStart(r) || strings.ContainsRune(s.ident, r) && r != '-':
			j := identEnd(line, i, s.ident)
			word := string(line[i:j])
			k := Plain
			if !s.lead || first {
				k = l.lookup(word)
			}
			if k == Plain {
				switch next := nextNonBlank(line, j); {
				case s.bang && j < n && line[j] == '!':
					k = Builtin
					j++
				case s.funcs && next == '(':
					k = Function
				case s.capType && isTypeName(line[i:j]):
					k = Type
				}
			}
			fill(out, i, j, k)
			i = j
			first = false
			continue
		}
		if !unicode.IsSpace(r) {
			first = false
		}
		i++
	}
	return 0
}

// quoteAt is the string that opens at line[i] (-1: none). A string's
// prefix letters (Python's f"…", r"…", b"…") belong to it.
func (l *Lang) quoteAt(line []rune, i int) int {
	for k, q := range l.spec.quotes {
		if !has(line, i, q.openR) {
			continue
		}
		if q.short {
			// A character, closed within a few runes; else not one (a
			// lifetime, an apostrophe).
			j := i + len(q.openR)
			if j < len(line) && line[j] == '\\' {
				j += 2
			} else {
				j++
			}
			for ; j < len(line) && j <= i+len(q.openR)+3; j++ {
				if has(line, j, q.closeR) {
					return k
				}
			}
			continue
		}
		return k
	}
	return -1
}

// str colors the string at line[i], escapes in it: one that opens there
// (open), or one that goes on from the line before; it returns where it
// ends and whether it closed.
func (l *Lang) str(line []rune, i int, q quote, out []Kind, open bool) (int, bool) {
	start := i
	if open {
		i += len(q.openR)
	}
	n := len(line)
	for i < n {
		if q.esc && line[i] == '\\' && i+1 < n {
			out[i], out[i+1] = Escape, Escape
			i += 2
			continue
		}
		if has(line, i, q.closeR) {
			i += len(q.closeR)
			fillUnset(out, start, i, String)
			return i, true
		}
		i++
	}
	fillUnset(out, start, n, String)
	return n, false
}

// Helpers on runes.

func fill(out []Kind, from, to int, k Kind) {
	for i := from; i < to && i < len(out); i++ {
		out[i] = k
	}
}

// fillUnset sets the runes of [from, to) that are not escapes.
func fillUnset(out []Kind, from, to int, k Kind) {
	for i := from; i < to && i < len(out); i++ {
		if out[i] != Escape {
			out[i] = k
		}
	}
}

func has(line []rune, i int, s []rune) bool {
	if len(s) == 0 || i+len(s) > len(line) {
		return false
	}
	for k, r := range s {
		if line[i+k] != r {
			return false
		}
	}
	return true
}

// index is where s is in line from from on (-1: not there).
func index(line []rune, s []rune, from int) int {
	for i := max(from, 0); i+len(s) <= len(line); i++ {
		if has(line, i, s) {
			return i
		}
	}
	return -1
}

// at is the first of ss (block comments' openings) at line[i].
func at(line []rune, i int, ss [][2][]rune) (int, bool) {
	for k, s := range ss {
		if has(line, i, s[0]) {
			return k, true
		}
	}
	return 0, false
}

func atAny(line []rune, i int, ss [][]rune) (int, bool) {
	for k, s := range ss {
		if has(line, i, s) {
			return k, true
		}
	}
	return 0, false
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func isIdent(r rune, extra string) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || extra != "" && strings.ContainsRune(extra, r)
}

func identEnd(line []rune, i int, extra string) int {
	for i < len(line) && isIdent(line[i], extra) {
		i++
	}
	return i
}

// numberEnd is the end of the number at line[i]: digits, a hex or binary
// one, a fraction, an exponent, a suffix.
func numberEnd(line []rune, i int) int {
	n := len(line)
	for i < n {
		r := line[i]
		switch {
		case isDigit(r) || unicode.IsLetter(r) || r == '_' || r == '.':
		case (r == '+' || r == '-') && i > 0 && (line[i-1] == 'e' || line[i-1] == 'E') && !isHex(line, i):
		default:
			return i
		}
		if r == '.' && i+1 < n && line[i+1] == '.' {
			return i // a range: 1..2
		}
		i++
	}
	return i
}

// isHex reports whether the number before line[i] is a hex one (0x1e+2 is
// not an exponent).
func isHex(line []rune, i int) bool {
	for j := i - 1; j > 0; j-- {
		if line[j] == 'x' || line[j] == 'X' {
			return line[j-1] == '0'
		}
		if !isIdent(line[j], "") {
			break
		}
	}
	return false
}

func firstNonBlank(line []rune) int {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

// nextNonBlank is the first rune from line[i] on that is not a blank (0
// at the end).
func nextNonBlank(line []rune, i int) rune {
	for ; i < len(line); i++ {
		if line[i] != ' ' && line[i] != '\t' {
			return line[i]
		}
	}
	return 0
}

// isTypeName reports a name like a type's: a capital, then small letters
// somewhere (FooBar; FOO is a constant's).
func isTypeName(w []rune) bool {
	if len(w) < 2 || !unicode.IsUpper(w[0]) {
		return false
	}
	for _, r := range w[1:] {
		if unicode.IsLower(r) {
			return true
		}
	}
	return false
}
