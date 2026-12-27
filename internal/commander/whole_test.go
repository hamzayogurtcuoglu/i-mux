package commander

import (
	"bytes"
	"context"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// A screen of 1200x800: i-mux's terminal at the left, the mail over a part
// of the password manager, an editor below, a program not on screen.
const screenWindows = `[{"id":"9","app":"Terminal","title":"imux","x":0,"y":0,"w":300,"h":300},` +
	`{"id":"5","app":"chrome","title":"Mail","x":300,"y":0,"w":500,"h":500},` +
	`{"id":"3","app":"1Password","title":"Vault","x":700,"y":100,"w":400,"h":600},` +
	`{"id":"7","app":"Code","title":"x.go","x":0,"y":500,"w":300,"h":200},` +
	`{"id":"6","app":"Telegram","title":"Ada","x":100,"y":100,"w":500,"h":500,"away":true}]`

// everything is a server whose user picked Everything.
func everything(t *testing.T, f *fake) (*Server, *desktop.Fake) {
	t.Helper()
	i18n.SetLocale("en")
	f.answer = pickThen(-1, f.answer)
	s := server(f)
	d := windows(t, s, screenWindows)
	put(t, d, "apps.json", `[{"id":"/a/Notes.app","name":"Notes","alt":"Notlar"},{"id":"/a/Photos.app","name":"Photos"},{"id":"/a/Photo Booth.app","name":"Photo Booth"},{"id":"/a/Bitwarden.app","name":"Bitwarden"},{"id":"/a/x.app","name":"Uninstall Notes"}]`)
	if a := s.Call(context.Background(), "choose_window", nil); a.Err || !strings.Contains(a.Text, "Everything") {
		t.Fatalf("choose_window: %q", a.Text)
	}
	return s, d
}

func at(x, y int, more ...string) map[string]any {
	m := map[string]any{"x": float64(x), "y": float64(y), "what": "the list", "effect": "none"}
	for i := 0; i+1 < len(more); i += 2 {
		m[more[i]] = more[i+1]
	}
	return m
}

func mustLook(t *testing.T, s *Server) Answer {
	t.Helper()
	a := s.Call(context.Background(), "screenshot", nil)
	if a.Err {
		t.Fatal(a.Text)
	}
	return a
}

// acts are the clicks, keys and starts among the actions.
func acts(d *desktop.Fake) string {
	var out []string
	for _, l := range strings.Split(did(d), "\n") {
		if l != "" && !strings.HasPrefix(l, "shot") && !strings.HasPrefix(l, "focus") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "; ")
}

func TestEverything(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	f.manual = true
	s, d := everything(t, f)

	a := mustLook(t, s)
	if !strings.Contains(a.Text, "terminal i-mux runs in") || strings.Contains(a.Text, "Mail") {
		t.Errorf("the first picture: %q", a.Text)
	}
	img, err := png.Decode(bytes.NewReader(a.PNG))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		x, y  int
		black bool
	}{{1000, 400, true}, {701, 650, true}, {750, 300, false}, {500, 200, false}, {50, 50, false}, {1150, 50, false}} {
		if r, _, _, _ := img.At(c.x, c.y).RGBA(); (r == 0) != c.black {
			t.Errorf("(%d, %d) black: %v", c.x, c.y, r == 0)
		}
	}

	refuse := func(tool string, args map[string]any, why string) {
		t.Helper()
		clearActions(d)
		n := len(f.asked)
		if a := s.Call(ctx, tool, args); !a.Err || !strings.Contains(a.Text, why) || acts(d) != "" || len(f.asked) != n {
			t.Errorf("%s %v: %q, did %q, asked %d", tool, args, a.Text, acts(d), len(f.asked)-n)
		}
	}
	refuse("click", at(10, 10), "terminal i-mux runs in")
	refuse("scroll", at(10, 10, "direction", "down"), "terminal i-mux runs in")
	refuse("click", at(1000, 400), "password manager")
	refuse("type", at(0, 0, "text", "hi"), "no window of the user's is in front")
	refuse("key", at(0, 0, "key", "enter"), "no window of the user's is in front")
	refuse("open_app", map[string]any{"name": "1Password"}, "password manager")
	refuse("open_app", map[string]any{"name": "bitwarden"}, "password manager")
	refuse("open_app", map[string]any{"name": "terminal"}, "terminal i-mux runs in")
	refuse("open_app", map[string]any{"name": "Solitaire"}, "no program")
	refuse("open_app", map[string]any{"name": "photo"}, "Photos, Photo Booth")
	refuse("open_app", nil, "name the program")

	// A click anywhere else; the terminal comes back, as it is Manual.
	clearActions(d)
	if a := s.Call(ctx, "click", at(500, 200)); a.Err || acts(d) != "click 500 200 right=false double=false" {
		t.Errorf("a click: %q, %q", a.Text, acts(d))
	}
	if a := s.Call(ctx, "click", at(1150, 780)); a.Err { // the desktop, the Dock
		t.Errorf("where no window is: %q", a.Text)
	}

	// A program open but not on screen, one that is not open, in either name.
	clearActions(d)
	if a := s.Call(ctx, "open_app", map[string]any{"name": "telegram"}); a.Err || !strings.Contains(a.Text, `in front is "Telegram — Ada"`) || acts(d) != "" || !strings.HasPrefix(did(d), "focus 6\n") || !strings.HasSuffix(did(d), "focus 9\n") {
		t.Errorf("an open program: %q\n%s", a.Text, did(d))
	}
	if a := s.Call(ctx, "open_app", map[string]any{"name": "Notlar"}); a.Err || !strings.Contains(a.Text, `in front is "Notes"`) || acts(d) != "launch /a/Notes.app" {
		t.Errorf("a program not open: %q, %q", a.Text, acts(d))
	}
	clearActions(d)
	if a := s.Call(ctx, "type", at(0, 0, "text", "milk")); a.Err || acts(d) != `type "milk"` || !strings.HasPrefix(did(d), "focus 105\n") || !strings.HasSuffix(did(d), "focus 9\n") {
		t.Errorf("text into it: %q\n%s", a.Text, did(d))
	}
	if len(f.asked) != 1 {
		t.Errorf("asked %d times: %+v", len(f.asked), f.asked)
	}
	// One that says it removes a program is asked.
	clearActions(d)
	if a := s.Call(ctx, "open_app", map[string]any{"name": "Uninstall Notes"}); !a.Err || len(f.asked) != 2 || acts(d) != "" {
		t.Errorf("an uninstaller: %q, asked %d, %q", a.Text, len(f.asked), acts(d))
	}
	// Started, its window not there yet.
	defer func(d time.Duration) { openWait = d }(openWait)
	openWait = 10 * time.Millisecond
	put(t, d, "slow", "")
	if a := s.Call(ctx, "open_app", map[string]any{"name": "Photos"}); a.Err || !strings.Contains(a.Text, "take a screenshot again") {
		t.Errorf("a slow program: %q", a.Text)
	}
	put(t, d, "locked", "")
	refuse("open_app", map[string]any{"name": "Photos"}, "screen is locked")
	refuse("click", at(500, 200), "screen is locked")
}

