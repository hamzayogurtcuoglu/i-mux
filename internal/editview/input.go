package editview

import (
	"bytes"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Input the editor reads: VS Code's keys need the modifiers on arrows and
// the like, mouse releases and drags, and the extended keys a terminal
// sends once asked (CSI > 4 ; 1 m): the sidebar's decoder has none of them.

// evKind is what an event is.
type evKind int

const (
	evKey   evKind = iota // a key: key names it, text holds a typed character
	evMouse               // a mouse report
	evPaste               // a bracketed paste: text
	evFocus               // the pane got (in) or lost the focus
)

// event is one input event.
type event struct {
	kind  evKind
	key   string // "ctrl+shift+z", "alt+up", "enter", "a"
	text  string // evKey: the character typed (no ctrl or alt); evPaste: the paste
	mouse mouse
	in    bool // evFocus: the focus came
}

// mouse is a mouse report: cells from 0.
type mouse struct {
	x, y    int
	button  int  // 0 left, 1 middle, 2 right, 3 none (a motion)
	wheel   int  // -1 up, 1 down (0: not the wheel)
	wheelX  int  // -1 left, 1 right
	release bool // the button went up
	motion  bool // the pointer moved (a drag when a button is down)
	shift   bool
	alt     bool
	ctrl    bool
}

// pasteStart and pasteEnd frame a bracketed paste.
const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
	maxPaste   = 16 << 20
)

// parse decodes terminal input. It returns the events and the bytes of an
// incomplete sequence to keep for the next read; with final, a lone ESC is
// the Esc key.
func parse(in []byte, final bool) ([]event, []byte) {
	var evs []event
	for i := 0; i < len(in); {
		c := in[i]
		if c == 0x1b {
			ev, n, ok := escape(in[i:], final)
			if !ok {
				return evs, in[i:]
			}
			if ev != nil {
				evs = append(evs, *ev)
			}
			i += n
			continue
		}
		if c < 0x20 || c == 0x7f {
			evs = append(evs, event{kind: evKey, key: control(c)})
			i++
			continue
		}
		if !utf8.FullRune(in[i:]) && !final {
			return evs, in[i:]
		}
		r, size := utf8.DecodeRune(in[i:])
		i += size
		if r == utf8.RuneError && size <= 1 {
			continue
		}
		evs = append(evs, event{kind: evKey, key: string(r), text: string(r)})
	}
	return evs, nil
}

