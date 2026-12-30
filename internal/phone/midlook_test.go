package phone

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// midEngine runs during once in the middle of its next look at what (the
// screen, the agents, a project's changes): after the server found the
// device paired and unlocked, before it has what it sends.
type midEngine struct {
	attachEngine
	mid    sync.Mutex
	what   string
	during func()
}

func (e *midEngine) next(what string, during func()) {
	e.mid.Lock()
	defer e.mid.Unlock()
	e.what, e.during = what, during
}

func (e *midEngine) at(what string) {
	e.mid.Lock()
	f := e.during
	if e.what != what || f == nil {
		e.mid.Unlock()
		return
	}
	e.during = nil
	e.mid.Unlock()
	f()
}

func (e *midEngine) show(text string) {
	e.fakeEngine.mu.Lock()
	defer e.fakeEngine.mu.Unlock()
	e.screen = text
}

func (e *midEngine) Screen(ctx context.Context, pane string, lines int) (Screen, error) {
	e.at("screen")
	return e.attachEngine.Screen(ctx, pane, lines)
}

func (e *midEngine) Projects(ctx context.Context) ([]Project, error) {
	e.at("projects")
	return e.attachEngine.Projects(ctx)
}

func (e *midEngine) Changes(context.Context, string) ([]Change, error) {
	e.at("changes")
	return []Change{{Path: "secret.txt"}}, nil
}

func (e *midEngine) Diff(context.Context, string, string, bool) (string, bool, error) {
	return "", false, nil
}

