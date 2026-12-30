package commander

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// reacting is a desktop where something happens after an input.
type reacting struct {
	*desktop.Fake
	after func(what string)
}

func (r *reacting) Click(ctx context.Context, x, y int, right, double bool) error {
	defer r.after("click")
	return r.Fake.Click(ctx, x, y, right, double)
}

func (r *reacting) Type(ctx context.Context, text string) error {
	defer r.after("type")
	return r.Fake.Type(ctx, text)
}

// covered is a desktop where the windows over lie on all others.
type covered struct {
	*desktop.Fake
	over []desktop.Window
	err  error
}

func (c *covered) Stack(ctx context.Context) ([]desktop.Window, desktop.Window, error) {
	ws, scr, err := c.Fake.Stack(ctx)
	return append(slices.Clone(c.over), ws...), scr, errors.Join(err, c.err)
}

func steps(l ...map[string]any) map[string]any {
	var out []any
	for _, m := range l {
		out = append(out, m)
	}
	return map[string]any{"steps": out}
}

func clickAt(x, y int, what string) map[string]any {
	return map[string]any{"tool": "click", "x": float64(x), "y": float64(y), "what": what, "effect": "none"}
}

func typing(text string) map[string]any {
	return map[string]any{"tool": "type", "text": text, "what": "the message box", "effect": "none"}
}

func enter(effect string) map[string]any {
	return map[string]any{"tool": "key", "key": "enter", "what": "the message box", "effect": effect}
}

// inOne is a server in Auto with the window 5 chosen and looked at.
func inOne(t *testing.T) (*Server, *fake, *desktop.Fake, *reacting) {
	t.Helper()
	i18n.SetLocale("en")
	k, d := desk(t)
	r := &reacting{d, func(string) {}}
	k.Desk = r
	f := newFake()
	s := server(f)
	k.Acted = s.touched
	s.work, s.desk, s.HandsWait = k, r, 50*time.Millisecond
	mustLook(t, s)
	clearActions(d)
	return s, f, d, r
}

// TestDoSteps (T214.3): click, type and Enter are one call with one picture
// at its end; the terminal stays behind.
func TestDoSteps(t *testing.T) {
	ctx := context.Background()
	s, f, d, _ := inOne(t)
	var saw int
	s.work.Saw = func(context.Context, desktop.Shot) { saw++ }
	chat := steps(clickAt(640, 360, "the message box"), typing("hello Ada"), enter("message"))
	a := s.Call(ctx, "do_steps", chat)
	if a.Err || len(a.PNG) == 0 || !strings.HasPrefix(a.Text, "All 3 steps were done. The window") || saw != 1 || len(f.asked) != 0 {
		t.Errorf("%+v, seen %d, asked %d", a.Text, saw, len(f.asked))
	}
	if want := "click 1380 770 right=false double=false; type \"hello Ada\"; key enter"; acts(d) != want || strings.Contains(did(d), "focus 9") {
		t.Errorf("did %s, want %s", did(d), want)
	}
	if s.work.steps != 3 {
		t.Errorf("counted %d steps", s.work.steps)
	}

	// Claude Code's manual mode asked about the whole call: the terminal comes
	// back once, at its end.
	f.manual = true
	clearActions(d)
	put(t, d, "front", "9")
	if a := s.Call(ctx, "do_steps", steps(clickAt(640, 360, "the box"), typing("one more"))); a.Err || strings.Count(did(d), "focus 9\n") != 1 || !strings.HasSuffix(did(d), "focus 9\n") {
		t.Errorf("Manual: %q\n%s", a.Text, did(d))
	}

	// The other CLIs' manual mode: i-mux asks for each, until the user says Auto.
	f.manual, f.each = false, true
	f.answer = func(context.Context, Question) (int, error) { return len(f.asked) - 1, nil } // yes, then Auto
	clearActions(d)
	if a := s.Call(ctx, "do_steps", steps(clickAt(640, 360, "the box"), typing("one more"), enter("none"))); a.Err || len(f.asked) != 2 || f.each {
		t.Errorf("asked %d times: %q", len(f.asked), a.Text)
	}
	if want := "click 1380 770 right=false double=false; type \"one more\"; key enter"; acts(d) != want {
		t.Errorf("did %s", acts(d))
	}
}

