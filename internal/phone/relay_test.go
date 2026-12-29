package phone

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/qr"
)

// fakeRelay follows docs/RELAY-PROTOCOL.md v1 just enough for the
// computer's side to be tested against it (the relay's own repository is
// not imported).
type fakeRelay struct {
	t        *testing.T
	srv      *httptest.Server
	secret   string
	mu       sync.Mutex
	rooms    map[string]*http.ClientConn
	keys     map[string]string // each room's key, once it was connected with one (D132)
	connects int
	agents   []string // User-Agent of each connection
	sent     []string // X-Imux-Room-Key of each connection
}

func newFakeRelay(t *testing.T, secret string) *fakeRelay {
	t.Helper()
	fr := &fakeRelay{t: t, secret: secret, rooms: map[string]*http.ClientConn{}, keys: map[string]string{}}
	fr.srv = httptest.NewServer(http.HandlerFunc(fr.serve))
	t.Cleanup(func() {
		fr.mu.Lock()
		for _, cc := range fr.rooms {
			_ = cc.Close()
		}
		fr.mu.Unlock()
		fr.srv.Close()
	})
	return fr
}

func (fr *fakeRelay) serve(w http.ResponseWriter, r *http.Request) {
	fr.mu.Lock()
	authed := r.Header.Get("Authorization") == "Bearer "+fr.secret
	fr.mu.Unlock()
	switch {
	case r.URL.Path == "/v1/check":
		if !authed {
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(204)
	case r.URL.Path == "/v1/connect":
		fr.mu.Lock()
		fr.connects++
		fr.agents = append(fr.agents, r.Header.Get("User-Agent"))
		fr.mu.Unlock()
		if !authed {
			w.WriteHeader(401)
			return
		}
		key := r.Header.Get("Sec-WebSocket-Key")
		if r.Header.Get("Upgrade") != "websocket" || r.Header.Get("Sec-WebSocket-Version") != "13" || key == "" || r.Header.Get("Sec-WebSocket-Protocol") != RelayVersion {
			w.WriteHeader(426)
			return
		}
		room, rk := r.URL.Query().Get("room"), r.Header.Get("X-Imux-Room-Key")
		fr.mu.Lock()
		fr.sent = append(fr.sent, rk)
		held, claimed := fr.keys[room]
		if !claimed && rk != "" {
			fr.keys[room] = rk
		}
		fr.mu.Unlock()
		if claimed && held != rk {
			w.WriteHeader(409)
			return
		}
		conn, brw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			fr.t.Error(err)
			return
		}
		_, _ = brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: " + wsAccept(key) + "\r\nSec-WebSocket-Protocol: " + RelayVersion + "\r\n\r\n")
		_ = brw.Flush()
		var p http.Protocols
		p.SetUnencryptedHTTP2(true)
		var once sync.Once
		tr := &http.Transport{Protocols: &p, DialContext: func(context.Context, string, string) (net.Conn, error) {
			var c net.Conn
			once.Do(func() { c = &readerConn{Conn: conn, ws: newWS(brw.Reader, conn, conn, false)} })
			if c == nil {
				return nil, errors.New("gone")
			}
			return c, nil
		}}
		cc, err := tr.NewClientConn(context.Background(), "http", "computer:80")
		if err != nil {
			fr.t.Error(err)
			return
		}
		fr.mu.Lock()
		if old := fr.rooms[room]; old != nil {
			_ = old.Close()
		}
		fr.rooms[room] = cc
		fr.mu.Unlock()
	case strings.HasPrefix(r.URL.Path, "/r/"):
		room, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/r/"), "/")
		fr.mu.Lock()
		cc := fr.rooms[room]
		fr.mu.Unlock()
		if cc == nil {
			w.WriteHeader(503)
			return
		}
		out, _ := http.NewRequestWithContext(r.Context(), r.Method, "http://computer/"+rest+"?"+r.URL.RawQuery, r.Body)
		out.Header.Set("Content-Type", r.Header.Get("Content-Type"))
		// No X-Imux-Relay, as a taken relay might leave it off: the computer
		// marks what comes over the relay's connection itself (D136).
		resp, err := cc.RoundTrip(out)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		defer resp.Body.Close()
		for k, v := range resp.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(resp.StatusCode)
		buf := make([]byte, 32<<10)
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				_, _ = w.Write(buf[:n])
				w.(http.Flusher).Flush()
			}
			if err != nil {
				return
			}
		}
	default:
		w.WriteHeader(404)
	}
}

