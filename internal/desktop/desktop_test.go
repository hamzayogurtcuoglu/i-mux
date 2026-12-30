package desktop

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestParseKey(t *testing.T) {
	for in, want := range map[string]string{
		"Enter": "enter", "return": "enter", "ctrl+s": "ctrl+s", "Ctrl + L": "ctrl+l", "shift+tab": "shift+tab",
		"cmd+shift+t": "cmd+shift+t", "alt+f4": "alt+f4", "pgdn": "pagedown", "command+c": "cmd+c", "F12": "f12", "ctrl+alt+t": "ctrl+alt+t",
		"shift+escape": "shift+escape", "ctrl+tab": "ctrl+tab", "ctrl+space": "ctrl+space", "cmd+q": "cmd+q",
	} {
		c, err := ParseKey(in)
		if err != nil || c.String() != want {
			t.Errorf("ParseKey(%q) = %q, %v; want %s", in, c, err, want)
		}
	}
	for _, bad := range []string{
		"", "win", "super+l", "win+r", "ctrl+alt+delete", "ctrl+alt+del", "ctrl", "ctrl+", "ctrl++", "a", "7",
		"ctrl+ctrl+s", "f13", "ctrl+é", "print", "capslock", "ctrl+s+x", "enter; rm -rf /",
		// The Windows key by another name (T211.4).
		"ctrl+esc", "ctrl+shift+escape", "cmd+escape", "alt+tab", "alt+shift+tab", "alt+escape",
		// Spotlight, the app switcher, log out, lock the screen (T212.4).
		"cmd+space", "cmd+alt+space", "cmd+tab", "cmd+shift+tab", "cmd+shift+q", "cmd+alt+shift+q", "ctrl+cmd+q",
	} {
		if c, err := ParseKey(bad); err == nil {
			t.Errorf("ParseKey(%q) = %q, want refused", bad, c)
		}
	}
}

func TestSystemsKeys(t *testing.T) {
	for k, want := range map[string]int{"enter": 0x0D, "a": 0x41, "z": 0x5A, "0": 0x30, "f1": 0x70, "f12": 0x7B, "left": 0x25} {
		if vk, _, err := virtualKey(k); err != nil || vk != want {
			t.Errorf("virtualKey(%s) = %#x, %v", k, vk, err)
		}
	}
	if _, ext, _ := virtualKey("delete"); !ext {
		t.Error("delete is an extended key")
	}
	for _, k := range named {
		if _, _, err := virtualKey(k); err != nil {
			t.Errorf("Windows has no %s", k)
		}
		if k != "space" && strings.HasPrefix(x11Key(Combo{Key: k}), k) && len(k) > 1 && k[0] != 'f' {
			t.Errorf("X11 name of %s: %s", k, x11Key(Combo{Key: k}))
		}
	}
	if got := x11Key(Combo{Mods: []string{"cmd", "shift"}, Key: "pageup"}); got != "ctrl+shift+Prior" {
		t.Errorf("x11Key = %s", got)
	}
	if got := x11Key(Combo{Key: "f5"}); got != "F5" {
		t.Errorf("x11Key = %s", got)
	}
	s := macKeyScript(Combo{Mods: []string{"cmd", "shift"}, Key: "t"}, false)
	if !strings.Contains(s, "keystroke (item 1 of argv) using {command down, shift down}") {
		t.Errorf("mac letter: %s", s)
	}
	if s := macKeyScript(Combo{Key: "enter"}, true); !strings.Contains(s, "key code ((item 1 of argv) as integer)") || strings.Contains(s, "using") {
		t.Errorf("mac named: %s", s)
	}
}

func TestPowerShellStaysData(t *testing.T) {
	// Text a model chose reaches PowerShell only as base64.
	evil := "'); Remove-Item -Recurse C:\\ ; ('"
	expr := psString(evil)
	if strings.Contains(expr, "Remove-Item") || !strings.HasPrefix(expr, "[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('") {
		t.Errorf("psString = %s", expr)
	}
	b64 := strings.TrimSuffix(strings.TrimPrefix(expr, "[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('"), "'))")
	if got, _ := base64.StdEncoding.DecodeString(b64); string(got) != evil {
		t.Errorf("round trip %q", got)
	}
	for _, bad := range []string{"1; calc", "", "0x10", "-1", "12a"} {
		if checkID(bad) == nil {
			t.Errorf("checkID(%q) passed", bad)
		}
	}
	enc, _ := base64.StdEncoding.DecodeString(encodedCommand("Ağ $x"))
	u := make([]uint16, len(enc)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(enc[2*i:])
	}
	if string(utf16.Decode(u)) != "Ağ $x" {
		t.Errorf("encodedCommand: %q", string(utf16.Decode(u)))
	}
	if !strings.Contains(psLoop, "Add-Type") || !strings.Contains(psLoop, "public static class ImuxDesk") || strings.Count(psLoop, "'@") != 1 {
		t.Error("the loop does not hold the helper once")
	}
}

