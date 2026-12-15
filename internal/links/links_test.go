package links

import (
	"strings"
	"testing"
)

func TestAt(t *testing.T) {
	osc := func(uri, text string) string { return "\x1b]8;;" + uri + "\x1b\\" + text + "\x1b]8;;\x1b\\" }
	for _, c := range []struct {
		name   string
		lines  []string
		row, x int
		width  int
		want   string
	}{
		{"plain", []string{"see https://example.com/a?b=1 now"}, 0, 10, 40, "https://example.com/a?b=1"},
		{"plain, its first column", []string{"see https://example.com/a now"}, 0, 4, 40, "https://example.com/a"},
		{"beside it", []string{"see https://example.com/a now"}, 0, 2, 40, ""},
		{"after it", []string{"see https://example.com/a now"}, 0, 27, 40, ""},
		{"past the text", []string{"https://example.com/"}, 0, 30, 40, ""},
		{"a sentence's end", []string{"Open https://example.com/docs."}, 0, 10, 40, "https://example.com/docs"},
		{"in brackets", []string{"(https://en.wikipedia.org/wiki/Go_(lang))"}, 0, 5, 60, "https://en.wikipedia.org/wiki/Go_(lang)"},
		{"markdown", []string{"[docs](https://example.com/x)"}, 0, 10, 60, "https://example.com/x"},
		{"www", []string{"go to www.example.com today"}, 0, 8, 40, "https://www.example.com"},
		{"colors", []string{"\x1b[1;34mhttps://example.com/\x1b[0m x"}, 0, 3, 40, "https://example.com/"},
		{"wide characters before", []string{"日本 https://example.com/jp"}, 0, 6, 40, "https://example.com/jp"},
		{"osc 8", []string{"click " + osc("https://example.com/real", "here") + " please"}, 0, 7, 40, "https://example.com/real"},
		{"osc 8 over a URL's text", []string{osc("https://example.com/real", "https://example.com/shown")}, 0, 3, 40, "https://example.com/real"},
		{"osc 8, bel", []string{"\x1b]8;;https://example.com/b\x07link\x1b]8;;\x07"}, 0, 1, 40, "https://example.com/b"},
		{"osc 8, unsafe", []string{osc("file:///etc/passwd", "here")}, 0, 1, 40, ""},
		{"javascript", []string{"javascript:alert(1)"}, 0, 3, 40, ""},
		{
			"broken over two lines, clicked on the first",
			[]string{"  https://example.com/a/very/long/pat", "  h/to/page more text"},
			0, 10, 37,
			"https://example.com/a/very/long/path/to/page",
		},
		{
			"broken over two lines, clicked on the second",
			[]string{"  https://example.com/a/very/long/pat", "  h/to/page more text"},
			1, 4, 37,
			"https://example.com/a/very/long/path/to/page",
		},
		{
			"broken, not indented",
			[]string{"https://example.com/abcdefghijklmnopq", "rstu"},
			1, 1, 37,
			"https://example.com/abcdefghijklmnopqrstu",
		},
		{
			"a short line is not broken",
			[]string{"https://example.com/a", "next line"},
			0, 3, 80,
			"https://example.com/a",
		},
		{
			"a line under a URL that does not end the line",
			[]string{"https://example.com/abcdefghijklmnop x", "rest"},
			1, 1, 38,
			"",
		},
		{
			"three lines",
			[]string{"xx https://example.com/0123456789", "   abcdefghijklmnopqrstuvwxyz0123", "   end"},
			2, 4, 34,
			"https://example.com/0123456789abcdefghijklmnopqrstuvwxyz0123end",
		},
	} {
		got, ok := At(c.lines, c.row, c.x, c.width)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q %v, want %q", c.name, got, ok, c.want)
		}
	}
}

func TestSafe(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.com/x":                             "https://example.com/x",
		"HTTP://EXAMPLE.COM":                                "HTTP://EXAMPLE.COM",
		"www.example.com":                                   "https://www.example.com",
		"file:///etc/passwd":                                "",
		"javascript:alert(1)":                               "",
		"ms-msdt:/id PCWDiagnostic":                         "",
		"vscode://x/y":                                      "",
		"https://":                                          "",
		"https://ex ample.com":                              "",
		"https://example.com/\x1b[2J":                       "",
		"https://" + strings.Repeat("a", MaxLen):            "",
		"https://example.com/a\"&calc|x^y`z<b>{c}\\d?q=%41": "https://example.com/a%22&calc%7Cx%5Ey%60z%3Cb%3E%7Bc%7D%5Cd?q=%41",
	} {
		got, ok := Safe(in)
		if got != want || ok != (want != "") {
			t.Errorf("Safe(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}
