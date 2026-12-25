package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// MinVersion is the command language version the engine must speak: i-mux-core reports itself as
// version 3.8 (D87); i-mux no longer has code for older ones.
var MinVersion = [2]int{3, 8}

// ConfInput is everything the generated engine.conf depends on.
type ConfInput struct {
	// Appearance is the terminal's light or dark, for a theme that follows
	// it ("" not known: dark).
	Appearance string
	Self       string         // absolute path of the imux binary
	Cfg        *config.Config // effective configuration
	Version    Version        // the engine's version
	Terminal   string         // default-terminal; "" = TermType
	AgentBar   string         // status-format[1]; "" = no agent bar
	LocalConf  string         // the user's engine.local.conf, sourced last
	// PluginKeys are the enabled plugins' commands with a key (D190), in
	// their order: bound after the prefix unless the key is taken.
	PluginKeys []PluginKey
}

// PluginKey is a plugin's command on a key after the prefix (D190).
type PluginKey struct {
	Key, Plugin, Command string
}

// EngineKeys are the engine's own keys after the prefix, tmux's defaults
// (i-mux-core's key-bindings defaults): a plugin does not take them.
var EngineKeys = []string{
	"C-b", "C-o", "C-z", "Space", "!", `"`, "#", "$", "%", "&", "'", "*", "@", "(", ")", ",", "-", ".", "/",
	"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", ":", ";", "<", "=", ">", "?", "C", "D", "E", "L", "M", "T",
	"[", "]", "c", "d", "f", "g", "i", "l", "m", "n", "o", "p", "q", "r", "s", "t", "w", "x", "z", "{", "}", "~",
	"Tab", "BTab", "DC", "PPage", "Up", "Down", "Left", "Right", "S-Up", "S-Down", "S-Left", "S-Right",
	"M-1", "M-2", "M-3", "M-4", "M-5", "M-6", "M-7", "M-n", "M-o", "M-p",
	"M-Up", "M-Down", "M-Left", "M-Right", "C-Up", "C-Down", "C-Left", "C-Right",
}

// Plugin key owners (KeyTakenBy).
const (
	KeyIMux   = "i-mux"
	KeyEngine = "engine"
)

// KeyTakenBy says who has plugin key k instead of it: KeyIMux (one of
// i-mux's own keys), KeyEngine (the engine's defaults), another plugin's
// id (it came first), or "" when k is bound for its command.
func KeyTakenBy(in *ConfInput, k PluginKey) string {
	for _, b := range BoundKeys(&ConfInput{Cfg: in.Cfg, AgentBar: in.AgentBar}) {
		if b == "prefix "+k.Key {
			return KeyIMux
		}
	}
	if slices.Contains(EngineKeys, k.Key) {
		return KeyEngine
	}
	for _, o := range in.PluginKeys {
		if o == k {
			break
		}
		if o.Key == k.Key {
			return o.Plugin
		}
	}
	return ""
}

// PluginBinds are the plugin keys bound: PluginKeys less the taken ones.
func PluginBinds(in *ConfInput) []PluginKey {
	var out []PluginKey
	for _, k := range in.PluginKeys {
		if KeyTakenBy(in, k) == "" {
			out = append(out, k)
		}
	}
	return out
}

// Clickable reports whether the status line (agent bar, tab bar) gets
// click handling.
func (in *ConfInput) Clickable() bool {
	return (in.AgentBar != "" || in.Cfg.Workspace.Tabs) && in.Cfg.Workspace.Mouse
}

// OptMoved names the client a sidebar click just showed another project or
// tab (D53): while it is set, MouseDown1Pane drops that client's presses on
// a sidebar. version 3.7 and later report a double click's second press as a
// new press once the pane under it changed, so the press that switched
// would act again in the new sidebar.
const OptMoved = "@imux_moved"

// MovedFor is how long OptMoved stays (run-shell -d): a double click's
// second press, and a triple click's third.
const MovedFor = "0.5"

// MovedCmds mark client as moved by a click (OptMoved) and have the engine clear
// the mark after MovedFor; they run with the commands that switch it.
func MovedCmds(client string) []Cmd {
	return []Cmd{
		{"set-option", "-g", OptMoved, client},
		{"run-shell", "-b", "-C", "-d", MovedFor, "set-option -gu " + OptMoved},
	}
}

// Silent is appended to every shell command imux's bindings, hooks and menu
// items run: the engine shows any output of run-shell (or a non-zero exit) in the
// pane's view mode, so imux reports results with display-message instead.
const Silent = " >/dev/null 2>&1 || true"

// UICommand returns the command line that runs imux with args silently: a
// sh line, or i-mux-core's quiet argv form where no POSIX shell runs it
// (§9.2a). args are sh words (several may share a string); formats
// (#{pane_id}) are expanded by run-shell before the shell sees them (in each
// element of the argv form), and the values imux puts there (pane ids,
// client names, agent-bar ranges, exit statuses, agent:id) need no sh
// quoting.
func UICommand(self string, args ...string) string {
	// UIFlag ends every such command: imux then reports a failure itself,
	// as its output goes nowhere (D124).
	if ArgvForm {
		return argvJSON(append(append([]string{self}, shWords(args)...), UIFlag), true)
	}
	return ShQuote(self) + " " + strings.Join(args, " ") + " " + UIFlag + Silent
}

// UIFlag is the last argument of a command a binding, hook or menu runs
// (D124): imux takes it off and reports a failure in ui.log and on screen.
const UIFlag = "--ui"

