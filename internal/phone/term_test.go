package phone

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
)

// fakeStream is an attached stream client: what it was typed and sized.
type fakeStream struct {
	mu     sync.Mutex
	in     []byte
	sizes  [][2]int
	out    io.Writer
	done   chan struct{}
	once   sync.Once
	reason string
}

func (f *fakeStream) Input(b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.in = append(f.in, b...)
	return nil
}

func (f *fakeStream) Resize(c, r int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sizes = append(f.sizes, [2]int{c, r})
	return nil
}

func (f *fakeStream) end(reason string) {
	f.once.Do(func() { f.reason = reason; close(f.done) })
}

func (f *fakeStream) Close() error                { f.end("closed"); return nil }
func (f *fakeStream) Done() <-chan struct{}       { return f.done }
func (f *fakeStream) Wait() (string, error)       { <-f.done; return f.reason, nil }
func (f *fakeStream) typed() string               { f.mu.Lock(); defer f.mu.Unlock(); return string(f.in) }
func (f *fakeStream) write(s string) (int, error) { return f.out.Write([]byte(s)) }

// attachEngine attaches fake stream clients.
type attachEngine struct {
	guestEngine
	mu      sync.Mutex
	clients []*fakeStream
	asked   []string // session|pane|cols|rows
}

func (a *attachEngine) Attach(_ context.Context, session, pane, name string, cols, rows int, out io.Writer) (engine.Stream, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, strings.Join([]string{session, pane, itoa(cols), itoa(rows)}, "|"))
	f := &fakeStream{out: out, done: make(chan struct{})}
	a.clients = append(a.clients, f)
	_, _ = out.Write([]byte("\x1b[H\x1b[2Jwindow of " + session))
	return f, nil
}

func (a *attachEngine) last() *fakeStream {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.clients) == 0 {
		return nil
	}
	return a.clients[len(a.clients)-1]
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// eventsOn opens a named stream (D165) and returns its messages; the
// channel closes when the stream ends.
func (p *phone) eventsOn(ctx context.Context, stream string) <-chan map[string]any {
	p.t.Helper()
	u := p.srv.URL + "/api/events?d=" + url.QueryEscape(p.id) + "&a=" + url.QueryEscape(p.seal(map[string]any{"op": "events"})) + "&s=" + stream
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		p.t.Fatalf("stream %s: %v %v", stream, resp, err)
	}
	ch := make(chan map[string]any, 256)
	go func() {
		defer close(ch)
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			if line, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				if plain, _, err := Open(p.key, p.id, line); err == nil {
					var m map[string]any
					_ = json.Unmarshal(plain, &m)
					ch <- m
				}
			}
		}
	}()
	return ch
}

// termText gathers term messages until want is in them.
func termText(t *testing.T, ch <-chan map[string]any, want string) string {
	t.Helper()
	var got strings.Builder
	timeout := time.After(5 * time.Second)
	for !strings.Contains(got.String(), want) {
		select {
		case m, ok := <-ch:
			if !ok {
				t.Fatalf("stream ended; had %q, want %q", got.String(), want)
			}
			if m["t"] == "term" {
				b, err := base64.StdEncoding.DecodeString(m["b"].(string))
				if err != nil {
					t.Fatal(err)
				}
				got.Write(b)
			}
		case <-timeout:
			t.Fatalf("had %q, want %q", got.String(), want)
		}
	}
	return got.String()
}

