package commander

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// desk is a fake desktop with the chosen window 5 and the terminal 9.
func desk(t *testing.T) (*Worker, *desktop.Fake) {
	t.Helper()
	d := &desktop.Fake{Dir: t.TempDir()}
	ws := `[{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":2560,"h":1440}]`
	if err := os.WriteFile(filepath.Join(d.Dir, "windows.json"), []byte(ws), 0o600); err != nil {
		t.Fatal(err)
	}
	wins, _ := d.Windows(context.Background())
	return &Worker{Desk: d, Win: wins[1], Home: "9"}, d
}

func did(d *desktop.Fake) string {
	b, _ := os.ReadFile(filepath.Join(d.Dir, "actions.log"))
	return string(b)
}

func clearActions(d *desktop.Fake) { _ = os.Remove(filepath.Join(d.Dir, "actions.log")) }

func TestWorkerCheck(t *testing.T) {
	k, _ := desk(t)
	if _, err := k.Check("click", map[string]any{"x": 1.0, "y": 1.0, "what": "OK"}); err == nil {
		t.Error("a click before any picture")
	}
	if s, err := k.Check("screenshot", nil); err != nil || !s.Look() {
		t.Fatalf("screenshot: %v", err)
	}
	k.Do(context.Background(), Step{Tool: "screenshot"}) // 1280x720
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"click", map[string]any{"x": 1.0, "y": 1.0}},
		{"click", map[string]any{"x": 1.0, "y": 1.0, "what": "  "}},
		{"click", map[string]any{"x": 1280.0, "y": 1.0, "what": "edge"}},
		{"click", map[string]any{"x": -1.0, "y": 1.0, "what": "edge"}},
		{"click", map[string]any{"x": "1", "y": 1.0, "what": "edge"}},
		{"scroll", map[string]any{"x": 1.0, "y": 1.0, "what": "list", "direction": "left"}},
		{"scroll", map[string]any{"x": 1.0, "y": 1.0, "what": "list", "direction": "up", "amount": 11.0}},
		{"type", map[string]any{"text": " \x1b ", "what": "box"}},
		{"type", map[string]any{"text": strings.Repeat("a", MaxType+1), "what": "box"}},
		{"key", map[string]any{"key": "win+r", "what": "run"}},
		{"key", map[string]any{"key": "ctrl+alt+delete", "what": "x"}},
		{"key", map[string]any{"key": "q", "what": "x"}},
		{"drag", map[string]any{"what": "x"}},
	} {
		if s, err := k.Check(c.tool, c.args); err == nil {
			t.Errorf("%s %v passed as %+v", c.tool, c.args, s)
		}
	}
	s, err := k.Check("click", map[string]any{"x": 10.0, "y": 20.0, "what": "Send\x1b[2J", "button": "right", "double": true})
	if err != nil || s.X != 10 || s.Y != 20 || !s.Right || !s.Double || strings.Contains(s.What, "\x1b") {
		t.Errorf("click %+v %v", s, err)
	}
	s, err = k.Check("scroll", map[string]any{"x": 10.0, "y": 20.0, "what": "list", "direction": "up"})
	if err != nil || s.N != -3 {
		t.Errorf("scroll %+v %v", s, err)
	}
	s, err = k.Check("type", map[string]any{"text": "hi\tthere\nok", "what": "box"})
	if err != nil || s.Text != "hi there\nok" {
		t.Errorf("type %q %v", s.Text, err)
	}
	s, err = k.Check("key", map[string]any{"key": "Ctrl+L", "what": "address bar"})
	if err != nil || s.Combo.String() != "ctrl+l" {
		t.Errorf("key %v %v", s.Combo, err)
	}
}