// RunShell returns the engine command `run-shell -b '<imux> args...'`.
func RunShell(self string, args ...string) string {
	return "run-shell -b " + Quote(UICommand(self, args...))
}

func runShell(self string, args ...string) string { return RunShell(self, args...) }

// RunShellWait returns a synchronous `run-shell '<imux> args...'`: the
// command queue waits for it, so two keys pressed in a row run in the order
// they were pressed. The pane swaps use it (D67): with -b, a second press
// raced the first's background command and could swap by stale geometry.
func RunShellWait(self string, args ...string) string {
	return "run-shell " + Quote(UICommand(self, args...))
}

// SwapKeys are prefix H/J/K/L: swap the active pane with the one on that
// side (`imux __pane swap <dir>`, D67).
var SwapKeys = []struct{ Key, Dir string }{
	{"H", "left"}, {"J", "down"}, {"K", "up"}, {"L", "right"},
}

// DirectKeys are the arrows of the keys without the prefix
// (workspace.direct_pane_keys): Ctrl moves to the pane there, Ctrl+Alt splits
// that way after asking which agent (D67).
var DirectKeys = []struct{ Arrow, Flag, Split string }{
	{"Left", "-L", "h"}, {"Down", "-D", "v"}, {"Up", "-U", "v"}, {"Right", "-R", "h"},
}

// ResizeTable is the key table of the resize mode (prefix r, D67).
const ResizeTable = "imux-resize"

// resizeKeys resize the active pane in the resize mode: h j k l and the
// arrows by 2 cells, Shift by 10.
var resizeKeys = []struct {
	key, flag string
	n         int
}{
	{"h", "-L", 2},
	{"j", "-D", 2},
	{"k", "-U", 2},
	{"l", "-R", 2},
	{"Left", "-L", 2},
	{"Down", "-D", 2},
	{"Up", "-U", 2},
	{"Right", "-R", 2},
	{"H", "-L", 10},
	{"J", "-D", 10},
	{"K", "-U", 10},
	{"L", "-R", 10},
	{"S-Left", "-L", 10},
	{"S-Down", "-D", 10},
	{"S-Up", "-U", 10},
	{"S-Right", "-R", 10},
}

// resizeDone leave the resize mode (any other key leaves it too, and does
// what it does).
var resizeDone = []string{"Escape", "Enter", "q"}

// ResizeMode is the engine command that enters the resize mode, saying so on
// the status line until the next key.
func ResizeMode() string {
	return "switch-client -T " + ResizeTable + " ; display-message -d 0 " + Quote(EscapeMessage(i18n.T("resize.mode")))
}

// statusPresses are a press on the status line and the second and third
// within 300 ms, which the engine reports as other keys (tmux 3.8): on ‹ and
// › each one pages, so ‹ or › clicked quickly pages again.
var statusPresses = []string{"MouseDown", "SecondClick", "TripleClick"}

// OptStatusPress is the client and the range of the last press on the
// status line ("<client> <range>"), which a release must match to act.
const OptStatusPress = "@imux_spress"

const statusPressed = "#{client_name} #{mouse_status_range}"

// optStatusAt is the client and the column of the last press on a range of
// the status line ("<client> <x>"): a second or third press within a column
// of it is a double or triple click in place, which switches no more (D181).
const optStatusAt = "@imux_spress_at"

const statusPressedAt = "#{client_name} #{mouse_x}"

// statusNear is true for a press within a column of the client's last one
// on a range of the status line (optStatusAt).
func statusNear() string {
	same := func(x string) string { return "#{==:#{" + optStatusAt + "},#{client_name} " + x + "}" }
	return "#{||:" + same("#{mouse_x}") + ",#{||:" + same(fe("-", "#{mouse_x}", "1")) + "," + same(fe("+", "#{mouse_x}", "1")) + "}}"
}

// BoundKeys lists the "table key" pairs the config binds, so a reload can
// unbind keys that a changed config no longer uses.
func BoundKeys(in *ConfInput) []string {
	t := in.Cfg.Workspace
	var ks []string
	if t.MenuKeyRoot != "" {
		ks = append(ks, "root "+t.MenuKeyRoot)
	}
	if t.QuickOpenKeyRoot != "" {
		ks = append(ks, "root "+t.QuickOpenKeyRoot)
	}
	if t.MenuKeyPrefix != "" {
		ks = append(ks, "prefix "+t.MenuKeyPrefix)
	}
	if t.PickerKeyPrefix != "" {
		ks = append(ks, "prefix "+t.PickerKeyPrefix)
	}
	keys := []string{t.SidebarKey, t.CommanderKey, t.SplitRightKey, t.SplitDownKey, t.ResizeKey, t.HelpKey}
	if t.SwapPaneKeys {
		for _, sw := range SwapKeys {
			keys = append(keys, sw.Key)
		}
	}
	if t.ResizeKey != "" {
		for _, r := range resizeKeys {
			ks = append(ks, ResizeTable+" "+r.key)
		}
		for _, k := range resizeDone {
			ks = append(ks, ResizeTable+" "+k)
		}
	}
	if t.DirectPaneKeys {
		for _, d := range DirectKeys {
			ks = append(ks, "root C-"+d.Arrow, "root C-M-"+d.Arrow)
		}
	}
	if t.Tabs {
		keys = append(keys, t.NewTabKey, t.RenameTabKey)
	}
	for _, k := range keys {
		if k != "" {
			ks = append(ks, "prefix "+k)
		}
	}
	if in.Clickable() {
		ks = append(ks, "root MouseDown1Status", "root SecondClick1Status", "root TripleClick1Status", "root MouseUp1Status")
	}
	if t.Mouse {
		// The engine's defaults too: a reload that turns the tabs off binds them again.
		ks = append(ks, "root WheelUpStatus", "root WheelDownStatus")
		if t.Tabs {
			ks = append(ks, "root WheelUpStatusDefault", "root WheelDownStatusDefault")
			for _, k := range statusPresses {
				ks = append(ks, "root "+k+"1StatusDefault")
			}
		}
	}
	if t.Mouse {
		ks = append(ks, "root MouseDown3Border", "root MouseDown1Pane", "root MouseDown2Pane", "root MouseDown3Pane", "root SecondClick1Pane", "root DoubleClick1Pane", "root TripleClick1Pane",
			"root MouseDrag1Control0", "root MouseDown1Control0", "root MouseDown3Control0", "root C-MouseDown1Pane")
	}
	ks = append(ks, "root C-z")
	if in.Cfg.Paste.Images {
		ks = append(ks, "root C-v", "root M-v")
	}
	for _, k := range PluginBinds(in) {
		ks = append(ks, "prefix "+k.Key)
	}
	return ks
}