// kick drops a room's computer, as a relay restarting would.
func (fr *fakeRelay) kick(room string) {
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if cc := fr.rooms[room]; cc != nil {
		_ = cc.Close()
		delete(fr.rooms, room)
	}
}

// joined waits for the room's computer: it says "connected" at the relay's
// answer, a moment before the relay has the room.
func (fr *fakeRelay) joined(room string) {
	fr.t.Helper()
	for i := 0; i < 300; i++ {
		fr.mu.Lock()
		cc := fr.rooms[room]
		fr.mu.Unlock()
		if cc != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	fr.t.Fatal("the computer did not join its room")
}

func (fr *fakeRelay) count() int {
	fr.mu.Lock()
	defer fr.mu.Unlock()
	return fr.connects
}

// readerConn is the relay's side of the WebSocket, as a net.Conn.
type readerConn struct {
	net.Conn
	ws *wsConn
}

func (c *readerConn) Read(b []byte) (int, error)  { return c.ws.Read(b) }
func (c *readerConn) Write(b []byte) (int, error) { return c.ws.Write(b) }
func (c *readerConn) Close() error                { return c.ws.Close() }

func fastRelay(t *testing.T) {
	t.Helper()
	poll, lo, hi := relayPoll, relayMinBackoff, relayMaxBackoff
	relayPoll, relayMinBackoff, relayMaxBackoff = 30*time.Millisecond, 20*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { relayPoll, relayMinBackoff, relayMaxBackoff = poll, lo, hi })
}