// TestWorkerDo: an approved step acts in the chosen window only, at the
// point of the picture, and gives the terminal its front back.
func TestWorkerDo(t *testing.T) {
	k, d := desk(t)
	ctx := context.Background()
	a := k.Do(ctx, Step{Tool: "screenshot"})
	if a.Err || len(a.PNG) == 0 || !strings.Contains(a.Text, "1280x720") || did(d) != "shot 5\n" {
		t.Fatalf("screenshot %+v %q", a, did(d))
	}
	clearActions(d)
	a = k.Do(ctx, Step{Tool: "click", What: "OK", X: 640, Y: 360})
	if a.Err || len(a.PNG) == 0 || !strings.HasPrefix(a.Text, "Done.") {
		t.Errorf("click %+v", a)
	}
	// The picture is half size: its 640,360 is the screen's 100+1280, 50+720.
	if want := "focus 5\nshot 5\nclick 1380 770 right=false double=false\nshot 5\nfocus 9\n"; did(d) != want {
		t.Errorf("click did\n%s\nwant\n%s", did(d), want)
	}
	clearActions(d)
	k.Do(ctx, Step{Tool: "type", What: "box", Text: "hi"})
	k.Do(ctx, Step{Tool: "key", What: "box", Combo: desktop.Combo{Mods: []string{"ctrl"}, Key: "s"}})
	k.Do(ctx, Step{Tool: "scroll", What: "list", X: 0, Y: 0, N: -2})
	if want := "focus 5\ntype \"hi\"\nshot 5\nfocus 9\nfocus 5\nkey ctrl+s\nshot 5\nfocus 9\nfocus 5\nshot 5\nscroll 100 50 -2\nshot 5\nfocus 9\n"; did(d) != want {
		t.Errorf("steps did\n%s\nwant\n%s", did(d), want)
	}
	if k.steps != 4 {
		t.Errorf("steps %d", k.steps)
	}

	// Another window keeps the front: nothing is done.
	clearActions(d)
	_ = os.WriteFile(filepath.Join(d.Dir, "front"), []byte("9"), 0o600)
	_ = os.WriteFile(filepath.Join(d.Dir, "front.locked"), nil, 0o600)
	a = k.Do(ctx, Step{Tool: "type", What: "box", Text: "secret"})
	if !a.Err || strings.Contains(did(d), "type") || !strings.Contains(a.Text, "nothing was done") {
		t.Errorf("locked front: %+v\n%s", a, did(d))
	}
	_ = os.Remove(filepath.Join(d.Dir, "front.locked"))

	// The window moved since the picture: nothing is done, a new picture.
	clearActions(d)
	ws := `[{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"Mail","x":300,"y":50,"w":2560,"h":1440}]`
	_ = os.WriteFile(filepath.Join(d.Dir, "windows.json"), []byte(ws), 0o600)
	a = k.Do(ctx, Step{Tool: "click", What: "OK", X: 10, Y: 10})
	if !a.Err || len(a.PNG) == 0 || strings.Contains(did(d), "click") || !strings.Contains(a.Text, "moved") {
		t.Errorf("moved: %+v\n%s", a, did(d))
	}
	// The next click goes by the new picture.
	clearActions(d)
	k.Do(ctx, Step{Tool: "click", What: "OK", X: 10, Y: 10})
	if !strings.Contains(did(d), "click 320 70 ") {
		t.Errorf("after the move:\n%s", did(d))
	}

	// No terminal to come back to: the window stays in front.
	clearActions(d)
	k.Home = "0"
	k.Do(ctx, Step{Tool: "key", What: "x", Combo: desktop.Combo{Key: "enter"}})
	if strings.Contains(did(d), "focus 0") {
		t.Errorf("focused 0:\n%s", did(d))
	}
}

// TestWorkerAway: a window that is not on screen comes to the front for its
// picture and the terminal comes back; nothing is pressed for it.
func TestWorkerAway(t *testing.T) {
	k, d := desk(t)
	ctx := context.Background()
	ws := `[{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":2560,"h":1440,"away":true}]`
	_ = os.WriteFile(filepath.Join(d.Dir, "windows.json"), []byte(ws), 0o600)
	a := k.Do(ctx, Step{Tool: "screenshot"})
	if want := "focus 5\nshot 5\nfocus 9\n"; a.Err || len(a.PNG) == 0 || did(d) != want {
		t.Errorf("look %+v did\n%s\nwant\n%s", a, did(d), want)
	}
	if k.steps != 0 {
		t.Errorf("a look counted as %d steps", k.steps)
	}
	// It does not come to the front: no picture of anything else.
	clearActions(d)
	_ = os.WriteFile(filepath.Join(d.Dir, "front.locked"), nil, 0o600)
	a = k.Do(ctx, Step{Tool: "screenshot"})
	if !a.Err || a.PNG != nil || strings.Contains(did(d), "shot") {
		t.Errorf("locked front: %+v\n%s", a, did(d))
	}
}