func TestParseWindows(t *testing.T) {
	ws := parseWindows("131234\tchrome\t-8\t0\t1936\t1048\t0\tInbox - Gmail\r\n42\tnotepad\t10\t20\t300\t200\t1\tnotes\tx.txt\nbad line\n7\tx\ta\t0\t1\t1\t0\tt\n")
	if len(ws) != 2 || ws[0] != (Window{ID: "131234", App: "chrome", X: -8, Y: 0, W: 1936, H: 1048, Title: "Inbox - Gmail"}) || !ws[1].Away || ws[1].Title != "notes\tx.txt" && ws[1].Title != "notes x.txt" {
		t.Errorf("parseWindows = %+v", ws)
	}
}

func TestChoosable(t *testing.T) {
	ws := []Window{
		{ID: "1", App: "WindowsTerminal", Title: "imux", W: 800, H: 600},
		{ID: "8", App: "Mail", Title: "away", W: 800, H: 600, Away: true},
		{ID: "2", App: "chrome", Title: "Inbox", W: 800, H: 600},
		{ID: "3", App: "1Password", Title: "Vault", W: 800, H: 600},
		{ID: "4", App: "KeePassXC", Title: "db", W: 800, H: 600},
		{ID: "5", App: "tool", Title: "tip", W: 20, H: 20},
		{ID: "6", App: "", Title: "", W: 800, H: 600},
		{ID: "7", App: "Finder", Title: "", W: 800, H: 600},
		{ID: "9", App: "Parolalar", Prog: "Passwords", Title: "Parolalar", W: 800, H: 600},
		{ID: "10", App: "Anahtar Zinciri Erişimi", Prog: "Keychain Access", Title: "login", W: 800, H: 600},
	}
	var ids []string
	for _, w := range Choosable(ws, "1") {
		ids = append(ids, w.ID)
	}
	if strings.Join(ids, ",") != "2,7,8" {
		t.Errorf("Choosable = %v", ids)
	}
}

// TestMacFront: a full-screen app's toolbar is not another window; anything
// else without a title in front is.
// Under WSL Linux's windows all go by the remote desktop client's name (T217.2).
func TestPrivateWSL(t *testing.T) {
	for title, want := range map[string]bool{"Passwords and Keys (Ubuntu)": true, "Parolalar ve Anahtarlar (Ubuntu)": true, "KeePassXC (Ubuntu)": true, "notes.txt - gedit (Ubuntu)": false} {
		if got := Private(Window{App: "msrdc", Title: title}); got != want {
			t.Errorf("%q is private: %v", title, got)
		}
	}
	if Private(Window{App: "chrome", Title: "Passwords and keys, a guide"}) {
		t.Error("a page's title makes a browser private")
	}
}

