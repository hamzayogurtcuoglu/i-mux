package phone

// A linked computer's project, whole (D168): a client of the engine whose
// terminal is a stream (i-mux-core's E19), attached to the project's
// session, one per named stream; its output goes out on that stream.

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
)

// Attacher is an Engine that can attach a stream client to a project
// (D168); the server offers the whole window only when its engine is one.
type Attacher interface {
	// Attach attaches a client named name to session at cols × rows, pane
	// (one of the session's, "" for none) selected first; its output goes
	// to out.
	Attach(ctx context.Context, session, pane, name string, cols, rows int, out io.Writer) (engine.Stream, error)
}

// Padder is an Attacher that reads a stream client's pad (D178).
type Padder interface {
	Pad(ctx context.Context, client string) (TermPad, error)
}

// TermPad is a stream client's pad (D178): the width of its window's side
// panel and the panel's border, where i-mux's tabs start (0 with no panel or
// a zoomed pane), and whether its status line shows a command prompt or a
// message, which the other computer then shows over its own tabs.
type TermPad struct {
	N    int
	Busy bool
}

// Limits of a stream client (D168).
const (
	// MaxTermIn is the most bytes one term-in carries (a paste comes in
	// several).
	MaxTermIn = 16 << 10
	// MaxTermBuf is the most output kept for a stream that has not taken
	// it: past it the client ends.
	MaxTermBuf = 8 << 20
	// termChunk is the most output one term message carries.
	termChunk = 64 << 10
	// The sizes a client may say.
	minCols, maxCols = 10, 1000
	minRows, maxRows = 3, 500
	// padEvery is how often a drawing window's pad is read (D178).
	padEvery = 250 * time.Millisecond
	// inWait is how long a term-in that came before its turn waits for the
	// one before it (D197).
	inWait = time.Second
)

// Deflate is the output's compression a term-open may ask for (D197).
const Deflate = "deflate"

var errTooSlow = errors.New("phone: the stream did not take the output")

// term is a stream's client and the output it has not sent yet.
type term struct {
	wake chan struct{} // its stream's
	name string        // the client's, in the engine

	mu      sync.Mutex
	s       engine.Stream
	buf     []byte
	endSent bool
	// The pad last sent, whether one was, when it was read last, and whether
	// output came since (D178).
	pad     TermPad
	padSent bool
	padAt   time.Time
	padDue  bool

	// Typing in order (D197): next is the seq to type next (0: the client
	// numbers none, and its typing is typed as it comes); turn is closed,
	// and replaced, each time one is typed, for those that came early.
	inMu sync.Mutex
	next int64
	turn chan struct{}

	// z is the output's deflate stream, when the client asked (D197); only
	// the stream's own loop uses it.
	z    *flate.Writer
	zbuf bytes.Buffer
}

// input types b, the term-in numbered seq (D197): in seq's order when the
// client numbers them, one that came early waiting for the one before it at
// most inWait; one at or below the last typed is not typed again.
func (t *term) input(ctx context.Context, st engine.Stream, seq int64, b []byte) error {
	t.inMu.Lock()
	defer t.inMu.Unlock()
	if t.next <= 0 || seq <= 0 {
		return st.Input(b)
	}
	if seq > t.next {
		wait := time.NewTimer(inWait)
		defer wait.Stop()
		for seq > t.next {
			turn := t.turn
			t.inMu.Unlock()
			var gone error
			gaveUp := false
			select {
			case <-turn:
			case <-wait.C:
				gaveUp = true
			case <-ctx.Done():
				gone = ctx.Err()
			case <-st.Done():
				gone = errors.New("phone: the window ended")
			}
			t.inMu.Lock()
			if gone != nil {
				return gone
			}
			if gaveUp {
				break
			}
		}
	}
	if seq < t.next {
		return nil // typed already, or given up on
	}
	err := st.Input(b)
	t.next = seq + 1
	close(t.turn)
	t.turn = make(chan struct{})
	return err
}

