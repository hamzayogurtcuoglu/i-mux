package phone

import (
	"context"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// restingServer is a test server whose streams have nothing due for an
// hour: only a wake makes them look (D180).
func restingServer(t *testing.T) (*phone, *Store) {
	t.Helper()
	st := &Store{Dir: t.TempDir()}
	s := &Server{Store: st, Engine: &fakeEngine{screen: "hi"}, Every: time.Hour, AgentsEvery: time.Hour}
	return pairWith(t, s), st
}

// within waits for a message of kind on ch for at most d.
func within(t *testing.T, ch <-chan map[string]any, kind string, d time.Duration) map[string]any {
	t.Helper()
	timeout := time.After(d)
	for {
		select {
		case m, ok := <-ch:
			if !ok {
				t.Fatalf("stream ended before %s", kind)
			}
			if m["t"] == kind {
				return m
			}
		case <-timeout:
			t.Fatalf("no %s within %v", kind, d)
		}
	}
}

// TestDeviceChangeWakesStreams (D180, D164): a stream with nothing due
// looks again at once when its device is made read only, and ends at once
// when it is removed; a poll waiting is answered 401 at once.
func TestDeviceChangeWakesStreams(t *testing.T) {
	p, st := restingServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch, code := p.events(ctx)
	if code != 200 {
		t.Fatalf("events %d", code)
	}
	within(t, ch, "hello", time.Second)
	within(t, ch, "agents", time.Second)
	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if h := within(t, ch, "hello", time.Second); h["read_only"] != true {
		t.Errorf("hello after read only: %v", h)
	}
	// Only when it was seen last: nothing new.
	st.Touch(p.id, time.Now().Add(time.Minute))
	select {
	case m := <-ch:
		t.Errorf("a message for a device only seen: %v", m)
	case <-time.After(200 * time.Millisecond):
	}

	if c, _ := p.pollOnce(true, ""); c != 200 { // the feed's hello, at once
		t.Fatalf("first poll %d", c)
	}
	done := make(chan int, 1)
	go func() { c, _ := p.pollOnce(false, ""); done <- c }()
	time.Sleep(200 * time.Millisecond) // the poll waits
	if err := st.Forget(p.id); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				goto ended
			}
		case <-time.After(time.Second):
			t.Fatal("the stream of a removed device did not end at once")
		}
	}
ended:
	select {
	case c := <-done:
		if c != http.StatusUnauthorized {
			t.Errorf("the waiting poll: %d", c)
		}
	case <-time.After(time.Second):
		t.Error("the waiting poll was not answered at once")
	}
}

// TestRequestWakesEveryStream (D180, D165): a watch for a named stream shows
// its screen at once though another stream of the device opened after it.
func TestRequestWakesEveryStream(t *testing.T) {
	p, _ := restingServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tab := p.eventsOn(ctx, "tabA")
	within(t, tab, "hello", time.Second)
	main, code := p.events(ctx)
	if code != 200 {
		t.Fatalf("events %d", code)
	}
	within(t, main, "hello", time.Second)
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%1", "stream": "tabA"}); c != http.StatusNoContent {
		t.Fatalf("watch %d", c)
	}
	if m := within(t, tab, "screen", time.Second); m["pane"] != "%1" {
		t.Errorf("screen %v", m)
	}
}

