package phone

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestWebPushVector: RFC 8291's own example (Appendix A) encrypts to the
// RFC's bytes.
func TestWebPushVector(t *testing.T) {
	asPriv, _ := decodeB64u("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw")
	eph, err := ecdh.P256().NewPrivateKey(asPriv)
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{
		Endpoint: "https://push.example.net/push/JzLQ3raZJfFBR0aqvOMsLrt54w4rJUsV",
		P256dh:   "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		Auth:     "BTBZMqHH6r4Tts7J_aSIgg",
	}
	salt, _ := decodeB64u("DGv6ra1nlYgDCS1FRnbzlw")
	got, err := encrypt(sub, []byte("When I grow up, I want to be a watermelon"), eph, salt)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64u.EncodeToString(got) != want {
		t.Fatalf("got  %s\nwant %s", b64u.EncodeToString(got), want)
	}
}

// browser is a subscribed browser: its keys, and how it opens a push.
type browser struct {
	priv *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T, endpoint string) (*browser, Subscription) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return &browser{priv: priv, auth: auth}, Subscription{
		Endpoint: endpoint, P256dh: b64u.EncodeToString(priv.PublicKey().Bytes()), Auth: b64u.EncodeToString(auth),
	}
}

// open decrypts a push body as RFC 8291 says a browser does.
func (b *browser) open(t *testing.T, body []byte) []byte {
	t.Helper()
	salt, idlen := body[:16], int(body[20])
	asPub, err := ecdh.P256().NewPublicKey(body[21 : 21+idlen])
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := b.priv.ECDH(asPub)
	prkKey, _ := hkdf.Extract(sha256.New, shared, b.auth)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(b.priv.PublicKey().Bytes())+string(asPub.Bytes()), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	blk, _ := aes.NewCipher(cek)
	g, _ := cipher.NewGCM(blk)
	plain, err := g.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		t.Fatalf("the browser cannot open the push: %v", err)
	}
	if plain[len(plain)-1] != 2 {
		t.Fatalf("no last-record delimiter: %v", plain[len(plain)-1])
	}
	return plain[:len(plain)-1]
}

// pushService records the pushes it takes, answering status.
type pushService struct {
	mu     sync.Mutex
	status int
	got    []*http.Request
	bodies [][]byte
}

func (p *pushService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.got = append(p.got, r)
	p.bodies = append(p.bodies, b)
	if p.status != 0 {
		w.WriteHeader(p.status)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (p *pushService) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.got)
}

