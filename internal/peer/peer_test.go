package peer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// engine is another computer's workspace: one project, one agent.
type engine struct {
	mu   sync.Mutex
	sent []string
	name string
}

func (e *engine) Projects(context.Context) ([]phone.Project, error) {
	return []phone.Project{{
		Name: "api\x1b]52;c;aGk=\x07", Session: "api-1", Branch: "main", Pane: "%9",
		Agents: []phone.Agent{{Pane: "%1", CLI: "claude", Name: e.name, State: "blocked", Since: 1}, {Pane: "bad pane", CLI: "codex"}},
		Shells: []phone.Shell{{Pane: "%5"}},
	}}, nil
}

func (e *engine) Screen(_ context.Context, pane string, _ int) (phone.Screen, error) {
	return phone.Screen{Text: "screen of " + pane, Width: 80, Height: 24}, nil
}

func (e *engine) Send(_ context.Context, pane, text string, keys []string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sent = append(e.sent, pane+"|"+text+"|"+strings.Join(keys, ","))
	return nil
}

// other is another computer's phone server: its store and its address.
type other struct {
	st  *phone.Store
	url string
	eng *engine
}

// serve runs a phone server; relay serves it as a relay does, under
// /r/<room>/ with X-Imux-Relay (docs/RELAY-PROTOCOL.md).
func serve(t *testing.T, relay bool) *other {
	t.Helper()
	eng := &engine{name: "fix"}
	st := &phone.Store{Dir: t.TempDir()}
	s := &phone.Server{Store: st, Engine: eng, Computer: "ahmet-pc", Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	h := s.Handler()
	prefix := ""
	if relay {
		prefix = "/r/AAAAAAAAAAAAAAAAAAAAAA"
		inner := h
		h = http.StripPrefix(prefix, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set("X-Imux-Relay", "v1")
			inner.ServeHTTP(w, r)
		}))
	}
	srv := httptest.NewServer(h)
	t.Cleanup(func() { close(s.Done); srv.Close() })
	return &other{st: st, url: srv.URL + prefix, eng: eng}
}

func (o *other) link(t *testing.T, guest bool) string {
	t.Helper()
	p, err := o.st.NewPairingFor(time.Now(), guest)
	if err != nil {
		t.Fatal(err)
	}
	return o.url + "/#p=" + p.Token + "." + p.Key
}

// TestParseLink (D161): the three forms; plain http only to a private,
// Tailscale or loopback address; a bad fragment, a room or a scheme refused.
func TestParseLink(t *testing.T) {
	key := strings.Repeat("A", 43)
	tok := "abcdefghijklmnopqrstuv"
	for in, want := range map[string]string{
		"http://192.168.1.20:7655/#p=" + tok + "." + key:                                                         "http://192.168.1.20:7655/",
		" http://100.101.102.103:7655/#p=" + tok + "." + key + " ":                                               "http://100.101.102.103:7655/",
		"https://box.tail1234.ts.net/#p=" + tok + "." + key:                                                      "https://box.tail1234.ts.net/",
		"https://u.github.io/i-mux/app/v0.96.0/#c=relay.example.com/AAAAAAAAAAAAAAAAAAAAAA&p=" + tok + "." + key: "https://relay.example.com/r/AAAAAAAAAAAAAAAAAAAAAA/",
		"https://u.github.io/app/#c=https://relay.example.com/r/AAAAAAAAAAAAAAAAAAAAAA/&p=" + tok + "." + key:    "https://relay.example.com/r/AAAAAAAAAAAAAAAAAAAAAA/",
	} {
		l, err := ParseLink(in)
		if err != nil || l.Base != want || l.Token != tok {
			t.Errorf("%q: %+v %v, want %s", in, l, err, want)
		}
	}
	for _, in := range []string{
		"http://example.com/#p=" + tok + "." + key,       // plain http over the internet
		"https://example.com/#p=" + tok,                  // no key
		"https://example.com/#p=" + tok + "." + key[:40], // a short key
		"https://u.github.io/#c=relay.example.com/short&p=" + tok + "." + key,
		"https://u.github.io/#c=http://relay.example.com/r/AAAAAAAAAAAAAAAAAAAAAA/&p=" + tok + "." + key,
		"ftp://192.168.1.2/#p=" + tok + "." + key,
		"https://user@example.com/#p=" + tok + "." + key,
		"not a link",
	} {
		if _, err := ParseLink(in); err == nil {
			t.Errorf("%q taken", in)
		}
	}
}

