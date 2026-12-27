package peerview

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/base64"
	"io"
	"net/url"
	"slices"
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
	// D197: the hello's offers, the opens' options, each typing's number,
	// how long each takes, how many fail with no answer first, and how many
	// were on their way at once at most.
	seqOn, zOn bool
	opts       []peer.TermOpts
	seqs       []int64
	sent       [][]byte // each typing's bytes, beside its number
	delay      time.Duration
	failFirst  int
	calls      int
	busy, most int
	// D218: the files put there (name: data), and an error to refuse with.
	put    map[string]string
	putErr error
}

func newFakeWin(term bool) *fakeWin { return &fakeWin{term: term, msgs: make(chan peer.Message, 16)} }

func (f *fakeWin) Events(ctx context.Context, stream string, fn func(peer.Message)) error {
	f.mu.Lock()
	f.streams++
	f.mu.Unlock()
	fn(peer.Message{T: "hello", Term: f.term, TermSeq: f.seqOn, TermZ: f.zOn})
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-f.msgs:
			if m.T == "drop" { // the connection drops (a test's own message)
				return io.ErrUnexpectedEOF
			}
			fn(m)
		}
	}
}

func (f *fakeWin) TermOpen(_ context.Context, stream, session, pane string, cols, rows int, o peer.TermOpts) error {
	f.mu.Lock()
	f.opened = append(f.opened, strings.Join([]string{session, pane, itoa(cols), itoa(rows)}, "|"))
	f.opts = append(f.opts, o)
	f.mu.Unlock()
	first := "\x1b]52;c;eA==\x07window \x1b[32mgreen"
	if !o.Deflate {
		f.msgs <- peer.Message{T: "term", B: base64.StdEncoding.EncodeToString([]byte(first))}
		return nil
	}
	// One deflate stream, flushed at each message, as the server sends it.
	var buf bytes.Buffer
	zw, _ := flate.NewWriter(&buf, flate.BestSpeed)
	for _, part := range []string{first, " and \x1b]0;title\x07more"} {
		buf.Reset()
		_, _ = zw.Write([]byte(part))
		_ = zw.Flush()
		f.msgs <- peer.Message{T: "term", Z: base64.StdEncoding.EncodeToString(buf.Bytes())}
	}
	return nil
}

func (f *fakeWin) TermInput(ctx context.Context, _ string, seq int64, b []byte) error {
	f.mu.Lock()
	f.calls++
	if f.failFirst > 0 {
		f.failFirst--
		f.mu.Unlock()
		return &url.Error{Op: "Post", URL: "http://test/api/cmd", Err: io.ErrUnexpectedEOF}
	}
	f.busy++
	f.most = max(f.most, f.busy)
	f.mu.Unlock()
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
	}
	f.mu.Lock()
	f.busy--
	f.typed = append(f.typed, b...)
	f.seqs = append(f.seqs, seq)
	f.sent = append(f.sent, slices.Clone(b))
	f.mu.Unlock()
	return nil
}

func (f *fakeWin) TermSize(_ context.Context, _ string, cols, rows int) error {
	f.mu.Lock()
	f.sizes = append(f.sizes, itoa(cols)+"x"+itoa(rows))
	f.mu.Unlock()
	return nil
}

