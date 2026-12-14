package plugin

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const goodManifest = `id = "reviewr"
name = "Reviewr"
version = "0.1.0"
description = "Comments on a diff, sent to the agent"
platforms = ["macos", "linux", "windows"]
min_imux = "0.104.0"
requires = ["python3"]
requires_windows = ["py"]

[[command]]
id = "review"
title = "Review changes"
key = "R"
in = "pane"
run = ["python3", "review.py"]
run_windows = ["py", "-3", "review.py"]

[[command]]
id = "send"
title = "Send review"
run = ["python3", "send.py"]

[[on]]
event = "agent.done"
run = ["python3", "done.py"]
`

// TestParse (D190): every field of a manifest; a command's popup by
// default and its argv for each system; what a plugin needs on each.
func TestParse(t *testing.T) {
	m, warnings, err := Parse([]byte(goodManifest))
	if err != nil || len(warnings) != 0 {
		t.Fatalf("Parse: %v %v", err, warnings)
	}
	if m.ID != "reviewr" || m.Name != "Reviewr" || m.Version != "0.1.0" || m.MinImux != "0.104.0" || len(m.Commands) != 2 || len(m.On) != 1 {
		t.Fatalf("manifest %+v", m)
	}
	review, send := m.Commands[0], m.Commands[1]
	if review.Where() != InPane || send.Where() != InPopup || review.Key != "R" {
		t.Errorf("where: %q %q, key %q", review.Where(), send.Where(), review.Key)
	}
	if got := review.For("windows"); !reflect.DeepEqual(got, []string{"py", "-3", "review.py"}) {
		t.Errorf("windows argv %q", got)
	}
	if got := review.For("macos"); !reflect.DeepEqual(got, []string{"python3", "review.py"}) {
		t.Errorf("macos argv %q", got)
	}
	if got := m.RequiresFor("windows"); !reflect.DeepEqual(got, []string{"py"}) {
		t.Errorf("windows requires %q", got)
	}
	if got := m.RequiresFor("linux"); !reflect.DeepEqual(got, []string{"python3"}) {
		t.Errorf("linux requires %q", got)
	}
	if !m.RunsOn("windows") || m.On[0].Event != EventAgentDone {
		t.Errorf("platforms %q, event %q", m.Platforms, m.On[0].Event)
	}
	only := &Manifest{Platforms: []string{"linux"}}
	if only.RunsOn("macos") || !(&Manifest{}).RunsOn("macos") {
		t.Error("platforms: one listed, or all when none")
	}
}