func newMid(t *testing.T) (*midEngine, *Server, *phone, *Store) {
	t.Helper()
	eng := &midEngine{}
	eng.show("before")
	s := &Server{Store: &Store{Dir: t.TempDir()}, Engine: eng, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	return eng, s, pairWith(t, s), s.Store
}

// lockable gives the phone a lock, in use.
func lockable(t *testing.T, s *Server, id string) {
	t.Helper()
	s.keepUnlocked(id)
	if err := s.Store.SetLock(id, &Passkey{ID: "x"}); err != nil {
		t.Fatal(err)
	}
}

// drain reads messages until quiet for a while or the end, and returns
// them as one text and whether the stream ended.
func drain(ch <-chan map[string]any, quiet time.Duration) (string, bool) {
	var sb strings.Builder
	for {
		select {
		case m, ok := <-ch:
			if !ok {
				return sb.String(), true
			}
			b, _ := json.Marshal(m)
			sb.Write(append(b, '\n'))
		case <-time.After(quiet):
			return sb.String(), false
		}
	}
}

// until reads messages until each of want is in one, and a while longer.
func until(t *testing.T, ch <-chan map[string]any, want ...string) string {
	t.Helper()
	var got string
	for end := time.Now().Add(5 * time.Second); ; {
		more, ended := drain(ch, 200*time.Millisecond)
		got += more
		missing := ""
		for _, w := range want {
			if !strings.Contains(got, w) {
				missing = w
			}
		}
		if missing == "" && !ended {
			return got
		}
		if ended || time.Now().After(end) {
			t.Fatalf("ended %v, no %s in %s", ended, missing, got)
		}
	}
}

// TestRemovedInTheMiddle (D245): a device removed while the server reads
// what it is about to send does not get that: its stream ends, its poll and
// its command are answered 401.
func TestRemovedInTheMiddle(t *testing.T) {
	forget := func(t *testing.T, e *midEngine, st *Store, id string) func() {
		return func() {
			if err := st.Forget(id); err != nil {
				t.Error(err)
			}
			e.show("after")
		}
	}
	t.Run("stream", func(t *testing.T) {
		eng, _, p, st := newMid(t)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ch, _ := p.events(ctx)
		p.cmd(map[string]any{"op": "watch", "pane": "%1"})
		next(t, ch, "screen")
		eng.next("screen", forget(t, eng, st, p.id))
		if got, ended := drain(ch, 3*time.Second); !ended || got != "" {
			t.Fatalf("ended %v, sent %s", ended, got)
		}
	})
	t.Run("poll", func(t *testing.T) {
		eng, _, p, st := newMid(t)
		eng.next("projects", forget(t, eng, st, p.id))
		if code, m := p.pollOnce(true, ""); code != http.StatusUnauthorized {
			t.Fatalf("%d %v", code, m)
		}
	})
	t.Run("command", func(t *testing.T) {
		eng, _, p, st := newMid(t)
		eng.next("changes", forget(t, eng, st, p.id))
		if code, m := p.reply(map[string]any{"op": "changes", "project": "api-1"}); code != http.StatusUnauthorized {
			t.Fatalf("%d %v", code, m)
		}
	})
	t.Run("window", func(t *testing.T) {
		eng, s, p, st := newMid(t)
		s.AgentsEvery = time.Hour // only the window's output wakes the stream
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ch := p.eventsOn(ctx, "tab1")
		if code := p.cmd(map[string]any{"op": "term-open", "stream": "tab1", "project": "api-1", "cols": 80, "rows": 24}); code != http.StatusNoContent {
			t.Fatal(code)
		}
		termText(t, ch, "window of api-1")
		// Removed by another process, whose wake has not come yet.
		if err := st.locked(func() error { return st.write("devices.json", []Device{}) }); err != nil {
			t.Fatal(err)
		}
		_, _ = eng.last().write("after")
		if got, ended := drain(ch, 3*time.Second); !ended || strings.Contains(got, `"term"`) {
			t.Fatalf("ended %v, sent %s", ended, got)
		}
	})
	t.Run("notification", func(t *testing.T) {
		eng, s, p, st := newMid(t)
		svc := &pushService{}
		ps := httptest.NewTLSServer(svc)
		defer ps.Close()
		letPushHost(t, ps.URL)
		v, err := st.VAPID()
		if err != nil {
			t.Fatal(err)
		}
		n := &Server{Store: st, Engine: eng, Vapid: v, PushClient: ps.Client(), Now: s.Now}
		br, sub := newBrowser(t, ps.URL+"/push/abc")
		if err := st.SetPush(p.id, &sub); err != nil {
			t.Fatal(err)
		}
		was := map[string]seen{"%1": {state: "working"}} // blocked by now
		eng.next("projects", func() { lockable(t, s, p.id) })
		n.notifyOnce(context.Background(), was)
		if svc.count() != 1 {
			t.Fatalf("pushes: %d", svc.count())
		}
		if b := string(br.open(t, svc.bodies[0])); strings.Contains(b, "api") {
			t.Errorf("locked in the middle, told %s", b)
		}
		eng.next("projects", forget(t, eng, st, p.id))
		n.notifyOnce(context.Background(), was)
		if svc.count() != 1 {
			t.Error("a removed device was notified")
		}
	})
}

// TestLockedInTheMiddle (D245): the same for a phone that gets locked: it is
// told that it is, no more, and gets everything again once unlocked.
func TestLockedInTheMiddle(t *testing.T) {
	t.Run("stream", func(t *testing.T) {
		eng, s, p, _ := newMid(t)
		lockable(t, s, p.id)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ch, _ := p.events(ctx)
		p.cmd(map[string]any{"op": "watch", "pane": "%1"})
		next(t, ch, "screen")
		eng.next("screen", func() { s.relock(p.id); eng.show("after") })
		if got := until(t, ch, `"locked":true`); strings.Count(got, "\n") != 1 {
			t.Fatalf("sent %s", got)
		}
		s.keepUnlocked(p.id)
		s.wake(p.id)
		until(t, ch, `"t":"hello"`, `"t":"agents"`, `%1: after`)
	})
	t.Run("command", func(t *testing.T) {
		eng, s, p, _ := newMid(t)
		lockable(t, s, p.id)
		eng.next("changes", func() { s.relock(p.id) })
		if code, m := p.reply(map[string]any{"op": "changes", "project": "api-1"}); code != http.StatusLocked {
			t.Fatalf("%d %v", code, m)
		}
	})
}

// TestTermLocked (D245): a locked device's whole window sends nothing; what
// it drew meanwhile comes once unlocked, in order, and waiting for that
// does not keep the stream busy.
func TestTermLocked(t *testing.T) {
	eng, s, p, _ := newMid(t)
	lockable(t, s, p.id)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := p.eventsOn(ctx, "tab1")
	if code := p.cmd(map[string]any{"op": "term-open", "stream": "tab1", "project": "api-1", "cols": 80, "rows": 24}); code != http.StatusNoContent {
		t.Fatal(code)
	}
	termText(t, ch, "window of api-1")
	s.relock(p.id)
	_, _ = eng.last().write("one ")
	_, _ = eng.last().write("two")
	if got, ended := drain(ch, 300*time.Millisecond); ended || strings.Contains(got, `"term"`) {
		t.Fatalf("ended %v, a locked phone was sent %s", ended, got)
	}
	f := &feed{stream: "tab1", locked: true}
	if d := s.idleFor(f, watchKey(p.id, "tab1"), time.Time{}); d <= 0 {
		t.Errorf("it waits %v while locked", d)
	}
	s.keepUnlocked(p.id)
	s.wake(p.id)
	termText(t, ch, "one two")

	// Its end waits too.
	s.relock(p.id)
	eng.last().end("bye")
	if got, ended := drain(ch, 300*time.Millisecond); ended || strings.Contains(got, `"term`) {
		t.Fatalf("ended %v, a locked phone was sent %s", ended, got)
	}
	s.keepUnlocked(p.id)
	s.wake(p.id)
	if m := next(t, ch, "term-end"); m["reason"] != "bye" {
		t.Fatalf("the end: %v", m)
	}
}

// TestTermCutShort (D245): locked while a long output goes out, the rest
// waits and comes in order; removed, the rest never comes.
func TestTermCutShort(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	if err := st.write("devices.json", []Device{{ID: "d", Lock: &Passkey{ID: "x"}}}); err != nil {
		t.Fatal(err)
	}
	want := strings.Repeat("0123456789", termChunk/4) // three chunks
	mine := make(chan struct{}, 1)
	w := &term{wake: mine, buf: []byte(want), turn: make(chan struct{})}
	s := &Server{Store: st, terms: map[string]*term{"d/s": w}}
	var got strings.Builder
	var after func()
	send := func(m any) bool {
		b, err := base64.StdEncoding.DecodeString(m.(map[string]any)["b"].(string))
		if err != nil {
			t.Fatal(err)
		}
		got.Write(b)
		after()
		return true
	}
	s.keepUnlocked("d")
	after = func() {
		s.relock("d")
		if got.Len() == termChunk {
			_, _ = w.Write([]byte("later"))
		}
	}
	if !s.sendTerm(context.Background(), "d", "d/s", mine, send) || got.Len() != termChunk {
		t.Fatalf("locked after one chunk of %d, sent %d", termChunk, got.Len())
	}
	if !s.sendTerm(context.Background(), "d", "d/s", mine, send) || got.Len() != termChunk {
		t.Fatalf("still locked, sent %d", got.Len())
	}
	s.keepUnlocked("d")
	after = func() {}
	if !s.sendTerm(context.Background(), "d", "d/s", mine, send) || got.String() != want+"later" {
		t.Fatalf("unlocked, %d of %d sent, in order: %v", got.Len(), len(want)+5, strings.HasPrefix(want+"later", got.String()))
	}
	got.Reset()
	_, _ = w.Write([]byte(want))
	after = func() { _ = st.Forget("d") }
	if s.sendTerm(context.Background(), "d", "d/s", mine, send) || got.Len() != termChunk {
		t.Fatalf("removed after one chunk, sent %d", got.Len())
	}
}