// output is a term message of b: deflated in the window's stream when the
// client asked (z), else as it is (b).
func (t *term) output(b []byte) map[string]any {
	if t.z == nil {
		return map[string]any{"t": "term", "b": base64.StdEncoding.EncodeToString(b)}
	}
	t.zbuf.Reset()
	_, _ = t.z.Write(b) // into a bytes.Buffer: it does not fail
	_ = t.z.Flush()     // the message decodes whole when it comes
	return map[string]any{"t": "term", "z": base64.StdEncoding.EncodeToString(t.zbuf.Bytes())}
}

// Write keeps the engine's output for the stream and wakes it.
func (t *term) Write(b []byte) (int, error) {
	t.mu.Lock()
	if len(t.buf)+len(b) > MaxTermBuf {
		t.mu.Unlock()
		return 0, errTooSlow
	}
	t.buf = append(t.buf, b...)
	t.mu.Unlock()
	poke(t.wake)
	return len(b), nil
}

// padWait is how long until the window's pad is to be read again: output
// came since it was read last (D178). false: nothing to read.
func (t *term) padWait(now time.Time) (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.padDue && len(t.buf) == 0 {
		return 0, false
	}
	return max(t.padAt.Add(padEvery).Sub(now), 0), true
}

func (t *term) stream() engine.Stream {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.s
}

func poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// openStream records a named stream as open; its wake-up is returned.
func (s *Server) openStream(key string) chan struct{} {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if s.streams == nil {
		s.streams = map[string]chan struct{}{}
	}
	s.streams[key] = ch
	s.mu.Unlock()
	return ch
}

// closeStream ends a named stream's connection ch: its watch and its
// window's client go, and the stream is forgotten, only while the name is
// still ch's (D212). A tab connecting again after a drop keeps its stream's
// name, and the old connection is often found gone only after the new one
// opened: its end must leave the new one's watch and client alone.
func (s *Server) closeStream(key string, ch chan struct{}) {
	s.mu.Lock()
	mine := s.streams[key] == ch
	if mine {
		delete(s.streams, key)
		delete(s.watch, key)
	}
	s.mu.Unlock()
	if mine {
		s.closeTerm(key)
	}
}

// closeTerm ends the stream's client, if it has one.
func (s *Server) closeTerm(key string) {
	s.mu.Lock()
	t := s.terms[key]
	delete(s.terms, key)
	s.mu.Unlock()
	if t != nil {
		if st := t.stream(); st != nil {
			_ = st.Close()
		}
	}
}

func (s *Server) termOf(key string) *term {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.terms[key]
}