// GenerateConf renders ~/.imux/engine.conf (§9.2).
func GenerateConf(in *ConfInput) string {
	cfg := in.Cfg
	term := in.Terminal
	if term == "" {
		term = TermType
	}
	onOff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	pane := "--pane #{pane_id} --client #{client_name}"
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w("# Generated by imux. Do not edit; put overrides in %s", in.LocalConf)
	w("# engine %s, agent bar: %s, clickable: %s", in.Version, onOff(in.AgentBar != ""), onOff(in.Clickable()))
	w("")
	w("set -g  default-terminal %s", Quote(term))
	w("%%if \"#{!=:#{@imux_loaded},1}\"")
	w("set -as terminal-features ',*:RGB'")
	w("set -as terminal-features ',*:extkeys'")
	w("%%endif")
	w("set -g  @imux_loaded 1")
	w("# Updates of a pane in the background (a sidebar's spinner) reach the terminal as one")
	w("# synchronized update (DECSET 2026), with the cursor's way back to the active pane: it never")
	w("# shows in the sidebar mid-update. version 3.2's own Sync is an older form; terminals without")
	w("# 2026 ignore it. Applies to clients that attach after it is set.")
	w("%%if \"#{!=:#{@imux_sync},1}\"")
	w("set -as terminal-overrides ',*:Sync=\\E[?2026%%?%%p1%%{1}%%-%%tl%%eh%%;'")
	w("%%endif")
	w("set -g  @imux_sync 1")
	w("set -s  extended-keys on")
	w("set -s  escape-time 10")
	w("set -g  history-limit %d", cfg.Workspace.HistoryLimit)
	w("set -g  mouse %s", onOff(cfg.Workspace.Mouse))
	w("# Text a program copies (OSC 52: a CLI's own selection) becomes a buffer and reaches the")
	w("# terminal's clipboard, as without i-mux (D114).")
	w("set -s  set-clipboard on")
	w("set -g  focus-events on")
	w("set -g  pane-border-status top")
	// Windows are named after the active pane's agent ("claude"), not its process ("node").
	w("set -g  automatic-rename-format %s", Quote("#{?@imux_agent,#{@imux_agent},#{pane_current_command}}"))
	// A named pane shows its name first: " backend fix · Claude ". The label
	// is a control range, the pane's handle: a press there is
	// MouseDown1Control0 and a drag MouseDrag1Control0 (D141).
	w("set -g  pane-border-format %s", Quote(PaneLabel))
	w("set -g  status-right %s", Quote("#{?@imux_status,#{@imux_status} · ,}%H:%M "))
	w("set -g  status-right-length 80")
	w("set -g  status-left-length 32") // session names are <dir>-<hash>; the default 10 cuts them
	w("set -gq @imux_status ''")
	if cfg.Workspace.Tabs {
		w("# Tab bar at the top: the session's windows, and + for a new tab.")
		w("set -g  status-position top")
		w("set -g  status-format[0] %s", Quote(TabFormat()))
		if cfg.Workspace.Mouse {
			w("# Where the tab strip should start, from where it starts now (%s): the wheel's and ‹ ›'s (D145).", tabsHere)
			for _, f := range tabsFormulas() {
				w("set -g  %s %s", f[0], Quote(f[1]))
			}
		}
	} else {
		w("set -g  status-position bottom")
		w("set -gu status-format[0]")
	}
	if in.AgentBar != "" {
		w("set -g  status 2")
		w("set -g  status-format[1] %s", Quote(in.AgentBar))
	} else {
		w("set -g  status on")
	}
	w("# The theme's colors (D68): the tab bar reads @imux_c_*; styles of the status line, borders,")
	w("# messages, the copy mode, popups and menus.")
	pal := theme.Resolve(cfg.Theme, in.Appearance)
	for _, c := range ThemeOptions(pal, in.Version) {
		switch c[1] {
		case "-gu", "-gqu":
			w("set %s %s", c[1], c[2])
		case "-gq":
			w("set -gq %s %s", c[2], Quote(c[3]))
		default:
			w("set -g  %s %s", c[2], Quote(c[3]))
		}
	}
	w("# The terminal's own background in the theme's panel while a client shows i-mux, its own")
	w("# again when the client leaves (D77): with the focus-event strings the engine writes then.")
	w("set -g  %s %s", TermBgItem, Quote(TerminalBgOverride(TerminalBg(pal, cfg.Theme.AutoSwitch))))
	w("")
	w("# Pane menu, session picker.")
	// In a machine's tab (@imux_remote, D73) the keys without the prefix go
	// on to the machine's i-mux.
	remote := func(k, cmd string) string {
		return "if-shell -F " + Quote("#{"+OptRemote+"}") + " " + QuoteDouble("send-keys "+Quote(k)) + " " + QuoteDouble(cmd)
	}
	if k := cfg.Workspace.MenuKeyRoot; k != "" {
		w("bind -n %s %s", Quote(k), remote(k, runShell(in.Self, "__menu", pane)))
	}
	if k := cfg.Workspace.MenuKeyPrefix; k != "" {
		w("bind    %s %s", Quote(k), runShell(in.Self, "__menu", pane))
	}
	if k := cfg.Workspace.QuickOpenKeyRoot; k != "" {
		w("# Go to File, the editor's Ctrl+P (§9.3).")
		w("bind -n %s %s", Quote(k), remote(k, runShell(in.Self, "__goto", pane)))
	}
	if k := cfg.Workspace.PickerKeyPrefix; k != "" {
		w("bind    %s %s", Quote(k), runShell(in.Self, "__menu", "--sessions", pane))
	}
	if cfg.Paste.Images {
		w("# Ctrl+V / Alt+V in an agent's pane paste the clipboard's image; elsewhere, or with no image, the key goes on.")
		for _, k := range []string{"C-v", "M-v"} {
			w("bind -n %s if-shell -F %s %s %s", k, Quote("#{@imux_agent}"),
				QuoteDouble(runShell(in.Self, "__paste-image", pane, "--key", k)), Quote("send-keys "+k))
		}
	}
	w("# Ctrl+Z would suspend an agent with no shell to bring it back (D207): Claude Code gets its")
	w("# undo, another agent a word on the status line; every other pane gets the key.")
	w("bind -n C-z if -F %s { send-keys C-_ } { if -F %s { display-message %s } { send-keys C-z } }",
		Quote("#{==:#{@imux_agent},claude}"), Quote("#{@imux_agent}"), Quote(EscapeMessage(i18n.T("key.no_suspend"))))
	w("# Sidebar on/off, and splits that ask which agent to start.")
	if k := cfg.Workspace.SidebarKey; k != "" {
		w("bind    %s %s", Quote(k), runShell(in.Self, "sidebar", "toggle", pane))
	}
	if k := cfg.Workspace.CommanderKey; k != "" {
		w("# The Commander (D220): a bar at the bottom that does what you say with your agents.")
		w("bind    %s %s", Quote(k), runShell(in.Self, "commander", pane))
	}
	if k := cfg.Workspace.SplitRightKey; k != "" {
		w("bind    %s %s", Quote(k), runShell(in.Self, "__menu", "--split", "h", pane))
	}
	if k := cfg.Workspace.SplitDownKey; k != "" {
		w("bind    %s %s", Quote(k), runShell(in.Self, "__menu", "--split", "v", pane))
	}
	w("# Panes from the keyboard (D67): swap with the pane on a side, the resize mode, the help.")
	if cfg.Workspace.SwapPaneKeys {
		for _, sw := range SwapKeys {
			w("bind    %s %s", Quote(sw.Key), RunShellWait(in.Self, "__pane", "swap", sw.Dir, pane))
		}
	}
	if k := cfg.Workspace.ResizeKey; k != "" {
		w("bind    %s { %s }", Quote(k), ResizeMode())
		for _, r := range resizeKeys {
			w("bind -T %s %s { resize-pane %s %d ; %s }", ResizeTable, Quote(r.key), r.flag, r.n, ResizeMode())
		}
		for _, k := range resizeDone {
			w("bind -T %s %s { switch-client -T root ; display-message -d 1 '' }", ResizeTable, Quote(k))
		}
	}
	if k := cfg.Workspace.HelpKey; k != "" {
		w("bind    %s %s", Quote(k), runShell(in.Self, "__menu", "--keys", pane))
	}
	if cfg.Workspace.DirectPaneKeys {
		w("# Without the prefix: Ctrl+arrows move to the pane there, Ctrl+Alt+arrows split that way.")
		for _, d := range DirectKeys {
			w("bind -n C-%s select-pane %s", d.Arrow, d.Flag)
			args := []string{"__menu", "--split", d.Split}
			if d.Arrow == "Left" || d.Arrow == "Up" {
				args = append(args, "--before")
			}
			w("bind -n C-M-%s %s", d.Arrow, runShell(in.Self, append(args, pane)...))
		}
	}
	if cfg.Workspace.Tabs {
		w("# New tab (asks which agent) and the tab's name.")
		if k := cfg.Workspace.NewTabKey; k != "" {
			w("bind    %s %s", Quote(k), runShell(in.Self, "__menu", "--tab", pane))
		}
		if k := cfg.Workspace.RenameTabKey; k != "" {
			w("bind    %s command-prompt -I %s -p %s %s", Quote(k), Quote("#{@imux_tab}"), Quote(i18n.T("prompt.tab")),
				Quote("set-option -w @imux_tab \"%%%\""))
		}
	}
	if binds := PluginBinds(in); len(binds) > 0 {
		w("# Plugins' commands on their keys (D190).")
		for _, k := range binds {
			w("bind    %s %s", Quote(k.Key), runShell(in.Self, "plugin", "run", k.Plugin, k.Command, pane))
		}
	}
	if in.Clickable() {
		w("# Clicks on imux regions (range=user|imux:<x>) go to imux when the button is released: a menu")
		w("# opened while it is still down would be closed by the release. Other status clicks keep the engine's default.")
		w("# The release acts only on the range that was pressed (%s): a press that switched tabs or", OptStatusPress)
		w("# scrolled the tab strip may have put another range under the pointer, as a tab's × (D145).")
		press := "set -gF " + OptStatusPress + " '" + statusPressed + "'"
		at := "set -gF " + optStatusAt + " '" + statusPressedAt + "'"
		// A press on a tab switches to it: with the tab bar, the strip kept where it is.
		switchTab := "switch-client -t ="
		if cfg.Workspace.Tabs {
			w("# A click on another tab switches to it and leaves the tab strip where it is, but for showing")
			w("# that tab whole (D145).")
			keep := "#{&&:#{==:#{mouse_status_line},0},#{==:#{mouse_status_range},window},#{!:#{window_active}}," + tabsOver() + "}"
			switchTab = fmt.Sprintf("if -F -t= %s { %s ; switch-client -t= ; %s ; %s } { switch-client -t= }",
				Quote(keep), tabsSetX(optTabsKeep), tabsSetFor, tabsSetX(optTabsShow))
			w("bind -n MouseDown1Status { %s ; %s ; if -F %s {} { %s } }", press, at, Quote("#{m:imux:*,#{mouse_status_range}}"), switchTab)
		} else {
			w("bind -n MouseDown1Status { %s ; %s ; if-shell -F %s %s }", press, at,
				Quote("#{?#{m:imux:*,#{mouse_status_range}},0,1}"),
				QuoteDouble(switchTab))
		}
		w("# A second or third press within 300 ms (the engine's SecondClick and TripleClick) on another")
		w("# tab switches to it as the first does. Not within a column of the press before (%s):", optStatusAt)
		w("# a double or triple click in place, after which the switch may have put another tab or the new")
		w("# tab's × under the pointer; nor anywhere else on the status line (D181).")
		act := "#{&&:#{==:#{mouse_status_range},window},#{!:" + statusNear() + "}}"
		for _, k := range []string{"SecondClick", "TripleClick"} {
			w("bind -n %s1Status { if -F %s { %s ; %s ; %s } { %s } }", k, Quote(act), press, at, switchTab, at)
		}
		w("bind -n MouseUp1Status if-shell -F %s %s",
			Quote("#{&&:#{m:imux:*,#{mouse_status_range}},#{==:#{"+OptStatusPress+"},"+statusPressed+"}}"),
			QuoteDouble(runShell(in.Self, "__click", "#{mouse_status_range}", pane)))
	}
	if cfg.Workspace.Mouse && cfg.Workspace.Tabs {
		w("# The wheel over the tab bar scrolls its tabs when they do not fit, a tab a notch, and a click")
		w("# on ‹ or › a page (D145); the wheel elsewhere on the status line keeps the engine's default.")
		line0 := "#{==:#{mouse_status_line},0}"
		on := "#{&&:" + line0 + "," + tabsOver() + "}"
		w("bind -n WheelDownStatus if -F %s { if -F %s { %s } } { next-window }", Quote(line0), Quote(tabsOver()), tabsSet(optTabsRight))
		w("bind -n WheelUpStatus if -F %s { if -F %s { %s } } { previous-window }", Quote(line0), Quote(tabsOver()), tabsSet(optTabsLeft))
		w("bind -n WheelDownStatusDefault if -F %s { %s }", Quote(on), tabsSet(optTabsRight))
		w("bind -n WheelUpStatusDefault if -F %s { %s }", Quote(on), tabsSet(optTabsLeft))
		// ‹ and › are the list's first and last tabMarkW columns, past the pad.
		end := fe("+", TabsPad(), TabsRoom())
		left := "#{&&:" + fe(">=", "#{mouse_x}", TabsPad()) + "," + fe("<", "#{mouse_x}", fe("+", TabsPad(), fnum(tabMarkW))) + "}"
		right := "#{&&:" + fe(">=", "#{mouse_x}", fminus(end, tabMarkW)) + "," + fe("<", "#{mouse_x}", end) + "}"
		w("# ‹ and › stay where they are: a press there within 300 ms of another (SecondClick, TripleClick)")
		w("# pages again.")
		for _, k := range statusPresses {
			w("bind -n %s1StatusDefault { set -gF %s '%s' ; if -F %s { if -F %s { %s } { if -F %s { %s } } } }",
				k, OptStatusPress, statusPressed, Quote(on), Quote(left), tabsSet(optTabsPrev), Quote(right), tabsSet(optTabsNext))
		}
	} else if cfg.Workspace.Mouse {
		w("bind -n WheelDownStatus next-window")
		w("bind -n WheelUpStatus previous-window")
	}
	if cfg.Workspace.Mouse {
		w("# Right-click on a pane border opens that pane's menu (-t = is the pane under the mouse).")
		w("bind -n MouseDown3Border run-shell -t = -b %s", Quote(UICommand(in.Self, "__menu", pane)))
		w("# A pane's label is its handle (D141): dragged, the engine moves the pane where it is")
		w("# dropped (move-pane -M); pressed, it focuses the pane (not a sidebar), and a right press")
		w("# opens the pane's menu as on its border.")
		w("bind -n MouseDrag1Control0 move-pane -M")
		w("bind -n MouseDown1Control0 if -F -t= %s { select-pane -t= } {}", Quote("#{!=:#{@imux_role},sidebar}"))
		w("bind -n MouseDown3Control0 run-shell -t = -b %s", Quote(UICommand(in.Self, "__menu", pane)))
		w("# A sidebar acts on a click at once, so a double or triple click on it must not select it")
		w("# (the engine's own bindings do, 300 ms after a double click: the focus went back to the sidebar),")
		w("# and the second and third press reach a sidebar only if the first did: a click that showed")
		w("# another tab or project must not act again in that one's sidebar. Other panes keep the engine's")
		w("# defaults (the engine's MouseDown1Pane, which also notes the pane, @imux_press). From version 3.7 the engine reports")
		w("# a second press in another pane as a new one: while a click that showed this client another")
		w("# tab or project is fresh (%s, D53), its presses on a sidebar are dropped.", OptMoved)
		const sidebar = "#{==:#{@imux_role},sidebar}"
		const mouse = "#{||:#{pane_in_mode},#{mouse_any_flag}}"
		const same = "#{==:#{pane_id},#{@imux_press}}"
		const moved = "#{&&:" + sidebar + ",#{==:#{" + OptMoved + "},#{client_name}}}"
		w("# A press on a sidebar does not select it (D186): the pane the user was in keeps the keyboard")
		w("# and its frame, and the click acts in the panel; the panel selects itself to be typed in. The")
		w("# middle and right presses too: other panes keep the engine's defaults for them.")
		w("bind -n MouseDown1Pane if -F -t= %s {} { set -gF @imux_press '#{mouse_pane}'; if -F -t= %s { send -M } { select-pane -t=; send -M } }",
			Quote(moved), Quote(sidebar))
		w("bind -n MouseDown2Pane if -F -t= %s { send -M } { %s }", Quote(sidebar), engineMouseDown2Pane)
		w("bind -n MouseDown3Pane if -F -t= %s { send -M } { %s }", Quote(sidebar), engineMouseDown3Pane)
		w("# Ctrl+click opens the link under the pointer (D206): the terminal never sees the click while")
		w("# the mouse is on. A sidebar, and a pane in copy mode, get it as before.")
		w("bind -n C-MouseDown1Pane if -F -t= %s { send -M } { %s }", Quote("#{||:"+sidebar+",#{pane_in_mode}}"),
			runShell(in.Self, "__open-link", "#{mouse_pane}", "#{mouse_x}", "#{mouse_y}", "#{client_name}"))
		w("bind -n SecondClick1Pane if -F -t= %s { send -M } {}", Quote("#{||:#{!=:#{@imux_role},sidebar},"+same+"}"))
		for _, c := range []struct{ key, sel, own string }{
			{"DoubleClick1Pane", "select-word", "send -M"},
			{"TripleClick1Pane", "select-line", "if -F -t= " + Quote(same) + " { send -M } {}"},
		} {
			w("bind -n %s if -F -t= %s { %s } { select-pane -t=; if -F %s { send -M } { copy-mode -H; send -X %s; run -d0.3; send -X copy-pipe-and-cancel } }",
				c.key, Quote(sidebar), c.own, Quote(mouse), c.sel)
		}
	}
	w("set -g  @imux_keys %s", Quote(strings.Join(BoundKeys(in), ",")))
	w("")
	w("# Pane lifecycle and watcher.")
	w("set-hook -g pane-died %s", QuoteDouble(runShell(in.Self, "__pane-died", "#{pane_id}", "#{pane_dead_status}")))
	w("set-hook -g client-attached %s", QuoteDouble(runShell(in.Self, "__watch", "ensure")))
	// What is copied reaches the system clipboard too, for terminals that
	// ignore OSC 52 (D121).
	w("set-hook -g pane-set-clipboard %s", QuoteDouble(runShell(in.Self, "__clip")))
	// A pane moved (dragged by its label, D141): a tab left with only its
	// sidebar closes, a pane moved into a new tab gets the tab's sidebar
	// (D152), and the sidebars redraw.
	w("set-hook -g pane-moved %s", QuoteDouble(runShell(in.Self, "__pane-moved", "#{hook_old_window}", "#{hook_pane}")))
	w("# The terminal turned light or dark (DEC mode 2031): the theme may follow it (D68).")
	w("set-hook -g client-light-theme %s", QuoteDouble(runShell(in.Self, "__theme", "appearance", "light")))
	w("set-hook -g client-dark-theme %s", QuoteDouble(runShell(in.Self, "__theme", "appearance", "dark")))
	if cfg.Workspace.Sidebar {
		w("# Sidebars redraw when panes change (they sleep otherwise).")
		for _, h := range SidebarHooks {
			w("set-hook -g %s %s", h, QuoteDouble(runShell(in.Self, "__sidebar-refresh")))
		}
	}
	if cfg.Workspace.Tabs && cfg.Workspace.Mouse {
		w("# Another tab is current: the tab strip follows it again (D145). After the line above, which")
		w("# sets the hook's first command and drops the others.")
		w("set-hook -g 'pane-focus-in[9]' %s", QuoteDouble(tabsForget))
	}
	w("")
	w("source-file -q %s", Quote(in.LocalConf))
	return b.String()
}

