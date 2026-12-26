package phone

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// TestSeal: sealed for one device opens with its key and id only, and any
// change to the message is refused.
func TestSeal(t *testing.T) {
	k, _ := NewKey()
	other, _ := NewKey()
	s, err := Seal(k, "dev1", []byte(`{"ts":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if plain, _, err := Open(k, "dev1", s); err != nil || string(plain) != `{"ts":1}` {
		t.Fatalf("open: %q %v", plain, err)
	}
	if _, _, err := Open(other, "dev1", s); !errors.Is(err, ErrSeal) {
		t.Error("another key opened it")
	}
	if _, _, err := Open(k, "dev2", s); !errors.Is(err, ErrSeal) {
		t.Error("another device's id opened it")
	}
	b, _ := b64.DecodeString(s)
	b[len(b)-1] ^= 1
	if _, _, err := Open(k, "dev1", b64.EncodeToString(b)); !errors.Is(err, ErrSeal) {
		t.Error("a changed message opened")
	}
	if k2, err := ParseKey(k.String()); err != nil || k2 != k {
		t.Error("key round trip")
	}
	if _, err := ParseKey("short"); err == nil {
		t.Error("a short key parsed")
	}
}

// TestGuard: a message's time must be within a minute, and a nonce is
// taken once.
func TestGuard(t *testing.T) {
	var g Guard
	now := time.Unix(1_800_000_000, 0)
	if err := g.Check("a", now.UnixMilli(), now); err != nil {
		t.Fatal(err)
	}
	if err := g.Check("a", now.UnixMilli(), now); !errors.Is(err, ErrStale) {
		t.Error("a replay was taken")
	}
	if err := g.Check("b", now.Add(-2*time.Minute).UnixMilli(), now); !errors.Is(err, ErrStale) {
		t.Error("an old message was taken")
	}
	if err := g.Check("c", now.Add(2*time.Minute).UnixMilli(), now); !errors.Is(err, ErrStale) {
		t.Error("a message from the future was taken")
	}
}

// TestGuardRestart (D132): a server that started anew forgot the nonces it
// saw, so a message sealed before its start is refused (a lagging clock's
// few seconds aside), while what comes after it is taken once.
func TestGuardRestart(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	g := Guard{Start: start}
	now := start.Add(10 * time.Second)
	if err := g.Check("before", start.Add(-30*time.Second).UnixMilli(), now); !errors.Is(err, ErrStale) {
		t.Error("a message from before the restart was taken")
	}
	if err := g.Check("lag", start.Add(-StartGrace/2).UnixMilli(), now); err != nil {
		t.Errorf("a clock a little behind: %v", err)
	}
	if err := g.Check("after", start.Add(time.Second).UnixMilli(), now); err != nil {
		t.Fatal(err)
	}
	if err := g.Check("after", start.Add(time.Second).UnixMilli(), now); !errors.Is(err, ErrStale) {
		t.Error("a replay after the restart was taken")
	}
}

// TestPairing: a pairing is used once and only in time; devices can be
// made read-only and forgotten.
func TestPairing(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	now := time.Unix(1_800_000_000, 0)
	p, err := st.NewPairing(now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseKey(p.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pair("wrong", "x", false, now); !errors.Is(err, ErrPairing) {
		t.Error("a wrong token paired")
	}
	d, err := st.Pair(p.Token, "iPhone", false, now.Add(time.Minute))
	if err != nil || d.Key != p.Key || d.Name != "iPhone" {
		t.Fatalf("pair: %+v %v", d, err)
	}
	if _, err := st.Pair(p.Token, "again", false, now); !errors.Is(err, ErrPairing) {
		t.Error("a pairing was used twice")
	}
	late, _ := st.NewPairing(now)
	if _, err := st.Pair(late.Token, "late", false, now.Add(PairFor+time.Second)); !errors.Is(err, ErrPairing) {
		t.Error("an expired pairing paired")
	}
	if st.Device(d.ID) == nil || st.Device("nope") != nil {
		t.Error("Device")
	}
	if err := st.SetReadOnly(d.ID, true); err != nil || !st.Device(d.ID).ReadOnly {
		t.Errorf("read-only: %v", err)
	}
	if err := st.Forget(d.ID); err != nil || st.Device(d.ID) != nil {
		t.Errorf("forget: %v", err)
	}
	if err := st.Forget(d.ID); !errors.Is(err, ErrNoDevice) {
		t.Error("forgot twice")
	}
}

// fakeEngine is a workspace with one project and two agents.
type fakeEngine struct {
	mu     sync.Mutex
	screen string
	sent   []string
	lines  int // the scrollback asked for last
}

func (f *fakeEngine) Projects(context.Context) ([]Project, error) {
	return []Project{{Name: "api", Branch: "main", Agents: []Agent{{Pane: "%1", CLI: "claude", State: "working"}, {Pane: "%2", CLI: "codex", State: "blocked"}}}}, nil
}

func (f *fakeEngine) Screen(_ context.Context, pane string, lines int) (Screen, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lines = lines
	text := pane + ": " + f.screen
	if lines > 0 {
		text = fmt.Sprintf("[%d earlier] ", lines) + text
	}
	return Screen{Text: text, Width: 80, Height: 24}, nil
}

func (f *fakeEngine) Send(_ context.Context, pane, text string, keys []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, pane+"|"+text+"|"+strings.Join(keys, ","))
	return nil
}

// phone is a paired phone talking to a test server.
type phone struct {
	t   *testing.T
	srv *httptest.Server
	id  string
	key Key
}

func newPhone(t *testing.T, eng Engine) (*phone, *Store) {
	t.Helper()
	return newPhoneLook(t, eng, nil)
}

func newPhoneLook(t *testing.T, eng Engine, look func() Look) (*phone, *Store) {
	t.Helper()
	st := &Store{Dir: t.TempDir()}
	s := &Server{Store: st, Engine: eng, Look: look, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	return pairWith(t, s), st
}

// pairWith serves s and pairs a phone with it.
func pairWith(t *testing.T, s *Server) *phone {
	t.Helper()
	st := s.Store
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { close(s.Done); srv.Close() })
	p, err := st.NewPairing(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(srv.URL+"/api/pair", "application/json", strings.NewReader(`{"token":"`+p.Token+`","name":"test phone"}`))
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

func (p *phone) seal(v map[string]any) string {
	p.t.Helper()
	v["ts"] = time.Now().UnixMilli()
	b, _ := json.Marshal(v)
	s, err := Seal(p.key, p.id, b)
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

func (p *phone) cmd(v map[string]any) int {
	p.t.Helper()
	body, _ := json.Marshal(map[string]string{"d": p.id, "m": p.seal(v)})
	resp, err := http.Post(p.srv.URL+"/api/cmd", "application/json", bytes.NewReader(body))
	if err != nil {
		p.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// events opens the stream and returns its decrypted messages.
func (p *phone) events(ctx context.Context) (<-chan map[string]any, int) {
	p.t.Helper()
	u := p.srv.URL + "/api/events?d=" + url.QueryEscape(p.id) + "&a=" + url.QueryEscape(p.seal(map[string]any{"op": "events"}))
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, resp.StatusCode
	}
	ch := make(chan map[string]any, 64)
	go func() {
		defer resp.Body.Close()
		defer close(ch)
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line, ok := strings.CutPrefix(sc.Text(), "data: ")
			if !ok {
				continue
			}
			plain, _, err := Open(p.key, p.id, line)
			if err != nil {
				p.t.Errorf("an event not sealed for this phone: %v", err)
				return
			}
			var m map[string]any
			_ = json.Unmarshal(plain, &m)
			ch <- m
		}
	}()
	return ch, 200
}

func next(t *testing.T, ch <-chan map[string]any, kind string) map[string]any {
	t.Helper()
	timeout := time.After(5 * time.Second)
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
			t.Fatalf("no %s", kind)
		}
	}
}

// TestServer: a paired phone gets the agents and the screen it watches,
// sealed; it types into an agent's pane; the server refuses what it must.
func TestServer(t *testing.T) {
	eng := &fakeEngine{screen: "hello"}
	p, st := newPhone(t, eng)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, code := p.events(ctx)
	if code != 200 {
		t.Fatalf("events: %d", code)
	}
	if h := next(t, ch, "hello"); h["read_only"] != false || h["name"] != "test phone" {
		t.Errorf("hello %v", h)
	}
	a := next(t, ch, "agents")
	if b, _ := json.Marshal(a["projects"]); !strings.Contains(string(b), `"pane":"%2"`) {
		t.Errorf("agents %s", b)
	}
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%2"}); c != 204 {
		t.Fatalf("watch: %d", c)
	}
	sc := next(t, ch, "screen")
	if b, _ := json.Marshal(sc["screen"]); !strings.Contains(string(b), `"text":"%2: hello"`) {
		t.Errorf("screen %s", b)
	}
	eng.mu.Lock()
	eng.screen = "changed"
	eng.mu.Unlock()
	if b, _ := json.Marshal(next(t, ch, "screen")["screen"]); !strings.Contains(string(b), "changed") {
		t.Errorf("no new screen: %s", b)
	}

	if c := p.cmd(map[string]any{"op": "send", "pane": "%2", "text": "yes please", "keys": []string{"Enter"}}); c != 204 {
		t.Fatalf("send: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "send", "pane": "%2", "keys": []string{"C-c", "1"}}); c != 204 {
		t.Fatalf("keys: %d", c)
	}
	eng.mu.Lock()
	sent := strings.Join(eng.sent, " / ")
	eng.mu.Unlock()
	if sent != "%2|yes please|Enter / %2||C-c,1" {
		t.Errorf("sent %q", sent)
	}

	// Refused: a key not on the list, a pane that is no agent's, a message
	// sealed again (a replay), another device's id.
	if c := p.cmd(map[string]any{"op": "send", "pane": "%2", "keys": []string{"M-x"}}); c != 400 {
		t.Errorf("unknown key: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "send", "pane": "%2", "keys": []string{"F1; kill-server"}}); c != 400 {
		t.Errorf("a key with a command: %d", c)
	}
	// A computer's keyboard (D157): Ctrl with a letter, Home … Delete.
	eng.mu.Lock()
	eng.sent = nil
	eng.mu.Unlock()
	if c := p.cmd(map[string]any{"op": "send", "pane": "%2", "keys": []string{"C-d", "C-z", "Home", "End", "PPage", "NPage", "DC"}}); c != 204 {
		t.Fatalf("computer keys: %d", c)
	}
	eng.mu.Lock()
	sent = strings.Join(eng.sent, " / ")
	eng.mu.Unlock()
	if sent != "%2||C-d,C-z,Home,End,PPage,NPage,DC" {
		t.Errorf("computer keys sent %q", sent)
	}
	// A long message (D222): 16,000 bytes go, more is 413.
	if c := p.cmd(map[string]any{"op": "send", "pane": "%2", "text": strings.Repeat("ş", MaxText/2)}); c != 204 {
		t.Errorf("16,000 bytes: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "send", "pane": "%2", "text": strings.Repeat("ş", MaxText/2) + "x"}); c != 413 {
		t.Errorf("too long: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "send", "pane": "%9", "text": "x"}); c != 404 {
		t.Errorf("not an agent: %d", c)
	}
	m := p.seal(map[string]any{"op": "watch", "pane": "%1"})
	body, _ := json.Marshal(map[string]string{"d": p.id, "m": m})
	for i, want := range []int{204, 401} {
		resp, err := http.Post(p.srv.URL+"/api/cmd", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("send %d of the same message: %d, want %d", i+1, resp.StatusCode, want)
		}
	}
	stranger := &phone{t: t, srv: p.srv, id: "nobody", key: p.key}
	if c := stranger.cmd(map[string]any{"op": "watch", "pane": "%1"}); c != 401 {
		t.Errorf("unknown device: %d", c)
	}
	if _, c := stranger.events(ctx); c != 401 {
		t.Errorf("unknown device's events: %d", c)
	}

	// Read-only: watches, never types.
	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if c := p.cmd(map[string]any{"op": "send", "pane": "%2", "text": "x"}); c != 403 {
		t.Errorf("read-only send: %d", c)
	}
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%1"}); c != 204 {
		t.Errorf("read-only watch: %d", c)
	}
	// Forgotten: nothing any more.
	if err := st.Forget(p.id); err != nil {
		t.Fatal(err)
	}
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%1"}); c != 401 {
		t.Errorf("forgotten device: %d", c)
	}
}

// TestStatic: the app's files, with headers that keep it to itself.
func TestStatic(t *testing.T) {
	s := &Server{Store: &Store{Dir: t.TempDir()}, Engine: &fakeEngine{}}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	for _, f := range []string{"/", "/app.js", "/app.css", "/noble-aes.js", "/choices.js", "/manifest.webmanifest", "/icon.svg"} {
		resp, err := http.Get(srv.URL + f)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("%s: %d", f, resp.StatusCode)
		}
		if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || resp.Header.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: headers %v", f, resp.Header)
		}
	}
	if resp, _ := http.Get(srv.URL + "/../phone.go"); resp.StatusCode != 404 {
		t.Errorf("outside the app: %d", resp.StatusCode)
	}
}

// TestPairURL: the token and key go in the fragment.
func TestPairURL(t *testing.T) {
	u := PairURL("100.101.1.2", 7655, Pending{Token: "tok", Key: "key"})
	if u != "http://100.101.1.2:7655/#p=tok.key" {
		t.Fatal(u)
	}
}

// TestMore (D110): hello carries the desktop's theme; watch asks for
// scrollback (clamped); the phone may send Shift+Tab and 4-9.
func TestMore(t *testing.T) {
	eng := &fakeEngine{screen: "hi"}
	p, _ := newPhoneLook(t, eng, func() Look { return Look{Colors: map[string]string{"accent": "#39c5cf"}} })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, _ := p.events(ctx)
	if b, _ := json.Marshal(next(t, ch, "hello")["theme"]); string(b) != `{"colors":{"accent":"#39c5cf"}}` {
		t.Errorf("theme %s", b)
	}
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%1", "lines": 200}); c != 204 {
		t.Fatalf("watch: %d", c)
	}
	if b, _ := json.Marshal(next(t, ch, "screen")["screen"]); !strings.Contains(string(b), "[200 earlier] %1: hi") {
		t.Errorf("scrollback: %s", b)
	}
	for _, c := range []struct{ ask, want int }{{100000, MaxLines}, {-5, 0}} {
		if code := p.cmd(map[string]any{"op": "watch", "pane": "%1", "lines": c.ask}); code != 204 {
			t.Fatalf("watch %d: %d", c.ask, code)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			eng.mu.Lock()
			got := eng.lines
			eng.mu.Unlock()
			if got == c.want {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("lines %d asked: %d, want %d", c.ask, got, c.want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	if c := p.cmd(map[string]any{"op": "send", "pane": "%1", "keys": []string{"BTab", "7"}}); c != 204 {
		t.Errorf("new keys: %d", c)
	}
	// No theme: hello has none.
	q, _ := newPhone(t, eng)
	ch2, _ := q.events(ctx)
	if h := next(t, ch2, "hello"); h["theme"] != nil {
		t.Errorf("theme without one: %v", h["theme"])
	}
}

// TestLookOf (D110): a 24-bit theme's colors as they are, the i-mux theme's
// 256 colors as xterm's, the terminal's own left out; light only when the
// theme follows the terminal.
func TestLookOf(t *testing.T) {
	l := LookOf(theme.Config{Name: "catppuccin"})
	if l.Colors["accent"] == "" || len(l.Colors["accent"]) != 7 || l.Light != nil {
		t.Errorf("catppuccin: %v", l)
	}
	if l := LookOf(theme.Config{Name: "catppuccin", AutoSwitch: true}); l.Light == nil || l.Light["panel_bg"] == l.Colors["panel_bg"] {
		t.Errorf("auto: %v", l)
	}
	if l := LookOf(theme.Config{Name: "terminal"}); l.Colors != nil {
		t.Errorf("terminal theme sent colors: %v", l.Colors)
	}
	for in, want := range map[string]string{
		"#a1b2c3": "#a1b2c3", "colour16": "#000000", "colour231": "#ffffff", "colour244": "#808080",
		"colour9": "#ff0000", "red": "", "default": "", "colour300": "",
	} {
		if got := hexOf(in); got != want {
			t.Errorf("hexOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// pollOnce polls with a sealed {"op":"poll"} (or a, when given) and
// returns the status and the decrypted messages.
func (p *phone) pollOnce(first bool, a string) (int, []map[string]any) {
	p.t.Helper()
	if a == "" {
		a = p.seal(map[string]any{"op": "poll", "first": first})
	}
	resp, err := http.Get(p.srv.URL + "/api/poll?d=" + url.QueryEscape(p.id) + "&a=" + url.QueryEscape(a))
	if err != nil {
		p.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return resp.StatusCode, nil
	}
	var body struct{ M []string }
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		p.t.Fatal(err)
	}
	var out []map[string]any
	for _, s := range body.M {
		plain, _, err := Open(p.key, p.id, s)
		if err != nil {
			p.t.Fatalf("a polled message not sealed for this phone: %v", err)
		}
		var m map[string]any
		_ = json.Unmarshal(plain, &m)
		out = append(out, m)
	}
	return 200, out
}

func kinds(ms []map[string]any) string {
	var k []string
	for _, m := range ms {
		k = append(k, fmt.Sprint(m["t"]))
	}
	return strings.Join(k, ",")
}

// TestPoll (D115): where a proxy holds the stream, polls carry the same
// sealed messages: everything on the first, then only what changed, and an
// empty answer after the wait.
func TestPoll(t *testing.T) {
	wait := PollWait
	PollWait = 150 * time.Millisecond
	t.Cleanup(func() { PollWait = wait })
	eng := &fakeEngine{screen: "hello"}
	p, _ := newPhone(t, eng)

	code, ms := p.pollOnce(true, "")
	if code != 200 || kinds(ms) != "hello,agents" {
		t.Fatalf("first poll: %d %s", code, kinds(ms))
	}
	start := time.Now()
	if _, ms := p.pollOnce(false, ""); len(ms) != 0 {
		t.Errorf("nothing new, yet: %s", kinds(ms))
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Error("an empty poll did not wait")
	}
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%2"}); c != 204 {
		t.Fatalf("watch: %d", c)
	}
	_, ms = p.pollOnce(false, "")
	if kinds(ms) != "screen" || !strings.Contains(fmt.Sprint(ms[0]["screen"]), "hello") {
		t.Errorf("after watch: %v", ms)
	}
	eng.mu.Lock()
	eng.screen = "changed"
	eng.mu.Unlock()
	if _, ms = p.pollOnce(false, ""); kinds(ms) != "screen" || !strings.Contains(fmt.Sprint(ms[0]["screen"]), "changed") {
		t.Errorf("after a change: %v", ms)
	}
	// first starts over: hello, the agents and the screen again.
	if _, ms = p.pollOnce(true, ""); kinds(ms) != "hello,agents,screen" {
		t.Errorf("first again: %s", kinds(ms))
	}

	a := p.seal(map[string]any{"op": "poll"})
	if c, _ := p.pollOnce(false, a); c != 200 {
		t.Errorf("poll: %d", c)
	}
	if c, _ := p.pollOnce(false, a); c != 401 {
		t.Errorf("a replayed poll: %d", c)
	}
	if c, _ := p.pollOnce(false, p.seal(map[string]any{"op": "events"})); c != 401 {
		t.Errorf("another op: %d", c)
	}
	stranger := &phone{t: t, srv: p.srv, id: "nobody", key: p.key}
	if c, _ := stranger.pollOnce(false, ""); c != 401 {
		t.Errorf("unknown device: %d", c)
	}
}

// managingEngine is a fakeEngine that can act on its agents (D116).
type managingEngine struct {
	fakeEngine
	acts []Action
}

func (m *managingEngine) Installed() []CLI {
	return []CLI{{ID: "claude", Name: "Claude"}, {ID: "codex", Name: "Codex"}}
}

func (m *managingEngine) Act(_ context.Context, a Action) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acts = append(m.acts, a)
	return nil
}

// TestActions (D116): hello lists the installed CLIs; act runs switch,
// rename, close and new on an agent's pane, and refuses what it must.
func TestActions(t *testing.T) {
	eng := &managingEngine{}
	p, st := newPhone(t, eng)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, code := p.events(ctx)
	if code != 200 {
		t.Fatalf("events: %d", code)
	}
	hello := next(t, ch, "hello")
	if clis, _ := hello["clis"].([]any); len(clis) != 2 {
		t.Fatalf("hello's clis: %v", hello["clis"])
	}

	ok := []map[string]any{
		{"op": "act", "act": "switch", "pane": "%1", "cli": "codex"},
		{"op": "act", "act": "rename", "pane": "%1", "name": "  api work  "},
		{"op": "act", "act": "new", "pane": "%2", "cli": "claude"},
		{"op": "act", "act": "close", "pane": "%2"},
	}
	for _, c := range ok {
		if code := p.cmd(c); code != http.StatusNoContent {
			t.Fatalf("%v: %d", c, code)
		}
	}
	want := []Action{
		{Op: "switch", Pane: "%1", CLI: "codex"},
		{Op: "rename", Pane: "%1", Name: "api work"},
		{Op: "new", Pane: "%2", CLI: "claude"},
		{Op: "close", Pane: "%2"},
	}
	if fmt.Sprint(eng.acts) != fmt.Sprint(want) {
		t.Fatalf("acts:\n%v\nwant\n%v", eng.acts, want)
	}

	bad := map[string]map[string]any{
		"not an agent":    {"op": "act", "act": "close", "pane": "%9"},
		"no pane":         {"op": "act", "act": "close"},
		"unknown act":     {"op": "act", "act": "explode", "pane": "%1"},
		"CLI not here":    {"op": "act", "act": "switch", "pane": "%1", "cli": "gemini"},
		"no CLI":          {"op": "act", "act": "new", "pane": "%1"},
		"empty name":      {"op": "act", "act": "rename", "pane": "%1", "name": "  "},
		"a flag for name": {"op": "act", "act": "rename", "pane": "%1", "name": "--pane"},
		"control in name": {"op": "act", "act": "rename", "pane": "%1", "name": "a\x1bb"},
		"too long a name": {"op": "act", "act": "rename", "pane": "%1", "name": strings.Repeat("ş", MaxName+1)},
	}
	for why, c := range bad {
		if code := p.cmd(c); code < 400 {
			t.Errorf("%s: %d", why, code)
		}
	}
	if code := p.cmd(map[string]any{"op": "act", "act": "rename", "pane": "%1", "name": strings.Repeat("ş", MaxName)}); code != http.StatusNoContent {
		t.Errorf("a name of MaxName: %d", code)
	}

	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if code := p.cmd(map[string]any{"op": "act", "act": "close", "pane": "%1"}); code != http.StatusForbidden {
		t.Fatalf("read-only close: %d", code)
	}
	if len(eng.acts) != 5 {
		t.Fatalf("acts after the refusals: %v", eng.acts)
	}
}

// TestNoActions: an engine that cannot act offers no CLIs and refuses act.
func TestNoActions(t *testing.T) {
	p, _ := newPhone(t, &fakeEngine{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, _ := p.events(ctx)
	if hello := next(t, ch, "hello"); hello["clis"] != nil {
		t.Fatalf("clis without a Manager: %v", hello["clis"])
	}
	if code := p.cmd(map[string]any{"op": "act", "act": "close", "pane": "%1"}); code != http.StatusNotImplemented {
		t.Fatalf("act without a Manager: %d", code)
	}
}

// TestRewatch: opening the same agent again sends its screen again, even
// when it has not changed (an idle agent showed nothing).
func TestRewatch(t *testing.T) {
	eng := &fakeEngine{screen: "idle screen"}
	p, _ := newPhone(t, eng)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, _ := p.events(ctx)
	next(t, ch, "hello")
	for i := 0; i < 2; i++ {
		if code := p.cmd(map[string]any{"op": "watch", "pane": "%1"}); code != http.StatusNoContent {
			t.Fatal(code)
		}
		if m := next(t, ch, "screen"); m["pane"] != "%1" {
			t.Fatalf("screen %d: %v", i, m)
		}
	}
}