// TestServerPID (D180): another process wakes the server only while it
// holds server.lock: a pid in server.json alone, maybe another program's
// by now, is never woken.
func TestServerPID(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	if pid := st.serverPID(); pid != 0 {
		t.Fatalf("no server: %d", pid)
	}
	if err := st.write("server.json", Info{PID: 4242, Port: 7655}); err != nil {
		t.Fatal(err)
	}
	if pid := st.serverPID(); pid != 0 {
		t.Fatalf("a server.json left behind gave %d", pid)
	}
	lock, err := st.holdServerLock()
	if err != nil {
		t.Fatal(err)
	}
	if pid := st.serverPID(); pid != 4242 {
		t.Errorf("the server holding its lock: %d", pid)
	}
	if _, err := st.holdServerLock(); err == nil {
		t.Error("a second server took the lock")
	}
	lock.Close()
	if pid := st.serverPID(); pid != 0 {
		t.Errorf("after the server let go: %d", pid)
	}
	if _, err := os.Stat(st.file("server.lock")); err != nil {
		t.Errorf("the lock file: %v", err)
	}

	// Another process looking holds the lock a moment: a server starting
	// then still takes it.
	look, err := os.OpenFile(st.file("server.lock"), os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer look.Close()
	if got, err := sysx.Lock(look, false); err != nil || !got {
		t.Fatalf("the look's lock: %v %v", got, err)
	}
	released := make(chan struct{})
	go func() {
		time.Sleep(20 * time.Millisecond)
		_ = sysx.Unlock(look)
		close(released)
	}()
	lock, err = st.holdServerLock()
	<-released
	if err != nil {
		t.Fatalf("a server starting while another process looked: %v", err)
	}
	lock.Close()
}

// slowLook is fakeEngine whose screen takes took to look at.
type slowLook struct {
	*fakeEngine
	took func()
}

func (e slowLook) Screen(ctx context.Context, pane string, lines int) (Screen, error) {
	e.took()
	return e.fakeEngine.Screen(ctx, pane, lines)
}

// TestScreenEveryFromItsLook (T159.3): a watched screen is looked at every
// Every counted from when its look began, as the ticker kept it: the time a
// look takes is not added to the wait.
func TestScreenEveryFromItsLook(t *testing.T) {
	var mu sync.Mutex
	clock := time.Unix(1_000_000, 0)
	now := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return clock
	}
	st := &Store{Dir: t.TempDir()}
	pend, err := st.NewPairing(now())
	if err != nil {
		t.Fatal(err)
	}
	d, err := st.Pair(pend.Token, "test phone", false, now())
	if err != nil {
		t.Fatal(err)
	}
	eng := slowLook{&fakeEngine{screen: "hi"}, func() {
		mu.Lock()
		clock = clock.Add(200 * time.Millisecond)
		mu.Unlock()
	}}
	s := &Server{Store: st, Engine: eng, Now: now, Every: 250 * time.Millisecond, AgentsEvery: time.Hour}
	key := watchKey(d.ID, "")
	s.watch = map[string]watch{key: {pane: "%1"}}
	f := &feed{}
	if msgs, gone := s.collect(context.Background(), f, &d); gone || len(msgs) == 0 {
		t.Fatalf("the first look: %v %v", msgs, gone)
	}
	if got := s.idleFor(f, key, time.Time{}); got != 50*time.Millisecond {
		t.Errorf("the next look in %v, want 50ms: 250ms from when the 200ms look began", got)
	}
}

// TestLockSetStaysUnlocked (D117, D180): a stream open while its phone turns
// the lock on is not sent the lock screen: saving the lock wakes the stream,
// and the phone is unlocked before that.
func TestLockSetStaysUnlocked(t *testing.T) {
	p, st := restingServer(t)
	// As the real server: it holds server.lock and server.json names it, so
	// the saving looks there after the wake too (no signal: it is itself).
	if err := st.write("server.json", Info{PID: os.Getpid(), Port: 7655}); err != nil {
		t.Fatal(err)
	}
	lock, err := st.holdServerLock()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ch, code := p.events(ctx)
	if code != 200 {
		t.Fatalf("events %d", code)
	}
	within(t, ch, "hello", time.Second)
	a := newAuthenticator(t, AlgES256)
	for range 20 {
		if code := p.cmd(map[string]any{"op": "lock-set", "cred": a.create(t, p.challenge())}); code != http.StatusNoContent {
			t.Fatalf("lock-set: %d", code)
		}
		if code := p.cmd(map[string]any{"op": "lock-off"}); code != http.StatusNoContent {
			t.Fatalf("lock-off: %d", code)
		}
	}
	for {
		select {
		case m := <-ch:
			if m["t"] == "hello" && m["locked"] == true {
				t.Fatalf("the lock screen as the lock was turned on: %v", m)
			}
		case <-time.After(300 * time.Millisecond):
			return
		}
	}
}
