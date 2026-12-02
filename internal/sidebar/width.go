package sidebar

import (
	"strings"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/cellwidth"
)

// runeWidth is how many columns r takes (cellwidth.Rune).
func runeWidth(r rune) int { return cellwidth.Rune(r) }

// DisplayWidth counts the terminal columns of plain text.
func DisplayWidth(s string) int { return cellwidth.String(s) }

// clip cuts a drawn line (escape sequences kept) to w columns, so that no
// text can wrap and push the rows below (a ✨ in a commit subject did).
func clip(s string, w int) string {
	if w <= 0 {
		return s
	}
	var b strings.Builder
	used := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b { // copy an escape sequence whole
			j := i + 1
			switch {
			case j < len(s) && s[j] == '[':
				j++
				for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
					j++
				}
				j++
			case j < len(s) && s[j] == ']':
				for j < len(s) && s[j] != 0x07 && (s[j] != 0x1b || j+1 >= len(s) || s[j+1] != '\\') {
					j++
				}
				if j < len(s) && s[j] == 0x1b {
					j++
				}
				j++
			default:
				j++
			}
			j = min(j, len(s))
			b.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		cw := runeWidth(r)
		if used+cw > w {
			b.WriteString(strings.Repeat(" ", w-used) + reset)
			return b.String()
		}
		b.WriteString(s[i : i+size])
		used += cw
		i += size
	}
	return b.String()
}