// TestDoStepsStops: i-mux looks between the steps in the model's place.
func TestDoStepsStops(t *testing.T) {
	ctx := context.Background()
	ws := func(title string, x int, more string) string {
		return `[{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"` + title + `","x":` + strconv.Itoa(x) + `,"y":50,"w":2560,"h":1440}` + more + `]`
	}
	list := steps(clickAt(300, 300, "the box"), typing("hello Ada"), enter("message"))
	for _, c := range []struct {
		name string
		on   string // the input after which it happens
		do   func(t *testing.T, s *Server, d *desktop.Fake)
		list map[string]any
		did  int // steps
		why  string
	}{
		{"another window", "click", func(t *testing.T, _ *Server, d *desktop.Fake) {
			put(t, d, "windows.json", ws("Mail", 100, `,{"id":"8","app":"chrome","title":"Really?","x":0,"y":0,"w":300,"h":200}`))
			put(t, d, "front", "8")
		}, list, 1, "another window came to the front"},
		{"moved", "click", func(t *testing.T, _ *Server, d *desktop.Fake) { put(t, d, "windows.json", ws("Mail", 300, "")) }, list, 1, "moved"},
		{"another chat", "click", func(t *testing.T, _ *Server, d *desktop.Fake) { put(t, d, "windows.json", ws("Grace", 100, "")) }, list, 1, "title changed"},
		{"typed nowhere", "", nil, list, 2, "shows nowhere"},
		{
			"another place", "click", func(t *testing.T, _ *Server, d *desktop.Fake) { put(t, d, "lines", "20") },
			steps(clickAt(300, 600, "the first field"), clickAt(300, 300, "the second field")), 1, "does not look as in your picture",
		},
		{"the user's hands", "click", func(t *testing.T, s *Server, d *desktop.Fake) {
			put(t, d, "idle", "0")
			s.HandsWait = 10 * time.Second // a step alone waits, a list ends
			long := time.Now().Add(-time.Minute)
			s.work.Acted = func() { s.acted.Store(&long) }
		}, list, 1, "the user is using the computer"},
		{"final", "", nil, steps(clickAt(300, 300, "the box"), clickAt(300, 400, "Delete"), enter("none")), 1, "cannot be undone"},
		{"no effect said", "", nil, steps(clickAt(300, 300, "the box"), map[string]any{"tool": "key", "key": "enter", "what": "the box"}), 1, "cannot be undone"},
		{"closed", "click", func(t *testing.T, _ *Server, d *desktop.Fake) { put(t, d, "windows.json", "[]") }, list, 1, "No picture"},
		{"locked", "click", func(t *testing.T, _ *Server, d *desktop.Fake) { put(t, d, "locked", "") }, list, 1, "locked"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, f, d, r := inOne(t)
			if c.name == "typed nowhere" {
				put(t, d, "blind", "")
			}
			r.after = func(what string) {
				if what == c.on {
					c.do(t, s, d)
				}
			}
			start := time.Now()
			a := s.Call(ctx, "do_steps", c.list)
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("took %v", took)
			}
			n := strings.Count(acts(d), "; ") + 1
			if n != c.did || !strings.Contains(a.Text, c.why) || !strings.Contains(a.Text, "Steps done: "+strconv.Itoa(c.did)+" of ") || len(f.asked) != 0 {
				t.Errorf("%d steps, %q\n%s", n, a.Text, did(d))
			}
			if (len(a.PNG) == 0) != (c.name == "closed") {
				t.Errorf("a picture of %d bytes", len(a.PNG))
			}
		})
	}
}