// engineMouseDown2Pane and engineMouseDown3Pane are the engine's own bindings of the middle and
// right presses on a pane (i-mux-core's keydefaults, as tmux's), which other panes than a sidebar
// keep (D186). The e2e test TestPanelClickKeepsFocus compares them with the engine's.
const engineMouseDown2Pane = `select-pane -t=; if -F '#{||:#{pane_in_mode},#{mouse_any_flag}}' { send -M } { paste -p }`

const engineMouseDown3Pane = `if -Ft= '#{||:#{mouse_any_flag},#{&&:#{pane_in_mode},#{?#{m/r:(copy|view)-mode,#{pane_mode}},0,1}}}' { select-pane -t=; send -M } { display-menu -t= -xM -yM -T '#[align=centre]#{pane_index} (#{pane_id})'  '#{?#{m/r:(copy|view)-mode,#{pane_mode}},Go To Top,}' '<' {send -X history-top} '#{?#{m/r:(copy|view)-mode,#{pane_mode}},Go To Bottom,}' '>' {send -X history-bottom} '' '#{?#{==:#{pane_mode},copy-mode},#{?copy_line_numbers,Hide Line Numbers,Show Line Numbers},}' 'L' {send -X line-numbers-toggle} '#{?#{==:#{pane_mode},copy-mode},#{?refresh_active,Refresh Off,Refresh On},}' 'r' {send -X refresh-toggle} '' '#{?#{&&:#{buffer_size},#{!:#{pane_in_mode}}},Paste #[underscore]#{=/9/...:buffer_sample},}' 'p' {paste-buffer} '' '#{?mouse_word,Search For #[underscore]#{=/9/...:mouse_word},}' 'C-r' {if -F '#{?#{m/r:(copy|view)-mode,#{pane_mode}},0,1}' 'copy-mode -t='; send -Xt= search-backward -- "#{q:mouse_word}"} '#{?mouse_word,Type #[underscore]#{=/9/...:mouse_word},}' 'C-y' {copy-mode -q; send-keys -l -- "#{q:mouse_word}"} '#{?mouse_word,Copy #[underscore]#{=/9/...:mouse_word},}' 'c' {copy-mode -q; set-buffer -- "#{q:mouse_word}"} '#{?mouse_line,Copy Line,}' 'l' {copy-mode -q; set-buffer -- "#{q:mouse_line}"} '' '#{?mouse_hyperlink,Type #[underscore]#{=/9/...:mouse_hyperlink},}' 'C-h' {copy-mode -q; send-keys -l -- "#{q:mouse_hyperlink}"} '#{?mouse_hyperlink,Copy #[underscore]#{=/9/...:mouse_hyperlink},}' 'h' {copy-mode -q; set-buffer -- "#{q:mouse_hyperlink}"} '' '#{?#{#{pane_floating_flag}},Move,}' '' {display-menu -xL -yL -T '#[align=centre]Move'  'Centre' 'c' {move-pane -P centre} '' 'Top Left' '1' {move-pane -P top-left} 'Top Right' '2' {move-pane -P top-right} 'Bottom Left' '3' {move-pane -P bottom-left} 'Bottom Right' '4' {move-pane -P bottom-right} '' 'Top' 't' {move-pane -P top-centre} 'Bottom' 'b' {move-pane -P bottom-centre} 'Left' 'l' {move-pane -P centre-left} 'Right' 'r' {move-pane -P centre-right} } '#{?#{#{pane_floating_flag}},Move & Resize,}' '' {display-menu -xL -yL -T '#[align=centre]Move & Resize'  'Fill' '0' {resize-pane -x100% -y100%; move-pane -P top-left} '' 'Top Left' '1' {resize-pane -x50% -y50%; move-pane -P top-left} 'Top Right' '2' {resize-pane -x50% -y50%; move-pane -P top-right} 'Bottom Left' '3' {resize-pane -x50% -y50%; move-pane -P bottom-left} 'Bottom Right' '4' {resize-pane -x50% -y50%; move-pane -P bottom-right} '' 'Top' 't' {resize-pane -x100% -y50%; move-pane -P top-centre} 'Bottom' 'b' {resize-pane -x100% -y50%; move-pane -P bottom-centre} 'Left' 'l' {resize-pane -x50% -y100%; move-pane -P centre-left} 'Right' 'r' {resize-pane -x50% -y100%; move-pane -P centre-right} } '#{?#{#{pane_floating_flag}},Tile,}' 't' { join-pane } '#{?#{!:#{pane_floating_flag}},Float,}' 'f' { break-pane -W } '#{?#{!:#{pane_floating_flag}},Horizontal Split,}' 'h' {split-window -h} '#{?#{!:#{pane_floating_flag}},Vertical Split,}' 'v' {split-window -v} '' '#{?#{&&:#{!:#{pane_floating_flag}},#{>:#{window_panes},1}},Swap Up,}' 'u' {swap-pane -U} '#{?#{&&:#{!:#{pane_floating_flag}},#{>:#{window_panes},1}},Swap Down,}' 'd' {swap-pane -D} '#{?pane_marked_set,,-}Swap Marked' 's' {swap-pane} '' 'Kill' 'X' {kill-pane} 'Respawn' 'R' {respawn-pane -k} '#{?pane_marked,Unmark,Mark}' 'm' {select-pane -m} '#{?#{>:#{window_panes},1},,-}#{?window_zoomed_flag,Unzoom,Zoom}' 'z' {resize-pane -Z} }`