// termCmd answers term-open, term-in, term-size and term-close (D168).
func (s *Server) termCmd(w http.ResponseWriter, ctx context.Context, d *Device, c Cmd) {
	if c.Stream == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	key := watchKey(d.ID, c.Stream)
	switch c.Op {
	case "term-open":
		a, ok := s.Engine.(Attacher)
		if !ok {
			http.Error(w, "no whole window here", http.StatusNotImplemented)
			return
		}
		s.mu.Lock()
		wake := s.streams[key]
		s.mu.Unlock()
		if wake == nil {
			http.Error(w, "no such stream", http.StatusConflict)
			return
		}
		if !s.isProject(ctx, c.Project) {
			http.Error(w, "no such project", http.StatusNotFound)
			return
		}
		s.closeTerm(key)
		t := &term{wake: wake, name: "peer-" + c.Stream, next: max(c.Seq, 0), turn: make(chan struct{})}
		if c.Z == Deflate {
			t.z, _ = flate.NewWriter(&t.zbuf, flate.BestSpeed) // a valid level: no error
		}
		cols, rows := clamp(c.Cols, minCols, maxCols), clamp(c.Rows, minRows, maxRows)
		st, err := a.Attach(ctx, c.Project, c.Pane, t.name, cols, rows, t)
		if err != nil {
			http.Error(w, "could not attach", http.StatusBadGateway)
			return
		}
		t.mu.Lock()
		t.s = st
		t.mu.Unlock()
		s.mu.Lock()
		if s.streams[key] != wake {
			// The stream ended while the client attached.
			s.mu.Unlock()
			_ = st.Close()
			http.Error(w, "no such stream", http.StatusConflict)
			return
		}
		if s.terms == nil {
			s.terms = map[string]*term{}
		}
		s.terms[key] = t
		s.mu.Unlock()
		// Output the client wrote while it attached woke the stream before
		// the window was its own (T186.2): it goes out now.
		poke(wake)
		go func() {
			<-st.Done()
			poke(wake) // its end goes out
		}()
		w.WriteHeader(http.StatusNoContent)
	case "term-in":
		if d.ReadOnly {
			http.Error(w, "this device only watches", http.StatusForbidden)
			return
		}
		b, err := base64.StdEncoding.DecodeString(c.Data)
		if err != nil || len(b) == 0 || len(b) > MaxTermIn {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		t := s.termOf(key)
		if t == nil || t.stream() == nil || t.input(ctx, t.stream(), c.Seq, b) != nil {
			http.Error(w, "no window open", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "term-size":
		t := s.termOf(key)
		if t == nil || t.stream() == nil {
			http.Error(w, "no window open", http.StatusConflict)
			return
		}
		_ = t.stream().Resize(clamp(c.Cols, minCols, maxCols), clamp(c.Rows, minRows, maxRows))
		w.WriteHeader(http.StatusNoContent)
	case "term-close":
		s.closeTerm(key)
		w.WriteHeader(http.StatusNoContent)
	}
}

func clamp(v, lo, hi int) int { return min(max(v, lo), hi) }

// sendTerm sends what the stream's client has for it: its output, its pad
// when that changed (D178), then term-end once it has ended (with the
// engine's reason). The output goes before the pad is read, so it never
// waits for that engine call (D197). mine is the stream's wake-up: a window
// opened on a newer stream of the same name is that one's alone (its
// output, its deflate stream). false: a send failed, or device id was
// removed; while it is locked, its window waits (D245).
func (s *Server) sendTerm(ctx context.Context, id, key string, mine chan struct{}, send func(any) bool) bool {
	t := s.termOf(key)
	if t == nil || t.wake != mine {
		return true
	}
	switch s.may(id) {
	case http.StatusUnauthorized:
		return false
	case http.StatusLocked:
		return true
	}
	st := t.stream()
	ended := st != nil && closed(st.Done()) // every write is in before Done
	now := s.now()
	t.mu.Lock()
	buf := t.buf
	t.buf = nil
	sendEnd := ended && !t.endSent
	if sendEnd {
		t.endSent = true
	}
	// A window that draws may have a new pad: read it at most every
	// padEvery, and once more after its last output.
	t.padDue = t.padDue || len(buf) > 0
	readPad := t.padDue && !ended && now.Sub(t.padAt) >= padEvery
	if readPad {
		t.padDue, t.padAt = false, now
	}
	t.mu.Unlock()
	for len(buf) > 0 {
		switch s.may(id) { // since buf was taken (D245)
		case http.StatusUnauthorized:
			return false
		case http.StatusLocked:
			t.mu.Lock()
			t.buf = append(buf, t.buf...)
			t.padDue, t.endSent = true, false
			t.mu.Unlock()
			return true
		}
		n := min(len(buf), termChunk)
		if !send(t.output(buf[:n])) {
			return false
		}
		buf = buf[n:]
	}
	var out []any
	if p, ok := s.Engine.(Padder); ok && readPad {
		if pad, err := p.Pad(ctx, t.name); err == nil && pad.N >= 0 {
			t.mu.Lock()
			changed := !t.padSent || pad != t.pad
			t.pad, t.padSent = pad, true
			t.mu.Unlock()
			if changed {
				out = append(out, map[string]any{"t": "term-pad", "n": pad.N, "busy": pad.Busy})
			}
		}
	}
	if sendEnd {
		reason, err := st.Wait()
		if errors.Is(err, errTooSlow) {
			reason = "too slow"
		}
		out = append(out, map[string]any{"t": "term-end", "reason": reason})
		s.mu.Lock()
		if s.terms[key] == t {
			delete(s.terms, key)
		}
		s.mu.Unlock()
	}
	for _, m := range out {
		if !send(m) {
			return false
		}
	}
	return true
}