func TestMacFront(t *testing.T) {
	win := func(id, title string, pid, x, y, w, h int) macWindow {
		return macWindow{Window: Window{ID: id, Title: title, X: x, Y: y, W: w, H: h}, PID: pid}
	}
	full := win("5", "Mail", 7, 0, 0, 1470, 923)
	away := full
	away.Away = true
	// The active app has the keys, whatever lies on top (T212.2).
	front := []macWindow{full, win("9", "term", 1, 0, 0, 800, 600), win("6", "", 1, 0, 0, 800, 40)}
	for pid, want := range map[int]string{7: "5", 1: "9", 3: "", 0: "5"} {
		if got, _ := macFront(front, pid); got != want {
			t.Errorf("front with process %d active is %q, want %q", pid, got, want)
		}
	}
	if got, _ := macFront([]macWindow{away, win("9", "term", 1, 0, 0, 800, 600)}, 7); got != "" {
		t.Errorf("front with the active app's window away is %q", got)
	}
	for name, c := range map[string]struct {
		ws   []macWindow
		want string // "/5": or the app's window 5, if it has the keys
	}{
		"none":              {nil, ""},
		"plain":             {[]macWindow{full, win("9", "term", 1, 0, 0, 800, 600)}, "5"},
		"toolbar":           {[]macWindow{win("6", "", 7, 0, 0, 1470, 52), full}, "5"},
		"two strips":        {[]macWindow{win("6", "", 7, 0, 0, 1470, 52), win("8", "", 7, 0, 0, 1470, 30), full}, "5"},
		"another app's":     {[]macWindow{win("6", "", 8, 0, 0, 1470, 52), full}, "6"},
		"a popup in it":     {[]macWindow{win("6", "", 7, 200, 100, 400, 52), full}, "6/5"},
		"beside it":         {[]macWindow{win("6", "", 7, 1500, 100, 66, 22), full}, "6"},
		"a word suggested":  {[]macWindow{win("6", "", 7, 77, 172, 66, 22), win("8", "", 7, 69, 157, 82, 45), full}, "6/5"},
		"a sheet over it":   {[]macWindow{win("6", "", 7, 0, 0, 1470, 600), full}, "6/5"},
		"a list, tall":      {[]macWindow{win("6", "", 7, 121, 72, 685, 458), full}, "6/5"},
		"a tall one beside": {[]macWindow{win("6", "", 7, 1500, 72, 400, 458), full}, "6"},
		"a window untitled": {[]macWindow{win("6", "", 7, 121, 72, 685, 458), win("9", "term", 1, 0, 0, 800, 600)}, "6"},
		"all away":          {[]macWindow{away}, ""},
		"window under away": {[]macWindow{win("6", "", 7, 0, 0, 1470, 52), away}, "6"},
	} {
		got, under := macFront(c.ws, 0)
		if under != nil {
			got += "/" + under.ID
		}
		if got != c.want {
			t.Errorf("%s: front %q, want %q", name, got, c.want)
		}
	}
	for answer, want := range map[string]bool{"[0,0,1470,923]": true, "[0,1,1470,923.5]": true, "[200,100,400,52]": false, "[0,0]": false, "": false} {
		if macKeyIn(answer, full.Window) != want {
			t.Errorf("the keys in %q: not %v", answer, want)
		}
	}
}

func TestShotScreen(t *testing.T) {
	s := Shot{Win: Window{X: 100, Y: 50, W: 2560, H: 1440}, Scale: 0.5}
	if x, y := s.Screen(640, 360); x != 1380 || y != 770 {
		t.Errorf("Screen = %d, %d", x, y)
	}
	if !s.Win.Inside(1380, 770) || s.Win.Inside(100+2560, 60) || s.Win.Inside(99, 60) {
		t.Error("Inside")
	}
}

func TestFake(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "windows.json"), []byte(`[{"id":"9","app":"term","title":"t","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"app","title":"A","x":10,"y":20,"w":2000,"h":1000}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &Fake{Dir: dir}
	ctx := context.Background()
	if id, _ := f.Front(ctx); id != "9" {
		t.Errorf("front %s", id)
	}
	s, err := f.Shot(ctx, "5")
	if err != nil || s.Scale != 0.64 || s.Win.X != 10 {
		t.Errorf("shot %v %v %v", s.Scale, s.Win, err)
	}
	_ = f.Focus(ctx, "5")
	_ = f.Click(ctx, 1, 2, false, true)
	_ = f.Type(ctx, "hi")
	if id, _ := f.Front(ctx); id != "5" {
		t.Errorf("front after focus %s", id)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "actions.log"))
	if string(b) != "shot 5\nfocus 5\nclick 1 2 right=false double=true\ntype \"hi\"\n" {
		t.Errorf("log %q", b)
	}
}

func TestComboCheck(t *testing.T) {
	if err := (Combo{Mods: []string{"ctrl"}, Key: "s"}).check(); err != nil {
		t.Error(err)
	}
	for _, c := range []Combo{{Mods: []string{"ctrl', 0, $true); calc; ('"}, Key: "s"}, {Key: "a"}, {Mods: []string{"win"}, Key: "r"}, {Key: "enter\"; do shell script \"x"}} {
		if c.check() == nil {
			t.Errorf("%q passed", c)
		}
	}
}

// A value that starts with a dash is no option of osascript's (T212.1).
func TestOsaArgs(t *testing.T) {
	want := []string{"-l", "JavaScript", "-e", "x", "--", "- milk", "-30"}
	if got := osaArgs("JavaScript", "x", "- milk", "-30"); !slices.Equal(got, want) {
		t.Errorf("osaArgs = %q", got)
	}
}
