package syntax

import (
	"strings"
	"unicode"
)

// The languages that are not code: Markdown, HTML and XML, YAML, TOML and
// ini files, diffs, ignore files; and what Batch, Makefiles and CSS add to
// the C-like colorer.

// States of the markup colorers.
const (
	inFence   State = 1 // Markdown: in a fenced code block
	inComment State = 1 // HTML: in <!-- -->
	inTag     State = 2 // HTML: in a tag that goes on (its attributes)
	inMulti   State = 3 // TOML: in a """ string
)

// markdown colors headings, quotes, list marks, code (fenced and inline),
// links and front matter.
func markdown(_ *Lang, line []rune, in State, out []Kind) State {
	n := len(line)
	j := firstNonBlank(line)
	rest := string(line[j:])
	if strings.HasPrefix(rest, "```") || strings.HasPrefix(rest, "~~~") {
		fill(out, 0, n, Code)
		if in == inFence {
			return 0
		}
		return inFence
	}
	if in == inFence {
		fill(out, 0, n, Code)
		return inFence
	}
	switch {
	case strings.HasPrefix(rest, "#"):
		k := 0
		for k < len(rest) && rest[k] == '#' {
			k++
		}
		if k <= 6 && (k == len(rest) || rest[k] == ' ') {
			fill(out, 0, n, Heading)
			return 0
		}
	case strings.HasPrefix(rest, ">"):
		fill(out, 0, n, Comment)
		return 0
	case rest == "---" || rest == "***" || rest == "___":
		fill(out, 0, n, Meta)
		return 0
	}
	// A list's mark.
	if k := listMark(line[j:]); k > 0 {
		fill(out, j, j+k, Keyword)
	}
	// Inline code and links.
	for i := 0; i < n; i++ {
		switch line[i] {
		case '`':
			end := index(line, []rune("`"), i+1)
			if end < 0 {
				continue
			}
			fill(out, i, end+1, Code)
			i = end
		case '[':
			close := index(line, []rune("]("), i+1)
			if close < 0 {
				continue
			}
			end := index(line, []rune(")"), close+2)
			if end < 0 {
				continue
			}
			fill(out, i+1, close, Link)
			fill(out, close+2, end, String)
			i = end
		}
	}
	return 0
}

// listMark is the length of a list item's mark ("- ", "1. ") at the start
// of line, 0 for none.
func listMark(line []rune) int {
	if len(line) >= 2 && (line[0] == '-' || line[0] == '*' || line[0] == '+') && line[1] == ' ' {
		return 1
	}
	k := 0
	for k < len(line) && isDigit(line[k]) {
		k++
	}
	if k > 0 && k+1 < len(line) && (line[k] == '.' || line[k] == ')') && line[k+1] == ' ' {
		return k + 1
	}
	return 0
}

// markup colors HTML and XML: tags, attributes and their values,
// comments, entities, <!DOCTYPE> and <?xml?>.
func markup(_ *Lang, line []rune, in State, out []Kind) State {
	n := len(line)
	i := 0
	if in == inComment {
		end := index(line, []rune("-->"), 0)
		if end < 0 {
			fill(out, 0, n, Comment)
			return inComment
		}
		fill(out, 0, end+3, Comment)
		i = end + 3
	}
	inside := in == inTag
	for i < n {
		r := line[i]
		if inside {
			switch {
			case r == '>' || r == '/' && i+1 < n && line[i+1] == '>' || r == '?' && i+1 < n && line[i+1] == '>':
				end := i + 1
				if r != '>' {
					end++
				}
				fill(out, i, end, Tag)
				i, inside = end, false
			case r == '"' || r == '\'':
				end := index(line, []rune{r}, i+1)
				if end < 0 {
					end = n - 1
				}
				fill(out, i, end+1, String)
				i = end + 1
			case isIdentStart(r):
				j := identEnd(line, i, "-:.")
				fill(out, i, j, Attr)
				i = j
			default:
				i++
			}
			continue
		}
		switch {
		case has(line, i, []rune("<!--")):
			end := index(line, []rune("-->"), i+4)
			if end < 0 {
				fill(out, i, n, Comment)
				return inComment
			}
			fill(out, i, end+3, Comment)
			i = end + 3
		case r == '<' && i+1 < n && (line[i+1] == '!' || line[i+1] == '?'):
			end := index(line, []rune(">"), i)
			if end < 0 {
				end = n - 1
			}
			fill(out, i, end+1, Meta)
			i = end + 1
		case r == '<' && i+1 < n && (isIdentStart(line[i+1]) || line[i+1] == '/'):
			j := i + 1
			if line[j] == '/' {
				j++
			}
			j = identEnd(line, j, "-:.")
			fill(out, i, j, Tag)
			i, inside = j, true
		case r == '&':
			end := index(line, []rune(";"), i)
			if end > i && end-i <= 10 {
				fill(out, i, end+1, Constant)
				i = end + 1
				continue
			}
			i++
		default:
			i++
		}
	}
	if inside {
		return inTag
	}
	return 0
}