// TestEverythingChanged: what the picture showed is not there any more: the
// step is not done, and the model gets the new picture.
func TestEverythingChanged(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		now  string
		tool string
	}{
		"another window came over it": {strings.Replace(screenWindows, `[`, `[{"id":"8","app":"Zoom","title":"Join","x":400,"y":100,"w":300,"h":300},`, 1), "click"},
		"a menu opened over it":       {strings.Replace(screenWindows, `[`, `[{"id":"8","app":"chrome","x":400,"y":100,"w":300,"h":300,"over":true},`, 1), "click"},
		"the window moved":            {strings.Replace(screenWindows, `"x":300,"y":0`, `"x":310,"y":0`, 1), "click"},
		"keys, a search over it":      {strings.Replace(screenWindows, `[`, `[{"id":"8","app":"Spotlight","x":400,"y":100,"w":300,"h":300,"over":true},`, 1), "key"},
	} {
		f := newFake()
		s, d := everything(t, f)
		if a := s.Call(ctx, "open_app", map[string]any{"name": "chrome"}); a.Err {
			t.Fatal(a.Text)
		}
		put(t, d, "windows.json", c.now)
		if strings.Contains(c.now, "Zoom") {
			put(t, d, "front", "8")
		}
		clearActions(d)
		args := at(500, 200, "key", "enter")
		if a := s.Call(ctx, c.tool, args); !a.Err || !strings.Contains(a.Text, "The screen changed") || len(a.PNG) == 0 || acts(d) != "" {
			t.Errorf("%s: %q, did %q", name, a.Text, acts(d))
		}
		if a := s.Call(ctx, "scroll", at(310, 480, "direction", "down")); a.Err {
			t.Errorf("%s, with the new picture: %q", name, a.Text)
		}
	}
	// In front of the keys is another window than the picture's.
	f := newFake()
	s, d := everything(t, f)
	s.Call(ctx, "open_app", map[string]any{"name": "chrome"})
	put(t, d, "front", "7")
	clearActions(d)
	if a := s.Call(ctx, "type", at(0, 0, "text", "hi")); !a.Err || acts(d) != "" {
		t.Errorf("another window took the front: %q, did %q", a.Text, acts(d))
	}
}