// TestTermWindow (D168): a named stream opens a project's whole window: its
// output comes on the stream, typing and sizes go to its client, the end
// comes with its reason; closing the stream ends the client.
func TestTermWindow(t *testing.T) {
	eng := &attachEngine{}
	p, _ := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := p.eventsOn(ctx, "tabA")
	if h := next(t, ch, "hello"); h["term"] != true {
		t.Fatalf("hello does not say term: %v", h)
	}
	// Not a stream that is open, not a project, not one of its panes.
	if c := p.cmd(map[string]any{"op": "term-open", "stream": "nope", "project": "api-1", "cols": 80, "rows": 24}); c != http.StatusConflict {
		t.Errorf("term-open on no stream: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "term-open", "stream": "tabA", "project": "other", "cols": 80, "rows": 24}); c != http.StatusNotFound {
		t.Errorf("term-open of no project: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "term-open", "stream": "tabA", "project": "api-1", "pane": "%77", "cols": 80, "rows": 24}); c != http.StatusNotFound {
		t.Errorf("term-open with no such pane: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "term-in", "stream": "tabA", "data": base64.StdEncoding.EncodeToString([]byte("x"))}); c != http.StatusConflict {
		t.Errorf("term-in with nothing open: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "term-open", "stream": "tabA", "project": "api-1", "pane": "%5", "cols": 5000, "rows": 1}); c != http.StatusNoContent {
		t.Fatalf("term-open: %d", c)
	}
	if got := eng.asked[len(eng.asked)-1]; got != "api-1|%5|1000|3" {
		t.Errorf("attached %s, want the size bounded", got)
	}
	termText(t, ch, "window of api-1")
	f := eng.last()
	_, _ = f.write("more \x1b[31mred")
	termText(t, ch, "more \x1b[31mred")
	if c := p.cmd(map[string]any{"op": "term-in", "stream": "tabA", "data": base64.StdEncoding.EncodeToString([]byte("ls\r\x1b[<0;3;4M"))}); c != http.StatusNoContent {
		t.Fatalf("term-in: %d", c)
	}
	if got := f.typed(); got != "ls\r\x1b[<0;3;4M" {
		t.Errorf("typed %q", got)
	}
	big := base64.StdEncoding.EncodeToString(make([]byte, MaxTermIn+1))
	if c := p.cmd(map[string]any{"op": "term-in", "stream": "tabA", "data": big}); c != http.StatusBadRequest {
		t.Errorf("too much at once: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "term-size", "stream": "tabA", "cols": 120, "rows": 40}); c != http.StatusNoContent {
		t.Fatalf("term-size: %d", c)
	}
	f.mu.Lock()
	if len(f.sizes) != 1 || f.sizes[0] != [2]int{120, 40} {
		t.Errorf("sizes %v", f.sizes)
	}
	f.mu.Unlock()
	// The engine ends it (detached there): term-end with its reason.
	f.end("detached")
	if m := next(t, ch, "term-end"); m["reason"] != "detached" {
		t.Errorf("term-end %v", m)
	}
	// Opened again, then the stream goes: the client ends.
	if c := p.cmd(map[string]any{"op": "term-open", "stream": "tabA", "project": "api-1", "cols": 80, "rows": 24}); c != http.StatusNoContent {
		t.Fatalf("term-open again: %d", c)
	}
	f2 := eng.last()
	if f2 == f {
		t.Fatal("no new client")
	}
	cancel()
	select {
	case <-f2.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the client outlived its stream")
	}
}

// TestTermRefused (D168): a guest may not open the window; a read-only
// device sees it and may not type.
func TestTermRefused(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st := &Store{Dir: t.TempDir()}
	s := &Server{Store: st, Engine: &attachEngine{}, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	g := pairGuest(t, s)
	gch := g.eventsOn(ctx, "g1")
	if h := next(t, gch, "hello"); h["term"] == true {
		t.Error("a guest's hello says term")
	}
	if c := g.cmd(map[string]any{"op": "term-open", "stream": "g1", "project": "api-1", "cols": 80, "rows": 24}); c != http.StatusForbidden {
		t.Errorf("a guest opened the window: %d", c)
	}

	eng := &attachEngine{}
	p, pst := newPhone(t, eng)
	if err := pst.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	ch := p.eventsOn(ctx, "r1")
	next(t, ch, "hello")
	if c := p.cmd(map[string]any{"op": "term-open", "stream": "r1", "project": "api-1", "cols": 80, "rows": 24}); c != http.StatusNoContent {
		t.Fatalf("read only: term-open %d", c)
	}
	termText(t, ch, "window of api-1")
	if c := p.cmd(map[string]any{"op": "term-in", "stream": "r1", "data": base64.StdEncoding.EncodeToString([]byte("rm -rf ~\r"))}); c != http.StatusForbidden {
		t.Errorf("read only typed: %d", c)
	}
	if got := eng.last().typed(); got != "" {
		t.Errorf("typed %q", got)
	}
}

// TestTermEndsOnRemoval (D164, D168): removing the device ends its window.
func TestTermEndsOnRemoval(t *testing.T) {
	eng := &attachEngine{}
	p, st := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := p.eventsOn(ctx, "t1")
	next(t, ch, "hello")
	if c := p.cmd(map[string]any{"op": "term-open", "stream": "t1", "project": "api-1", "cols": 80, "rows": 24}); c != http.StatusNoContent {
		t.Fatalf("term-open %d", c)
	}
	termText(t, ch, "window of api-1")
	if err := st.Forget(p.id); err != nil {
		t.Fatal(err)
	}
	select {
	case <-eng.last().Done():
	case <-time.After(5 * time.Second):
		t.Fatal("a removed device's window went on")
	}
}

// padEngine is an attachEngine that knows its clients' pad (D178).
type padEngine struct {
	attachEngine
	pmu   sync.Mutex
	pad   TermPad
	reads int
}

func (e *padEngine) Pad(_ context.Context, client string) (TermPad, error) {
	e.pmu.Lock()
	defer e.pmu.Unlock()
	if !strings.HasPrefix(client, "peer-") {
		return TermPad{}, io.ErrUnexpectedEOF
	}
	e.reads++
	return e.pad, nil
}

func (e *padEngine) setPad(p TermPad) {
	e.pmu.Lock()
	e.pad = p
	e.pmu.Unlock()
}

// TestTermPad (D178): the window's pad goes out once it draws, then only
// when it changes (a prompt on its status line too); it is read while output
// comes, not while it is still.
func TestTermPad(t *testing.T) {
	eng := &padEngine{pad: TermPad{N: 44}}
	p, _ := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := p.eventsOn(ctx, "tabP")
	next(t, ch, "hello")
	if c := p.cmd(map[string]any{"op": "term-open", "stream": "tabP", "project": "api-1", "cols": 120, "rows": 30}); c != http.StatusNoContent {
		t.Fatalf("term-open: %d", c)
	}
	if m := next(t, ch, "term-pad"); m["n"] != float64(44) || m["busy"] != false {
		t.Fatalf("first pad %v", m)
	}
	pads := func(d time.Duration) []any {
		var got []any
		end := time.After(d)
		for {
			select {
			case m, ok := <-ch:
				if !ok {
					t.Fatal("stream ended")
				}
				if m["t"] == "term-pad" {
					got = append(got, m["n"])
				}
			case <-end:
				return got
			}
		}
	}
	f := eng.last()
	_, _ = f.write("same layout")
	if got := pads(700 * time.Millisecond); len(got) != 0 {
		t.Errorf("pad sent again unchanged: %v", got)
	}
	eng.pmu.Lock()
	before := eng.reads
	eng.pmu.Unlock()
	time.Sleep(700 * time.Millisecond)
	eng.pmu.Lock()
	still := eng.reads - before
	eng.pmu.Unlock()
	if still != 0 {
		t.Errorf("the pad read %d times while the window was still", still)
	}
	// The panel closed there: the window draws again with a new pad.
	eng.setPad(TermPad{N: 7})
	_, _ = f.write("panel closed")
	if m := next(t, ch, "term-pad"); m["n"] != float64(7) || m["busy"] != false {
		t.Errorf("new pad %v", m)
	}
	// A prompt there, then gone.
	eng.setPad(TermPad{N: 7, Busy: true})
	_, _ = f.write("Rename: ")
	if m := next(t, ch, "term-pad"); m["n"] != float64(7) || m["busy"] != true {
		t.Errorf("a prompt's pad %v", m)
	}
	eng.setPad(TermPad{N: 7})
	_, _ = f.write("renamed")
	if m := next(t, ch, "term-pad"); m["busy"] != false {
		t.Errorf("after the prompt %v", m)
	}
}