// yaml colors keys, comments, strings, numbers, constants, anchors and
// the document's marks.
func yaml(_ *Lang, line []rune, _ State, out []Kind) State {
	n := len(line)
	j := firstNonBlank(line)
	rest := strings.TrimSpace(string(line))
	if rest == "---" || rest == "..." {
		fill(out, 0, n, Meta)
		return 0
	}
	if j < n && line[j] == '-' && j+1 < n && line[j+1] == ' ' {
		out[j] = Keyword
		j = firstNonBlankFrom(line, j+1)
	}
	// The key: up to a ": " (or a line's end) outside quotes.
	if k := yamlKey(line, j); k > j {
		fill(out, j, k, Attr)
		j = k + 1
	}
	value(line, j, out, "#")
	return 0
}

// yamlKey is where a key's colon is from line[j] on (-1: none).
func yamlKey(line []rune, j int) int {
	if j >= len(line) || line[j] == '#' {
		return -1
	}
	quote := rune(0)
	for i := j; i < len(line); i++ {
		r := line[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			if i == j {
				quote = r
			}
		case r == ':' && (i+1 == len(line) || line[i+1] == ' '):
			return i
		case r == ' ' && i+1 < len(line) && line[i+1] == '#':
			return -1
		}
	}
	return -1
}

