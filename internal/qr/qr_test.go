package qr

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

// helloM is "HELLO" as Encode makes it (version 1, level M), decoded back
// to "HELLO" by an independent decoder (OpenCV's) when it was recorded.
var helloM = []string{
	"111111101101001111111",
	"100000100110101000001",
	"101110100111101011101",
	"101110101001001011101",
	"101110101000101011101",
	"100000101011001000001",
	"111111101010101111111",
	"000000001111100000000",
	"100010111111011111001",
	"000111001011100101111",
	"101100101011001110010",
	"111001000100011010000",
	"001011100100111000110",
	"000000001110111001011",
	"111111101100110001010",
	"100000100001100100010",
	"101110101001001110101",
	"101110100001100001011",
	"101110100111001111000",
	"100000100100011000000",
	"111111101000111110101",
}

func rows(c *Code) []string {
	var out []string
	for y := range c.Size {
		var b strings.Builder
		for x := range c.Size {
			if c.Dark(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		out = append(out, b.String())
	}
	return out
}

func TestHello(t *testing.T) {
	c, err := Encode("HELLO")
	if err != nil {
		t.Fatal(err)
	}
	if got := rows(c); strings.Join(got, "\n") != strings.Join(helloM, "\n") {
		t.Fatalf("HELLO:\n%s", strings.Join(got, "\n"))
	}
}

// TestVersions: the smallest version that holds the text at level M, else
// at level L (D136), the standard's patterns in place, and the format
// information readable in both copies.
func TestVersions(t *testing.T) {
	for _, c := range []struct {
		n, version int
		level      byte
	}{
		{1, 1, 'M'},
		{14, 1, 'M'},
		{15, 2, 'M'},
		{84, 5, 'M'},
		{100, 6, 'M'},
		{122, 7, 'M'},
		{180, 9, 'M'},
		{181, 10, 'M'},
		{213, 10, 'M'},
		{214, 9, 'L'},
		{230, 9, 'L'},
		{231, 10, 'L'},
		{271, 10, 'L'},
	} {
		code, err := Encode(strings.Repeat("a", c.n))
		if err != nil {
			t.Fatalf("%d bytes: %v", c.n, err)
		}
		if code.Version != c.version || code.Level != c.level || code.Size != 4*c.version+17 {
			t.Errorf("%d bytes: version %d%c size %d, want version %d%c", c.n, code.Version, code.Level, code.Size, c.version, c.level)
		}
		n := code.Size
		// Finders: a dark ring, a light ring, a dark 3×3 center.
		for _, o := range [][2]int{{0, 0}, {n - 7, 0}, {0, n - 7}} {
			for dy := range 7 {
				for dx := range 7 {
					d := max(abs(dx-3), abs(dy-3))
					if code.Dark(o[0]+dx, o[1]+dy) != (d != 2) {
						t.Fatalf("version %d: finder at %v broken at %d,%d", code.Version, o, dx, dy)
					}
				}
			}
		}
		for i := 8; i < n-8; i++ {
			if code.Dark(i, 6) != (i%2 == 0) || code.Dark(6, i) != (i%2 == 0) {
				t.Fatalf("version %d: timing broken at %d", code.Version, i)
			}
		}
		if !code.Dark(8, n-8) {
			t.Fatalf("version %d: no dark module", code.Version)
		}
		// The format's two copies say the level (M 00, L 01) and the mask.
		var a, b int
		for i := 0; i <= 5; i++ {
			a |= bit(code.Dark(8, i)) << i
		}
		a |= bit(code.Dark(8, 7))<<6 | bit(code.Dark(8, 8))<<7 | bit(code.Dark(7, 8))<<8
		for i := 9; i < 15; i++ {
			a |= bit(code.Dark(14-i, 8)) << i
		}
		for i := range 8 {
			b |= bit(code.Dark(n-1-i, 8)) << i
		}
		for i := 8; i < 15; i++ {
			b |= bit(code.Dark(8, n-15+i)) << i
		}
		want := code.Mask
		if code.Level == 'L' {
			want |= 1 << 3
		}
		if a != b || (a^0x5412)>>10 != want {
			t.Fatalf("version %d: format %015b / %015b, mask %d", code.Version, a, b, code.Mask)
		}
	}
	if _, err := Encode(strings.Repeat("a", 272)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("272 bytes: %v", err)
	}
}

func bit(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestTerminal: two modules a line, the quiet zone around, black on white.
func TestTerminal(t *testing.T) {
	c, _ := Encode("HELLO")
	lines := strings.Split(strings.TrimSuffix(c.Terminal(), "\n"), "\n")
	if want := (21 + 2*Quiet + 1) / 2; len(lines) != want {
		t.Fatalf("%d lines, want %d", len(lines), want)
	}
	if got := strings.Count(lines[0], "▀"); got != 21+2*Quiet {
		t.Fatalf("%d columns", got)
	}
	if !strings.HasPrefix(lines[0], "\x1b[38;5;231;48;5;231m▀") {
		t.Fatalf("quiet zone: %q", lines[0][:30])
	}
}

// TestTerminalSmall (D189): the small drawing read back module by module is
// the code with its quiet zone, a third of the rows and half the columns,
// in sextants and the four Block Elements only.
func TestTerminalSmall(t *testing.T) {
	// Each mask's character, read back.
	back := map[rune]int{}
	for mask := range 64 {
		r := Sextant(mask)
		if _, dup := back[r]; dup {
			t.Fatalf("mask %d: %q drawn for two masks", mask, r)
		}
		if sextant := r >= 0x1FB00 && r <= 0x1FB3B; !sextant && r != ' ' && r != '█' && r != '▌' && r != '▐' {
			t.Fatalf("mask %d: %U is not a sextant", mask, r)
		}
		back[r] = mask
	}
	if Sextant(1) != 0x1FB00 || Sextant(22) != 0x1FB14 || Sextant(62) != 0x1FB3B {
		t.Fatalf("sextants: %U %U %U, want U+1FB00 U+1FB14 U+1FB3B", Sextant(1), Sextant(22), Sextant(62))
	}
	strip := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, text := range []string{"HELLO", strings.Repeat("a", 155)} {
		c, err := EncodeCompact(text)
		if err != nil {
			t.Fatal(err)
		}
		const q = 2
		n := c.Size + 2*q
		out := c.TerminalSmall(q)
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if want := (n + 2) / 3; len(lines) != want {
			t.Fatalf("%q: %d lines, want %d", text, len(lines), want)
		}
		if !strings.HasPrefix(lines[0], "\x1b[38;5;16;48;5;231m") {
			t.Fatalf("not black on white: %q", lines[0][:20])
		}
		for y, l := range lines {
			cells := []rune(strip.ReplaceAllString(l, ""))
			if want := (n + 1) / 2; len(cells) != want {
				t.Fatalf("%q line %d: %d characters, want %d", text, y, len(cells), want)
			}
			for x, r := range cells {
				mask := back[r]
				for i, d := range sextantCells {
					mx, my := 2*x+d[0]-q, 3*y+d[1]-q
					want := mx >= 0 && my >= 0 && mx < c.Size && my < c.Size && c.Dark(mx, my)
					if got := mask&(1<<i) != 0; got != want {
						t.Fatalf("%q: module %d,%d drawn %v, want %v", text, mx, my, got, want)
					}
				}
			}
		}
	}
}

// TestEncodeCompact (D158): level L first, so a long link takes a smaller
// version than Encode's level M; the quiet zone as asked.
func TestEncodeCompact(t *testing.T) {
	text := strings.Repeat("a", 173) // a relay's pairing link
	m, _ := Encode(text)
	l, err := EncodeCompact(text)
	if err != nil || l.Level != 'L' || l.Version >= m.Version {
		t.Fatalf("compact %d%c, Encode %d%c: %v", l.Version, l.Level, m.Version, m.Level, err)
	}
	lines := strings.Split(strings.TrimSuffix(l.TerminalQuiet(2), "\n"), "\n")
	if want := (l.Size + 4 + 1) / 2; len(lines) != want || strings.Count(lines[0], "▀") != l.Size+4 {
		t.Fatalf("%d lines of %d, want %d of %d", len(lines), strings.Count(lines[0], "▀"), want, l.Size+4)
	}
	if l.TerminalQuiet(Quiet) != l.Terminal() {
		t.Error("Terminal is TerminalQuiet(Quiet)")
	}
}