// PaneLabel is the panes' border label: the pane's name, its agent or
// program, its environment and its flag, as one control range (D141).
const PaneLabel = "#[range=control|0] #{?@imux_name,#{@imux_name} · ,}#{?@imux_label,#{@imux_label},#{pane_current_command}} #{?@imux_env,· 🔑 #{@imux_env} ,}#{?@imux_flag,#{@imux_flag} ,}#[norange]"

// OptDragDrop is the engine's pane flag that lets a pane be dragged and
// dropped onto (i-mux-core's E20); sidebars have it off (D141).
const OptDragDrop = "drag-drop"

// OptOverStatus is the engine's pane flag that gives a pane at the window's
// top its border line and the status lines above it (i-mux-core's E22): the
// sidebar sets it, so the panel starts on the screen's first row, beside the
// tab bar (D147). An engine without it ignores `set -pq`.
const OptOverStatus = "pane-over-status"

// OptOverStatusColumns is the engine's pane option that lets a pane reach
// under the status line, which stays drawn over it but for its first N
// columns (i-mux-core's E24): a linked computer's project tab shows the other
// window's side panel there, beside our tabs (D178). An engine without it
// refuses the option.
const OptOverStatusColumns = "pane-over-status-columns"

// OptDropHeader is the engine's pane option that makes a pane's first lines
// its header (i-mux-core's E23): a drop there goes to the pane's centre and
// the zone shown is those lines. Editors set it to their tab strip's line, so
// a file dropped on another editor's tabs joins them (D152). An engine without
// it ignores `set -pq`.
const OptDropHeader = "pane-drop-header"