// TestEverythingAuto: the program stays in front, so a menu stays open; the
// terminal comes back to ask; the user's hands stop it.
func TestEverythingAuto(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	var d *desktop.Fake
	f.answer = func(context.Context, Question) (int, error) {
		if !strings.HasSuffix(did(d), "focus 9\n") {
			t.Errorf("asked behind the program:\n%s", did(d))
		}
		return 0, nil
	}
	s, desk := everything(t, f)
	d = desk
	if a := s.Call(ctx, "open_app", map[string]any{"name": "chrome"}); a.Err || !strings.HasSuffix(did(d), "shot screen\n") {
		t.Fatalf("open_app in Auto: %q\n%s", a.Text, did(d))
	}
	put(t, d, "windows.json", strings.Replace(screenWindows, `[`, `[{"id":"8","app":"chrome","x":320,"y":20,"w":100,"h":300,"over":true},`, 1))
	mustLook(t, s)
	clearActions(d)
	if a := s.Call(ctx, "click", at(350, 100)); a.Err || strings.Contains(did(d), "focus") || acts(d) == "" || len(f.asked) != 1 {
		t.Errorf("a click in a menu: %q, asked %d\n%s", a.Text, len(f.asked), did(d))
	}
	// Asked: a purchase, an editor, text into a search that starts programs.
	for i, c := range []struct {
		tool string
		args map[string]any
	}{
		{"click", at(500, 400, "what", "Buy now")},
		{"click", at(100, 600)},
	} {
		clearActions(d)
		if a := s.Call(ctx, c.tool, c.args); a.Err || len(f.asked) != 2+i || acts(d) == "" {
			t.Errorf("%v: %q, asked %d, %q", c.args, a.Text, len(f.asked), acts(d))
		}
	}
	put(t, d, "windows.json", strings.Replace(screenWindows, `[`, `[{"id":"8","app":"Spotlight","x":300,"y":200,"w":600,"h":60,"over":true},`, 1))
	mustLook(t, s)
	if a := s.Call(ctx, "type", at(0, 0, "text", "notes")); a.Err || len(f.asked) != 4 || !strings.Contains(strings.Join(f.asked[3].Text, " "), "start a program") {
		t.Errorf("text into a search: %q, asked %d", a.Text, len(f.asked))
	}
	// The user has the mouse.
	put(t, d, "windows.json", screenWindows)
	mustLook(t, s)
	put(t, d, "idle", "1")
	long := time.Now().Add(-time.Minute)
	s.acted.Store(&long)
	clearActions(d)
	if a := s.Call(ctx, "click", at(500, 200)); !a.Err || !strings.Contains(a.Text, "the user is using the computer") || acts(d) != "" {
		t.Errorf("over the user's hands: %q, %q", a.Text, acts(d))
	}
}

// TestEverythingFromThePhone: a program in front, not the terminal, is
// worked in and left there; a terminal in front is i-mux's.
func TestEverythingFromThePhone(t *testing.T) {
	ctx := context.Background()
	for _, front := range []string{"5", "9"} {
		f := newFake()
		f.away, f.manual, f.answer = true, true, pickThen(-1, nil)
		s := server(f)
		d := windows(t, s, screenWindows)
		put(t, d, "front", front)
		if a := s.Call(ctx, "choose_window", nil); a.Err {
			t.Fatal(a.Text)
		}
		mustLook(t, s)
		clearActions(d)
		if a := s.Call(ctx, "click", at(500, 200)); a.Err || strings.Contains(did(d), "focus") || acts(d) == "" {
			t.Errorf("in front %s: %q\n%s", front, a.Text, did(d))
		}
		if front == "9" {
			if a := s.Call(ctx, "click", at(10, 10)); !strings.Contains(a.Text, "terminal i-mux runs in") {
				t.Errorf("the terminal: %q", a.Text)
			}
		}
	}
}

