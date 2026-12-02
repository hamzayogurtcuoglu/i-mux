package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// OptPaneColors is the engine's palette option for the panes' programs (3.3+).
const OptPaneColors = "pane-colours" //nolint:misspell // the engine's spelling

// OptRemote marks a pane that shows a machine's project (D73): the keys
// i-mux binds without the prefix go on to it.
const OptRemote = "@imux_remote"

// OptAppearance is the terminal's light or dark ("light", "dark", "" not
// known), global (D68).
const OptAppearance = "@imux_appearance"

// ColorOpt is the global option holding a palette color for formats (the
// tab bar): "@imux_c_accent" … (D68).
func ColorOpt(token string) string { return "@imux_c_" + token }

// TabBgToken is the option (@imux_c_tab_bg) with the open tab's background
// (D91): the panes' color.
const TabBgToken = "tab_bg"

// colorRef is a palette color in a format: #{@imux_c_<token>}.
func colorRef(token string) string { return "#{" + ColorOpt(token) + "}" }

// ThemeOptions are the set-option commands that give the engine the palette: the
// colors the tab bar reads, and the styles of the status line, borders,
// messages, the copy mode, popups and menus.
func ThemeOptions(p theme.Palette, v Version) []Cmd {
	var out []Cmd
	for _, t := range theme.Tokens {
		c, _ := p.Get(t)
		v := c.Engine()
		if p.Classic {
			// The tab bar's grays before themes (only it reads these).
			switch t {
			case "subtext0":
				v = "colour245"
			case "text":
				v = "colour255"
			}
		}
		out = append(out, Cmd{"set-option", "-g", ColorOpt(t), v})
	}
	style := func(opt, s string) { out = append(out, Cmd{"set-option", "-g", opt, s}) }
	// The tab bar (D91): its strip is the status line's background, the
	// open tab on the panes' color ("terminal" in a format is the
	// terminal's background; "default" would be the status line's).
	strip, open := theme.TabColors(p)
	openBg := open.Engine()
	if open.IsReset() {
		openBg = "terminal"
	}
	out = append(out, Cmd{"set-option", "-g", ColorOpt(TabBgToken), openBg})
	if p.Classic {
		// i-mux's look before themes: the tab bar's grays, the engine's own
		// borders, messages, popups and menus.
		style("status-style", "bg="+strip.Engine()+",fg=colour245")
		for _, o := range classicUnset(v) {
			out = append(out, Cmd{"set-option", "-gu", o})
		}
		out = append(out, keepPanes(p, v)...)
		return append(out, dropStyle(p, v)...)
	}
	// The whole window in the theme (D70): every pane (the agents' too) on
	// its panel and text color with its 16 colors, as a terminal theme
	// would, the borders and the tab bar on the same panel. A theme on the
	// terminal's colors (terminal) leaves the panes theirs.
	if base, _, _ := theme.PaneBase(p); base != "" {
		pane := "bg=" + p.PanelBg.Engine() + ",fg=" + p.Text.Engine()
		style("window-style", pane)
		style("window-active-style", pane)
		for i, c := range ANSIColors(p) {
			out = append(out, Cmd{"set-option", "-g", OptPaneColors + "[" + strconv.Itoa(i) + "]", c.Engine()})
		}
		style("status-style", "bg="+strip.Engine()+",fg="+p.Subtext0.Engine())
		style("pane-border-style", "bg="+p.PanelBg.Engine()+",fg="+p.Surface1.Engine())
		style("pane-active-border-style", "bg="+p.PanelBg.Engine()+",fg="+p.Accent.Engine())
	} else {
		for _, o := range paneUnset(v) {
			out = append(out, Cmd{"set-option", "-gu", o})
		}
		style("status-style", "bg="+strip.Engine()+",fg="+p.Subtext0.Engine())
		style("pane-border-style", "fg="+p.Surface1.Engine())
		style("pane-active-border-style", "fg="+p.Accent.Engine())
	}
	style("message-style", "bg="+p.Surface0.Engine()+",fg="+p.Text.Engine())
	style("message-command-style", "bg="+p.Surface0.Engine()+",fg="+p.Text.Engine())
	style("mode-style", "bg="+p.SelectionBg.Engine()+",fg="+p.Text.Engine())
	style("popup-style", "bg="+p.PanelBg.Engine()+",fg="+p.Text.Engine())
	style("popup-border-style", "bg="+p.PanelBg.Engine()+",fg="+p.Surface1.Engine())
	style("menu-style", "bg="+p.PanelBg.Engine()+",fg="+p.Text.Engine())
	style("menu-selected-style", "bg="+p.SelectionBg.Engine()+",fg="+p.Text.Engine())
	style("menu-border-style", "bg="+p.PanelBg.Engine()+",fg="+p.Surface1.Engine())
	out = append(out, keepPanes(p, v)...)
	return append(out, dropStyle(p, v)...)
}

