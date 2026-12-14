// Package plugin reads and keeps i-mux's plugins (D190): folders holding an
// imux-plugin.toml and any program, which add commands to the menus and
// keys and run on the agents' events, driving i-mux through its CLI.
package plugin

import (
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// ManifestFile is the name of a plugin's manifest.
const ManifestFile = "imux-plugin.toml"

// Where a command runs (D190).
const (
	InPopup      = "popup"
	InPane       = "pane"
	InTab        = "tab"
	InBackground = "background"
	// InHere runs in the caller's own terminal, `imux plugin run <id>
	// <command> [-- args…]` (D200): no key, not in the menus.
	InHere = "here"
)

// The events a plugin's on entries run on (D190).
const (
	EventAgentDone     = "agent.done"
	EventAgentNeedsYou = "agent.needs_you"
	EventLimitHit      = "limit.hit"
	EventProjectOpen   = "project.open"
)

// Events are the events, in the order the docs list them.
var Events = []string{EventAgentDone, EventAgentNeedsYou, EventLimitHit, EventProjectOpen}

// Systems are the names a manifest's platforms use.
var Systems = []string{"macos", "linux", "windows"}

// goos is the running system as Go names it; a test sets it.
var goos = runtime.GOOS

// System is the running system as a manifest names it ("macos", "linux",
// "windows"), "" for another.
func System() string {
	return map[string]string{"darwin": "macos", "linux": "linux", "windows": "windows"}[goos]
}

// Argv is a program and its arguments, with a form for one system.
type Argv struct {
	Run        []string `toml:"run"`
	RunWindows []string `toml:"run_windows"`
	RunMacOS   []string `toml:"run_macos"`
	RunLinux   []string `toml:"run_linux"`
}

// For is the argv to run on system: its own form when it has one, else run.
func (a Argv) For(system string) []string {
	own := map[string][]string{"windows": a.RunWindows, "macos": a.RunMacOS, "linux": a.RunLinux}[system]
	if len(own) > 0 {
		return own
	}
	return a.Run
}

// Command is a [[command]]: a row of the Plugins… Quick Pick, on a key.
type Command struct {
	ID    string `toml:"id"`
	Title string `toml:"title"`
	// Key is bound after the engine's prefix ("R", "M-r"); "" for none.
	Key string `toml:"key"`
	In  string `toml:"in"` // InPopup (the default), InPane, InTab, InBackground, InHere
	// Rail is its icon on the sidebar's rail (D201): one emoji or symbol;
	// "" for none.
	Rail string `toml:"rail"`
	// RailNerd is its rail icon in the nerd icon theme (D203): one Nerd
	// Font glyph; Rail stays the emoji theme's. "" shows Rail in both.
	RailNerd string `toml:"rail_nerd"`
	Argv
}

// RailIcon reports whether s may be a command's rail icon (D201): one
// symbol (an emoji is one), maybe with the emoji presentation selector;
// nothing a terminal would take as a control.
func RailIcon(s string) bool {
	r := []rune(s)
	if !utf8.ValidString(s) || len(r) == 0 || len(r) > 2 || !unicode.Is(unicode.S, r[0]) {
		return false
	}
	return len(r) == 1 || r[1] == '\uFE0F'
}

// NerdIcon reports whether s may be a command's rail icon in the nerd
// theme (D203): one private-use character, where Nerd Fonts keep their
// glyphs (U+E000–U+F8FF, and planes 15 and 16 for Material Design).
func NerdIcon(s string) bool {
	r := []rune(s)
	return utf8.ValidString(s) && len(r) == 1 && unicode.Is(unicode.Co, r[0])
}

// Where is where c runs: In, or a popup.
func (c Command) Where() string {
	if c.In == "" {
		return InPopup
	}
	return c.In
}

// Handler is an [[on]]: what runs on an event.
type Handler struct {
	Event string `toml:"event"`
	Argv
}

// Manifest is a plugin's imux-plugin.toml.
type Manifest struct {
	ID          string   `toml:"id"`
	Name        string   `toml:"name"`
	Version     string   `toml:"version"`
	Description string   `toml:"description"`
	Platforms   []string `toml:"platforms"` // all when empty
	MinImux     string   `toml:"min_imux"`
	// Requires are programs that must be on PATH, with a form for one
	// system (python3, and py on Windows).
	Requires        []string  `toml:"requires"`
	RequiresWindows []string  `toml:"requires_windows"`
	RequiresMacOS   []string  `toml:"requires_macos"`
	RequiresLinux   []string  `toml:"requires_linux"`
	Commands        []Command `toml:"command"`
	On              []Handler `toml:"on"`
}

// RequiresFor is what m needs on PATH on system.
func (m *Manifest) RequiresFor(system string) []string {
	own := map[string][]string{"windows": m.RequiresWindows, "macos": m.RequiresMacOS, "linux": m.RequiresLinux}[system]
	if len(own) > 0 {
		return own
	}
	return m.Requires
}

// RunsOn reports whether m is for system.
func (m *Manifest) RunsOn(system string) bool {
	return len(m.Platforms) == 0 || slices.Contains(m.Platforms, system)
}

// Error is a manifest's error, at a line when it is known (0 when not).
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s line %d: %s", ManifestFile, e.Line, e.Msg)
	}
	return ManifestFile + ": " + e.Msg
}

