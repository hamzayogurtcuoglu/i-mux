package editview

import (
	"strconv"

	"github.com/hamzayogurtcuoglu/i-mux/internal/syntax"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textedit"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// colorer is a tab's colors for code (T131.2): the state each line starts
// in, worked out as far down as the screen needs, and again from the first
// line an edit changed.
type colorer struct {
	lang   *syntax.Lang
	states []syntax.State // states[i]: the state line i starts in
	kinds  []syntax.Kind
}

// colorerFor is the colorer of a language (nil for one without colors).
func colorerFor(l Lang) *colorer {
	if s := syntax.For(l.ID); s != nil {
		return &colorer{lang: s}
	}
	return nil
}

// line is the kind of each rune of line i of b.
func (c *colorer) line(b *textedit.Buffer, i int) []syntax.Kind {
	if ch := b.Changed(); ch >= 0 && ch+1 < len(c.states) {
		c.states = c.states[:ch+1]
	}
	if len(c.states) == 0 {
		c.states = append(c.states, 0)
	}
	for len(c.states) <= i && len(c.states) <= b.Lines() {
		k := len(c.states) - 1
		c.states = append(c.states, c.lang.Line(b.Line(k), c.states[k], c.buf(len(b.Line(k)))))
	}
	l := b.Line(i)
	out := make([]syntax.Kind, len(l))
	if i < len(c.states) {
		c.lang.Line(l, c.states[i], out)
	}
	return out
}

func (c *colorer) buf(n int) []syntax.Kind {
	if cap(c.kinds) < n {
		c.kinds = make([]syntax.Kind, n)
	}
	return c.kinds[:n]
}

// The attributes a color sets, so each piece turns off the one before it.
const (
	plainAttrs  = "\x1b[22;23;24m"
	italicAttrs = "\x1b[22;3;24m"
	boldAttrs   = "\x1b[1;23;24m"
)

// syntaxStyles are the colors of the kinds of code in palette p: VS Code's
// Dark+ on the i-mux theme (256 colors, as near as they come), the
// theme's own colors on the others.
func syntaxStyles(p theme.Palette) [syntax.Link + 1]string {
	var s [syntax.Link + 1]string
	if p.Classic {
		c := func(n int) string { return plainAttrs + "\x1b[38;5;" + strconv.Itoa(n) + "m" }
		s[syntax.Comment] = c(65)
		s[syntax.String] = c(174)
		s[syntax.Escape] = c(180)
		s[syntax.Number] = c(151)
		s[syntax.Keyword] = c(175)
		s[syntax.Storage] = c(74)
		s[syntax.Type] = c(79)
		s[syntax.Constant] = c(74)
		s[syntax.Function] = c(187)
		s[syntax.Builtin] = c(187)
		s[syntax.Tag] = c(74)
		s[syntax.Attr] = c(153)
		s[syntax.Heading] = boldAttrs + "\x1b[38;5;74m"
		s[syntax.Meta] = c(175)
		s[syntax.Added] = c(114)
		s[syntax.Removed] = c(167)
		s[syntax.Code] = c(174)
		s[syntax.Link] = c(74)
		return s
	}
	c := func(col theme.Color) string { return plainAttrs + col.Fg() }
	s[syntax.Comment] = italicAttrs + p.Overlay1.Fg()
	s[syntax.String] = c(p.Green)
	s[syntax.Escape] = c(p.Peach)
	s[syntax.Number] = c(p.Peach)
	s[syntax.Keyword] = c(p.Mauve)
	s[syntax.Storage] = c(p.Mauve)
	s[syntax.Type] = c(p.Yellow)
	s[syntax.Constant] = c(p.Peach)
	s[syntax.Function] = c(p.Blue)
	s[syntax.Builtin] = c(p.Teal)
	s[syntax.Tag] = c(p.Blue)
	s[syntax.Attr] = c(p.Yellow)
	s[syntax.Heading] = boldAttrs + p.Blue.Fg()
	s[syntax.Meta] = c(p.Yellow)
	s[syntax.Added] = c(p.Green)
	s[syntax.Removed] = c(p.Red)
	s[syntax.Code] = c(p.Teal)
	s[syntax.Link] = c(p.Blue)
	return s
}