// dropStyle is the drop zone's style while a pane is dragged (D141): the
// theme's selection under its text; the engine's own with the classic look.
// Quiet and last, as keepPanes: an older engine server has no such option.
func dropStyle(p theme.Palette, v Version) []Cmd {
	if v.Engine == "" {
		return nil
	}
	if p.Classic {
		return []Cmd{{"set-option", "-gqu", OptDropStyle}}
	}
	return []Cmd{{"set-option", "-gq", OptDropStyle, "bg=" + p.SelectionBg.Engine() + ",fg=" + p.Text.Engine()}}
}

// classicUnset are the styles the i-mux theme leaves to the engine.
func classicUnset(v Version) []string {
	out := append(paneUnset(v), "pane-border-style", "pane-active-border-style", "message-style", "message-command-style", "mode-style")
	out = append(out, "popup-style", "popup-border-style")
	out = append(out, "menu-style", "menu-selected-style", "menu-border-style")
	return out
}

// paneUnset are the panes' colors a theme on the terminal's leaves to it.
func paneUnset(v Version) []string {
	out := []string{"window-style", "window-active-style"}
	out = append(out, OptPaneColors)
	return out
}

// keepPanes is the engine's OptDefaultColours for palette p (D96): off
// while the theme colors the panes, so a program cannot paint its pane over
// it (GitHub Copilot CLI sets the background to GitHub's dark with OSC 11);
// unset otherwise. Last in ThemeOptions and quiet (-q): an older engine
// server, without the option, fails on it, and a failing command stops the
// ones after it.
func keepPanes(p theme.Palette, v Version) []Cmd {
	if v.Engine == "" {
		return nil
	}
	if base, _, _ := theme.PaneBase(p); base != "" && !p.Classic {
		return []Cmd{{"set-option", "-gq", OptDefaultColours, "off"}}
	}
	return []Cmd{{"set-option", "-gqu", OptDefaultColours}}
}

// OptDefaultColours is i-mux-core's own option (its E19, not the engine's): off,
// a pane's program cannot set its default colors (OSC 10/11), so the theme's
// window-style stays (D96).
const OptDefaultColours = "allow-default-colours" //nolint:misspell // the engine's spelling

// TermBgItem is the item of terminal-overrides that carries the terminal's
// own background (D77).
const TermBgItem = "terminal-overrides[90]"

// TerminalBg is the color the terminal's own background takes with p
// (D77), in OSC 11's form ("rgb:27/2c/36"): the panes' panel, so the
// terminal's padding and the strip beside the last whole cells are the
// theme's too. It is "" when the panes are on the terminal's colors (i-mux,
// terminal), when the panel is no 24-bit color, and when the theme follows
// the terminal's light or dark (follow): that background is the terminal's.
func TerminalBg(p theme.Palette, follow bool) string {
	if base, _, _ := theme.PaneBase(p); follow || base == "" || !p.PanelBg.IsRGB() {
		return ""
	}
	return fmt.Sprintf("rgb:%02x/%02x/%02x", p.PanelBg.R, p.PanelBg.G, p.PanelBg.B)
}

// TerminalBgOverride is TermBgItem's value for background bg: the engine writes
// Enfcs when a client starts (with focus-events on) and Dsfcs when it stops
// (detached, suspended, the server gone), so OSC 11 after the first gives
// the terminal bg and OSC 111 before the second gives it its own back. With
// no bg only the second. terminal-overrides separates capabilities with
// ":", so the color's is doubled.
func TerminalBgOverride(bg string) string {
	const reset = `Dsfcs=\E]111\007\E[?1004l`
	if bg == "" {
		return "*:" + reset
	}
	return `*:Enfcs=\E[?1004h\E]11;` + strings.ReplaceAll(bg, ":", "::") + `\007:` + reset
}

// TerminalBgSeq is the escape that gives a terminal background bg now (OSC
// 11), or its own again (OSC 111) for "".
func TerminalBgSeq(bg string) string {
	if bg == "" {
		return "\x1b]111\x07"
	}
	return "\x1b]11;" + bg + "\x07"
}

// ANSIColors are the 16 colors the panes' programs get with a theme (D70):
// red, green, yellow, blue, magenta and cyan are the theme's, in both
// intensities; "white" is its secondary text and bright white its text, so
// a program's white reads on a light theme too; black and bright black are
// its border and hint grays.
func ANSIColors(p theme.Palette) []theme.Color {
	six := []theme.Color{p.Red, p.Green, p.Yellow, p.Blue, p.Mauve, p.Teal}
	out := []theme.Color{p.Surface1}
	out = append(out, six...)
	out = append(out, p.Subtext0, p.Overlay0)
	out = append(out, six...)
	return append(out, p.Text)
}
