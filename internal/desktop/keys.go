package desktop

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Combo is a key with its modifiers: ctrl, shift, alt, cmd.
type Combo struct {
	Mods []string
	Key  string // a named key (enter, f5 …), a letter or a digit
}

func (c Combo) String() string {
	return strings.Join(append(append([]string{}, c.Mods...), c.Key), "+")
}

// The named keys Computer mode may press.
var named = []string{
	"enter", "tab", "escape", "backspace", "delete", "up", "down", "left", "right",
	"home", "end", "pageup", "pagedown", "space",
	"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12",
}

var aliases = map[string]string{
	"return": "enter", "esc": "escape", "del": "delete", "bksp": "backspace", "pgup": "pageup", "pgdn": "pagedown",
	"control": "ctrl", "option": "alt", "command": "cmd", "meta": "cmd",
}

var mods = []string{"ctrl", "shift", "alt", "cmd"}

// ParseKey reads a combination ("ctrl+s", "Enter", "shift+tab") and
// refuses what is not on the list: the Windows/Super key and what does the
// same on Windows (Ctrl+Escape, Alt+Tab, Alt+Escape) and on macOS (Spotlight,
// Cmd+Tab, logging out, locking the screen), Ctrl+Alt+Delete, a modifier
// alone or a key it does not know.
func ParseKey(s string) (Combo, error) {
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "")), "+")
	var c Combo
	for i, p := range parts {
		if a, ok := aliases[p]; ok {
			p = a
		}
		last := i == len(parts)-1
		switch {
		case p == "":
			if last && i > 0 { // "ctrl++": the plus key is not on the list
				return Combo{}, fmt.Errorf("key %q is not allowed", s)
			}
			return Combo{}, fmt.Errorf("key %q is empty", s)
		case p == "win" || p == "super" || p == "windows":
			return Combo{}, errors.New("the Windows/Super key is not allowed: it reaches outside the window")
		case !last && slices.Contains(mods, p):
			if slices.Contains(c.Mods, p) {
				return Combo{}, fmt.Errorf("%s twice in %q", p, s)
			}
			c.Mods = append(c.Mods, p)
		case last && (slices.Contains(named, p) || len(p) == 1 && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= '0' && p[0] <= '9')):
			c.Key = p
		default:
			return Combo{}, fmt.Errorf("key %q is not allowed: Enter, Tab, Escape, Backspace, Delete, the arrows, Home, End, PageUp, PageDown, Space, F1-F12, a letter or a digit, with ctrl, shift, alt or cmd", s)
		}
	}
	if slices.Contains(c.Mods, "ctrl") && slices.Contains(c.Mods, "alt") && c.Key == "delete" {
		return Combo{}, errors.New("Ctrl+Alt+Delete is not allowed")
	}
	has := func(m string) bool { return slices.Contains(c.Mods, m) }
	if c.Key == "escape" && (has("ctrl") || has("cmd") || has("alt")) || c.Key == "tab" && (has("alt") || has("cmd")) ||
		c.Key == "space" && has("cmd") || c.Key == "q" && has("cmd") && (has("shift") || has("ctrl")) {
		return Combo{}, fmt.Errorf("%s is not allowed: it reaches outside the window", c)
	}
	if len(c.Mods) == 0 && len(c.Key) == 1 {
		return Combo{}, fmt.Errorf("a single letter or digit is typed, not pressed: use type for %q", s)
	}
	return c, nil
}

// check refuses a combination ParseKey would not give: what reaches a
// system's script is only ever from the list.
func (c Combo) check() error {
	p, err := ParseKey(c.String())
	if err != nil || p.String() != c.String() {
		return fmt.Errorf("the key %q is not allowed", c.String())
	}
	return nil
}