// control names a C0 control or DEL. Inside the engine Backspace is DEL;
// ^H is what terminals send for Ctrl+Backspace (and Ctrl+H).
func control(c byte) string {
	switch c {
	case 0x00:
		return "ctrl+space"
	case 0x08:
		return "ctrl+backspace"
	case 0x09:
		return "tab"
	case 0x0a, 0x0d:
		return "enter"
	case 0x1c:
		return `ctrl+\`
	case 0x1d:
		return "ctrl+]"
	case 0x1e:
		return "ctrl+^"
	case 0x1f:
		return "ctrl+/"
	case 0x7f:
		return "backspace"
	}
	return "ctrl+" + string(rune('a'+c-1))
}

// escape decodes the sequence at the start of b (b[0] is ESC): the event
// (nil for one to ignore), its length, and false when it is not complete.
func escape(b []byte, final bool) (*event, int, bool) {
	if len(b) == 1 {
		if final {
			return &event{kind: evKey, key: "esc"}, 1, true
		}
		return nil, 0, false
	}
	switch b[1] {
	case '[':
		return csi(b, final)
	case 'O':
		if len(b) < 3 {
			if final {
				return &event{kind: evKey, key: "alt+shift+o"}, 2, true
			}
			return nil, 0, false
		}
		if name := ss3(b[2]); name != "" {
			return &event{kind: evKey, key: name}, 3, true
		}
		return nil, 3, true
	case ']', 'P', '_', '^':
		// OSC, DCS, APC, PM: a terminal's reply, up to BEL or ST.
		for j := 2; j < len(b); j++ {
			if b[j] == 0x07 {
				return nil, j + 1, true
			}
			if b[j] == 0x1b && j+1 < len(b) && b[j+1] == '\\' {
				return nil, j + 2, true
			}
		}
		if len(b) > 4096 || final {
			return nil, len(b), true
		}
		return nil, 0, false
	case 0x1b:
		return &event{kind: evKey, key: "esc"}, 1, true
	}
	// Alt with a key: ESC and the key.
	c := b[1]
	if c < 0x20 || c == 0x7f {
		k := control(c)
		switch {
		case c == 0x7f:
			k = "alt+backspace"
		case c == 0x0d:
			k = "alt+enter"
		case strings.HasPrefix(k, "ctrl+"):
			k = "ctrl+alt+" + strings.TrimPrefix(k, "ctrl+")
		default:
			k = "alt+" + k
		}
		return &event{kind: evKey, key: k}, 2, true
	}
	if !utf8.FullRune(b[1:]) {
		if final {
			return &event{kind: evKey, key: "esc"}, 1, true
		}
		return nil, 0, false
	}
	r, size := utf8.DecodeRune(b[1:])
	return &event{kind: evKey, key: "alt+" + keyRune(r)}, 1 + size, true
}

// keyRune is r as a key's name: letters in lower case, with shift+ for a
// capital one.
func keyRune(r rune) string {
	if unicode.IsUpper(r) {
		return "shift+" + string(unicode.ToLower(r))
	}
	return string(r)
}

// ss3 names the key of ESC O x.
func ss3(c byte) string {
	switch c {
	case 'A':
		return "up"
	case 'B':
		return "down"
	case 'C':
		return "right"
	case 'D':
		return "left"
	case 'H':
		return "home"
	case 'F':
		return "end"
	case 'P':
		return "f1"
	case 'Q':
		return "f2"
	case 'R':
		return "f3"
	case 'S':
		return "f4"
	case 'M':
		return "enter"
	}
	return ""
}

// csi decodes ESC [ … final.
func csi(b []byte, final bool) (*event, int, bool) {
	if bytes.HasPrefix(b, []byte(pasteStart)) {
		body := b[len(pasteStart):]
		end := bytes.Index(body, []byte(pasteEnd))
		if end < 0 {
			if len(body) < maxPaste {
				return nil, 0, false // the rest of the paste is still coming
			}
			return &event{kind: evPaste, text: string(body)}, len(b), true
		}
		return &event{kind: evPaste, text: string(body[:end])}, len(pasteStart) + end + len(pasteEnd), true
	}
	j := 2
	for j < len(b) && b[j] >= 0x20 && b[j] <= 0x3f {
		j++
	}
	if j >= len(b) {
		if final || j > 64 {
			return nil, len(b), true
		}
		return nil, 0, false
	}
	params, fin := string(b[2:j]), b[j]
	n := j + 1
	if strings.HasPrefix(params, "<") && (fin == 'M' || fin == 'm') {
		if m, ok := sgrMouse(params[1:], fin == 'm'); ok {
			return &event{kind: evMouse, mouse: m}, n, true
		}
		return nil, n, true
	}
	if strings.HasPrefix(params, "?") || strings.HasPrefix(params, ">") || strings.ContainsAny(params, " $") {
		return nil, n, true // replies and reports
	}
	p := numbers(params)
	arg := func(i, def int) int {
		if i < len(p) && p[i] >= 0 {
			return p[i]
		}
		return def
	}
	mods := modifiers(arg(1, 1))
	name := ""
	switch fin {
	case 'A':
		name = "up"
	case 'B':
		name = "down"
	case 'C':
		name = "right"
	case 'D':
		name = "left"
	case 'H':
		name = "home"
	case 'F':
		name = "end"
	case 'P':
		name = "f1"
	case 'Q':
		name = "f2"
	case 'R':
		if len(p) < 2 || p[0] != 1 {
			return nil, n, true // a cursor position report
		}
		name = "f3"
	case 'S':
		name = "f4"
	case 'Z':
		return &event{kind: evKey, key: "shift+tab"}, n, true
	case 'I', 'O':
		if params == "" {
			return &event{kind: evFocus, in: fin == 'I'}, n, true
		}
		return nil, n, true
	case 'u':
		return codeKey(arg(0, 0), modifiers(arg(1, 1))), n, true
	case '~':
		k := arg(0, 0)
		if k == 27 { // xterm's modifyOtherKeys: 27 ; mods ; code
			return codeKey(arg(2, 0), modifiers(arg(1, 1))), n, true
		}
		name = tilde(k)
	}
	if name == "" {
		return nil, n, true
	}
	return &event{kind: evKey, key: mods + name}, n, true
}

// numbers are the ;-separated numbers of params (-1 for an empty one); a
// number's :-separated sub-parameters are left out.
func numbers(params string) []int {
	if params == "" {
		return nil
	}
	parts := strings.Split(params, ";")
	out := make([]int, len(parts))
	for i, s := range parts {
		s, _, _ = strings.Cut(s, ":")
		v, err := strconv.Atoi(s)
		if err != nil {
			v = -1
		}
		out[i] = v
	}
	return out
}

// modifiers names the modifiers of a parameter m (1 + shift 1, alt 2, ctrl
// 4) as the start of a key's name: "ctrl+alt+shift+".
func modifiers(m int) string {
	if m <= 1 {
		return ""
	}
	m--
	s := ""
	if m&4 != 0 {
		s += "ctrl+"
	}
	if m&2 != 0 {
		s += "alt+"
	}
	if m&1 != 0 {
		s += "shift+"
	}
	return s
}

// tilde names the key of CSI n ~.
func tilde(n int) string {
	switch n {
	case 1, 7:
		return "home"
	case 2:
		return "insert"
	case 3:
		return "delete"
	case 4, 8:
		return "end"
	case 5:
		return "pgup"
	case 6:
		return "pgdown"
	case 11, 12, 13, 14:
		return "f" + strconv.Itoa(n-10)
	case 15:
		return "f5"
	case 17, 18, 19, 20, 21:
		return "f" + strconv.Itoa(n-11)
	case 23, 24:
		return "f" + strconv.Itoa(n-12)
	case 29:
		return "menu" // the context menu key (VTE, Windows Terminal)
	}
	return ""
}

// codeKey is the key of an extended report (CSI u, or xterm's 27 ; m ; c ~):
// a code point with its modifiers. A character with Shift alone is typed.
func codeKey(code int, mods string) *event {
	name := ""
	switch code {
	case 9:
		name = "tab"
	case 13:
		name = "enter"
	case 27:
		name = "esc"
	case 8, 127:
		name = "backspace"
	case 32:
		name = "space"
	}
	if name != "" {
		if mods == "shift+" && name == "space" {
			return &event{kind: evKey, key: " ", text: " "}
		}
		return &event{kind: evKey, key: mods + name}
	}
	if code <= 0 || code > unicode.MaxRune || !unicode.IsPrint(rune(code)) {
		return nil
	}
	r := rune(code)
	if mods == "" || mods == "shift+" {
		if mods == "shift+" {
			r = unicode.ToUpper(r)
		}
		return &event{kind: evKey, key: string(r), text: string(r)}
	}
	if unicode.IsUpper(r) {
		r = unicode.ToLower(r)
		if !strings.Contains(mods, "shift+") {
			mods += "shift+"
		}
	}
	return &event{kind: evKey, key: mods + string(r)}
}

// sgrMouse decodes the body "b;x;y" of an SGR mouse report.
func sgrMouse(body string, release bool) (mouse, bool) {
	p := numbers(body)
	if len(p) != 3 || p[0] < 0 || p[1] < 1 || p[2] < 1 {
		return mouse{}, false
	}
	b := p[0]
	m := mouse{x: p[1] - 1, y: p[2] - 1, button: b & 3, shift: b&4 != 0, alt: b&8 != 0, ctrl: b&16 != 0}
	switch {
	case b&64 != 0:
		switch b & 3 {
		case 0:
			m.wheel = -1
		case 1:
			m.wheel = 1
		case 2:
			m.wheelX = -1
		case 3:
			m.wheelX = 1
		}
		m.button = 3
	case b&32 != 0:
		m.motion = true
	default:
		m.release = release
	}
	return m, true
}