// OptDropStyle is the engine's style of a drop zone (E20).
const OptDropStyle = "pane-drop-style"

// AllSidebarHooks are the hooks that wake the sidebars on macOS and Linux
// (SidebarHooks).
var AllSidebarHooks = []string{"pane-focus-in", "after-split-window", "after-kill-pane", "pane-exited", "window-pane-changed"}

// WriteConf writes content to path if it differs from what is there (by
// content hash) and reports whether it changed.
func WriteConf(path, content string, write func(string, []byte) error) (bool, error) {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err == nil && sha256.Sum256(old) == sha256.Sum256([]byte(content)) {
		return false, nil
	}
	if write == nil {
		write = func(p string, b []byte) error { return os.WriteFile(p, b, 0o600) }
	}
	if err := write(path, []byte(content)); err != nil {
		return false, err
	}
	return true, nil
}

// ParseBoundKeys reads @imux_keys (BoundKeys joined by ","): its table and
// key pairs. A key that is a comma ("prefix ," names a tab) is read as one,
// not as an empty key and an empty entry.
func ParseBoundKeys(v string) [][2]string {
	parts := strings.Split(strings.TrimSpace(v), ",")
	var out [][2]string
	for i := 0; i < len(parts); i++ {
		tk := parts[i]
		if strings.HasSuffix(tk, " ") && i+1 < len(parts) && parts[i+1] == "" {
			tk, i = tk+",", i+1
		}
		table, key, ok := strings.Cut(strings.TrimLeft(tk, " "), " ")
		if !ok || key == "" {
			continue
		}
		out = append(out, [2]string{table, key})
	}
	return out
}