func firstNonBlankFrom(line []rune, i int) int {
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

// value colors a value from line[i] on: strings, numbers, constants,
// anchors, and a comment after a blank (cmt starts it).
func value(line []rune, i int, out []Kind, cmt string) {
	n := len(line)
	for i < n {
		r := line[i]
		switch {
		case strings.ContainsRune(cmt, r) && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			fill(out, i, n, Comment)
			return
		case r == '"' || r == '\'':
			end := i + 1
			for end < n && line[end] != r {
				if r == '"' && line[end] == '\\' {
					end++
				}
				end++
			}
			fill(out, i, min(end+1, n), String)
			i = end + 1
		case (r == '&' || r == '*') && i+1 < n && isIdentStart(line[i+1]):
			j := identEnd(line, i+1, "-")
			fill(out, i, j, Meta)
			i = j
		case isDigit(r) || (r == '-' || r == '+') && i+1 < n && isDigit(line[i+1]):
			j := numberEnd(line, i+1)
			if j == n || line[j] == ' ' || line[j] == ',' || line[j] == ']' || line[j] == '}' {
				fill(out, i, j, Number)
			}
			i = j
		case isIdentStart(r):
			j := identEnd(line, i, "-")
			switch strings.ToLower(string(line[i:j])) {
			case "true", "false", "null", "yes", "no", "on", "off", "none", "nan", "inf":
				if j == n || !isIdent(line[j], "") && line[j] != ' ' || strings.TrimSpace(string(line[j:])) == "" || line[j] == ' ' && nextNonBlank(line, j) == '#' {
					fill(out, i, j, Constant)
				}
			}
			i = j
		default:
			i++
		}
	}
}

// ini colors TOML, ini, .env and the like: [sections], keys, values and
// comments.
func ini(_ *Lang, line []rune, in State, out []Kind) State {
	n := len(line)
	if in == inMulti {
		end := index(line, []rune(`"""`), 0)
		if end < 0 {
			fill(out, 0, n, String)
			return inMulti
		}
		fill(out, 0, end+3, String)
		return 0
	}
	j := firstNonBlank(line)
	if j >= n {
		return 0
	}
	switch line[j] {
	case '#', ';':
		fill(out, j, n, Comment)
		return 0
	case '[':
		end := index(line, []rune("]"), j)
		if end < 0 {
			end = n - 1
		}
		for end+1 < n && line[end+1] == ']' {
			end++
		}
		fill(out, j, end+1, Heading)
		value(line, end+1, out, "#;")
		return 0
	}
	if strings.HasPrefix(string(line[j:]), "export ") {
		fill(out, j, j+6, Storage)
		j = firstNonBlankFrom(line, j+6)
	}
	eq := -1
	for i := j; i < n; i++ {
		if line[i] == '=' || line[i] == ':' {
			eq = i
			break
		}
	}
	if eq < 0 {
		return 0
	}
	k := eq
	for k > j && (line[k-1] == ' ' || line[k-1] == '\t') {
		k--
	}
	fill(out, j, k, Attr)
	v := firstNonBlankFrom(line, eq+1)
	if has(line, v, []rune(`"""`)) {
		end := index(line, []rune(`"""`), v+3)
		if end < 0 {
			fill(out, v, n, String)
			return inMulti
		}
		fill(out, v, end+3, String)
		return 0
	}
	value(line, eq+1, out, "#;")
	return 0
}

// diff colors a diff's lines: added, removed, hunks and headers.
func diff(_ *Lang, line []rune, _ State, out []Kind) State {
	s := string(line)
	k := Plain
	switch {
	case strings.HasPrefix(s, "+++") || strings.HasPrefix(s, "---") || strings.HasPrefix(s, "diff ") || strings.HasPrefix(s, "index "):
		k = Heading
	case strings.HasPrefix(s, "@@"):
		k = Meta
	case strings.HasPrefix(s, "+"):
		k = Added
	case strings.HasPrefix(s, "-"):
		k = Removed
	}
	fill(out, 0, len(line), k)
	return 0
}

// ignore colors .gitignore and the like: comments and negations.
func ignore(_ *Lang, line []rune, _ State, out []Kind) State {
	switch j := firstNonBlank(line); {
	case j < len(line) && line[j] == '#':
		fill(out, j, len(line), Comment)
	case j < len(line) && line[j] == '!':
		out[j] = Keyword
	}
	return 0
}

// batch colors Batch files: a line that starts with REM or :: is a
// comment, a :label a function; the rest as code.
func batch(l *Lang, line []rune, in State, out []Kind) State {
	j := firstNonBlank(line)
	rest := strings.ToLower(string(line[j:]))
	switch {
	case strings.HasPrefix(rest, "::") || rest == "rem" || strings.HasPrefix(rest, "rem "):
		fill(out, j, len(line), Comment)
		return 0
	case strings.HasPrefix(rest, ":"):
		fill(out, j, len(line), Function)
		return 0
	}
	st := l.code(line, in, out)
	// %VARIABLES%.
	for i := 0; i < len(line); i++ {
		if line[i] == '%' && out[i] != String {
			end := index(line, []rune("%"), i+1)
			if end > i+1 {
				fill(out, i, end+1, Constant)
				i = end
			}
		}
	}
	return st
}

// makefile colors a Makefile as code, and the targets of a rule.
func makefile(l *Lang, line []rune, in State, out []Kind) State {
	st := l.code(line, in, out)
	if len(line) == 0 || line[0] == '\t' || line[0] == '#' {
		return st
	}
	for i, r := range line {
		switch {
		case r == '=' || r == '?' && i+1 < len(line) && line[i+1] == '=':
			return st // a variable
		case r == ':' && (i+1 == len(line) || line[i+1] != '='):
			for k := 0; k < i; k++ {
				if out[k] == Plain && !unicode.IsSpace(line[k]) {
					out[k] = Function
				}
			}
			return st
		}
	}
	return st
}

// css colors CSS as code: selectors before {, properties before :, and
// colors (#fff).
func css(l *Lang, line []rune, in State, out []Kind) State {
	st := l.code(line, in, out)
	brace := index(line, []rune("{"), 0)
	j := firstNonBlank(line)
	if j < len(line) && line[j] == '@' {
		k := identEnd(line, j+1, "-")
		fill(out, j, k, Keyword)
		return st
	}
	if brace >= 0 {
		for k := 0; k < brace; k++ {
			if out[k] == Plain && (isIdent(line[k], "-") || line[k] == '.' || line[k] == '#' || line[k] == ':') {
				out[k] = Tag
			}
		}
	} else if k := index(line, []rune(":"), j); k > j && out[j] == Plain {
		fill(out, j, k, Attr)
	}
	// Colors.
	for i := 0; i < len(line); i++ {
		if line[i] == '#' && out[i] == Plain && i+1 < len(line) && isHexDigit(line[i+1]) {
			k := i + 1
			for k < len(line) && isHexDigit(line[k]) {
				k++
			}
			fill(out, i, k, Number)
			i = k
		}
	}
	return st
}

func isHexDigit(r rune) bool {
	return isDigit(r) || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F'
}
