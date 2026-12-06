// Package peerview is a linked computer's agent in a tab (D162): its screen,
// as the other computer sends it, cleaned of everything but colors and
// fitted to the tab, and the keys typed here turned into the keys the
// other computer takes.
package peerview

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// Sanitize is a screen another computer sent, safe to draw here: text and
// line ends, and SGR sequences (ESC [ … m: colors and styles). Every other
// escape sequence (OSC 52 that sets the clipboard, a title, cursor moves,
// modes …), C0 and C1 control and invalid UTF-8 is dropped; a tab is a
// space.
func Sanitize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == 0x1b:
			i = escape(s, i, &b)
			continue
		case c == '\n':
			b.WriteByte('\n')
		case c == '\t':
			b.WriteByte(' ')
		case c < 0x20 || c == 0x7f:
		case c < 0x80:
			b.WriteByte(c)
		default:
			r, n := utf8.DecodeRuneInString(s[i:])
			if r != utf8.RuneError && (r < 0x80 || r >= 0xa0) && r != 0x2028 && r != 0x2029 {
				b.WriteString(s[i : i+n])
			}
			i += n
			continue
		}
		i++
	}
	return b.String()
}

// escape handles the escape sequence at s[i]: an SGR one is copied into
// b, any other skipped; it returns where the sequence ends.
func escape(s string, i int, b *strings.Builder) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch s[i+1] {
	case '[':
		j := i + 2
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == ';' || s[j] == ':') {
			j++
		}
		if j < len(s) && s[j] == 'm' {
			b.WriteString(s[i : j+1])
			return j + 1
		}
		// Another CSI: its parameters, intermediates and final byte.
		j = i + 2
		for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
			j++
		}
		for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
			j++
		}
		return min(j+1, len(s))
	case ']', 'P', '_', '^', 'X':
		// A string (OSC, DCS, APC, PM, SOS) up to BEL or ST.
		for j := i + 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	}
	return i + 2 // ESC and one character
}

// Fit is a sanitized screen as w columns by h rows: its last h lines (an
// agent's prompt is at the bottom), each cut after w columns, colors kept
// and reset at each end.
func Fit(screen string, w, h int) []string {
	out, _ := FitAt(screen, w, h, -1)
	return out
}

// FitAt is Fit keeping line cursorY (-1 none) in sight: the lines up to it
// count even when they are empty at the end. It returns the first line
// shown, for the cursor's place.
func FitAt(screen string, w, h, cursorY int) ([]string, int) {
	lines := strings.Split(strings.TrimRight(screen, "\n"), "\n")
	for len(lines) <= cursorY {
		lines = append(lines, "")
	}
	first := 0
	if len(lines) > h {
		first = len(lines) - h
		lines = lines[first:]
	}
	out := make([]string, 0, h)
	for _, l := range lines {
		out = append(out, cut(l, w)+"\x1b[0m")
	}
	for len(out) < h {
		out = append(out, "")
	}
	return out, first
}

// cut is line's first w columns, its SGR sequences kept.
func cut(line string, w int) string {
	var b strings.Builder
	used := 0
	for i := 0; i < len(line); {
		if line[i] == 0x1b {
			j := strings.IndexByte(line[i:], 'm')
			if j < 0 {
				break
			}
			b.WriteString(line[i : i+j+1])
			i += j + 1
			continue
		}
		r, n := utf8.DecodeRuneInString(line[i:])
		cw := sidebar.DisplayWidth(string(r))
		if used+cw > w {
			break
		}
		b.WriteString(line[i : i+n])
		used += cw
		i += n
	}
	return b.String()
}

// Item is a key typed here: text, a key the other computer takes (its
// names: Enter, BSpace, C-a …), or Quit (Ctrl+Q: the tab closes).
type Item struct {
	Text string
	Key  string
	Quit bool
}

var csiKeys = map[byte]string{'A': "Up", 'B': "Down", 'C': "Right", 'D': "Left", 'H': "Home", 'F': "End", 'Z': "BTab"}