var (
	idRE  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	keyRE = regexp.MustCompile(`^([CMS]-)*([!-~]|F([1-9]|1[0-2])|Up|Down|Left|Right|Home|End|PageUp|PageDown|Tab|Space|Enter)$`)
)

// Parse reads a manifest: the first error found, with its line; warnings
// for keys it does not know (a newer i-mux's), which do not stop it.
func Parse(data []byte) (*Manifest, []string, error) {
	var m Manifest
	md, err := toml.Decode(string(data), &m)
	if err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			return nil, nil, &Error{Line: pe.Position.Line, Msg: pe.Message}
		}
		return nil, nil, &Error{Msg: err.Error()}
	}
	var warnings []string
	for _, k := range md.Undecoded() {
		warnings = append(warnings, fmt.Sprintf("unknown key %q ignored", k.String()))
	}
	lines := lineIndex(data)
	bad := func(line int, format string, a ...any) error {
		return &Error{Line: line, Msg: fmt.Sprintf(format, a...)}
	}
	switch {
	case !idRE.MatchString(m.ID):
		return nil, nil, bad(lines.key("id"), "id %q: a lowercase letter, then letters, digits or -, 32 at most", m.ID)
	case strings.TrimSpace(m.Name) == "":
		return nil, nil, bad(lines.key("name"), "name is missing")
	case strings.TrimSpace(m.Version) == "":
		return nil, nil, bad(lines.key("version"), "version is missing")
	}
	for _, p := range m.Platforms {
		if !slices.Contains(Systems, p) {
			return nil, nil, bad(lines.key("platforms"), "platform %q: one of %s", p, strings.Join(Systems, ", "))
		}
	}
	seen := map[string]bool{}
	keys := map[string]bool{}
	for i, c := range m.Commands {
		line := lines.table("command", i)
		switch {
		case !idRE.MatchString(c.ID):
			return nil, nil, bad(line, "command id %q: a lowercase letter, then letters, digits or -, 32 at most", c.ID)
		case seen[c.ID]:
			return nil, nil, bad(line, "command id %q is used twice", c.ID)
		case strings.TrimSpace(c.Title) == "":
			return nil, nil, bad(line, "command %q has no title", c.ID)
		case !c.any():
			return nil, nil, bad(line, "command %q has no run", c.ID)
		case !slices.Contains([]string{"", InPopup, InPane, InTab, InBackground, InHere}, c.In):
			return nil, nil, bad(line, "command %q: in %q is not popup, pane, tab, background or here", c.ID, c.In)
		case c.Key != "" && c.In == InHere:
			return nil, nil, bad(line, "command %q: a command in here has no key (it runs in the terminal that runs it)", c.ID)
		case c.Key != "" && !keyRE.MatchString(c.Key):
			return nil, nil, bad(line, "command %q: key %q is not a key (R, M-r, C-F5)", c.ID, c.Key)
		case c.Rail != "" && c.In == InHere:
			return nil, nil, bad(line, "command %q: a command in here has no rail icon (it runs in the terminal that runs it)", c.ID)
		case c.Rail != "" && !RailIcon(c.Rail):
			return nil, nil, bad(line, "command %q: rail %q is not one emoji or symbol", c.ID, c.Rail)
		case c.RailNerd != "" && c.Rail == "":
			return nil, nil, bad(line, "command %q: rail_nerd needs rail, the icon of the emoji theme", c.ID)
		case c.RailNerd != "" && !NerdIcon(c.RailNerd):
			return nil, nil, bad(line, "command %q: rail_nerd %q is not one Nerd Font glyph (a private-use character)", c.ID, c.RailNerd)
		case c.Key != "" && keys[c.Key]:
			return nil, nil, bad(line, "command %q: key %q is used twice", c.ID, c.Key)
		}
		seen[c.ID], keys[c.Key] = true, c.Key != ""
	}
	for i, h := range m.On {
		line := lines.table("on", i)
		switch {
		case !slices.Contains(Events, h.Event):
			return nil, nil, bad(line, "event %q: one of %s", h.Event, strings.Join(Events, ", "))
		case !h.any():
			return nil, nil, bad(line, "the %s entry has no run", h.Event)
		}
	}
	return &m, warnings, nil
}

// any reports whether a has an argv for some system.
func (a Argv) any() bool {
	return len(a.Run) > 0 || len(a.RunWindows) > 0 || len(a.RunMacOS) > 0 || len(a.RunLinux) > 0
}

// lineIndex finds the lines of a manifest's keys and tables, for errors
// found after decoding (the decoder keeps positions to itself).
type lineIndex []byte

// key is the line of a top-level key, 0 when absent.
func (d lineIndex) key(name string) int {
	re := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(name) + `\s*=`)
	for i, l := range strings.Split(string(d), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "[") {
			return 0 // past the top-level keys
		}
		if re.MatchString(l) {
			return i + 1
		}
	}
	return 0
}

// table is the line of the n-th [[name]], 0 when absent.
func (d lineIndex) table(name string, n int) int {
	re := regexp.MustCompile(`^\s*\[\[\s*` + regexp.QuoteMeta(name) + `\s*\]\]`)
	for i, l := range strings.Split(string(d), "\n") {
		if re.MatchString(l) {
			if n == 0 {
				return i + 1
			}
			n--
		}
	}
	return 0
}
