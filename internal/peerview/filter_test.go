package peerview

import (
	"strings"
	"testing"
)

// TestFilter (D168): the screen's sequences pass, everything that reaches
// past the screen does not, whole or split anywhere.
func TestFilter(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain text é 🔗", "plain text é 🔗"},
		{"\x1b[H\x1b[2J\x1b[38;2;1;2;3mred\x1b[0m\r\n", "\x1b[H\x1b[2J\x1b[38;2;1;2;3mred\x1b[0m\r\n"},
		{"\x1b[?1049h\x1b[?1000h\x1b[?1006h\x1b[?25l\x1b[3;7r", "\x1b[?1049h\x1b[?1000h\x1b[?1006h\x1b[?25l\x1b[3;7r"},
		{"\x1b(B\x1b)0\x1b7\x1b8\x1b=\x1b>\x1bM", "\x1b(B\x1b)0\x1b7\x1b8\x1b=\x1b>\x1bM"},
		{"a\x1b]52;c;cm0gLXJmIH4=\x07b", "ab"},                   // the clipboard
		{"a\x1b]0;pwned\x1b\\b", "ab"},                           // the title
		{"a\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\b", "alinkb"}, // a link
		{"a\x1bPq#0;2;0;0;0\x1b\\b", "ab"},                       // DCS (sixel, requests)
		{"a\x1b_payload\x1b\\b\x1b^pm\x1b\\c\x1bXsos\x1b\\d", "abcd"},
		{"a\x1bkscreen title\x1b\\b", "ab"},
		{"a\x1b[21tb\x1b[8;100;200tc", "abc"},          // window operations
		{"a\x07b\x00c\x05d\x7fe", "abcde"},             // bell, controls
		{"a\xc2\x9b31mb\xc2\x9d0;x\x07c", "a31mb0;xc"}, // C1 controls
		{"a\xc2\xa0b", "a\xc2\xa0b"},                   // a no-break space is text
		{"a\x1b]0;unterminated\x1b[31mred", "a\x1b[31mred"},
		{"\x1b[" + strings.Repeat("1;", 300) + "mx", "x"},
	}
	for _, c := range cases {
		var f Filter
		if got := string(f.Write([]byte(c.in))); got != c.want {
			t.Errorf("Write(%q) = %q, want %q", c.in, got, c.want)
		}
		// Split at every byte: the same.
		for cut := 1; cut < len(c.in); cut++ {
			var g Filter
			got := string(g.Write([]byte(c.in[:cut]))) + string(g.Write([]byte(c.in[cut:])))
			if got != c.want {
				t.Errorf("split at %d: Write(%q) = %q, want %q", cut, c.in, got, c.want)
				break
			}
		}
	}
}