var tildeKeys = map[string]string{"1": "Home", "7": "Home", "4": "End", "8": "End", "3": "DC", "5": "PPage", "6": "NPage"}

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// Input turns what the terminal sent into keys: text, Enter, Tab and
// Shift+Tab, Backspace, Delete, Esc, the arrows, Home, End, Page Up and
// Down, Ctrl with a letter, a bracketed paste as text. Mouse reports and
// unknown sequences are dropped. It returns the bytes of an incomplete
// sequence to keep; a lone ESC at the end is Esc when final.
func Input(in []byte, final bool) ([]Item, []byte) {
	var out []Item
	key := func(k string) { out = append(out, Item{Key: k}) }
	for i := 0; i < len(in); {
		c := in[i]
		switch {
		case c == 0x1b:
			if i+1 >= len(in) {
				if final {
					key("Escape")
					return out, nil
				}
				return out, in[i:]
			}
			switch in[i+1] {
			case '[':
				if bytes.HasPrefix(in[i:], []byte(pasteStart)) {
					body := in[i+len(pasteStart):]
					end := bytes.Index(body, []byte(pasteEnd))
					if end < 0 {
						return out, in[i:]
					}
					if t := Sanitize(string(body[:end])); t != "" {
						out = append(out, Item{Text: t})
					}
					i += len(pasteStart) + end + len(pasteEnd)
					continue
				}
				j := i + 2
				for j < len(in) && in[j] >= 0x30 && in[j] <= 0x3f {
					j++
				}
				if j >= len(in) {
					return out, in[i:]
				}
				params := string(in[i+2 : j])
				switch f := in[j]; {
				case f == '~':
					if k, ok := tildeKeys[params]; ok {
						key(k)
					}
				case f == 'M' || f == 'm' || strings.HasPrefix(params, "<"):
					// a mouse report: not for the other computer
				default:
					if k, ok := csiKeys[f]; ok {
						key(k)
					}
				}
				i = j + 1
				continue
			case 'O':
				if i+2 >= len(in) {
					return out, in[i:]
				}
				if k, ok := csiKeys[in[i+2]]; ok {
					key(k)
				}
				i += 3
				continue
			}
			key("Escape") // Esc, or Alt with a key: Esc then the key
			i++
			continue
		case c == '\r' || c == '\n':
			key("Enter")
		case c == '\t':
			key("Tab")
		case c == 0x7f || c == 0x08:
			key("BSpace")
		case c == 0x11:
			out = append(out, Item{Quit: true}) // Ctrl+Q
		case c >= 0x01 && c <= 0x1a:
			key("C-" + string(rune('a'+c-1)))
		case c < 0x20:
		case c < 0x80:
			out = appendText(out, string(c))
		default:
			if !utf8.FullRune(in[i:]) {
				return out, in[i:]
			}
			r, n := utf8.DecodeRune(in[i:])
			if r != utf8.RuneError {
				out = appendText(out, string(r))
			}
			i += n
			continue
		}
		i++
	}
	return out, nil
}

func appendText(out []Item, t string) []Item {
	if n := len(out); n > 0 && out[n-1].Key == "" && !out[n-1].Quit {
		out[n-1].Text += t
		return out
	}
	return append(out, Item{Text: t})
}

// Batch is what is sent at once: text, or keys.
type Batch struct {
	Text string
	Keys []string
}

// Batches groups items in order: a run of text as one message, a run of keys
// as another (Quit is not sent).
func Batches(items []Item) []Batch {
	var out []Batch
	for _, it := range items {
		n := len(out)
		switch {
		case it.Quit:
		case it.Key == "":
			if n > 0 && out[n-1].Keys == nil {
				out[n-1].Text += it.Text
			} else {
				out = append(out, Batch{Text: it.Text})
			}
		case n > 0 && out[n-1].Text == "" && out[n-1].Keys != nil:
			out[n-1].Keys = append(out[n-1].Keys, it.Key)
		default:
			out = append(out, Batch{Keys: []string{it.Key}})
		}
	}
	return out
}