func (f *fakeWin) Put(_ context.Context, name string, data []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.putErr != nil {
		return "", f.putErr
	}
	if f.put == nil {
		f.put = map[string]string{}
	}
	f.put[name] = string(data)
	return "/there/dropped/x/" + name, nil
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

// TestRunWindowPad (D178): the other window's pad goes to the tab, at most
// two thirds of its width; the same pad is not given twice; a bad one is
// dropped; a prompt there shows as much of its row as may; a narrower tab
// bounds it again.
func TestRunWindowPad(t *testing.T) {
	c := newFakeWin(true)
	term := &fakeTerm{keys: make(chan []byte, 8), cols: 120, rows: 40}
	resized := make(chan struct{}, 1)
	var mu sync.Mutex
	var given []int
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := Window{Name: "home", Session: "api-1", Pad: func(pad, show int) {
		mu.Lock()
		given = append(given, pad, show)
		mu.Unlock()
	}}
	go func() { _ = RunWindow(ctx, w, c, term, resized) }()
	got := func() string {
		mu.Lock()
		defer mu.Unlock()
		var s []string
		for _, n := range given {
			s = append(s, itoa(n))
		}
		return strings.Join(s, " ")
	}
	waitFor(t, "window output", func() bool { return strings.Contains(term.shown(), "window") })
	c.msgs <- peer.Message{T: "term-pad", N: 44}
	c.msgs <- peer.Message{T: "term-pad", N: 44}
	c.msgs <- peer.Message{T: "term-pad", N: -3}
	c.msgs <- peer.Message{T: "term-pad", N: 500}
	waitFor(t, "the pads", func() bool { return got() == "44 44 80 80" })
	c.msgs <- peer.Message{T: "term-pad", N: 44, Busy: true}
	waitFor(t, "a prompt's row shown", func() bool { return got() == "44 44 80 80 44 80" })
	c.msgs <- peer.Message{T: "term-pad", N: 44}
	waitFor(t, "the prompt gone", func() bool { return got() == "44 44 80 80 44 80 44 44" })
	term.mu.Lock()
	term.cols = 60
	term.mu.Unlock()
	resized <- struct{}{}
	waitFor(t, "the pad bounded again", func() bool { return got() == "44 44 80 80 44 80 44 44 40 40" })
}

// TestRunWindowGuess (D178): until the other computer says its pad (one
// before D178 never does), the guess is the pad, bounded at once and again
// when the tab's width changes.
func TestRunWindowGuess(t *testing.T) {
	c := newFakeWin(true)
	term := &fakeTerm{keys: make(chan []byte, 8), cols: 60, rows: 40}
	resized := make(chan struct{}, 1)
	var mu sync.Mutex
	var given []string
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := Window{Name: "home", Session: "api-1", Guess: 44, Pad: func(pad, show int) {
		mu.Lock()
		given = append(given, itoa(pad)+"/"+itoa(show))
		mu.Unlock()
	}}
	go func() { _ = RunWindow(ctx, w, c, term, resized) }()
	got := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(given, " ")
	}
	waitFor(t, "the guess bounded", func() bool { return got() == "40/40" })
	term.mu.Lock()
	term.cols = 120
	term.mu.Unlock()
	resized <- struct{}{}
	waitFor(t, "the guess on a wider tab", func() bool { return got() == "40/40 44/44" })
}

// typeKeys types each key alone, gap apart, once the window shows.
func typeKeys(t *testing.T, term *fakeTerm, keys string, gap time.Duration) {
	t.Helper()
	waitFor(t, "window output", func() bool { return strings.Contains(term.shown(), "window") })
	for _, k := range keys {
		term.keys <- []byte(string(k))
		time.Sleep(gap)
	}
}

func runTab(t *testing.T, c *fakeWin, term *fakeTerm) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- RunWindow(ctx, Window{Name: "home", Session: "api-1"}, c, term, make(chan struct{})) }()
	return func() {
		c.msgs <- peer.Message{T: "term-end", Reason: "detached"} // as the tab ends
		defer cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the tab did not end")
		}
	}
}

// TestRunWindowNumbered (D197): to a computer that numbers typing, several
// messages are on their way at once, numbered in the order typed from the
// open's seq, and all of it arrives.
func TestRunWindowNumbered(t *testing.T) {
	c := newFakeWin(true)
	c.seqOn, c.delay = true, 150*time.Millisecond
	term := &fakeTerm{keys: make(chan []byte, 16), cols: 80, rows: 24}
	stop := runTab(t, c, term)
	defer stop()
	typeKeys(t, term, "hello", 30*time.Millisecond)
	waitFor(t, "all typed", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return len(c.typed) == 5 })
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.opts) != 1 || c.opts[0].Seq != 1 {
		t.Fatalf("opened with %+v, want seq 1", c.opts)
	}
	if c.most < 2 {
		t.Errorf("at most %d on their way at once, want several", c.most)
	}
	// Sorted by their numbers they are what was typed (the fake takes them
	// in the order they finish, as a server's goroutines might; a slow
	// system may send two keys in one).
	type sent struct {
		n int64
		b []byte
	}
	var got []sent
	for i, n := range c.seqs {
		got = append(got, sent{n, c.sent[i]})
	}
	slices.SortFunc(got, func(a, b sent) int { return int(a.n - b.n) })
	var text []byte
	for i, g := range got {
		if g.n != int64(i+1) {
			t.Fatalf("numbers %v, want 1 on, one each", c.seqs)
		}
		text = append(text, g.b...)
	}
	if string(text) != "hello" {
		t.Errorf("typed %q in number order", text)
	}
}