// TestHits: an overlay may be see-through, so what is under it counts too.
func TestHits(t *testing.T) {
	scr := desktop.Window{W: 1000, H: 800}
	term := desktop.Window{ID: "1", App: "Terminal", W: 900, H: 700}
	mail := desktop.Window{ID: "2", App: "Mail", W: 1000, H: 800}
	banner := desktop.Window{ID: "3", App: "Notification Center", X: 600, W: 400, H: 800, Over: true}
	dock := desktop.Window{ID: "4", App: "Dock", W: 1000, H: 800, Over: true}
	vault := desktop.Window{ID: "5", App: "1Password", W: 1000, H: 800, Over: true}
	for name, c := range map[string]struct {
		ws   []desktop.Window
		x    int
		want string
	}{
		"one window over another":   {[]desktop.Window{term, mail}, 10, "1"},
		"beside it":                 {[]desktop.Window{term, mail}, 950, "2"},
		"a banner":                  {[]desktop.Window{banner, term, mail}, 700, "3 1"},
		"the Dock's whole screen":   {[]desktop.Window{dock, term}, 10, "1"},
		"a manager over the screen": {[]desktop.Window{banner, dock, vault, mail}, 700, "3 5 2"},
		"nothing":                   {nil, 10, ""},
	} {
		var got []string
		for _, w := range hits(c.ws, scr, c.x, 10) {
			got = append(got, w.ID)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %q", name, got, c.want)
		}
	}
}

// TestEverythingWatch: a part of the screen is watched in its own window.
func TestEverythingWatch(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	f.answer = yes
	s, d := everything(t, f)
	w := &fakeWaker{}
	s.Waker, s.Look, s.HandsWait = w, 10*time.Millisecond, 60*time.Millisecond
	t.Cleanup(s.close)
	put(t, d, "lines", "2")
	mustLook(t, s)
	area := func(x, y, wd, h float64) map[string]any {
		return map[string]any{"x": x, "y": y, "width": wd, "height": h}
	}
	for _, bad := range []map[string]any{area(10, 10, 200, 200), area(850, 200, 200, 200), area(1110, 700, 80, 80), area(400, 300, 380, 400)} {
		if a := s.Call(ctx, "watch_window", bad); !a.Err || w.name != "" {
			t.Errorf("%v: %q", bad, a.Text)
		}
	}
	if a := s.Call(ctx, "watch_window", area(310, 10, 400, 400)); a.Err || w.name != "chrome" {
		t.Fatalf("watch_window: %q", a.Text)
	}
	put(t, d, "lines", "3")
	for end := time.Now().Add(5 * time.Second); len(w.lines()) == 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if l := w.lines(); len(l) != 1 || !strings.Contains(l[0], "chrome") || !strings.Contains(l[0], "open_app") {
		t.Fatalf("woken %q", l)
	}
	// Its own answer does not wake it.
	w.set(true)
	put(t, d, "lines", "4")
	mustLook(t, s)
	w.set(false)
	time.Sleep(100 * time.Millisecond)
	if n := len(w.lines()); n != 1 {
		t.Errorf("woken %d times", n)
	}
}

// TestTypedAddress: text typed in File Explorer is asked in one window too.
func TestTypedAddress(t *testing.T) {
	f := newFake()
	f.answer = pickThen(0, nil)
	s := server(f)
	windows(t, s, `[{"id":"9","app":"WindowsTerminal","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"explorer","title":"Documents","x":0,"y":0,"w":800,"h":600}]`)
	ctx := context.Background()
	s.Call(ctx, "choose_window", nil)
	mustLook(t, s)
	if a := s.Call(ctx, "type", at(0, 0, "text", "cmd\n")); !a.Err || len(f.asked) != 2 {
		t.Errorf("text: %q, asked %d", a.Text, len(f.asked))
	}
	if a := s.Call(ctx, "click", at(5, 5)); a.Err || len(f.asked) != 2 {
		t.Errorf("a click: %q, asked %d", a.Text, len(f.asked))
	}
	if a := s.Call(ctx, "open_app", map[string]any{"name": "Notes"}); !a.Err || !strings.Contains(a.Text, "Everything") {
		t.Errorf("open_app with one window: %q", a.Text)
	}
}
