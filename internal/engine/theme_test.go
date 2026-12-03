package engine

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// TestThemeOptions (T73.3): the palette's colors as @imux_c_* options and
// the styles; popups' from version 3.3, menus' from 3.4; the terminal theme in
// the engine's color names.
func TestThemeOptions(t *testing.T) {
	join := func(cs []Cmd) string {
		var out []string
		for _, c := range cs {
			out = append(out, strings.Join(c[2:], " "))
		}
		return strings.Join(out, "\n")
	}
	v := func(s string) Version { x, _ := ParseVersion("tmux " + s); return x }
	got := join(ThemeOptions(theme.Builtin("nord"), v("3.4")))
	for _, want := range []string{
		"@imux_c_accent #88c0d0", "@imux_c_peach #d08770", "@imux_c_sidebar_bg default",
		"status-style bg=#1f232b,fg=#d8dee9", "@imux_c_tab_bg #272c36", "pane-active-border-style bg=#272c36,fg=#88c0d0", "pane-border-style bg=#272c36,fg=#434c5e",
		// Every pane in the theme (D70), with its 16 colors.
		"window-style bg=#272c36,fg=#eceff4", "window-active-style bg=#272c36,fg=#eceff4",
		OptPaneColors + "[1] #bf616a", OptPaneColors + "[4] #81a1c1", OptPaneColors + "[7] #d8dee9", OptPaneColors + "[15] #eceff4",
		"message-style bg=#3b4252,fg=#eceff4", "mode-style bg=#434c5e,fg=#eceff4",
		"popup-style bg=#272c36,fg=#eceff4", "menu-style bg=#272c36,fg=#eceff4", "menu-selected-style bg=#434c5e,fg=#eceff4",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q:\n%s", want, got)
		}
	}
	// The terminal theme leaves the panes the terminal's colors.
	if term := join(ThemeOptions(theme.Builtin("terminal"), v("3.4"))); !strings.Contains(term, "@imux_c_accent blue") || !strings.Contains(term, "status-style bg=default,fg=brightblack") ||
		strings.Contains(term, "window-style bg") || !strings.Contains(term, "window-style") || !strings.Contains(term, OptPaneColors) {
		t.Errorf("terminal:\n%s", term)
	}
	// The i-mux theme: the tab bar's gray as before, the engine's own borders,
	// messages, popups and menus (unset, so a theme before it goes).
	classic := ThemeOptions(theme.Builtin("i-mux"), v("3.4"))
	got = join(classic)
	if !strings.Contains(got, "status-style bg=colour234,fg=colour245") || !strings.Contains(got, "@imux_c_subtext0 colour245") || strings.Contains(got, "pane-border-style fg") {
		t.Errorf("classic:\n%s", got)
	}
	unset := 0
	for _, c := range classic {
		if c[1] == "-gu" {
			unset++
		}
	}
	if unset != 13 {
		t.Errorf("classic unsets %d styles, want 13", unset)
	}
	// The tab bar reads the options, so a change needs no new config.
	if f := TabFormat(); !strings.Contains(f, "#[fg=#{@imux_c_subtext0}]") || strings.Contains(f, "fg=c") {
		t.Errorf("tab bar %q", f)
	}
}

// TestTerminalBg (T82.1): the terminal's own background is the panel of a
// theme on its own 24-bit colors that does not follow the terminal (D77),
// set with the engine's Enfcs and given back with its Dsfcs; with the other
// themes it is only given back. The color's ":" is doubled, as overrides
// are separated by ":".
func TestTerminalBg(t *testing.T) {
	nord := TerminalBg(theme.Builtin("nord"), false)
	if nord != "rgb:27/2c/36" {
		t.Fatalf("nord %q", nord)
	}
	for name, follow := range map[string]bool{"nord": true, "i-mux": false, "terminal": false} {
		if bg := TerminalBg(theme.Builtin(name), follow); bg != "" {
			t.Errorf("%s (following the terminal: %v): %q", name, follow, bg)
		}
	}
	if got, want := TerminalBgOverride(nord), `*:Enfcs=\E[?1004h\E]11;rgb::27/2c/36\007:Dsfcs=\E]111\007\E[?1004l`; got != want {
		t.Errorf("override %q, want %q", got, want)
	}
	if got := TerminalBgOverride(""); got != `*:Dsfcs=\E]111\007\E[?1004l` {
		t.Errorf("override with no background %q", got)
	}
	if TerminalBgSeq(nord) != "\x1b]11;rgb:27/2c/36\x07" || TerminalBgSeq("") != "\x1b]111\x07" {
		t.Errorf("escapes %q %q", TerminalBgSeq(nord), TerminalBgSeq(""))
	}
}