// checkVAPID verifies the request's VAPID token with the server's key.
func checkVAPID(t *testing.T, r *http.Request, v *VAPID, aud string) {
	t.Helper()
	h := r.Header.Get("Authorization")
	tok, k, ok := strings.Cut(strings.TrimPrefix(h, "vapid t="), ", k=")
	if !ok || k != v.Public() {
		t.Fatalf("Authorization: %q", h)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("token: %q", tok)
	}
	sig, _ := decodeB64u(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(&v.Key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("the VAPID signature does not verify")
	}
	raw, _ := decodeB64u(parts[1])
	var c struct {
		Aud string
		Exp int64
		Sub string
	}
	_ = json.Unmarshal(raw, &c)
	if c.Aud != aud || c.Sub != VAPIDSubject || c.Exp < time.Now().Unix() {
		t.Fatalf("claims: %+v", c)
	}
	if r.Header.Get("Content-Encoding") != "aes128gcm" || r.Header.Get("TTL") == "" || len(r.Header.Get("Topic")) != 32 {
		t.Fatalf("headers: %v", r.Header)
	}
}

// TestVAPIDKept: the key pair is made once and read back.
func TestVAPIDKept(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	a, err := st.VAPID()
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.VAPID()
	if err != nil || a.Public() != b.Public() {
		t.Fatalf("a second read made another key: %v", err)
	}
	if raw, _ := decodeB64u(a.Public()); len(raw) != 65 || raw[0] != 4 {
		t.Fatalf("public key: %q", a.Public())
	}
}

// statesEngine is a fakeEngine whose agents' states the test sets.
type statesEngine struct {
	fakeEngine
	state map[string]string
}

func (e *statesEngine) Projects(context.Context) ([]Project, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return []Project{{Name: "api", Agents: []Agent{
		{Pane: "%1", CLI: "claude", State: e.state["%1"]},
		{Pane: "%2", CLI: "codex", Name: "tests", State: e.state["%2"]},
	}}}, nil
}

func (e *statesEngine) set(pane, st string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state[pane] = st
}

// TestNotify (D117): a subscribed phone gets one push when an agent starts
// to need you, encrypted for it and signed; nothing for what was already
// so; a locked phone's says no more than "an agent"; 410 drops it.
func TestNotify(t *testing.T) {
	svc := &pushService{}
	ps := httptest.NewTLSServer(svc)
	defer ps.Close()
	letPushHost(t, ps.URL)
	eng := &statesEngine{state: map[string]string{"%1": "working", "%2": "blocked"}}
	p, st := newPhone(t, eng)
	v, err := st.VAPID()
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st, Engine: eng, Vapid: v, PushClient: ps.Client()}
	ctx := context.Background()

	if last := s.notifyOnce(ctx, nil); last != nil {
		t.Fatal("states read with no subscription")
	}
	br, sub := newBrowser(t, ps.URL+"/push/abc")
	sub.Lang = "tr"
	if err := st.SetPush(p.id, &sub); err != nil {
		t.Fatal(err)
	}
	last := s.notifyOnce(ctx, nil)
	if svc.count() != 0 {
		t.Fatal("an agent that already needed you was pushed")
	}
	eng.set("%1", "blocked")
	last = s.notifyOnce(ctx, last)
	last = s.notifyOnce(ctx, last)
	if svc.count() != 1 {
		t.Fatalf("pushes: %d, want 1", svc.count())
	}
	checkVAPID(t, svc.got[0], v, ps.URL)
	var n Notification
	if err := json.Unmarshal(br.open(t, svc.bodies[0]), &n); err != nil {
		t.Fatal(err)
	}
	if n.Title != "Claude · api" || n.Body != "seni bekliyor" || n.Pane != "%1" {
		t.Fatalf("notification: %+v", n)
	}

	// Locked: no names.
	if err := st.update(p.id, func(d *Device) { d.Lock = &Passkey{ID: "x"} }); err != nil {
		t.Fatal(err)
	}
	eng.set("%2", "idle")
	last = s.notifyOnce(ctx, last)
	eng.set("%2", "blocked")
	last = s.notifyOnce(ctx, last)
	var ln Notification
	_ = json.Unmarshal(br.open(t, svc.bodies[1]), &ln)
	if n = ln; n.Title != "i-mux" || strings.Contains(n.Body, "tests") || n.Body != "Bir agent seni bekliyor" {
		t.Fatalf("a locked phone's notification: %+v", n)
	}

	// Gone: the subscription is dropped.
	svc.status = http.StatusGone
	eng.set("%1", "idle")
	last = s.notifyOnce(ctx, last)
	eng.set("%1", "blocked")
	s.notifyOnce(ctx, last)
	if d := st.Device(p.id); d.Push != nil {
		t.Fatal("a gone subscription kept")
	}
}

// TestPushCommand: the phone stores and drops its subscription; hello
// carries the key; a bad one is refused.
func TestPushCommand(t *testing.T) {
	eng := &fakeEngine{}
	st := &Store{Dir: t.TempDir()}
	v, _ := st.VAPID()
	p := pairWith(t, &Server{Store: st, Engine: eng, Vapid: v, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, _ := p.events(ctx)
	hello := next(t, ch, "hello")
	if hello["vapid"] != v.Public() || hello["push"] != false {
		t.Fatalf("hello: %v", hello)
	}
	_, sub := newBrowser(t, "https://fcm.googleapis.com/fcm/send/x")
	m := map[string]any{"endpoint": sub.Endpoint, "p256dh": sub.P256dh, "auth": sub.Auth, "lang": "de"}
	if code := p.cmd(map[string]any{"op": "push", "push": m}); code != http.StatusNoContent {
		t.Fatalf("push: %d", code)
	}
	if d := st.Device(p.id); d.Push == nil || d.Push.Endpoint != sub.Endpoint || d.Push.Lang != "en" {
		t.Fatalf("stored: %+v", d.Push)
	}
	for _, bad := range []map[string]any{
		{"endpoint": "http://fcm.googleapis.com/fcm/send/x", "p256dh": sub.P256dh, "auth": sub.Auth},
		{"endpoint": "https://10.0.0.1:8443/x", "p256dh": sub.P256dh, "auth": sub.Auth},
		{"endpoint": sub.Endpoint, "p256dh": "AAAA", "auth": sub.Auth},
		{"endpoint": sub.Endpoint, "p256dh": sub.P256dh, "auth": "AAAA"},
	} {
		if code := p.cmd(map[string]any{"op": "push", "push": bad}); code != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, code)
		}
	}
	if code := p.cmd(map[string]any{"op": "push"}); code != http.StatusNoContent || st.Device(p.id).Push != nil {
		t.Fatalf("off: %d", code)
	}
}