// TestDoStepsRefuses: a list that is not right does nothing at all.
func TestDoStepsRefuses(t *testing.T) {
	ctx := context.Background()
	if a := server(newFake()).Call(ctx, "do_steps", steps(enter("none"))); !a.Err || !strings.Contains(a.Text, "choose_window") {
		t.Errorf("without a window: %q", a.Text)
	}
	s, f, d, _ := inOne(t)
	many := make([]map[string]any, MaxList+1)
	for i := range many {
		many[i] = enter("none")
	}
	for name, l := range map[string]map[string]any{
		"none": {}, "not a list": {"steps": "click"}, "too many": steps(many...),
		"a bad step after a good one": steps(clickAt(10, 10, "the box"), map[string]any{"tool": "key", "key": "ctrl+alt+delete", "what": "x", "effect": "none"}),
		"another tool":                steps(clickAt(10, 10, "the box"), map[string]any{"tool": "open_app", "name": "Notes"}),
		"itself":                      steps(map[string]any{"tool": "do_steps", "steps": []any{}}),
		"not a step":                  {"steps": []any{"click"}},
		"final first":                 steps(clickAt(10, 10, "the Buy button"), enter("none")),
		"outside the picture":         steps(clickAt(5000, 10, "the box"), enter("none")),
	} {
		if a := s.Call(ctx, "do_steps", l); !a.Err || acts(d) != "" || len(f.asked) != 0 {
			t.Errorf("%s: %q did %s, asked %d", name, a.Text, acts(d), len(f.asked))
		}
	}
}

// TestDoStepsEverything: on the whole screen the window clicked takes the
// keys; the terminal and a password manager stay closed in a list too.
func TestDoStepsEverything(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s, d := everything(t, f)
	r := &reacting{d, func(string) {}}
	s.work.Desk, s.desk = r, r
	mustLook(t, s)
	clearActions(d)
	front := func(id string) func(string) {
		return func(what string) {
			if what == "click" {
				put(t, d, "front", id)
			}
		}
	}
	r.after = front("5") // the terminal was in front
	a := s.Call(ctx, "do_steps", steps(clickAt(400, 100, "the message box"), typing("hello Ada"), enter("message")))
	if want := "click 400 100 right=false double=false; type \"hello Ada\"; key enter"; a.Err || acts(d) != want || !strings.HasPrefix(a.Text, "All 3 steps were done. The screen") {
		t.Errorf("%q did %s", a.Text, acts(d))
	}
	// A click that brings another window than the one it hit.
	clearActions(d)
	r.after = front("7")
	if a := s.Call(ctx, "do_steps", steps(clickAt(400, 100, "the message box"), typing("rm x"))); acts(d) != "click 400 100 right=false double=false" || !strings.Contains(a.Text, "another window") {
		t.Errorf("%q did %s", a.Text, acts(d))
	}
	r.after = front("5")
	put(t, d, "front", "5")
	mustLook(t, s)
	for what, at := range map[string][2]int{"password manager": {900, 300}, "terminal": {50, 50}} {
		clearActions(d)
		a := s.Call(ctx, "do_steps", steps(clickAt(400, 100, "the box"), clickAt(at[0], at[1], "the list")))
		if acts(d) != "click 400 100 right=false double=false" || !strings.Contains(a.Text, what) || !strings.Contains(a.Text, "Steps done: 1 of 2") {
			t.Errorf("%s: %q did %s", what, a.Text, acts(d))
		}
	}
	// A window that runs commands: asked, the terminal in front.
	clearActions(d)
	mustLook(t, s)
	r.after = front("7")
	if a := s.Call(ctx, "do_steps", steps(clickAt(100, 600, "the editor"), typing("rm x"))); !a.Err || acts(d) != "" || !strings.Contains(a.Text, "said no") {
		t.Errorf("an editor: %q did %s", a.Text, acts(d))
	}
}

// TestYesIsNoHand: the Enter of a yes in the terminal is not the user's hands
// at work; one on the phone says nothing of who is at the computer.
func TestYesIsNoHand(t *testing.T) {
	for _, away := range []bool{false, true} {
		s, f, d, _ := inOne(t)
		s.HandsWait, f.away = 400*time.Millisecond, away
		f.answer = func(context.Context, Question) (int, error) {
			put(t, d, "idle", "0")
			return 0, nil
		}
		a := s.Call(context.Background(), "key", map[string]any{"key": "enter", "what": "the order", "effect": "final"})
		if a.Err != away || len(f.asked) != 1 || strings.Contains(acts(d), "key") == away {
			t.Errorf("on the phone %v: %q did %s", away, a.Text, acts(d))
		}
	}
}