// TestThemeHooks (T73.4): version 3.6+ tells imux when the terminal turns
// light or dark; an older engine has no such hooks (they would fail to load).
func TestThemeHooks(t *testing.T) {
	in := confInput("3.8")
	if got := GenerateConf(in); !strings.Contains(got, "set-hook -g client-light-theme \"run-shell -b '/opt/imux/bin/imux __theme appearance light") ||
		!strings.Contains(got, "client-dark-theme") {
		t.Error("no theme hooks")
	}
	// Following the terminal, the config has the theme for its appearance.
	in.Cfg.Theme = theme.Config{Name: "catppuccin", AutoSwitch: true}
	in.Appearance = theme.AppearanceLight
	if got := GenerateConf(in); !strings.Contains(got, "@imux_c_accent '#1e66f5'") {
		t.Error("light terminal: not Catppuccin Latte")
	}
}

// TestTabBarColors (D91): the open tab and its × are on the panes' color
// (the terminal's with the i-mux theme, never the status line's "default");
// the other tabs and the strip are the status line's background.
func TestTabBarColors(t *testing.T) {
	other, current := tabItems()
	open := "#{" + ColorOpt(TabBgToken) + "}"
	if strings.Count(current, "bg="+open) != 2 || strings.Contains(other, "bg=") || strings.Contains(TabFormat(), "surface0") {
		t.Errorf("tabs:\n%s\n%s", other, current)
	}
	opt := func(p theme.Palette, name string) string {
		for _, c := range ThemeOptions(p, Version{Major: 3, Minor: 8}) {
			if len(c) == 4 && c[2] == name {
				return c[3]
			}
		}
		return ""
	}
	classic := theme.Builtin(theme.Default)
	if got := opt(classic, ColorOpt(TabBgToken)); got != "terminal" {
		t.Errorf("i-mux theme's open tab %q", got)
	}
	if got := opt(classic, "status-style"); !strings.HasPrefix(got, "bg=colour234,") {
		t.Errorf("i-mux theme's strip %q", got)
	}
	cat := theme.Builtin("catppuccin")
	strip, _ := theme.TabColors(cat)
	if got := opt(cat, ColorOpt(TabBgToken)); got != cat.PanelBg.Engine() {
		t.Errorf("catppuccin's open tab %q", got)
	}
	if got := opt(cat, "status-style"); !strings.HasPrefix(got, "bg="+strip.Engine()+",") {
		t.Errorf("catppuccin's strip %q", got)
	}
}

// TestThemeKeepsPanes (D96): a theme that colors the panes turns the
// engine's OptDefaultColours off, quietly and last, so a program (GitHub
// Copilot CLI's OSC 11) cannot paint its pane over it; a theme on the
// terminal's colors and the i-mux theme unset it; the engine, which has no such
// option, gets neither.
func TestThemeKeepsPanes(t *testing.T) {
	engine := Version{Major: 3, Minor: 8, Engine: "imux-core 1.0.0"}
	find := func(cmds []Cmd) string {
		for _, c := range cmds {
			if len(c) >= 3 && c[2] == OptDefaultColours {
				return strings.Join(c, " ")
			}
		}
		return ""
	}
	nord := ThemeOptions(theme.Builtin("nord"), engine)
	if got := find(nord); got != "set-option -gq "+OptDefaultColours+" off" {
		t.Errorf("nord: %q", got)
	}
	// The engine's own options come last, every one quiet: an older engine
	// server fails on them, and a failing command stops the ones after it.
	at := -1
	for i, c := range nord {
		if len(c) >= 3 && c[2] == OptDefaultColours {
			at = i
		}
	}
	for _, c := range nord[at:] {
		if c[1] != "-gq" && c[1] != "-gqu" {
			t.Errorf("not quiet after %s: %v", OptDefaultColours, c)
		}
	}
	for _, name := range []string{"terminal", theme.Default} {
		if got := find(ThemeOptions(theme.Builtin(name), engine)); got != "set-option -gqu "+OptDefaultColours {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := find(ThemeOptions(theme.Builtin("nord"), Version{Major: 3, Minor: 8})); got != "" {
		t.Errorf("the engine got %q", got)
	}
}

// TestThemeDropStyle (D141): the drop zone of a dragged pane is the theme's
// selection under its text, quietly; the classic look leaves the engine's;
// an engine without the option gets nothing.
func TestThemeDropStyle(t *testing.T) {
	engine := Version{Major: 3, Minor: 8, Engine: "imux-core 1.0.0"}
	find := func(cmds []Cmd) string {
		for _, c := range cmds {
			if len(c) >= 3 && c[2] == OptDropStyle {
				return strings.Join(c, " ")
			}
		}
		return ""
	}
	p := theme.Builtin("nord")
	if got, want := find(ThemeOptions(p, engine)), "set-option -gq "+OptDropStyle+" bg="+p.SelectionBg.Engine()+",fg="+p.Text.Engine(); got != want {
		t.Errorf("nord: %q, want %q", got, want)
	}
	if got := find(ThemeOptions(theme.Builtin(theme.Default), engine)); got != "set-option -gqu "+OptDropStyle {
		t.Errorf("the classic look: %q", got)
	}
	if got := find(ThemeOptions(p, Version{Major: 3, Minor: 8})); got != "" {
		t.Errorf("an engine without it: %q", got)
	}
}