// TestPairAndFollow (D161): directly and through a relay: pairing once, the
// hello with the computer's name, its projects as a machine's with its text
// cleaned and a bad pane dropped, a screen watched, keys sent; the same code
// again is refused; a pairing removed there is seen as refused.
func TestPairAndFollow(t *testing.T) {
	for _, relay := range []bool{false, true} {
		o := serve(t, relay)
		link := o.link(t, false)
		l, err := ParseLink(link)
		if relay {
			// A relay's link is the app's; a test relay on 127.0.0.1 is
			// plain http, as only a loopback relay may be.
			l, err = ParseLink("https://u.github.io/app/#c=" + o.url + "/&p=" + strings.SplitN(link, "#p=", 2)[1])
		}
		if err != nil {
			t.Fatalf("relay %v: %v", relay, err)
		}
		ctx := context.Background()
		c, err := Pair(ctx, nil, l, "i-mux on test")
		if err != nil {
			t.Fatalf("relay %v: pair: %v", relay, err)
		}
		if d := o.st.Device(c.ID); d == nil || d.Name != "i-mux on test" || d.Relay != relay {
			t.Fatalf("relay %v: device %+v", relay, d)
		}
		if _, err := Pair(ctx, nil, l, "again"); !errors.Is(err, ErrCodeGone) {
			t.Errorf("relay %v: the same code twice: %v", relay, err)
		}
		ms, err := c.Poll(ctx, true)
		if err != nil || len(ms) < 2 || ms[0].T != "hello" || ms[0].Computer != "ahmet-pc" || ms[1].T != "agents" {
			t.Fatalf("relay %v: poll %+v %v", relay, ms, err)
		}
		ps := Projects(ms[1].Projects)
		// The agent, then the terminal (D165), and the pane a terminal splits.
		if len(ps) != 1 || ps[0].Name != "api]52;c;aGk=" || len(ps[0].Panes) != 2 || ps[0].Panes[0].ID != "%1" || ps[0].Panes[0].State != "blocked" ||
			!ps[0].Panes[1].Shell || ps[0].Panes[1].ID != "%5" || ps[0].NewIn != "%9" {
			t.Errorf("relay %v: projects %+v", relay, ps)
		}
		if err := c.Watch(ctx, "%1", ""); err != nil {
			t.Fatal(err)
		}
		ms, err = c.Poll(ctx, false)
		if err != nil || len(ms) != 1 || ms[0].T != "screen" || ms[0].Screen.Text != "screen of %1" {
			t.Errorf("relay %v: screen %+v %v", relay, ms, err)
		}
		if err := c.Send(ctx, "%1", "yes", []string{"Enter"}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(o.eng.sent, " "); got != "%1|yes|Enter" {
			t.Errorf("relay %v: sent %q", relay, got)
		}
		if err := o.st.Forget(c.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Poll(ctx, false); !IsRefused(err) {
			t.Errorf("relay %v: removed there: %v", relay, err)
		}
	}
}

// TestGuestPeer (D160, D161): a guest's pairing says so and starts read
// only; typing is refused until the other computer allows it.
func TestGuestPeer(t *testing.T) {
	o := serve(t, false)
	l, _ := ParseLink(o.link(t, true))
	ctx := context.Background()
	c, err := Pair(ctx, nil, l, "guest")
	if err != nil {
		t.Fatal(err)
	}
	ms, _ := c.Poll(ctx, true)
	if len(ms) == 0 || !ms[0].Guest || !ms[0].ReadOnly {
		t.Fatalf("hello %+v", ms)
	}
	if err := c.Send(ctx, "%1", "x", nil); err == nil {
		t.Fatal("a read-only guest typed")
	}
	if err := o.st.SetReadOnly(c.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := c.Send(ctx, "%1", "x", nil); err != nil {
		t.Fatalf("allowed: %v", err)
	}
}

// TestStore (D161): a name free among machines and peers, the key kept
// 0600, disconnect and remove; the state file.
func TestStore(t *testing.T) {
	testutil.Isolate(t)
	if err := machine.Add(machine.Machine{Name: "ahmet-pc", Target: "ali@box"}); err != nil {
		t.Fatal(err)
	}
	n, err := Add(Peer{Name: "Ahmet's PC", Base: "https://r/x/", ID: "d1", Key: strings.Repeat("A", 43), Computer: "Ahmet's PC"})
	if err != nil || n != "ahmet-s-pc" {
		t.Fatalf("name %q %v", n, err)
	}
	n2, err := Add(Peer{Name: "ahmet-pc", Base: "https://r/y/", ID: "d2", Key: strings.Repeat("B", 43), Computer: "ahmet-pc"})
	if err != nil || n2 != "ahmet-pc-2" {
		t.Fatalf("second %q %v", n2, err)
	}
	if _, err := Add(Peer{Name: "ahmet-pc", Base: "https://r/y/", ID: "d3", Key: strings.Repeat("B", 43), Computer: "ahmet-pc"}); err != ErrExists {
		t.Errorf("the same computer twice: %v", err)
	}
	if fi, err := statFile(); err != nil || fi.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Errorf("peers.json %v %v", fi, err)
	}
	if err := SetOff(n2, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := Get(n2); !p.Off {
		t.Error("not off")
	}
	if err := WriteState(n2, State{State: machine.State{Status: machine.StatusOK}, ReadOnly: true}); err != nil {
		t.Fatal(err)
	}
	if s := ReadState(n2); s.Status != machine.StatusOK || !s.ReadOnly {
		t.Errorf("state %+v", s)
	}
	if err := Remove(n2); err != nil {
		t.Fatal(err)
	}
	if _, err := Get(n2); err != ErrNone {
		t.Errorf("removed: %v", err)
	}
	if s := ReadState(n2); s.Status != machine.StatusConnecting {
		t.Errorf("state left: %+v", s)
	}
}

func statFile() (os.FileInfo, error) { return os.Stat(File()) }

// TestEvents (D162): the stream brings hello, the agents and the watched
// screen, apart from the polls: a poll after it still gets everything.
func TestEvents(t *testing.T) {
	for _, relay := range []bool{false, true} {
		o := serve(t, relay)
		link := o.link(t, false)
		l, _ := ParseLink(link)
		if relay {
			l, _ = ParseLink("https://u.github.io/app/#c=" + o.url + "/&p=" + strings.SplitN(link, "#p=", 2)[1])
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		c, err := Pair(ctx, nil, l, "tab")
		if err != nil {
			t.Fatal(err)
		}
		got := make(chan Message, 16)
		go func() { _ = c.Events(ctx, "", func(m Message) { got <- m }) }()
		want := func(kind string) Message {
			t.Helper()
			for {
				select {
				case m := <-got:
					if m.T == kind {
						return m
					}
				case <-ctx.Done():
					t.Fatalf("relay %v: no %s", relay, kind)
				}
			}
		}
		want("hello")
		want("agents")
		if err := c.Watch(ctx, "%1", ""); err != nil {
			t.Fatal(err)
		}
		if m := want("screen"); m.Screen.Text != "screen of %1" {
			t.Errorf("relay %v: screen %+v", relay, m.Screen)
		}
		ms, err := c.Poll(ctx, true)
		if err != nil || len(ms) < 2 || ms[0].T != "hello" || ms[1].T != "agents" {
			t.Errorf("relay %v: a poll beside the stream: %+v %v", relay, ms, err)
		}
		cancel()
	}
}

// TestRWError (D171): a 400 to a remote tool says the other i-mux may be
// older; a 404's text is the other computer's words; others stay as they are.
func TestRWError(t *testing.T) {
	if err := rwError(400, "bad request", status(400)); !strings.Contains(err.Error(), "older than 0.100.0") {
		t.Errorf("400: %v", err)
	}
	if err := rwError(404, "no such file", status(404)); err.Error() != "the other computer: no such file" {
		t.Errorf("404: %v", err)
	}
	if err := rwError(404, "", status(404)); !errors.Is(err, ErrAway) {
		t.Errorf("404 without words: %v", err)
	}
	if err := rwError(503, "the Remote server is restarting for an update; try again in a few seconds", status(503)); !strings.Contains(err.Error(), "restarting for an update") {
		t.Errorf("503: %v", err)
	}
	if err := rwError(401, "x", status(401)); !errors.Is(err, ErrRefused) {
		t.Errorf("401: %v", err)
	}
}

// TestProjectsLeaveMirrors (D172): a here agent's folder on the other
// computer is not one of its projects here.
func TestProjectsLeaveMirrors(t *testing.T) {
	ps := Projects([]phone.Project{
		{Name: "api", Session: "api-1", Agents: []phone.Agent{}},
		{Name: "web@box", Session: "web_box-2", Agents: []phone.Agent{{Pane: "%3", CLI: "claude"}}, Mirror: true},
	})
	if len(ps) != 1 || ps[0].Session != "api-1" {
		t.Errorf("projects %+v", ps)
	}
}
