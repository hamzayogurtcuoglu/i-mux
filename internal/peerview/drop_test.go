package peerview

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// pathDrops takes a paste of paths of existing files, one per line, for a
// drop.
type pathDrops struct{}

func (pathDrops) DroppedPaths(_ context.Context, text string) ([]string, bool) {
	f := strings.Split(strings.TrimSpace(text), "\n")
	for _, p := range f {
		if _, err := os.Stat(p); err != nil {
			return nil, false
		}
	}
	return f, len(f) > 0
}

// TestDropOnWindow (D218, T192.5): files dropped on a linked window's tab
// are asked about; Enter sends them there and pastes their paths there;
// Esc pastes the paths as typed and sends nothing; a refusal pastes them
// with a note; other pastes pass as they are.
func TestDropOnWindow(t *testing.T) {
	i18n.SetLocale("en")
	d := t.TempDir()
	a, b := filepath.Join(d, "a.txt"), filepath.Join(d, "b c.png")
	testutil.WriteFile(t, a, []byte("AAA"))
	testutil.WriteFile(t, b, []byte("BB"))
	run := func(c *fakeWin) (*fakeTerm, func()) {
		term := &fakeTerm{keys: make(chan []byte, 8), cols: 200, rows: 30}
		done := make(chan error, 1)
		go func() {
			done <- RunWindow(context.Background(), Window{Name: "home", Session: "s", Drops: pathDrops{}}, c, term, make(chan struct{}))
		}()
		waitFor(t, "window output", func() bool { return strings.Contains(term.shown(), "green") })
		return term, func() {
			c.msgs <- peer.Message{T: "term-end", Reason: "detached"}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the tab did not end")
			}
		}
	}
	typed := func(c *fakeWin) string {
		c.mu.Lock()
		defer c.mu.Unlock()
		return string(c.typed)
	}

	c := newFakeWin(true)
	term, stop := run(c)
	term.keys <- []byte("x\x1b[200~" + a + "\n" + filepath.Join(d, "b") + "\x1b[201~") // not all files: as typed
	waitFor(t, "a plain paste", func() bool { return strings.Contains(typed(c), "x\x1b[200~"+a) })
	// The drop arrives in two reads; the question waits for Enter.
	term.keys <- []byte("\x1b[200~" + a + "\n")
	term.keys <- []byte(b + "\x1b[201~y")
	waitFor(t, "the question", func() bool { return strings.Contains(term.shown(), "Send 2 file(s) to home? a.txt, b c.png (5 B)") })
	if strings.Contains(typed(c), "a.txt \x1b") {
		t.Fatal("the drop went on before the answer")
	}
	term.keys <- []byte("\r")
	want := "\x1b[200~/there/dropped/x/a.txt '/there/dropped/x/b c.png' \x1b[201~y"
	waitFor(t, "the paths there", func() bool { return strings.HasSuffix(typed(c), want) })
	c.mu.Lock()
	if c.put["a.txt"] != "AAA" || c.put["b c.png"] != "BB" {
		t.Errorf("put %v", c.put)
	}
	c.mu.Unlock()
	if !strings.Contains(term.shown(), "Sent 2 file(s) to home") {
		t.Error("no word of the files sent")
	}
	stop()

	// Esc: nothing sent, the paths as typed.
	c = newFakeWin(true)
	term, stop = run(c)
	term.keys <- []byte("\x1b[200~" + a + "\x1b[201~")
	waitFor(t, "the question", func() bool { return strings.Contains(term.shown(), "Send 1 file(s)") })
	term.keys <- []byte{0x1b}
	waitFor(t, "the paths as typed", func() bool { return strings.Contains(typed(c), "\x1b[200~"+a+"\x1b[201~") })
	if len(c.put) != 0 {
		t.Errorf("Esc sent %v", c.put)
	}
	stop()

	// Refused there (an older i-mux, a watching device): as typed, said.
	c = newFakeWin(true)
	c.putErr = peer.ErrRefused
	term, stop = run(c)
	term.keys <- []byte("\x1b[200~" + a + "\x1b[201~")
	waitFor(t, "the question", func() bool { return strings.Contains(term.shown(), "Send 1 file(s)") })
	term.keys <- []byte("\r")
	waitFor(t, "the paths as typed", func() bool { return strings.Contains(typed(c), "\x1b[200~"+a+"\x1b[201~") })
	waitFor(t, "the note", func() bool { return strings.Contains(term.shown(), "Not sent (the other computer did not take it") })
	stop()

	// A folder: not asked, as typed, said.
	c = newFakeWin(true)
	term, stop = run(c)
	term.keys <- []byte("\x1b[200~" + d + "\x1b[201~")
	waitFor(t, "the folder as typed", func() bool { return strings.Contains(typed(c), d+"\x1b[201~") })
	waitFor(t, "the note", func() bool { return strings.Contains(term.shown(), "is a folder") })
	stop()
}

func TestAnswerTimesOut(t *testing.T) {
	old := askFor
	askFor = 150 * time.Millisecond
	defer func() { askFor = old }()
	term := &fakeTerm{keys: make(chan []byte, 1), cols: 80, rows: 24}
	if answer(term, func() {}) {
		t.Fatal("no answer is yes")
	}
}

func TestQuotePath(t *testing.T) {
	for in, want := range map[string]string{
		"/a/b.txt":           "/a/b.txt",
		"/a/b c.txt":         "'/a/b c.txt'",
		"/a/it's":            `'/a/it'\''s'`,
		`C:\Users\x\d\a.txt`: `'C:\Users\x\d\a.txt'`,
	} {
		if got := quotePath(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
