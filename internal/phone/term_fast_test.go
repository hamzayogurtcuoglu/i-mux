package phone

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// post sends a command and returns its status, with no t.Fatal: for a
// goroutine of a test.
func (p *phone) post(v map[string]any) (int, error) {
	b, _ := json.Marshal(v)
	sealed, err := Seal(p.key, p.id, b)
	if err != nil {
		return 0, err
	}
	body, _ := json.Marshal(map[string]string{"d": p.id, "m": sealed})
	resp, err := http.Post(p.srv.URL+"/api/cmd", "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

func termIn(stream string, seq int64, s string) map[string]any {
	v := map[string]any{"op": "term-in", "stream": stream, "data": base64.StdEncoding.EncodeToString([]byte(s)), "ts": time.Now().UnixMilli()}
	if seq > 0 {
		v["seq"] = seq
	}
	return v
}

// openWindow opens a stream and its window with the term-open's extra
// fields, and waits for its first output.
func openWindow(t *testing.T, p *phone, ctx context.Context, stream string, extra map[string]any) <-chan map[string]any {
	t.Helper()
	ch := p.eventsOn(ctx, stream)
	if h := next(t, ch, "hello"); h["term_seq"] != true || h["term_z"] != true {
		t.Fatalf("hello does not offer term_seq and term_z: %v", h)
	}
	v := map[string]any{"op": "term-open", "stream": stream, "project": "api-1", "cols": 80, "rows": 24}
	for k, x := range extra {
		v[k] = x
	}
	if c := p.cmd(v); c != http.StatusNoContent {
		t.Fatalf("term-open: %d", c)
	}
	return ch
}

// TestTermInOrder (D197): numbered typing is typed in its order whatever
// order it comes in; one typed already is not typed again.
func TestTermInOrder(t *testing.T) {
	eng := &attachEngine{}
	p, _ := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := openWindow(t, p, ctx, "tabS", map[string]any{"seq": 7})
	termText(t, ch, "window of api-1")
	f := eng.last()

	// 9 and 8 come first and wait; 7 lets them in.
	var wg sync.WaitGroup
	codes := make([]int, 3)
	for i, n := range []int64{9, 8} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = p.post(termIn("tabS", n, string(rune('a'+n-7))))
		}()
		time.Sleep(50 * time.Millisecond)
	}
	if got := f.typed(); got != "" {
		t.Fatalf("typed %q before its turn", got)
	}
	codes[2], _ = p.post(termIn("tabS", 7, "a"))
	wg.Wait()
	if got := f.typed(); got != "abc" {
		t.Errorf("typed %q, want abc", got)
	}
	for i, c := range codes {
		if c != http.StatusNoContent {
			t.Errorf("request %d: %d", i, c)
		}
	}
	// Sent twice (its answer lost on the way): typed once.
	if c, _ := p.post(termIn("tabS", 8, "b")); c != http.StatusNoContent {
		t.Errorf("a repeat: %d", c)
	}
	if got := f.typed(); got != "abc" {
		t.Errorf("a repeat typed: %q", got)
	}
}

// TestTermInGap (D197): one that comes before its turn waits for the one
// before it at most inWait, then is typed; the one missing is dropped when
// it comes late.
func TestTermInGap(t *testing.T) {
	eng := &attachEngine{}
	p, _ := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := openWindow(t, p, ctx, "tabG", map[string]any{"seq": 1})
	termText(t, ch, "window of api-1")
	f := eng.last()
	start := time.Now()
	if c, _ := p.post(termIn("tabG", 2, "second")); c != http.StatusNoContent {
		t.Fatalf("term-in 2: %d", c)
	}
	if took := time.Since(start); took < inWait-100*time.Millisecond || took > inWait+2*time.Second {
		t.Errorf("waited %v for the missing one, want about %v", took, inWait)
	}
	if c, _ := p.post(termIn("tabG", 1, "first")); c != http.StatusNoContent {
		t.Fatalf("term-in 1: %d", c)
	}
	if c, _ := p.post(termIn("tabG", 3, "third")); c != http.StatusNoContent {
		t.Fatalf("term-in 3: %d", c)
	}
	if got := f.typed(); got != "secondthird" {
		t.Errorf("typed %q, want secondthird", got)
	}
}

// TestTermInUnnumbered (D168, D197): a client that numbers nothing (before
// D197) has its typing typed as it comes.
func TestTermInUnnumbered(t *testing.T) {
	eng := &attachEngine{}
	p, _ := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := openWindow(t, p, ctx, "tabU", nil)
	termText(t, ch, "window of api-1")
	for _, s := range []string{"l", "s", "\r"} {
		if c, _ := p.post(termIn("tabU", 0, s)); c != http.StatusNoContent {
			t.Fatalf("term-in: %d", c)
		}
	}
	if got := eng.last().typed(); got != "ls\r" {
		t.Errorf("typed %q", got)
	}
}

// countEngine counts the listings of the projects.
type countEngine struct {
	padEngine
	lists atomic.Int32
	hold  chan struct{} // while open, a pad's read waits
}

func (e *countEngine) Projects(ctx context.Context) ([]Project, error) {
	e.lists.Add(1)
	return e.padEngine.Projects(ctx)
}

func (e *countEngine) Pad(ctx context.Context, client string) (TermPad, error) {
	if e.hold != nil {
		<-e.hold
	}
	return e.padEngine.Pad(ctx, client)
}

