package peerview

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// TestSanitize (D162): only text, line ends and SGR survive; the clipboard
// (OSC 52), a title, a hyperlink, cursor moves, modes, DCS, C0 and C1
// controls and broken UTF-8 never reach this terminal.
func TestSanitize(t *testing.T) {
	in := "\x1b[1;38;5;196mred\x1b[0m ok\n" +
		"\x1b]52;c;cm0gLXJmIH4=\x07clip" + // OSC 52, BEL
		"\x1b]0;owned\x1b\\title" + // a title, ST
		"\x1b]8;;https://evil\x1b\\link\x1b]8;;\x1b\\" +
		"\x1b[2J\x1b[H\x1b[?1049h\x1b[6n\x1b[38:2::1:2:3mrgb\x1b[m" +
		"\x1bPdcs\x1b\\\x1bcreset" +
		"\x07\x08\x00\x7f\u009b31m\u0085x\xff\xfe" +
		"tab\there ü"
	got := Sanitize(in)
	want := "\x1b[1;38;5;196mred\x1b[0m ok\nclip" + "title" + "link" + "\x1b[38:2::1:2:3mrgb\x1b[m" + "reset" + "31mx" + "tab here" + "ü"
	if got != want {
		t.Fatalf("Sanitize:\n got %q\nwant %q", got, want)
	}
	for _, bad := range []string{"\x1b]", "\x1b[2J", "\x1b[?", "\x07", "\u009b", "\x1bc"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q left in %q", bad, got)
		}
	}
	// A sequence cut at the end goes too.
	if s := Sanitize("ok\x1b]52;c;abc"); s != "ok" {
		t.Errorf("cut OSC: %q", s)
	}
	if s := Sanitize("ok\x1b["); s != "ok" {
		t.Errorf("cut CSI: %q", s)
	}
}

// TestFit (D162): the last rows, the first columns, colors kept and reset.
func TestFit(t *testing.T) {
	screen := "one\ntwo\n\x1b[31mthree is long\x1b[0m\nfür ü\n"
	got := Fit(screen, 5, 3)
	want := []string{"two\x1b[0m", "\x1b[31mthree\x1b[0m", "für ü\x1b[0m"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Fit %q, want %q", got, want)
	}
	if got := Fit("a", 3, 3); len(got) != 3 || got[0] != "a\x1b[0m" || got[2] != "" {
		t.Errorf("short %q", got)
	}
	for _, l := range Fit("日本語のテキスト", 5, 1) {
		if d := sidebar.DisplayWidth(sidebar.Plain(l)); d > 5 {
			t.Errorf("wide %q is %d", l, d)
		}
	}
}

// TestInput (D162): text, the keys the other computer takes, Ctrl with a
// letter, a paste (cleaned), Ctrl+Q, mouse reports dropped, an incomplete
// sequence kept.
func TestInput(t *testing.T) {
	in := []byte("ls -la\r\x7f\t\x1b[Z\x1b[A\x1bOB\x1b[3~\x1b[5~\x1b[6~\x1b[H\x1b[4~\x03\x04" +
		"\x1b[<0;10;5M" + "\x1b[200~paste\x1b]52;c;x\x07 me\x1b[201~" + "ü\x11")
	items, rest := Input(in, true)
	want := []Item{
		{Text: "ls -la"},
		{Key: "Enter"},
		{Key: "BSpace"},
		{Key: "Tab"},
		{Key: "BTab"},
		{Key: "Up"},
		{Key: "Down"},
		{Key: "DC"},
		{Key: "PPage"},
		{Key: "NPage"},
		{Key: "Home"},
		{Key: "End"},
		{Key: "C-c"},
		{Key: "C-d"},
		{Text: "paste meü"},
		{Quit: true},
	}
	if !reflect.DeepEqual(items, want) || rest != nil {
		t.Fatalf("Input:\n got %+v\nwant %+v (rest %q)", items, want, rest)
	}
	if items, rest := Input([]byte("a\x1b"), false); len(items) != 1 || string(rest) != "\x1b" {
		t.Errorf("a lone ESC kept: %+v %q", items, rest)
	}
	if items, _ := Input([]byte("\x1b"), true); len(items) != 1 || items[0].Key != "Escape" {
		t.Errorf("Esc: %+v", items)
	}
	if _, rest := Input([]byte("\x1b[200~half"), true); string(rest) != "\x1b[200~half" {
		t.Errorf("a paste still coming: %q", rest)
	}
	if _, rest := Input([]byte{0xc3}, true); string(rest) != "\xc3" {
		t.Errorf("half a character: %q", rest)
	}
	runs := Batches([]Item{{Text: "a"}, {Text: "b"}, {Key: "Enter"}, {Key: "Tab"}, {Text: "c"}, {Quit: true}})
	if !reflect.DeepEqual(runs, []Batch{{Text: "ab"}, {Keys: []string{"Enter", "Tab"}}, {Text: "c"}}) {
		t.Errorf("Batches %+v", runs)
	}
}

