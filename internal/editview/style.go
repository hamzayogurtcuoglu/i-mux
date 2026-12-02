package editview

import (
	"github.com/hamzayogurtcuoglu/i-mux/internal/syntax"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// styles are the escapes the editor draws with, from the theme (D68).
type styles struct {
	base       string                  // the text's background and color: every cell starts here
	bg, fg     string                  // the background and the text color alone
	code       string                  // the text's color with no bold or italics: code that is no piece of a kind
	syn        [syntax.Link + 1]string // the kinds of code (T131.2)
	curLineBg  string                  // the cursor's line
	selBg      string                  // the selection
	matchBg    string                  // Find's matches
	curMatchBg string                  // the match gone to
	gutter     string                  // line numbers
	gutterCur  string                  // the cursor's line number
	faint      string                  // hints, control characters drawn
	strip      string                  // the tab strip's background
	tab        string                  // a tab's text on the strip
	tabOpen    string                  // the open tab: background and text
	tabMark    string                  // ● and × on a tab
	crumb      string                  // the path above the text
	crumbLast  string                  // its file name
	status     string                  // the status bar: background and text
	statusDim  string                  // the status bar's quieter text
	ok, warn   string                  // a message that went well, one that did not
	accent     string                  // a button's text, the focus
	panel      string                  // Find, Go to Line and questions: background and text
	panelDim   string
	field      string // a text field on the panel
	button     string // a button on the panel
	buttonOn   string // the default button, a toggle that is on
	barTrack   string
	barThumb   string
	gitAdded   string // the gutter's changes (T131.3)
	gitChanged string
	gitRemoved string
}

const (
	reset  = "\x1b[0m"
	italic = "\x1b[3m"
	bold   = "\x1b[1m"
)

var st styles

func init() { theme.Watch(func(p theme.Palette) { st = stylesOf(p) }) }

// stylesOf are p's styles. The i-mux and terminal themes keep the
// terminal's own background and colors, as the sidebar does.
func stylesOf(p theme.Palette) styles {
	base, fg, bg := theme.PaneBase(p)
	if base == "" {
		fg, bg = "\x1b[39m", "\x1b[49m"
		base = bg + fg
	}
	s := theme.StylesOf(p)
	strip, open := theme.TabColors(p)
	stripBg := strip.Bg()
	if strip.IsReset() {
		stripBg = "\x1b[49m"
	}
	openBg := open.Bg()
	if open.IsReset() {
		openBg = bg
	}
	text := p.Text.Fg()
	if p.Text.IsReset() {
		text = fg
	}
	out := styles{
		base:       base,
		bg:         bg,
		fg:         fg,
		code:       plainAttrs + fg,
		syn:        syntaxStyles(p),
		curLineBg:  p.Surface0.Bg(),
		selBg:      p.SelectionBg.Bg(),
		matchBg:    theme.Tint(p, p.Yellow, 0.22, "\x1b[48;5;58m"),
		curMatchBg: theme.Tint(p, p.Peach, 0.45, "\x1b[48;5;94m"),
		gutter:     p.Overlay0.Fg(),
		gutterCur:  text,
		faint:      p.Overlay0.Fg(),
		strip:      stripBg,
		tab:        stripBg + p.Subtext0.Fg(),
		tabOpen:    openBg + text,
		tabMark:    p.Overlay1.Fg(),
		crumb:      bg + p.Subtext0.Fg(),
		crumbLast:  bg + text,
		status:     stripBg + p.Subtext0.Fg(),
		statusDim:  p.Overlay0.Fg(),
		ok:         p.Green.Fg(),
		warn:       p.Yellow.Fg(),
		accent:     s.Accent,
		panel:      p.Surface0.Bg() + text,
		panelDim:   p.Overlay1.Fg(),
		field:      p.Surface1.Bg() + text,
		button:     p.Surface1.Bg() + text,
		buttonOn:   s.AccentBg,
		barTrack:   p.Surface0.Fg(),
		barThumb:   p.Overlay0.Fg(),
		gitAdded:   p.Green.Fg(),
		gitChanged: p.Blue.Fg(),
		gitRemoved: p.Red.Fg(),
	}
	if p.Classic {
		// i-mux's own look, VS Code's dark one: its line and selection.
		out.curLineBg = "\x1b[48;5;235m"
		out.selBg = "\x1b[48;5;24m"
		out.panel = "\x1b[48;5;236m" + text
		out.field = "\x1b[48;5;238m" + text
		out.button = "\x1b[48;5;238m" + text
		// VS Code's gutter: #487e02, #1b81a8, #f14c4c.
		out.gitAdded, out.gitChanged, out.gitRemoved = "\x1b[38;5;64m", "\x1b[38;5;31m", "\x1b[38;5;203m"
	}
	return out
}