// TestTermInNoListing (D197): typing into a window, and sizing it, lists
// no project (a server that looks at its agents once an hour, so only
// commands could).
func TestTermInNoListing(t *testing.T) {
	eng := &countEngine{}
	p, _ := newPhoneQuiet(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := openWindow(t, p, ctx, "tabL", map[string]any{"seq": 1})
	termText(t, ch, "window of api-1")
	n := eng.lists.Load()
	for i := int64(1); i <= 5; i++ {
		if c, _ := p.post(termIn("tabL", i, "y")); c != http.StatusNoContent {
			t.Fatalf("term-in: %d", c)
		}
	}
	if c, _ := p.post(map[string]any{"op": "term-size", "stream": "tabL", "cols": 90, "rows": 30, "ts": time.Now().UnixMilli()}); c != http.StatusNoContent {
		t.Fatalf("term-size: %d", c)
	}
	if got := eng.lists.Load() - n; got != 0 {
		t.Errorf("5 term-in and a term-size listed the projects %d times", got)
	}
	if got := eng.last().typed(); got != "yyyyy" {
		t.Errorf("typed %q", got)
	}
}

// newPhoneQuiet is a paired phone whose server looks at its agents only
// once an hour, so that only commands list the projects.
func newPhoneQuiet(t *testing.T, eng Engine) (*phone, *Store) {
	t.Helper()
	st := &Store{Dir: t.TempDir()}
	s := &Server{Store: st, Engine: eng, Every: time.Hour, AgentsEvery: time.Hour}
	return pairWith(t, s), st
}

// TestTermOutputBeforePad (D197): the window's output goes out while its
// pad's read still waits.
func TestTermOutputBeforePad(t *testing.T) {
	eng := &countEngine{hold: make(chan struct{})}
	p, _ := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	defer close(eng.hold)
	ch := openWindow(t, p, ctx, "tabO", nil)
	termText(t, ch, "window of api-1") // the pad's read, after it, waits
}

// TestTermDeflate (D197): a window opened with z: deflate sends its output
// as one deflate stream, each message decoding whole when it comes; a new
// term-open starts a new stream; one opened without it sends b.
func TestTermDeflate(t *testing.T) {
	eng := &attachEngine{}
	p, _ := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := openWindow(t, p, ctx, "tabZ", map[string]any{"z": Deflate})

	for round := range 2 {
		pr, pw := io.Pipe()
		zr := flate.NewReader(pr)
		read := func(want string) {
			t.Helper()
			var got []byte
			buf := make([]byte, 4096)
			for !bytes.Contains(got, []byte(want)) {
				n, err := zr.Read(buf)
				if err != nil {
					t.Fatalf("round %d: %v after %q", round, err, got)
				}
				got = append(got, buf[:n]...)
			}
		}
		feed := func() {
			t.Helper()
			m := next(t, ch, "term")
			if _, ok := m["b"]; ok {
				t.Fatalf("output in b: %v", m)
			}
			z, err := base64.StdEncoding.DecodeString(m["z"].(string))
			if err != nil {
				t.Fatal(err)
			}
			go func() { _, _ = pw.Write(z) }()
		}
		feed()
		read("window of api-1") // whole, with nothing after it yet
		_, _ = eng.last().write(strings.Repeat("\x1b[1;1Hthe same row ", 200) + "end")
		feed()
		read("end")
		_ = pw.Close()
		if round == 0 {
			if c := p.cmd(map[string]any{"op": "term-open", "stream": "tabZ", "project": "api-1", "cols": 80, "rows": 24, "z": Deflate}); c != http.StatusNoContent {
				t.Fatalf("term-open again: %d", c)
			}
		}
	}

	plain := openWindow(t, p, ctx, "tabB", nil)
	if m := next(t, plain, "term"); m["b"] == nil || m["z"] != nil {
		t.Errorf("not asked, yet not b: %v", m)
	}
}

// TestPing (D197): a paired device's ping is answered at once and does not
// count as its use; an unpaired one is refused, a locked one told so.
func TestPing(t *testing.T) {
	p, st := newPhone(t, &fakeEngine{})
	seen := func() int64 {
		d := st.Device(p.id)
		if d == nil {
			t.Fatal("not paired")
		}
		return d.Seen
	}
	before := seen()
	if before != 0 {
		time.Sleep(1100 * time.Millisecond) // a new second, were it touched
	}
	if c := p.cmd(map[string]any{"op": "ping"}); c != http.StatusNoContent {
		t.Fatalf("ping: %d", c)
	}
	if after := seen(); after != before {
		t.Errorf("a ping touched the device: seen %d, was %d", after, before)
	}
	stranger := *p
	stranger.id = "nobody"
	if c, _ := stranger.post(map[string]any{"op": "ping", "ts": time.Now().UnixMilli()}); c != http.StatusUnauthorized {
		t.Errorf("an unpaired device's ping: %d", c)
	}
}

// TestSendTermOwnStream (D197): a stream sends only the window opened on
// it, not one a newer stream of the same name opened, whose output and
// deflate stream are that one's.
func TestSendTermOwnStream(t *testing.T) {
	older, newer := make(chan struct{}, 1), make(chan struct{}, 1)
	st := &Store{Dir: t.TempDir()}
	if err := st.write("devices.json", []Device{{ID: "d"}}); err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st, terms: map[string]*term{"k": {wake: newer, buf: []byte("for the newer"), turn: make(chan struct{})}}}
	var sent []any
	send := func(m any) bool { sent = append(sent, m); return true }
	if !s.sendTerm(context.Background(), "d", "k", older, send) || len(sent) != 0 {
		t.Fatalf("the older stream sent %v", sent)
	}
	if !s.sendTerm(context.Background(), "d", "k", newer, send) || len(sent) != 1 {
		t.Fatalf("the newer stream sent %v", sent)
	}
}