// TestNotificationNamesComputer (D130): a phone paired with several
// computers is told which one sent it, locked too; with one, nothing changes.
func TestNotificationNamesComputer(t *testing.T) {
	s := &Server{Computer: "office-pc"}
	p := Project{Name: "api"}
	a := Agent{Pane: "%1", CLI: "claude", Name: "Claude"}
	one := Device{Push: &Subscription{Lang: "en"}}
	if n := s.notification(one, p, a); strings.Contains(n.Title+n.Body, "office-pc") {
		t.Fatalf("one computer named: %+v", n)
	}
	many := Device{Push: &Subscription{Lang: "tr", Many: true}}
	if n := s.notification(many, p, a); n.Title != "Claude · api" || n.Body != "seni bekliyor · office-pc" {
		t.Fatalf("many: %+v", n)
	}
	many.Lock = &Passkey{}
	if n := s.notification(many, p, a); n.Title != "i-mux · office-pc" || strings.Contains(n.Body, "Claude") {
		t.Fatalf("many, locked: %+v", n)
	}
}

// TestHelloNamesComputer (D130, D136): hello says which computer it is,
// and its version, which the app goes to.
func TestHelloNamesComputer(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	s := &Server{Store: st, Engine: &fakeEngine{}, Computer: "office-pc", Version: "0.85.0", Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	p := pairWith(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, _ := p.events(ctx)
	if hello := next(t, ch, "hello"); hello["computer"] != "office-pc" || hello["version"] != "0.85.0" {
		t.Fatalf("hello: %v", hello)
	}
}

// letPushHost lets the test's push service at rawURL in, as a browser's.
func letPushHost(t *testing.T, rawURL string) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	testPushHost = func(h string) bool { return h == u.Host }
	t.Cleanup(func() { testPushHost = nil })
}

// TestPushServices (D132): a push goes only to a browser's push service on
// port 443, never to an address, a LAN name or another host.
func TestPushServices(t *testing.T) {
	for _, ok := range []string{
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://android.googleapis.com/gcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://web.push.apple.com/abc",
		"https://wns2-par02p.notify.windows.com/w/?token=abc",
		"https://FCM.googleapis.com./fcm/send/abc",
		"https://fcm.googleapis.com:443/fcm/send/abc",
	} {
		u, _ := url.Parse(ok)
		if !atPushService(u) {
			t.Errorf("refused %s", ok)
		}
	}
	for _, bad := range []string{
		"https://10.0.0.1/x",
		"https://127.0.0.1/x",
		"https://[::1]/x",
		"https://192.168.1.10:8443/x",
		"https://router.local/x",
		"https://example.com/x",
		"https://fcm.googleapis.com:8443/x",
		"https://evilpush.apple.com/x",
		"https://push.apple.com.example.com/x",
		"https://googleapis.com/x",
	} {
		u, _ := url.Parse(bad)
		if atPushService(u) {
			t.Errorf("took %s", bad)
		}
	}
}

// TestPushNoRedirect (D132): a push service's redirect is not followed.
func TestPushNoRedirect(t *testing.T) {
	var elsewhere atomic.Int32
	ps := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			elsewhere.Add(1)
			w.WriteHeader(http.StatusCreated)
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer ps.Close()
	letPushHost(t, ps.URL)
	st := &Store{Dir: t.TempDir()}
	v, err := st.VAPID()
	if err != nil {
		t.Fatal(err)
	}
	_, sub := newBrowser(t, ps.URL+"/push/abc")
	err = v.Push(context.Background(), ps.Client(), sub, []byte(`{}`), "", time.Now())
	if err == nil || elsewhere.Load() != 0 {
		t.Fatalf("a redirect followed: %v, %d", err, elsewhere.Load())
	}
}
