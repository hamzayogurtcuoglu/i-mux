package commander

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

const chatWindows = `[{"id":"9","app":"Terminal","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":320,"h":180},{"id":"6","app":"Notes","title":"todo","x":0,"y":0,"w":300,"h":200}]`

// fakeWaker is the Commander's own pane.
type fakeWaker struct {
	mu    sync.Mutex
	busy  bool
	works bool // a wake makes it busy
	name  string
	woken []string
}

func (w *fakeWaker) Ready(context.Context) bool { w.mu.Lock(); defer w.mu.Unlock(); return !w.busy }
func (w *fakeWaker) Wake(_ context.Context, text string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.woken = append(w.woken, text)
	w.busy = w.busy || w.works
	return nil
}

func (w *fakeWaker) SetWatch(_ context.Context, name string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.name = name
	return nil
}

func (w *fakeWaker) Watching(context.Context) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.name != ""
}
func (w *fakeWaker) set(busy bool) { w.mu.Lock(); w.busy = busy; w.mu.Unlock() }
func (w *fakeWaker) lines() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.woken...)
}

// watched is a server that watches the chat's window, two lines in it.
func watched(t *testing.T) (*Server, *fakeWaker, *fake, *desktop.Fake) {
	t.Helper()
	i18n.SetLocale("en")
	f := newFake()
	f.answer = pickThen(0, yes)
	s := server(f)
	d := windows(t, s, chatWindows)
	w := &fakeWaker{}
	s.Waker, s.Look, s.HandsWait = w, 10*time.Millisecond, 60*time.Millisecond
	t.Cleanup(s.close)
	put(t, d, "lines", "2")
	ctx := context.Background()
	for _, tool := range []string{"choose_window", "screenshot"} {
		if a := s.Call(ctx, tool, nil); a.Err {
			t.Fatal(a.Text)
		}
	}
	if a := s.Call(ctx, "watch_window", part); a.Err || !strings.Contains(a.Text, "chrome") || w.name != "chrome" {
		t.Fatalf("watch_window: %q, marked %q", a.Text, w.name)
	}
	return s, w, f, d
}

var part = map[string]any{"x": 0.0, "y": 0.0, "width": 300.0, "height": 160.0}