// TestTypeEnter: a line break at the end of the text is the Enter that
// sends it; blanks around the text go.
func TestTypeEnter(t *testing.T) {
	k, _ := desk(t)
	for text, want := range map[string]string{"hi": "hi", "hi\n": "hi\n", " hi \r\n": "hi\n", "a\nb\n\n": "a\nb\n"} {
		if s, err := k.Check("type", map[string]any{"text": text, "what": "the box"}); err != nil || s.Text != want {
			t.Errorf("%q: %q, %v; want %q", text, s.Text, err, want)
		}
	}
	if _, err := k.Check("type", map[string]any{"text": " \n", "what": "the box"}); err == nil {
		t.Error("an empty text")
	}
}

func TestDescribeStep(t *testing.T) {
	i18n.SetLocale("en")
	for _, c := range []struct {
		s    Step
		want string
	}{
		{Step{Tool: "click", What: "OK", X: 1, Y: 2}, "OK"},
		{Step{Tool: "click", What: "OK", Right: true}, "OK"},
		{Step{Tool: "scroll", What: "list", N: -2}, "list"},
		{Step{Tool: "key", What: "bar", Combo: desktop.Combo{Key: "enter"}}, "enter"},
		{Step{Tool: "type", What: "box", Text: "line1\nline2"}, `\n`},
	} {
		if got := describeStep(c.s); !strings.Contains(got, c.want) {
			t.Errorf("describeStep(%+v) = %q", c.s, got)
		}
	}
	i18n.SetLocale("tr")
	defer i18n.SetLocale("en")
	if describeStep(Step{Tool: "click", What: "OK"}) == "" {
		t.Error("tr")
	}
}

// TestAskModeComputer (D225): i-mux asks once before a step of a CLI that
// does not, with Auto to choose, and a final one without it.
func TestAskModeComputer(t *testing.T) {
	i18n.SetLocale("en")
	ctx := context.Background()
	k, d := desk(t)
	f := newFake()
	s := server(f)
	s.work, s.desk, f.each = k, d, true
	s.Call(ctx, "screenshot", nil)
	if len(f.asked) != 0 {
		t.Fatalf("a picture was asked: %+v", f.asked)
	}
	field := map[string]any{"text": "hi", "what": "the To field", "effect": "none"}
	if a := s.Call(ctx, "type", field); !a.Err || strings.Contains(did(d), "type") || len(f.asked) != 1 || len(f.asked[0].Choices) != 2 {
		t.Errorf("no: %q asked %+v\n%s", a.Text, f.asked, did(d))
	}
	f.answer = yes
	k.steps = MaxSteps // each is asked: no count to ask about
	if a := s.Call(ctx, "type", field); a.Err || !strings.Contains(did(d), "type") || len(f.asked) != 2 || len(f.asked[1].Choices) != 2 {
		t.Errorf("yes: %q asked %+v", a.Text, f.asked)
	}
	if a := s.Call(ctx, "key", map[string]any{"key": "enter", "what": "pay", "effect": "final"}); a.Err || len(f.asked) != 3 || len(f.asked[2].Choices) != 1 {
		t.Errorf("final: %q asked %+v", a.Text, f.asked)
	}
	message := map[string]any{"key": "enter", "what": "send the mail", "effect": "message"}
	if a := s.Call(ctx, "key", message); a.Err || len(f.asked) != 4 || len(f.asked[3].Choices) != 2 { // Auto covers it
		t.Errorf("message: %q asked %+v", a.Text, f.asked)
	}
	f.answer = func(context.Context, Question) (int, error) { return 1, nil }
	s.Call(ctx, "key", message)
	for range 2 {
		s.Call(ctx, "type", field)
		s.Call(ctx, "key", message)
	}
	if len(f.asked) != 5 || f.each {
		t.Errorf("Auto: asked %d times", len(f.asked))
	}
}

