package editview

import (
	"reflect"
	"testing"
)

func keys(evs []event) []string {
	var out []string
	for _, e := range evs {
		switch e.kind {
		case evKey:
			out = append(out, e.key)
		case evPaste:
			out = append(out, "paste:"+e.text)
		case evFocus:
			if e.in {
				out = append(out, "focus-in")
			} else {
				out = append(out, "focus-out")
			}
		case evMouse:
			out = append(out, "mouse")
		}
	}
	return out
}

func TestParseKeys(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"aÇ漢", []string{"a", "Ç", "漢"}},
		{"\x13\x1a\x19\x7f\x08\t\r\x1f", []string{"ctrl+s", "ctrl+z", "ctrl+y", "backspace", "ctrl+backspace", "tab", "enter", "ctrl+/"}},
		{"\x1b[A\x1b[1;2B\x1b[1;5C\x1b[1;6D\x1b[1;3A", []string{"up", "shift+down", "ctrl+right", "ctrl+shift+left", "alt+up"}},
		{"\x1bOH\x1bOF\x1b[H\x1b[1;2F\x1b[1;5H", []string{"home", "end", "home", "shift+end", "ctrl+home"}},
		{"\x1b[3~\x1b[3;5~\x1b[5~\x1b[6;5~\x1b[5;2~", []string{"delete", "ctrl+delete", "pgup", "ctrl+pgdown", "shift+pgup"}},
		{"\x1bOR\x1b[1;2R\x1b[15~\x1b[24;5~", []string{"f3", "shift+f3", "f5", "ctrl+f12"}},
		{"\x1b[Z", []string{"shift+tab"}},
		// T131.3's keys: lines, the menu, word wrap.
		{"\x1b[1;4A\x1b[27;6;75~\x1b[21;2~\x1b[29~\x1bz", []string{"alt+shift+up", "ctrl+shift+k", "shift+f10", "menu", "alt+z"}},
		// Extended keys: CSI u and xterm's modifyOtherKeys.
		{"\x1b[122;6u\x1b[27;6;90~\x1b[9;5u\x1b[9;6u\x1b[13;2u\x1b[127;5u\x1b[47;5u", []string{"ctrl+shift+z", "ctrl+shift+z", "ctrl+tab", "ctrl+shift+tab", "shift+enter", "ctrl+backspace", "ctrl+/"}},
		{"\x1b[97;2u", []string{"A"}},
		// Alt: ESC and the key.
		{"\x1bc\x1bW\x1b\x7f\x1b\r", []string{"alt+c", "alt+shift+w", "alt+backspace", "alt+enter"}},
		{"\x1b[I\x1b[O", []string{"focus-in", "focus-out"}},
		{"\x1b[200~a\r\nb\x1b[201~x", []string{"paste:a\r\nb", "x"}},
		// Replies are no keys.
		{"\x1b]11;rgb:0000/0000/0000\x1b\\\x1b[?997;1n\x1b[12;40R", nil},
	} {
		evs, rest := parse([]byte(c.in), true)
		if got := keys(evs); !reflect.DeepEqual(got, c.want) || len(rest) != 0 {
			t.Errorf("parse(%q) = %q (rest %q), want %q", c.in, got, rest, c.want)
		}
	}
}

func TestParseKeepsWhatIsIncomplete(t *testing.T) {
	for _, in := range []string{"\x1b", "\x1b[1;5", "\x1b[200~half", "\xc3"} {
		evs, rest := parse([]byte(in), false)
		if len(evs) != 0 || string(rest) != in {
			t.Errorf("parse(%q, not final) = %v, rest %q", in, keys(evs), rest)
		}
	}
	evs, _ := parse([]byte("\x1b"), true)
	if got := keys(evs); !reflect.DeepEqual(got, []string{"esc"}) {
		t.Errorf("a lone ESC, final: %q", got)
	}
	// A paste waits for its end even when the read is the last.
	if _, rest := parse([]byte("\x1b[200~half"), true); string(rest) != "\x1b[200~half" {
		t.Errorf("a paste was cut: rest %q", rest)
	}
}

func TestParseMouse(t *testing.T) {
	for _, c := range []struct {
		in   string
		want mouse
	}{
		{"\x1b[<0;5;3M", mouse{x: 4, y: 2}},
		{"\x1b[<0;5;3m", mouse{x: 4, y: 2, release: true}},
		{"\x1b[<4;1;1M", mouse{shift: true}},
		{"\x1b[<32;10;2M", mouse{x: 9, y: 1, motion: true}},
		{"\x1b[<35;10;2M", mouse{x: 9, y: 1, button: 3, motion: true}},
		{"\x1b[<64;2;2M", mouse{x: 1, y: 1, button: 3, wheel: -1}},
		{"\x1b[<69;2;2M", mouse{x: 1, y: 1, button: 3, wheel: 1, shift: true}},
		{"\x1b[<1;3;3M", mouse{x: 2, y: 2, button: 1}},
		{"\x1b[<18;3;3M", mouse{x: 2, y: 2, button: 2, ctrl: true}},
	} {
		evs, _ := parse([]byte(c.in), true)
		if len(evs) != 1 || evs[0].kind != evMouse || evs[0].mouse != c.want {
			t.Errorf("parse(%q) = %+v, want %+v", c.in, evs, c.want)
		}
	}
}