// TestRunWindowOneAtATime (D168, D197): a computer that does not number
// typing gets one message at a time, in order, with no number.
func TestRunWindowOneAtATime(t *testing.T) {
	c := newFakeWin(true)
	c.delay = 60 * time.Millisecond
	term := &fakeTerm{keys: make(chan []byte, 16), cols: 80, rows: 24}
	stop := runTab(t, c, term)
	defer stop()
	typeKeys(t, term, "hello", 20*time.Millisecond)
	waitFor(t, "all typed", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return len(c.typed) == 5 })
	c.mu.Lock()
	defer c.mu.Unlock()
	if string(c.typed) != "hello" || c.most != 1 {
		t.Errorf("typed %q with %d at once, want hello one at a time", c.typed, c.most)
	}
	if c.opts[0].Seq != 0 || slices.ContainsFunc(c.seqs, func(n int64) bool { return n != 0 }) {
		t.Errorf("numbered for a computer that does not number: %+v %v", c.opts, c.seqs)
	}
}

// TestRunWindowRetry (D197): a numbered message that got no answer is sent
// again, with its number; one at a time, a failure is not sent again.
func TestRunWindowRetry(t *testing.T) {
	for _, numbered := range []bool{true, false} {
		c := newFakeWin(true)
		c.seqOn, c.failFirst = numbered, 1
		term := &fakeTerm{keys: make(chan []byte, 16), cols: 80, rows: 24}
		stop := runTab(t, c, term)
		typeKeys(t, term, "x", 0)
		time.Sleep(400 * time.Millisecond)
		c.mu.Lock()
		typed, seqs, calls := string(c.typed), slices.Clone(c.seqs), c.calls
		c.mu.Unlock()
		stop()
		if numbered && (typed != "x" || calls != 2 || len(seqs) != 1 || seqs[0] != 1) {
			t.Errorf("numbered: typed %q in %d calls, numbers %v; want x sent again as 1", typed, calls, seqs)
		}
		if !numbered && (typed != "" || calls != 1) {
			t.Errorf("one at a time: typed %q in %d calls; want it not sent again", typed, calls)
		}
	}
}

// TestRunWindowDeflate (D197): a computer that offers deflate is asked for
// it, and its window shows as the plain one would, filtered, part by part.
func TestRunWindowDeflate(t *testing.T) {
	c := newFakeWin(true)
	c.zOn = true
	term := &fakeTerm{keys: make(chan []byte, 16), cols: 80, rows: 24}
	stop := runTab(t, c, term)
	defer stop()
	waitFor(t, "both parts", func() bool { return strings.Contains(term.shown(), "window \x1b[32mgreen and more") })
	if strings.Contains(term.shown(), "]52;") || strings.Contains(term.shown(), "title") {
		t.Errorf("the deflated output was not filtered: %q", term.shown())
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.opts[0].Deflate {
		t.Errorf("opened with %+v, want deflate", c.opts[0])
	}
}

// TestRunWindowDeflateReconnect (D197): after a drop the window opens again
// with a deflate stream of its own, which decodes from its start.
func TestRunWindowDeflateReconnect(t *testing.T) {
	c := newFakeWin(true)
	c.seqOn, c.zOn = true, true
	term := &fakeTerm{keys: make(chan []byte, 16), cols: 80, rows: 24}
	stop := runTab(t, c, term)
	defer stop()
	const shown = "window \x1b[32mgreen and more"
	waitFor(t, "the window", func() bool { return strings.Contains(term.shown(), shown) })
	typeKeys(t, term, "ab", 20*time.Millisecond)
	waitFor(t, "typing", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return len(c.typed) == 2 })
	c.mu.Lock()
	next := slices.Max(c.seqs) + 1 // two keys may have gone in one message
	c.mu.Unlock()
	c.msgs <- peer.Message{T: "drop"}
	waitFor(t, "the window again", func() bool { return strings.Count(term.shown(), shown) == 2 })
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.opts) != 2 || !c.opts[1].Deflate || c.opts[1].Seq != next {
		t.Errorf("opened again with %+v, want deflate and the count going on at %d", c.opts, next)
	}
}