// put writes a file of the fake desktop, whole at once: it is being read.
func put(t *testing.T, d *desktop.Fake, name, s string) {
	t.Helper()
	tmp := filepath.Join(d.Dir, name+".tmp")
	if err := os.WriteFile(tmp, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ { // Windows does not replace a file while it is read
		err := os.Rename(tmp, filepath.Join(d.Dir, name))
		if err == nil {
			return
		}
		if i == 100 {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// wakes waits for n wakes, and a while longer for one too many.
func wakes(t *testing.T, w *fakeWaker, n int) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); len(w.lines()) < n && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	if got := w.lines(); len(got) != n {
		t.Fatalf("woken %d times, want %d: %q", len(got), n, got)
	}
}

// TestWatchWakes (T201.1): a new message wakes the Commander once; what it
// was shown does not; one that comes while it works does after.
func TestWatchWakes(t *testing.T) {
	s, w, _, d := watched(t)
	ctx := context.Background()
	wakes(t, w, 0)
	put(t, d, "lines", "3")
	wakes(t, w, 1)
	if l := w.lines()[0]; !strings.HasPrefix(l, "[i-mux] ") || !strings.Contains(l, "chrome") {
		t.Errorf("the line %q", l)
	}
	// It looks, answers (a line of its own) and sees that.
	w.set(true)
	s.Call(ctx, "screenshot", nil)
	put(t, d, "lines", "4")
	s.Call(ctx, "type", map[string]any{"text": "hi", "what": "the message box", "effect": "none"})
	w.set(false)
	wakes(t, w, 1)
	// One more comes while it works, after its last picture.
	w.set(true)
	put(t, d, "lines", "5")
	wakes(t, w, 1)
	w.set(false)
	wakes(t, w, 2)
	if a := s.Call(ctx, "stop_watching", nil); a.Err || w.name != "" {
		t.Errorf("stop: %q, marked %q", a.Text, w.name)
	}
	put(t, d, "lines", "6")
	wakes(t, w, 2)
	if a := s.Call(ctx, "stop_watching", nil); a.Err || !strings.Contains(a.Text, "No window") {
		t.Errorf("a second stop: %q", a.Text)
	}
}

// TestWatchEnds (D227): by the menu quietly; by itself with a line; with
// another window chosen.
func TestWatchEnds(t *testing.T) {
	ended := func(t *testing.T, s *Server) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); s.eye.Load() != nil; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("still watching")
			}
		}
	}
	t.Run("menu", func(t *testing.T) {
		s, w, _, _ := watched(t)
		_ = w.SetWatch(context.Background(), "")
		ended(t, s)
		wakes(t, w, 0)
	})
	t.Run("closed", func(t *testing.T) {
		s, w, _, d := watched(t)
		put(t, d, "windows.json", strings.Replace(chatWindows, `"id":"5"`, `"id":"55"`, 1))
		ended(t, s)
		wakes(t, w, 1)
		if l := w.lines()[0]; !strings.Contains(l, "closed") || w.name != "" {
			t.Errorf("%q, marked %q", l, w.name)
		}
	})
	t.Run("too many", func(t *testing.T) {
		s, w, _, d := watched(t)
		k := s.eye.Load()
		s.unwatch()
		for range maxWakes {
			k.wakes = append(k.wakes, time.Now())
		}
		ctx, stop := context.WithCancel(context.Background())
		k.stop, k.done = stop, make(chan struct{})
		_ = w.SetWatch(ctx, "chrome")
		s.eye.Store(k)
		go s.keepWatch(ctx, k)
		put(t, d, "lines", "3")
		ended(t, s)
		wakes(t, w, 1)
		if l := w.lines()[0]; !strings.Contains(l, "30 times") {
			t.Errorf("%q", l)
		}
	})
	t.Run("another window", func(t *testing.T) {
		s, w, f, _ := watched(t)
		f.answer = pickThen(1, yes)
		if a := s.Call(context.Background(), "choose_window", nil); a.Err || !strings.Contains(a.Text, "chrome is not watched any more") || w.name != "" {
			t.Errorf("%q, marked %q", a.Text, w.name)
		}
	})
	t.Run("away", func(t *testing.T) { // minimized: no picture, no end
		s, w, _, d := watched(t)
		put(t, d, "windows.json", strings.Replace(chatWindows, `"id":"5",`, `"id":"5","away":true,`, 1))
		put(t, d, "lines", "3")
		wakes(t, w, 0)
		if s.eye.Load() == nil {
			t.Error("ended")
		}
		put(t, d, "windows.json", chatWindows)
		wakes(t, w, 1)
	})
}

// TestWatchRefuses: a watch needs a window, a picture and a part of it.
func TestWatchRefuses(t *testing.T) {
	i18n.SetLocale("en")
	ctx := context.Background()
	f := newFake()
	f.answer = pickThen(0, yes)
	s := server(f)
	windows(t, s, chatWindows)
	s.Waker, s.Look = &fakeWaker{}, time.Hour
	t.Cleanup(s.close)
	refuse := func(why string, args map[string]any) {
		t.Helper()
		if a := s.Call(ctx, "watch_window", args); !a.Err || !strings.Contains(a.Text, why) || s.eye.Load() != nil {
			t.Errorf("%v: %q, want %q", args, a.Text, why)
		}
	}
	refuse("choose_window", part)
	s.Call(ctx, "choose_window", nil)
	refuse("screenshot", part)
	s.Call(ctx, "screenshot", nil)
	for _, p := range []map[string]any{
		{}, {"x": 0.0, "y": 0.0, "width": 10.0, "height": 700.0}, {"x": 300.0, "y": 0.0, "width": 50.0, "height": 100.0}, {"x": -1.0, "y": 0.0, "width": 50.0, "height": 50.0},
	} {
		refuse("inside the latest picture", p)
	}
	for _, h := range []float64{0, 25} {
		refuse("hours", map[string]any{"x": 0.0, "y": 0.0, "width": 100.0, "height": 100.0, "hours": h})
	}
	// A CLI that does not ask: i-mux does.
	f.each, f.asked = true, nil
	f.answer = func(context.Context, Question) (int, error) { return -1, nil }
	refuse("said no", part)
	if len(f.asked) != 1 {
		t.Errorf("asked %+v", f.asked)
	}
}

