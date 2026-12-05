package phone

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

// guestEngine is fakeEngine with a terminal and a pane to start agents in.
type guestEngine struct{ fakeEngine }

func (g *guestEngine) Projects(context.Context) ([]Project, error) {
	return []Project{{
		Name: "api", Session: "api-1", Pane: "%9", Agents: []Agent{{Pane: "%1", CLI: "claude", State: "blocked"}},
		Shells: []Shell{{Pane: "%5", Cmd: "zsh"}},
	}}, nil
}

// pairGuest pairs a guest with s (D160).
func pairGuest(t *testing.T, s *Server) *phone {
	t.Helper()
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { close(s.Done); srv.Close() })
	p, err := s.Store.NewPairingFor(time.Now(), true)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(srv.URL+"/api/pair", "application/json", strings.NewReader(`{"token":"`+p.Token+`","name":"i-mux on a friend's"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct{ ID string }
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&out) != nil {
		t.Fatalf("pair: %s", resp.Status)
	}
	k, _ := ParseKey(p.Key)
	return &phone{t: t, srv: srv, id: out.ID, key: k}
}

// TestGuest (D160): a guest starts read only; it sees the agents only (no
// terminal, no pane to start one); everything but watching, reading,
// typing (once allowed), answering, notifications and its lock is refused.
func TestGuest(t *testing.T) {
	eng := &guestEngine{fakeEngine{screen: "hi"}}
	st := &Store{Dir: t.TempDir()}
	s := &Server{Store: st, Engine: eng, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond, Images: t.TempDir()}
	g := pairGuest(t, s)
	d := st.Device(g.id)
	if d == nil || !d.Guest || !d.ReadOnly {
		t.Fatalf("device %+v", d)
	}
	code, ms := g.pollOnce(true, "")
	if code != 200 || len(ms) < 2 {
		t.Fatalf("poll %d %v", code, kinds(ms))
	}
	hello, agents := ms[0], ms[1]
	if hello["guest"] != true || hello["clis"] != nil || hello["folders"] != false || hello["changes"] != false || hello["read_only"] != true {
		t.Errorf("hello %v", hello)
	}
	b, _ := json.Marshal(agents["projects"])
	if strings.Contains(string(b), "%5") || strings.Contains(string(b), "%9") || !strings.Contains(string(b), "%1") {
		t.Errorf("a guest's projects: %s", b)
	}
	for _, c := range []map[string]any{
		{"op": "files", "project": "api-1"},
		{"op": "file", "project": "api-1", "path": "a"},
		{"op": "download", "project": "api-1", "path": "a"},
		{"op": "git", "project": "api-1"},
		{"op": "git-do", "project": "api-1"},
		{"op": "branches", "project": "api-1"},
		{"op": "changes", "project": "api-1"},
		{"op": "diff", "project": "api-1", "path": "a"},
		{"op": "act", "act": "close", "pane": "%1"},
		{"op": "act", "act": "new", "pane": "%9", "cli": "claude"},
		{"op": "approve", "on": true},
		{"op": "off"},
		{"op": "limits"},
	} {
		if code := g.cmd(c); code != http.StatusForbidden {
			t.Errorf("%v: %d, want 403", c, code)
		}
	}
	if code := g.cmd(map[string]any{"op": "watch", "pane": "%5"}); code != http.StatusNotFound {
		t.Errorf("a terminal watched: %d", code)
	}
	if code := g.cmd(map[string]any{"op": "watch", "pane": "%1"}); code != http.StatusNoContent {
		t.Errorf("watch: %d", code)
	}
	if code := g.cmd(map[string]any{"op": "send", "pane": "%1", "text": "hi"}); code != http.StatusForbidden {
		t.Errorf("send while read only: %d", code)
	}
	// The owner allows control: it may type to the agent, still not to a
	// terminal.
	if err := st.SetReadOnly(g.id, false); err != nil {
		t.Fatal(err)
	}
	if code := g.cmd(map[string]any{"op": "send", "pane": "%1", "text": "yes", "keys": []string{"Enter"}}); code != http.StatusNoContent {
		t.Errorf("send: %d", code)
	}
	if code := g.cmd(map[string]any{"op": "send", "pane": "%5", "text": "rm -rf ~"}); code != http.StatusNotFound {
		t.Errorf("send to a terminal: %d", code)
	}
	if strings.Contains(strings.Join(eng.sent, " "), "rm -rf") {
		t.Fatal("a guest typed into a terminal")
	}
}

// TestOwnersDeviceIsNoGuest: a pairing for one of the user's devices is not
// a guest's and starts with control, as before.
func TestOwnersDeviceIsNoGuest(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	p, _ := st.NewPairing(time.Now())
	d, err := st.Pair(p.Token, "phone", false, time.Now())
	if err != nil || d.Guest || d.ReadOnly {
		t.Fatalf("%+v %v", d, err)
	}
}

// TestHelloAgainOnReadOnly (D160): a device made read only, or allowed
// control, while it polls gets a new hello that says so.
func TestHelloAgainOnReadOnly(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	s := &Server{Store: st, Engine: &fakeEngine{screen: "hi"}, Every: 10 * time.Millisecond, AgentsEvery: time.Hour}
	g := pairGuest(t, s)
	if _, ms := g.pollOnce(true, ""); len(ms) == 0 || ms[0]["read_only"] != true {
		t.Fatalf("first %v", ms)
	}
	if err := st.SetReadOnly(g.id, false); err != nil {
		t.Fatal(err)
	}
	_, ms := g.pollOnce(false, "")
	if len(ms) != 1 || ms[0]["t"] != "hello" || ms[0]["read_only"] != false {
		t.Fatalf("after allowing: %v", ms)
	}
}

// TestServerVersion (D163): the server says its version; one of another
// version is stale and restarted by Ensure.
func TestServerVersion(t *testing.T) {
	old := version.Version
	version.Version = "v0.97.1"
	t.Cleanup(func() { version.Version = old })
	if (&Info{Version: "v0.97.1"}).Stale() || !(&Info{Version: "v0.96.2"}).Stale() || !(&Info{}).Stale() {
		t.Fatal("Stale")
	}
}

// TestForgetWhileTouched (D163): a device removed while the server writes
// its last-seen time at each of its messages stays removed.
func TestForgetWhileTouched(t *testing.T) {
	for round := range 20 {
		st := &Store{Dir: t.TempDir()}
		p, _ := st.NewPairing(time.Now())
		d, err := st.Pair(p.Token, "phone", false, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				select {
				case <-stop:
					return
				default:
					st.Touch(d.ID, time.Now())
				}
			}
		}()
		time.Sleep(2 * time.Millisecond)
		if err := st.Forget(d.ID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
		close(stop)
		<-done
		if st.Device(d.ID) != nil {
			t.Fatalf("round %d: a removed device came back", round)
		}
	}
}

// TestRemovedDeviceSeesNothing (D164): a device removed while its stream is
// open gets nothing more and its stream ends; a waiting poll is answered
// 401.
func TestRemovedDeviceSeesNothing(t *testing.T) {
	eng := &fakeEngine{screen: "secret"}
	p, st := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ch, code := p.events(ctx)
	if code != 200 {
		t.Fatalf("events %d", code)
	}
	next(t, ch, "hello")
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%1"}); c != http.StatusNoContent {
		t.Fatalf("watch %d", c)
	}
	next(t, ch, "screen")
	if err := st.Forget(p.id); err != nil {
		t.Fatal(err)
	}
	eng.mu.Lock()
	eng.screen = "more secret"
	eng.mu.Unlock()
	for {
		select {
		case m, ok := <-ch:
			if !ok {
				goto ended
			}
			if b, _ := json.Marshal(m); strings.Contains(string(b), "more secret") {
				t.Fatalf("a removed device was sent %s", b)
			}
		case <-ctx.Done():
			t.Fatal("the stream of a removed device did not end")
		}
	}
ended:
	// A poll waiting when it is removed.
	p2, st2 := newPhone(t, &fakeEngine{screen: "x"})
	if code, _ := p2.pollOnce(true, ""); code != 200 {
		t.Fatal("first poll")
	}
	old := PollWait
	PollWait = 3 * time.Second
	t.Cleanup(func() { PollWait = old })
	done := make(chan int, 1)
	go func() { c, _ := p2.pollOnce(false, ""); done <- c }()
	time.Sleep(200 * time.Millisecond)
	if err := st2.Forget(p2.id); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-done:
		if c != http.StatusUnauthorized {
			t.Errorf("waiting poll: %d, want 401", c)
		}
	case <-time.After(2 * time.Second):
		t.Error("the waiting poll went on after the removal")
	}
}

// TestStreamsWatchTheirOwn (D165): two streams of one device that name
// themselves watch a pane each; an unnamed one keeps the device's.
func TestStreamsWatchTheirOwn(t *testing.T) {
	p, _ := newPhone(t, &fakeEngine{screen: "s"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	open := func(stream string) <-chan map[string]any {
		u := p.srv.URL + "/api/events?d=" + url.QueryEscape(p.id) + "&a=" + url.QueryEscape(p.seal(map[string]any{"op": "events"})) + "&s=" + stream
		req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("stream %s: %v %v", stream, resp, err)
		}
		ch := make(chan map[string]any, 64)
		go func() {
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				if line, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
					plain, _, err := Open(p.key, p.id, line)
					if err == nil {
						var m map[string]any
						_ = json.Unmarshal(plain, &m)
						ch <- m
					}
				}
			}
		}()
		return ch
	}
	a, b := open("tabA"), open("tabB")
	next(t, a, "hello")
	next(t, b, "hello")
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%1", "stream": "tabA"}); c != http.StatusNoContent {
		t.Fatal(c)
	}
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%2", "stream": "tabB"}); c != http.StatusNoContent {
		t.Fatal(c)
	}
	if m := next(t, a, "screen"); m["pane"] != "%1" {
		t.Errorf("tab A watched %v", m["pane"])
	}
	if m := next(t, b, "screen"); m["pane"] != "%2" {
		t.Errorf("tab B watched %v", m["pane"])
	}
	// A bad name is refused.
	u := p.srv.URL + "/api/events?d=" + url.QueryEscape(p.id) + "&a=" + url.QueryEscape(p.seal(map[string]any{"op": "events"})) + "&s=" + url.QueryEscape("a b/../")
	if resp, err := http.Get(u); err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad stream name: %v %v", resp.StatusCode, err)
	}
}

// TestUnreadableDevicesKeepTheStream (D164): a devices file that cannot be
// read for a moment (Windows, while it is replaced) does not end a stream:
// only a file read whole without the device does.
func TestUnreadableDevicesKeepTheStream(t *testing.T) {
	eng := &fakeEngine{screen: "one"}
	p, st := newPhone(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ch, code := p.events(ctx)
	if code != 200 {
		t.Fatalf("events %d", code)
	}
	next(t, ch, "hello")
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%1"}); c != http.StatusNoContent {
		t.Fatalf("watch %d", c)
	}
	next(t, ch, "screen")
	file := filepath.Join(st.Dir, "devices.json")
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{half a fi"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng.mu.Lock()
	eng.screen = "two"
	eng.mu.Unlock()
	if m := next(t, ch, "screen"); !strings.Contains(fmt.Sprint(m["screen"]), "two") {
		t.Fatalf("screen %v", m)
	}
	if err := os.WriteFile(file, good, 0o600); err != nil {
		t.Fatal(err)
	}
}
