package phone

// A linked computer's project, whole (D168): a client of the engine whose
// terminal is a stream (i-mux-core's E19), attached to the project's
// session, one per named stream; its output goes out on that stream.

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"sync"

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
)

var errTooSlow = errors.New("phone: the stream did not take the output")

// term is a stream's client and the output it has not sent yet.
type term struct {
	wake chan struct{} // its stream's

	mu      sync.Mutex
	s       engine.Stream
	buf     []byte
	endSent bool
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

// closeStream ends a named stream's client and forgets the stream.
func (s *Server) closeStream(key string, ch chan struct{}) {
	s.mu.Lock()
	if s.streams[key] == ch {
		delete(s.streams, key)
	}
	s.mu.Unlock()
	s.closeTerm(key)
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
		t := &term{wake: wake}
		cols, rows := clamp(c.Cols, minCols, maxCols), clamp(c.Rows, minRows, maxRows)
		st, err := a.Attach(ctx, c.Project, c.Pane, "peer-"+c.Stream, cols, rows, t)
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
		if t == nil || t.stream() == nil || t.stream().Input(b) != nil {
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

// termMessages is what the stream's client has for it: its output, then
// term-end once it has ended (with the engine's reason).
func (s *Server) termMessages(key string) []any {
	t := s.termOf(key)
	if t == nil {
		return nil
	}
	st := t.stream()
	ended := st != nil && closed(st.Done()) // every write is in before Done
	t.mu.Lock()
	buf := t.buf
	t.buf = nil
	sendEnd := ended && !t.endSent
	if sendEnd {
		t.endSent = true
	}
	t.mu.Unlock()
	var out []any
	for len(buf) > 0 {
		n := min(len(buf), termChunk)
		out = append(out, map[string]any{"t": "term", "b": base64.StdEncoding.EncodeToString(buf[:n])})
		buf = buf[n:]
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
	return out
}