// TestSettled (T214.1): the picture after a step is of the window at rest.
func TestSettled(t *testing.T) {
	ctx := context.Background()
	const settle = 300 * time.Millisecond
	// draw is a picture whose first n rows are black.
	draw := func(n int) desktop.Shot {
		d := &desktop.Fake{Dir: t.TempDir()}
		put(t, d, "windows.json", `[{"id":"5","app":"a","x":0,"y":0,"w":400,"h":1000}]`)
		put(t, d, "lines", strconv.Itoa(n))
		sh, err := d.Shot(ctx, "5")
		if err != nil {
			t.Fatal(err)
		}
		return sh
	}
	blank, some, full := draw(0), draw(10), draw(20)
	for _, c := range []struct {
		name     string
		at       func(d time.Duration) desktop.Shot
		want     desktop.Shot
		min, max time.Duration
	}{
		{"at once", func(time.Duration) desktop.Shot { return full }, full, settle / 2, settle - 1},
		{"nothing shows", func(time.Duration) desktop.Shot { return blank }, blank, settle, 2 * settle},
		{"late", func(d time.Duration) desktop.Shot {
			if d < settle/2 {
				return blank
			}
			return full
		}, full, settle / 2, 2 * settle},
		{"in two goes", func(d time.Duration) desktop.Shot {
			switch {
			case d < settle/2:
				return some
			case d < settle*5/6:
				return blank
			}
			return full
		}, full, settle * 5 / 6, 3 * settle},
	} {
		k := &Worker{Settle: settle, last: &blank}
		start := time.Now()
		sh, err := k.settled(ctx, func() (desktop.Shot, error) { return c.at(time.Since(start)), nil })
		if took := time.Since(start); err != nil || !alike(grey(sh.PNG), grey(c.want.PNG)) || took < c.min || took > c.max+settle {
			t.Errorf("%s: %v after %v", c.name, err, took)
		}
	}
	// Never at rest: it ends.
	k, n, start := &Worker{Settle: settle, last: &blank}, 0, time.Now()
	if _, err := k.settled(ctx, func() (desktop.Shot, error) { n++; return []desktop.Shot{some, full}[n%2], nil }); err != nil || time.Since(start) < 2*settle || time.Since(start) > 6*settle {
		t.Errorf("a film: %v after %v", err, time.Since(start))
	}
}

// A caret that blinks is no change, a word typed is.
func TestAlike(t *testing.T) {
	a, b := image.NewGray(image.Rect(0, 0, 1280, 720)), image.NewGray(image.Rect(0, 0, 1280, 720))
	for y := range 18 {
		b.Pix[1280*(100+y)+200], b.Pix[1280*(100+y)+201] = 255, 255
	}
	if !alike(a, b) {
		t.Error("a caret")
	}
	for x := range 60 {
		for y := range 10 {
			b.Pix[1280*(100+y)+300+x] = 255
		}
	}
	if alike(a, b) {
		t.Error("a word")
	}
	if alike(a, nil) || alike(a, image.NewGray(image.Rect(0, 0, 1280, 700))) {
		t.Error("another size")
	}
}

// A refusal with a picture is no error to the CLI, which could drop the
// picture.
func TestRefusalWithPicture(t *testing.T) {
	s, _, d, _ := inOne(t)
	put(t, d, "windows.json", `[{"id":"5","app":"chrome","title":"Mail","x":300,"y":50,"w":2560,"h":1440}]`)
	m := message{Params: json.RawMessage(`{"name":"click","arguments":{"x":10,"y":10,"what":"the box","effect":"none"}}`)}
	res, _ := s.call(context.Background(), m)
	b, _ := json.Marshal(res)
	if !strings.Contains(string(b), "moved") || !strings.Contains(string(b), `"isError":false`) || !strings.Contains(string(b), `"type":"image"`) {
		t.Errorf("%.300s", b)
	}
}