// TestWindowStaysInFront (D232): in Auto the chosen window comes to the front
// once and stays; the terminal comes back to ask, and after each step in
// Manual; the user's hands stop it.
func TestWindowStaysInFront(t *testing.T) {
	i18n.SetLocale("en")
	ctx := context.Background()
	k, d := desk(t)
	f := newFake()
	s := server(f)
	s.work, s.desk, s.HandsWait = k, d, 50*time.Millisecond
	mustLook(t, s)
	clearActions(d)
	field := map[string]any{"text": "hi", "what": "the To field", "effect": "none"}
	three := func() string {
		t.Helper()
		for range 3 {
			if a := s.Call(ctx, "type", field); a.Err {
				t.Fatal(a.Text)
			}
		}
		return strings.Join(strings.Fields(strings.ReplaceAll(did(d), "type \"hi\"\nshot 5\n", "T ")), " ")
	}
	if got := three(); got != "focus 5 T T T" {
		t.Errorf("Auto: %s", got)
	}
	clearActions(d)
	f.answer = func(context.Context, Question) (int, error) {
		if did(d) != "focus 9\n" {
			t.Errorf("asked behind the window:\n%s", did(d))
		}
		return 0, nil
	}
	if a := s.Call(ctx, "key", map[string]any{"key": "enter", "what": "pay", "effect": "final"}); a.Err || len(f.asked) != 1 || !strings.HasSuffix(did(d), "focus 5\nkey enter\nshot 5\n") {
		t.Errorf("a purchase: %q, asked %d\n%s", a.Text, len(f.asked), did(d))
	}

	clearActions(d)
	long := time.Now().Add(-time.Minute)
	s.acted.Store(&long)
	put(t, d, "idle", "1")
	if a := s.Call(ctx, "type", field); !a.Err || !strings.Contains(a.Text, "the user is using the computer") || did(d) != "" {
		t.Errorf("over the user's hands: %q\n%s", a.Text, did(d))
	}

	f.manual = true
	put(t, d, "front", "9")
	if got := three(); got != "focus 5 T focus 9 focus 5 T focus 9 focus 5 T focus 9" {
		t.Errorf("Manual: %s", got)
	}
}

// TestLockedScreen (D230): with the screen locked no window is offered, no
// step asked and nothing pressed, also when it locks while the user is
// asked; the model is told so, and not of windows in front.
func TestLockedScreen(t *testing.T) {
	ctx := context.Background()
	k, d := desk(t)
	f := newFake()
	s := server(f)
	s.work, s.desk, f.each, f.answer = k, d, true, yes
	if a := s.Call(ctx, "screenshot", nil); a.Err {
		t.Fatal(a.Text)
	}
	lock := filepath.Join(d.Dir, "locked")
	set := func(on bool) {
		t.Helper()
		_ = os.Remove(lock)
		if on {
			if err := os.WriteFile(lock, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(what string, a Answer, asked int) {
		t.Helper()
		if !a.Err || !strings.Contains(a.Text, "screen is locked") || strings.Contains(a.Text, "Another window") || a.PNG != nil {
			t.Errorf("%s: %+v", what, a)
		}
		if got := did(d); strings.Contains(got, "type") || strings.Contains(got, "click") || strings.Contains(got, "focus 5") || strings.Contains(got, "shot") {
			t.Errorf("%s did\n%s", what, got)
		}
		if len(f.asked) != asked {
			t.Errorf("%s: asked %d times, want %d", what, len(f.asked), asked)
		}
	}
	field := map[string]any{"text": "hi", "what": "the message box", "effect": "none"}
	set(true)
	clearActions(d)
	check("choose_window", s.Call(ctx, "choose_window", nil), 0)
	check("screenshot", s.Call(ctx, "screenshot", nil), 0)
	check("type", s.Call(ctx, "type", field), 0)
	set(false)
	f.answer = func(context.Context, Question) (int, error) { set(true); return 0, nil }
	check("locked while asked", s.Call(ctx, "type", field), 1)
	set(false)
	f.answer = yes
	if a := s.Call(ctx, "type", field); a.Err || !strings.Contains(did(d), "type") {
		t.Errorf("unlocked: %+v", a)
	}
}