// TestWatchHands (T201.2): with a watch on, a step waits for the user's
// hands; given up, the Commander is woken once they rest. Without a watch it
// waits in Auto only, where the window stays in front (D232).
func TestWatchHands(t *testing.T) {
	s, w, f, d := watched(t)
	ctx := context.Background()
	step := map[string]any{"text": "hi", "what": "the message box", "effect": "none"}
	put(t, d, "idle", "0.5")
	if a := s.Call(ctx, "type", step); !a.Err || !strings.Contains(a.Text, "using the computer") || strings.Contains(did(d), "type") || strings.Contains(did(d), "focus") {
		t.Fatalf("over the user's hands: %q\n%s", a.Text, did(d))
	}
	wakes(t, w, 0)
	put(t, d, "idle", "10")
	wakes(t, w, 1)
	if a := s.Call(ctx, "type", step); a.Err || !strings.Contains(did(d), "type") {
		t.Errorf("at rest: %q", a.Text)
	}
	// The step itself was input too: the next one does not wait for it.
	put(t, d, "idle", "0.2")
	if a := s.Call(ctx, "type", step); a.Err {
		t.Errorf("after its own step: %q", a.Text)
	}
	s.unwatch()
	time.Sleep(600 * time.Millisecond) // the idle time is newer than the step's end now
	put(t, d, "idle", "0")
	if a := s.Call(ctx, "type", step); !a.Err || !strings.Contains(a.Text, "Stop here") {
		t.Errorf("no watch, Auto: %q", a.Text)
	}
	f.manual = true
	if a := s.Call(ctx, "type", step); a.Err {
		t.Errorf("no watch, Manual: %q", a.Text)
	}
}

// TestWatchGivesBack (D232): once the Commander has answered, the window the
// user was in is in front again, unless they are at work or went elsewhere.
func TestWatchGivesBack(t *testing.T) {
	for _, c := range []struct {
		name, front, idle string // as the turn ends
		back              bool
	}{
		{"answered", "", "", true},
		{"the user's hands", "", "0", false},
		{"another window", "9", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, w, _, d := watched(t)
			w.mu.Lock()
			w.works = true
			w.mu.Unlock()
			put(t, d, "front", "6")
			put(t, d, "lines", "3")
			wakes(t, w, 1)
			ctx := context.Background()
			for range 2 {
				if a := s.Call(ctx, "type", map[string]any{"text": "hi", "what": "the message box", "effect": "none"}); a.Err {
					t.Fatal(a.Text)
				}
			}
			if n := strings.Count(did(d), "focus"); n != 1 || !strings.Contains(did(d), "focus 5\n") {
				t.Errorf("two steps:\n%s", did(d))
			}
			clearActions(d)
			if c.front != "" {
				put(t, d, "front", c.front)
			}
			if c.idle != "" {
				time.Sleep(600 * time.Millisecond) // newer than the last step
				put(t, d, "idle", c.idle)
			}
			w.set(false)
			time.Sleep(150 * time.Millisecond)
			if got := strings.Contains(did(d), "focus 6\n"); got != c.back {
				t.Errorf("given back %v, want %v:\n%s", got, c.back, did(d))
			}
		})
	}
}

func TestChanged(t *testing.T) {
	d := &desktop.Fake{Dir: t.TempDir()}
	put(t, d, "windows.json", chatWindows)
	pic := func(lines string, p [4]float64) desktop.Shot {
		put(t, d, "lines", lines)
		sh, err := d.Shot(context.Background(), "5")
		if err != nil {
			t.Fatal(err)
		}
		return sh
	}
	all := [4]float64{0, 0, 1, 1}
	a, _ := cut(pic("2", all).PNG, all)
	b, _ := cut(pic("3", all).PNG, all)
	small, _ := cut(pic("2", all).PNG, all)
	for i := range 200 { // a clock: a few points
		small.Pix[i] = 255 - small.Pix[i]
	}
	if changed(a, a) || !changed(a, b) || changed(a, small) || !changed(a, nil) {
		t.Errorf("same %v, a line %v, a clock %v", changed(a, a), changed(a, b), changed(a, small))
	}
	none, _ := cut(pic("0", all).PNG, [4]float64{0.5, 0.5, 0.4, 0.4})
	if !blank(none) || blank(a) {
		t.Error("blank")
	}
	half, err := cut(pic("2", all).PNG, [4]float64{0.5, 0, 0.5, 0.5})
	if err != nil || half.Rect.Dx() != a.Rect.Dx()/2 || half.Rect.Dy() != a.Rect.Dy()/2 {
		t.Errorf("half %v of %v, %v", half.Rect, a.Rect, err)
	}
}