// TestListThenLook (T215.2): in Claude Code's Manual the terminal is in front
// again after a list, and after a picture that follows it.
func TestListThenLook(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	f.manual = true
	s, d := everything(t, f)
	put(t, d, "front", "5")
	mustLook(t, s)
	put(t, d, "front", "9")
	if a := s.Call(ctx, "do_steps", steps(clickAt(400, 100, "the box"), enter("none"))); a.Err {
		t.Fatal(a.Text)
	}
	for _, after := range []string{"the list", "a picture"} {
		if id, _ := d.Front(ctx); id != "9" || s.work.Keep {
			t.Errorf("after %s: %s is in front, kept %v", after, id, s.work.Keep)
		}
		mustLook(t, s)
	}
}

// TestCovered (T215.3): with one window chosen, a click does not go to
// another that lies over its point; keys do not mind.
func TestCovered(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		over string
		want string // in the refusal; "" the click is done
	}{
		"the terminal, on top":           {`{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600,"over":true}`, "imux"},
		"the terminal, in order":         {`{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600}`, "imux"},
		"the terminal, elsewhere":        {`{"id":"9","app":"term","title":"imux","x":900,"y":0,"w":800,"h":600,"over":true}`, ""},
		"the terminal, the same app's":   {`{"id":"9","app":"chrome","title":"imux","x":0,"y":0,"w":800,"h":600,"over":true}`, "imux"},
		"another terminal":               {`{"id":"8","app":"iTerm2","title":"sh","x":0,"y":0,"w":800,"h":600,"over":true}`, "iTerm2"},
		"a password manager":             {`{"id":"8","app":"1Password","title":"Vault","x":0,"y":0,"w":800,"h":600,"over":true}`, "1Password"},
		"another program's window":       {`{"id":"8","app":"Zoom","title":"Join","x":0,"y":0,"w":800,"h":600}`, "Zoom"},
		"its own list":                   {`{"id":"8","app":"chrome","title":"","x":120,"y":80,"w":685,"h":458}`, "of its own"},
		"its own menu":                   {`{"id":"8","app":"chrome","title":"","x":120,"y":80,"w":300,"h":458,"over":true}`, ""},
		"its own bubble":                 {`{"id":"8","app":"chrome","title":"","x":120,"y":80,"w":400,"h":84}`, ""},
		"see-through, over the screen":   {`{"id":"8","app":"Dock","title":"","x":0,"y":0,"w":1200,"h":800,"over":true}`, ""},
		"something under the terminal's": {`{"id":"8","app":"Dock","title":"","x":0,"y":0,"w":1200,"h":800,"over":true},{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600,"over":true}`, "imux"},
	} {
		for _, tool := range []string{"click", "scroll"} {
			s, _, d, _ := inOne(t)
			over := &covered{Fake: d}
			if err := json.Unmarshal([]byte("["+c.over+"]"), &over.over); err != nil {
				t.Fatal(err)
			}
			s.work.Desk = over
			a := s.Call(ctx, tool, map[string]any{"x": 50.0, "y": 50.0, "what": "the list", "effect": "none", "direction": "down"})
			if c.want == "" && (a.Err || acts(d) == "") {
				t.Errorf("%s, %s: %q, did %q", name, tool, a.Text, acts(d))
			}
			if c.want != "" && (!a.Err || !strings.Contains(a.Text, c.want) || !strings.Contains(a.Text, "nothing was done") || acts(d) != "") {
				t.Errorf("%s, %s: %q, did %q", name, tool, a.Text, acts(d))
			}
			if a := s.Call(ctx, "key", map[string]any{"key": "escape", "what": "the list", "effect": "none"}); a.Err {
				t.Errorf("%s: a key: %q", name, a.Text)
			}
		}
	}
	// A system that does not tell what lies on top (X11 without xprop).
	s, _, d, _ := inOne(t)
	s.work.Desk = &covered{Fake: d, err: errors.New("not told")}
	if a := s.Call(ctx, "click", map[string]any{"x": 50.0, "y": 50.0, "what": "the list", "effect": "none"}); a.Err || acts(d) == "" {
		t.Errorf("the order is not told: %q", a.Text)
	}
}