// TestView (D162): the status line names the computer, the project, the
// agent and its state, and says when it only watches; the screen is cleaned
// and fitted under it; another pane's screen is not taken.
func TestView(t *testing.T) {
	i18n.SetLocale("en")
	v := &View{Name: "other-box", Pane: "%1"}
	now := time.Now()
	if rows := v.Render(60, 10, now); !strings.Contains(sidebar.Plain(rows[0]), "🔗 other-box") || !strings.Contains(strings.Join(rows, "\n"), "Connecting") {
		t.Fatalf("before: %q", rows)
	}
	v.Take(peer.Message{T: "hello", ReadOnly: true})
	v.Take(peer.Message{T: "agents", Projects: []phone.Project{{Name: "api", Agents: []phone.Agent{{Pane: "%1", CLI: "claude", State: "working"}}}}})
	v.Take(peer.Message{T: "screen", Pane: "%1", Screen: phone.Screen{Text: "line\n\x1b]52;c;eA==\x07> prompt"}})
	v.Take(peer.Message{T: "screen", Pane: "%2", Screen: phone.Screen{Text: "not mine"}})
	rows := v.Render(90, 5, now)
	bar := sidebar.Plain(rows[0])
	if !strings.Contains(bar, "🔗 other-box · api · claude · working") || !strings.Contains(bar, "watching only") {
		t.Errorf("bar %q", bar)
	}
	all := strings.Join(rows, "\n")
	if !strings.Contains(all, "> prompt") || strings.Contains(all, "\x1b]52") || strings.Contains(all, "not mine") || len(rows) != 5 {
		t.Errorf("screen %q", rows)
	}
	v.Note("Not sent", now)
	if !strings.Contains(sidebar.Plain(v.Render(60, 5, now)[0]), "Not sent") || strings.Contains(sidebar.Plain(v.Render(60, 5, now.Add(5*time.Second))[0]), "Not sent") {
		t.Error("note")
	}
	v.Take(peer.Message{T: "agents"})
	if !strings.Contains(sidebar.Plain(v.Render(60, 5, now.Add(5*time.Second))[0]), "gone") {
		t.Error("agent gone")
	}
}

// TestViewCursor (D173): the agent's cursor is shown where it is there,
// below the tab's status line; kept in sight on an empty last line; not
// shown when the agent hides it or it is out of the tab.
func TestViewCursor(t *testing.T) {
	i18n.SetLocale("en")
	now := time.Now()
	v := &View{Name: "box", Pane: "%1"}
	screen := func(text string, x, y int, shown bool) {
		v.Take(peer.Message{T: "screen", Pane: "%1", Screen: phone.Screen{Text: text, CursorX: x, CursorY: y, Cursor: shown}})
	}
	screen("hello\n> ab", 4, 1, true)
	if _, row, col, ok := v.RenderCursor(40, 10, now); !ok || row != 2 || col != 4 {
		t.Errorf("cursor at %d,%d %v", row, col, ok)
	}
	// On a line below the text (trimmed there): still in sight.
	screen("a\nb\nc\nd\ne", 2, 7, true)
	if lines, row, _, ok := v.RenderCursor(40, 5, now); !ok || row != 4 || len(lines) != 5 {
		t.Errorf("below the text: row %d %v, %d lines", row, ok, len(lines))
	}
	screen("hello", 1, 0, false)
	if _, _, _, ok := v.RenderCursor(40, 10, now); ok {
		t.Error("a hidden cursor shown")
	}
	screen("hello", 50, 0, true)
	if _, _, _, ok := v.RenderCursor(40, 10, now); ok {
		t.Error("a cursor past the tab's width shown")
	}
}