func waitState(t *testing.T, st *Store, want string) RelayState {
	t.Helper()
	for i := 0; i < 300; i++ {
		if s := st.RelayState(); s.State == want {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("relay state %+v, want %s", st.RelayState(), want)
	return RelayState{}
}

// TestRelayURL: only HTTPS, with no path; plain HTTP on this computer only.
func TestRelayURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://Relay.Example.com":       "https://relay.example.com",
		"https://relay.example.com/":      "https://relay.example.com",
		" https://relay.example.com:8443": "https://relay.example.com:8443",
		"http://127.0.0.1:8080":           "http://127.0.0.1:8080",
		"http://localhost:8080":           "http://localhost:8080",
	} {
		if got, err := NormalizeRelayURL(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"http://relay.example.com", "relay.example.com", "https://relay.example.com/x", "https://u:p@relay.example.com", "https://relay.example.com?a=1", "ftp://relay.example.com", "https://"} {
		if _, err := NormalizeRelayURL(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
	t.Setenv("IMUX_PHONE_APP", "") // the default place
	u := RelayPairURL(&Relay{URL: "https://r.example.com", Room: "AAAAAAAAAAAAAAAAAAAAAA"}, Pending{Token: "tok", Key: "key"}, "0.85.0")
	if u != "https://hamzayogurtcuoglu.github.io/i-mux/app/v0.85.0/#c=r.example.com/AAAAAAAAAAAAAAAAAAAAAA&p=tok.key" {
		t.Error(u)
	}
}

// TestAppAddress (D136): the QR code opens the app of the computer's
// release, wherever IMUX_PHONE_APP puts it, and fits a long relay name.
func TestAppAddress(t *testing.T) {
	for in, want := range map[string]string{
		"0.85.0": "v0.85.0", "v0.85.0": "v0.85.0", "v0.85.0-3-g1a2b3c4-dirty": "v0.85.0", "v1.2.30-dirty": "v1.2.30",
		"dev": "latest", "": "latest", "1a2b3c4": "latest", "v0.86.0-rc1": "latest",
		// Go's stamp for a checkout one commit after v0.85.0: no such release.
		"v0.85.1-0.20261201123456-abcdef123456": "latest", "v0.85.1-0.20261201123456-abcdef123456+dirty": "latest",
	} {
		if got := AppVersion(in); got != want {
			t.Errorf("AppVersion(%q) = %q, want %q", in, got, want)
		}
	}
	t.Setenv("IMUX_PHONE_APP", " http://localhost:8765/i-mux/app/ ")
	u := RelayPairURL(&Relay{URL: "http://127.0.0.1:9", Room: "BBBBBBBBBBBBBBBBBBBBBB"}, Pending{Token: "t", Key: "k"}, "dev")
	if u != "http://localhost:8765/i-mux/app/latest/#c=http://127.0.0.1:9/r/BBBBBBBBBBBBBBBBBBBBBB/&p=t.k" {
		t.Error(u)
	}
	t.Setenv("IMUX_PHONE_APP", "")
	k, _ := NewKey()
	long := &Relay{URL: "https://twelve-letters-thirteenletter-fourteenletters.trycloudflare.com:8443", Room: "CCCCCCCCCCCCCCCCCCCCCC"}
	if _, err := qr.Encode(RelayPairURL(long, Pending{Token: randomID(16), Key: k.String()}, "v0.100.10")); err != nil {
		t.Errorf("a long relay name: %v", err)
	}
}

// TestRelayLink: imux-relay's link carries the secret in its fragment.
func TestRelayLink(t *testing.T) {
	u, sec, err := ParseRelayLink(" https://relay.example.com#abc-_123 ")
	if err != nil || u != "https://relay.example.com" || sec != "abc-_123" {
		t.Fatalf("%q %q %v", u, sec, err)
	}
	for _, in := range []string{"https://relay.example.com", "https://relay.example.com#", "http://relay.example.com#x", "https://relay.example.com/x#y", "https://relay.example.com#a b"} {
		if _, _, err := ParseRelayLink(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

// TestSetRelay: the relay is kept 0600; the same relay keeps its room (paired
// phones keep their address), another gets a new one.
func TestSetRelay(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	if st.Relay() != nil {
		t.Fatal("a relay with none set")
	}
	r1, err := st.SetRelay("https://relay.example.com/", "s1")
	if err != nil || !validRoom(r1.Room) || !validRoomKey(r1.RoomKey) || r1.URL != "https://relay.example.com" {
		t.Fatalf("%+v %v", r1, err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(st.file("relay.json")); fi.Mode().Perm() != 0o600 {
			t.Errorf("relay.json mode %v", fi.Mode())
		}
	}
	r2, _ := st.SetRelay("https://relay.example.com", "s2")
	if r2.Room != r1.Room || r2.RoomKey != r1.RoomKey || st.Relay().Secret != "s2" {
		t.Errorf("same relay, new room or key: %+v", r2)
	}
	r3, _ := st.SetRelay("https://other.example.com", "s2")
	if r3.Room == r1.Room || r3.RoomKey == r1.RoomKey {
		t.Error("another relay kept the room or its key")
	}
	// A room set up before rooms had keys keeps its address and gets a key.
	old := Relay{URL: "https://other.example.com", Secret: "s2", Room: r3.Room}
	if err := st.write("relay.json", old); err != nil {
		t.Fatal(err)
	}
	if r4, _ := st.SetRelay("https://other.example.com", "s3"); r4.Room != old.Room || !validRoomKey(r4.RoomKey) {
		t.Errorf("an old room: %+v", r4)
	}
	if _, err := st.SetRelay("http://relay.example.com", "s"); err == nil {
		t.Error("plain HTTP accepted")
	}
	if err := st.ClearRelay(); err != nil || st.Relay() != nil {
		t.Errorf("clear: %v", err)
	}
	if err := st.ClearRelay(); err != nil {
		t.Errorf("clear twice: %v", err)
	}
}

// TestSetRelayAgain (D132): the same relay set up again after it was turned
// off keeps its room and key, so the phones' pages still work; another
// relay, or a room the relay gave to another key, gets a new one.
func TestSetRelayAgain(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	r1, err := st.SetRelay("https://relay.example.com", "s1")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClearRelay(); err != nil {
		t.Fatal(err)
	}
	r2, err := st.SetRelay("https://relay.example.com", "s2")
	if err != nil || r2.Room != r1.Room || r2.RoomKey != r1.RoomKey || r2.Secret != "s2" {
		t.Fatalf("the same relay again: %+v %v", r2, err)
	}
	if st.lastRelay() != nil {
		t.Error("the room kept aside after it was taken back")
	}

	if err := st.ClearRelay(); err != nil {
		t.Fatal(err)
	}
	if r3, _ := st.SetRelay("https://other.example.com", "s2"); r3.Room == r1.Room {
		t.Error("another relay took the room kept aside")
	}

	// Refused for another key: turning it off does not keep the room.
	r4, _ := st.SetRelay("https://other.example.com", "s2")
	if err := st.write("relay-state.json", RelayState{State: "refused", Error: ErrRelayRoom.Error()}); err != nil {
		t.Fatal(err)
	}
	if err := st.ClearRelay(); err != nil {
		t.Fatal(err)
	}
	if r5, _ := st.SetRelay("https://other.example.com", "s2"); r5.Room == r4.Room || r5.RoomKey == r4.RoomKey {
		t.Errorf("a taken room set up again: %+v", r5)
	}
}

// TestCheckRelay: the relay's answer to the secret.
func TestCheckRelay(t *testing.T) {
	fr := newFakeRelay(t, "right")
	ctx := context.Background()
	if err := CheckRelay(ctx, fr.srv.URL, "right"); err != nil {
		t.Errorf("right secret: %v", err)
	}
	if err := CheckRelay(ctx, fr.srv.URL, "wrong"); !errors.Is(err, ErrRelaySecret) {
		t.Errorf("wrong secret: %v", err)
	}
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	if err := CheckRelay(ctx, other.URL, "right"); err == nil || errors.Is(err, ErrRelaySecret) {
		t.Errorf("not a relay: %v", err)
	}
}

// TestRunRelay: through the relay a phone pairs, gets its sealed events and
// types into a pane; the computer comes back when the relay drops it, and
// stops dialing when refused until the relay is set up again.
func TestRunRelay(t *testing.T) {
	fastRelay(t)
	fr := newFakeRelay(t, "right")
	st := &Store{Dir: t.TempDir()}
	r, err := st.SetRelay(fr.srv.URL, "right")
	if err != nil {
		t.Fatal(err)
	}
	eng := &fakeEngine{screen: "far away"}
	s := &Server{Store: st, Engine: eng, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	h := s.Handler()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { RunRelay(ctx, st, h, "v9.9.9", nil); close(done) }()
	defer func() { cancel(); close(s.Done); <-done }()
	waitState(t, st, "connected")
	fr.joined(r.Room)
	fr.mu.Lock()
	ua := fr.agents[0]
	fr.mu.Unlock()
	if ua != "imux/v9.9.9" {
		t.Errorf("User-Agent %q", ua)
	}

	base := fr.srv.URL + "/r/" + r.Room
	// No app through a relay (D136): it comes from GitHub Pages.
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusGone || strings.Contains(string(page), "app.js") || !strings.Contains(string(page), "Pair this phone again") {
		t.Fatalf("a page through the relay: %d %.300s", resp.StatusCode, page)
	}

	pend, _ := st.NewPairing(time.Now())
	resp, err = http.Post(base+"/api/pair", "text/plain;charset=UTF-8", strings.NewReader(`{"token":"`+pend.Token+`","name":"far phone"}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	ds, _ := st.Devices()
	if resp.StatusCode != 200 || len(ds) != 1 || !ds[0].Relay {
		t.Fatalf("pair through the relay: %d %s %+v", resp.StatusCode, b, ds)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("the API to the app from GitHub Pages: Access-Control-Allow-Origin %q", got)
	}
	k, _ := ParseKey(pend.Key)
	p := &phone{t: t, srv: &httptest.Server{URL: base}, id: ds[0].ID, key: k}
	sctx, scancel := context.WithCancel(ctx)
	ch, code := p.events(sctx)
	if code != 200 {
		t.Fatalf("events: %d", code)
	}
	next(t, ch, "hello")
	if c := p.cmd(map[string]any{"op": "watch", "pane": "%1"}); c != 204 {
		t.Fatalf("watch: %d", c)
	}
	if sc := next(t, ch, "screen"); !strings.Contains(sc["screen"].(map[string]any)["text"].(string), "far away") {
		t.Errorf("screen %v", sc)
	}
	if c := p.cmd(map[string]any{"op": "send", "pane": "%1", "text": "go on"}); c != 204 {
		t.Errorf("send: %d", c)
	}
	scancel()

	// A phone paired on the computer itself: its key may sit where a
	// relay's pages reach it, so the relay does not take it (D136).
	pend2, _ := st.NewPairing(time.Now())
	d2, err := st.Pair(pend2.Token, "near phone", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	k2, _ := ParseKey(pend2.Key)
	if c := (&phone{t: t, srv: &httptest.Server{URL: base}, id: d2.ID, key: k2}).cmd(map[string]any{"op": "watch", "pane": "%1"}); c != http.StatusUnauthorized {
		t.Errorf("a phone paired on the computer, through the relay: %d", c)
	}
	near := httptest.NewServer(h)
	defer near.Close()
	if c := (&phone{t: t, srv: near, id: d2.ID, key: k2}).cmd(map[string]any{"op": "watch", "pane": "%1"}); c != 204 {
		t.Errorf("a phone paired on the computer, there: %d", c)
	}

	// The relay drops the computer: it dials again.
	n := fr.count()
	fr.kick(r.Room)
	for i := 0; i < 300 && fr.count() == n; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	waitState(t, st, "connected")
	fr.joined(r.Room)
	if resp, err := http.Get(base + "/"); err != nil || resp.StatusCode != http.StatusGone {
		t.Errorf("after coming back: %v %v", resp, err)
	} else {
		resp.Body.Close()
	}

	// A wrong secret: refused, and no dialing again until it changes.
	fr.mu.Lock()
	fr.secret = "rotated"
	fr.mu.Unlock()
	fr.kick(r.Room)
	if s := waitState(t, st, "refused"); !strings.Contains(s.Error, "secret") {
		t.Errorf("refused: %+v", s)
	}
	n = fr.count()
	time.Sleep(200 * time.Millisecond)
	if fr.count() != n {
		t.Errorf("dialed %d more times after a refusal", fr.count()-n)
	}
	if _, err := st.SetRelay(fr.srv.URL, "rotated"); err != nil {
		t.Fatal(err)
	}
	waitState(t, st, "connected")
	fr.joined(r.Room)

	// No relay any more: the connection ends.
	if err := st.ClearRelay(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i++ {
		resp, err := http.Get(base + "/")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 503 {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("still connected after the relay was cleared")
}

// TestRelayRoomKey (D132): a room set up before rooms had keys gets one and
// sends it with every connection; a relay that keeps the room for another
// key refuses the computer, which stops dialing until the relay is set up
// again, and that makes a new room.
func TestRelayRoomKey(t *testing.T) {
	fastRelay(t)
	fr := newFakeRelay(t, "right")
	st := &Store{Dir: t.TempDir()}
	old := Relay{URL: fr.srv.URL, Secret: "right", Room: randomID(16)}
	if err := st.write("relay.json", old); err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st, Engine: &fakeEngine{}, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { RunRelay(ctx, st, s.Handler(), "v9.9.9", nil); close(done) }()
	defer func() { cancel(); close(s.Done); <-done }()
	waitState(t, st, "connected")
	fr.joined(st.Relay().Room)
	r := st.Relay()
	if r.Room != old.Room || !validRoomKey(r.RoomKey) {
		t.Fatalf("the old room's key: %+v", r)
	}
	fr.mu.Lock()
	sent := fr.sent[0]
	fr.mu.Unlock()
	if sent != r.RoomKey {
		t.Errorf("sent %q, kept %q", sent, r.RoomKey)
	}

	// Another computer took the room: refused, and no dialing again.
	fr.mu.Lock()
	fr.keys[r.Room] = randomID(32)
	fr.mu.Unlock()
	fr.kick(r.Room)
	if s := waitState(t, st, "refused"); s.Error != ErrRelayRoom.Error() {
		t.Errorf("refused: %+v", s)
	}
	n := fr.count()
	time.Sleep(200 * time.Millisecond)
	if fr.count() != n {
		t.Errorf("dialed %d more times after a refusal", fr.count()-n)
	}

	// Set up again: a new room and key, which the relay takes.
	r2, err := st.SetRelay(fr.srv.URL, "right")
	if err != nil {
		t.Fatal(err)
	}
	if r2.Room == r.Room || r2.RoomKey == r.RoomKey {
		t.Errorf("set up again, the same room: %+v", r2)
	}
	waitState(t, st, "connected")
	fr.joined(st.Relay().Room)
}