// Reload makes a running server pick up path: keys bound by the previous
// config are unbound first (they may have changed), then the file is
// sourced. A server that is not running is not an error.
func (c *Client) Reload(ctx context.Context, path string) error {
	out, err := c.Run(ctx, Cmd{"show-options", "-gqv", "@imux_keys"})
	if errors.Is(err, ErrNoServer) {
		return nil
	}
	if err != nil {
		return err
	}
	var cmds []Cmd
	for _, tk := range ParseBoundKeys(out) {
		cmds = append(cmds, Cmd{"unbind-key", "-q", "-T", tk[0], tk[1]})
	}
	cmds = append(cmds, Cmd{"source-file", path})
	_, err = c.Run(ctx, cmds...)
	if errors.Is(err, ErrNoServer) {
		return nil
	}
	return err
}

// TerminfoExists reports whether a terminfo entry is installed, looking in
// the usual directories (letter and hex subdirectory layouts).
func TerminfoExists(name string) bool {
	if name == "" {
		return false
	}
	var dirs []string
	if d := os.Getenv("TERMINFO"); d != "" {
		dirs = append(dirs, d)
	}
	if h, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(h, ".terminfo"))
	}
	for _, d := range strings.Split(os.Getenv("TERMINFO_DIRS"), ":") {
		if d != "" {
			dirs = append(dirs, d)
		}
	}
	dirs = append(dirs, "/etc/terminfo", "/lib/terminfo", "/usr/share/terminfo", "/usr/lib/terminfo",
		"/opt/homebrew/share/terminfo", "/usr/local/share/terminfo")
	for _, d := range dirs {
		for _, sub := range []string{name[:1], fmt.Sprintf("%x", name[0])} {
			if fi, err := os.Stat(filepath.Join(d, sub, name)); err == nil && !fi.IsDir() {
				return true
			}
		}
	}
	return false
}

// DefaultTerminal picks the engine-256color when its terminfo exists, else
// screen-256color (doctor explains how to install the former).
func DefaultTerminal() string {
	if TerminfoExists(TermType) {
		return TermType
	}
	return "screen-256color"
}
