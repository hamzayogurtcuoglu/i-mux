package peerview

import (
	"context"
	"encoding/base64"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
)

// fakeWin is the other computer: a stream that says hello, then the
// window's output once it is opened.
type fakeWin struct {
	mu      sync.Mutex
	term    bool
	opened  []string
	typed   []byte
	sizes   []string
	closed  bool
	msgs    chan peer.Message
	streams int
}

func newFakeWin(term bool) *fakeWin { return &fakeWin{term: term, msgs: make(chan peer.Message, 16)} }

func (f *fakeWin) Events(ctx context.Context, stream string, fn func(peer.Message)) error {
	f.mu.Lock()
	f.streams++
	f.mu.Unlock()
	fn(peer.Message{T: "hello", Term: f.term})
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-f.msgs:
			fn(m)
		}
	}
}

func (f *fakeWin) TermOpen(_ context.Context, stream, session, pane string, cols, rows int) error {
	f.mu.Lock()
	f.opened = append(f.opened, strings.Join([]string{session, pane, itoa(cols), itoa(rows)}, "|"))
	f.mu.Unlock()
	f.msgs <- peer.Message{T: "term", B: base64.StdEncoding.EncodeToString([]byte("\x1b]52;c;eA==\x07window \x1b[32mgreen"))}
	return nil
}

func (f *fakeWin) TermInput(_ context.Context, _ string, b []byte) error {
	f.mu.Lock()
	f.typed = append(f.typed, b...)
	f.mu.Unlock()
	return nil
}

func (f *fakeWin) TermSize(_ context.Context, _ string, cols, rows int) error {
	f.mu.Lock()
	f.sizes = append(f.sizes, itoa(cols)+"x"+itoa(rows))
	f.mu.Unlock()
	return nil
}

func (f *fakeWin) TermClose(context.Context, string) error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// fakeTerm is the tab's terminal: what is typed comes from keys.
type fakeTerm struct {
	mu         sync.Mutex
	out        strings.Builder
	keys       chan []byte
	cols, rows int
}

func (t *fakeTerm) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.out.Write(b)
}

func (t *fakeTerm) Read(d time.Duration) ([]byte, error) {
	select {
	case b := <-t.keys:
		return b, nil
	case <-time.After(d):
		return nil, nil
	}
}

func (t *fakeTerm) Size() (int, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cols, t.rows
}

func (t *fakeTerm) shown() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.out.String()
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("no %s", what)
}

// TestRunWindow (D168): the window opens at the tab's size with its pane,
// its output reaches the terminal filtered, typing and sizes go there, and
// its detaching there closes the tab, giving the terminal back.
func TestRunWindow(t *testing.T) {
	c := newFakeWin(true)
	term := &fakeTerm{keys: make(chan []byte, 8), cols: 120, rows: 40}
	resized := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- RunWindow(context.Background(), Window{Name: "home", Label: "api", Session: "api-1", Pane: "%5"}, c, term, resized)
	}()
	waitFor(t, "window output", func() bool { return strings.Contains(term.shown(), "window \x1b[32mgreen") })
	if strings.Contains(term.shown(), "52;") {
		t.Errorf("the clipboard sequence reached the terminal: %q", term.shown())
	}
	c.mu.Lock()
	if len(c.opened) != 1 || c.opened[0] != "api-1|%5|120|40" {
		t.Errorf("opened %v", c.opened)
	}
	c.mu.Unlock()
	term.keys <- []byte("ls")
	term.keys <- []byte("\r\x1b[<0;10;5M")
	waitFor(t, "typing sent", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return string(c.typed) == "ls\r\x1b[<0;10;5M"
	})
	term.mu.Lock()
	term.cols, term.rows = 90, 30
	term.mu.Unlock()
	resized <- struct{}{}
	waitFor(t, "the new size", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return len(c.sizes) == 1 && c.sizes[0] == "90x30"
	})
	c.msgs <- peer.Message{T: "term-end", Reason: "detached"}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a detached window did not close the tab")
	}
	if !strings.HasSuffix(term.shown(), Reset) {
		t.Error("the terminal was not given back")
	}
	c.mu.Lock()
	if !c.closed {
		t.Error("the window was not closed there")
	}
	c.mu.Unlock()
}

// TestRunWindowOlder (D168): a computer whose hello does not say term says
// so; a key closes the tab; nothing is opened or typed.
func TestRunWindowOlder(t *testing.T) {
	c := newFakeWin(false)
	term := &fakeTerm{keys: make(chan []byte, 8), cols: 80, rows: 24}
	done := make(chan error, 1)
	go func() { done <- RunWindow(context.Background(), Window{Name: "home", Session: "api-1"}, c, term, nil) }()
	waitFor(t, "the notice", func() bool { return strings.Contains(term.shown(), "update i-mux") })
	term.keys <- []byte("x")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a key did not close the tab")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.opened) != 0 || len(c.typed) != 0 {
		t.Errorf("opened %v typed %q", c.opened, c.typed)
	}
}