// TestParseErrors (D190): each error with its line, the first one found.
func TestParseErrors(t *testing.T) {
	head := "id = \"x\"\nname = \"X\"\nversion = \"1\"\n"
	for _, c := range []struct {
		name, text string
		line       int
		msg        string
	}{
		{"syntax", "id = \"x\"\nname = \n", 2, ""},
		{"bad id", "name = \"X\"\nid = \"Bad_Id\"\nversion = \"1\"\n", 2, "id \"Bad_Id\""},
		{"no id", "name = \"X\"\nversion = \"1\"\n", 0, "id \"\""},
		{"no name", "id = \"x\"\nversion = \"1\"\n", 0, "name is missing"},
		{"no version", "id = \"x\"\nname = \"X\"\n", 0, "version is missing"},
		{"platform", head + "platforms = [\"beos\"]\n", 4, "platform \"beos\""},
		{"no run", head + "\n[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\n\n[[command]]\nid = \"b\"\ntitle = \"B\"\n", 10, "command \"b\" has no run"},
		{"twice", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\n[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\n", 8, "used twice"},
		{"no title", head + "[[command]]\nid = \"a\"\nrun = [\"a\"]\n", 4, "no title"},
		{"in", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nin = \"window\"\n", 4, "in \"window\""},
		{"key", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nkey = \"Ctrl+R\"\n", 4, "key \"Ctrl+R\""},
		{"key in here", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nin = \"here\"\nkey = \"R\"\n", 4, "a command in here has no key"},
		{"rail in here", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nin = \"here\"\nrail = \"🌐\"\n", 4, "a command in here has no rail icon"},
		{"rail word", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nrail = \"web\"\n", 4, "rail \"web\" is not one emoji or symbol"},
		{"rail escape", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nrail = \"\\u001b[2J\"\n", 4, "is not one emoji or symbol"},
		{"rail_nerd alone", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nrail_nerd = \"\\ueb01\"\n", 4, "rail_nerd needs rail"},
		{"rail_nerd emoji", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nrail = \"🌐\"\nrail_nerd = \"🌐\"\n", 4, "is not one Nerd Font glyph"},
		{"rail_nerd two", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nrail = \"🌐\"\nrail_nerd = \"\\ueb01\\ueb01\"\n", 4, "is not one Nerd Font glyph"},
		{"key twice", head + "[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nkey = \"R\"\n[[command]]\nid = \"b\"\ntitle = \"B\"\nrun = [\"b\"]\nkey = \"R\"\n", 9, "key \"R\" is used twice"},
		{"event", head + "[[on]]\nevent = \"agent.started\"\nrun = [\"a\"]\n", 4, "event \"agent.started\""},
		{"on without run", head + "[[on]]\nevent = \"agent.done\"\n", 4, "no run"},
	} {
		_, _, err := Parse([]byte(c.text))
		var e *Error
		if !errors.As(err, &e) {
			t.Errorf("%s: %v, want an *Error", c.name, err)
			continue
		}
		if e.Line != c.line || !strings.Contains(e.Msg, c.msg) {
			t.Errorf("%s: line %d %q, want line %d with %q", c.name, e.Line, e.Msg, c.line, c.msg)
		}
		if c.line > 0 && !strings.Contains(e.Error(), "line ") {
			t.Errorf("%s: %q does not say the line", c.name, e.Error())
		}
	}
}

// TestParseKeys: the keys a command may take.
func TestParseKeys(t *testing.T) {
	for key, ok := range map[string]bool{"R": true, "r": true, "M-r": true, "C-F5": true, "S-Up": true, "?": true, "F12": true, "Ctrl+R": false, "RR": false, "M-": false, "F13": false} {
		text := "id = \"x\"\nname = \"X\"\nversion = \"1\"\n[[command]]\nid = \"a\"\ntitle = \"A\"\nrun = [\"a\"]\nkey = \"" + key + "\"\n"
		if _, _, err := Parse([]byte(text)); (err == nil) != ok {
			t.Errorf("key %q: %v", key, err)
		}
	}
}

// TestParseWarnings: a key this i-mux does not know is a warning, not an
// error: a newer i-mux's manifest still reads.
func TestParseWarnings(t *testing.T) {
	m, warnings, err := Parse([]byte(goodManifest + "\nhomepage = \"https://example.com\"\n"))
	if err != nil || m == nil || len(warnings) != 1 || !strings.Contains(warnings[0], "homepage") {
		t.Fatalf("%v %q", err, warnings)
	}
}

// TestSystem: Go's names as a manifest's.
func TestSystem(t *testing.T) {
	defer func(g string) { goos = g }(goos)
	for g, want := range map[string]string{"darwin": "macos", "linux": "linux", "windows": "windows", "plan9": ""} {
		goos = g
		if got := System(); got != want {
			t.Errorf("%s: %q, want %q", g, got, want)
		}
	}
}

// TestRailIcon (D201): one symbol, maybe with the emoji selector.
func TestRailIcon(t *testing.T) {
	for s, ok := range map[string]bool{
		"🌐": true, "☀\uFE0F": true, "★": true, "": false, "a": false, "🌐🌐": false,
		"\x1b": false, "☀\x07": false, "\u202e": false, "\xff": false,
	} {
		if RailIcon(s) != ok {
			t.Errorf("RailIcon(%q) = %v", s, !ok)
		}
	}
	m, _, err := Parse([]byte("id = \"web\"\nname = \"Web\"\nversion = \"1\"\n[[command]]\nid = \"open\"\ntitle = \"Open\"\nrun = [\"w\"]\nrail = \"🌐\"\n"))
	if err != nil || m.Commands[0].Rail != "🌐" {
		t.Errorf("rail: %v %+v", err, m)
	}
}

// TestNerdIcon (D203): a nerd theme rail icon is one private-use
// character, the BMP's or planes 15 and 16 (Material Design).
func TestNerdIcon(t *testing.T) {
	for s, ok := range map[string]bool{
		"\ueb01": true, "\U000F0001": true, "\U00100000": true, "": false, "a": false, "🌐": false,
		"\ueb01\ueb01": false, "\ueb01\uFE0F": false, "\x1b": false, "\xff": false, "\u202e": false,
	} {
		if NerdIcon(s) != ok {
			t.Errorf("NerdIcon(%q) = %v", s, !ok)
		}
	}
	m, warns, err := Parse([]byte("id = \"web\"\nname = \"Web\"\nversion = \"1\"\n[[command]]\nid = \"open\"\ntitle = \"Open\"\nrun = [\"w\"]\nrail = \"🌐\"\nrail_nerd = \"\\ueb01\"\n"))
	if err != nil || len(warns) != 0 || m.Commands[0].RailNerd != "\ueb01" {
		t.Errorf("rail_nerd: %v %v %+v", err, warns, m)
	}
}
