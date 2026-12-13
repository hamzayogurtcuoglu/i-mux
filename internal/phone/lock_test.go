package phone

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// authenticator is a software passkey: what a phone's platform
// authenticator does for navigator.credentials.
type authenticator struct {
	ecKey  *ecdsa.PrivateKey
	rsaKey *rsa.PrivateKey
	id     string
	origin string
	flags  byte // UP 0x01, UV 0x04
}

func newAuthenticator(t *testing.T, alg int) *authenticator {
	t.Helper()
	a := &authenticator{id: "cred-1", origin: "https://relay.example.com", flags: 0x05}
	var err error
	if alg == AlgRS256 {
		a.rsaKey, err = rsa.GenerateKey(rand.Reader, 2048)
	} else {
		a.ecKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *authenticator) alg() int {
	if a.rsaKey != nil {
		return AlgRS256
	}
	return AlgES256
}

func (a *authenticator) client(typ, challenge string) []byte {
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": a.origin, "crossOrigin": false})
	return b
}

func (a *authenticator) authData(rpID string) []byte {
	h := sha256.Sum256([]byte(rpID))
	return append(append(h[:], a.flags), 0, 0, 0, 1)
}

// create is a new passkey for the challenge.
func (a *authenticator) create(t *testing.T, challenge string) map[string]any {
	t.Helper()
	var pub any
	if a.rsaKey != nil {
		pub = &a.rsaKey.PublicKey
	} else {
		pub = &a.ecKey.PublicKey
	}
	spki, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{
		"id": a.id, "key": b64u.EncodeToString(spki), "alg": a.alg(),
		"client": b64u.EncodeToString(a.client("webauthn.create", challenge)),
		"auth":   b64u.EncodeToString(a.authData("relay.example.com")),
	}
}

// get is an assertion of the challenge.
func (a *authenticator) get(t *testing.T, challenge string) map[string]any {
	t.Helper()
	client := a.client("webauthn.get", challenge)
	auth := a.authData("relay.example.com")
	ch := sha256.Sum256(client)
	sum := sha256.Sum256(append(append([]byte{}, auth...), ch[:]...))
	var sig []byte
	var err error
	if a.rsaKey != nil {
		sig, err = rsa.SignPKCS1v15(rand.Reader, a.rsaKey, crypto.SHA256, sum[:])
	} else {
		sig, err = ecdsa.SignASN1(rand.Reader, a.ecKey, sum[:])
	}
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{
		"id": a.id, "client": b64u.EncodeToString(client), "auth": b64u.EncodeToString(auth),
		"sig": b64u.EncodeToString(sig),
	}
}

// reply posts a command and opens its sealed answer.
func (p *phone) reply(v map[string]any) (int, map[string]any) {
	p.t.Helper()
	body, _ := json.Marshal(map[string]string{"d": p.id, "m": p.seal(v)})
	resp, err := http.Post(p.srv.URL+"/api/cmd", "application/json", bytes.NewReader(body))
	if err != nil {
		p.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return resp.StatusCode, nil
	}
	var out struct{ M string }
	_ = json.NewDecoder(resp.Body).Decode(&out)
	plain, _, err := Open(p.key, p.id, out.M)
	if err != nil {
		p.t.Fatalf("a reply not sealed for this phone: %v", err)
	}
	var m map[string]any
	_ = json.Unmarshal(plain, &m)
	return 200, m
}

func (p *phone) challenge() string {
	p.t.Helper()
	code, m := p.reply(map[string]any{"op": "lock-challenge"})
	if code != 200 {
		p.t.Fatalf("lock-challenge: %d", code)
	}
	return m["challenge"].(string)
}

// TestLock (D117): a phone locks itself with a passkey; locked, its stream
// says only that and its commands are refused; the server checks the unlock
// (the challenge once, the origin, the user verified, the signature); the
// unlock ends after UnlockFor without requests, or at once with "lock".
func TestLock(t *testing.T) {
	for _, alg := range []int{AlgES256, AlgRS256} {
		t.Run(map[int]string{AlgES256: "ES256", AlgRS256: "RS256"}[alg], func(t *testing.T) {
			eng := &managingEngine{}
			st := &Store{Dir: t.TempDir()}
			s := &Server{Store: st, Engine: eng, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
			p := pairWith(t, s)
			a := newAuthenticator(t, alg)

			// A wrong challenge, then a missing UV, make no lock.
			p.challenge()
			if code := p.cmd(map[string]any{"op": "lock-set", "cred": a.create(t, "bm90LWl0")}); code != http.StatusBadRequest {
				t.Fatalf("a wrong challenge: %d", code)
			}
			a.flags = 0x01
			if code := p.cmd(map[string]any{"op": "lock-set", "cred": a.create(t, p.challenge())}); code != http.StatusBadRequest {
				t.Fatalf("no user verification: %d", code)
			}
			a.flags = 0x05
			ch := p.challenge()
			cred := a.create(t, ch)
			if code := p.cmd(map[string]any{"op": "lock-set", "cred": cred}); code != http.StatusNoContent {
				t.Fatalf("lock-set: %d", code)
			}
			if code := p.cmd(map[string]any{"op": "lock-set", "cred": cred}); code != http.StatusBadRequest {
				t.Fatalf("a challenge used twice: %d", code)
			}
			if d := st.Device(p.id); d.Lock == nil || d.Lock.RPID != "relay.example.com" || d.Lock.Alg != alg {
				t.Fatalf("lock: %+v", d.Lock)
			}

			// Locked now: "lock", or time.
			if code := p.cmd(map[string]any{"op": "lock"}); code != http.StatusNoContent {
				t.Fatal(code)
			}
			if code := p.cmd(map[string]any{"op": "ping"}); code != http.StatusLocked {
				t.Fatalf("a locked phone's ping: %d (D197)", code)
			}
			if code := p.cmd(map[string]any{"op": "act", "act": "close", "pane": "%1"}); code != http.StatusLocked {
				t.Fatalf("a locked phone's command: %d", code)
			}
			for _, c := range []map[string]any{{"op": "envs"}, {"op": "act", "act": "env", "pane": "%1", "name": "glm"}} {
				if code := p.cmd(c); code != http.StatusLocked {
					t.Fatalf("a locked phone's %v: %d", c, code) // D194
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ch2, _ := p.events(ctx)
			hello := next(t, ch2, "hello")
			if hello["locked"] != true || hello["clis"] != nil {
				t.Fatalf("a locked phone's hello: %v", hello)
			}
			if code, m := p.reply(map[string]any{"op": "lock-challenge"}); code != 200 || m["id"] != a.id {
				t.Fatalf("the challenge names no passkey: %d %v", code, m)
			}

			// Unlocks that must fail: another origin, no UV, a replay, a
			// wrong signature.
			bad := []func() map[string]any{
				func() map[string]any {
					a.origin = "https://evil.example"
					defer func() { a.origin = "https://relay.example.com" }()
					return a.get(t, p.challenge())
				},
				func() map[string]any {
					a.flags = 0x01
					defer func() { a.flags = 0x05 }()
					return a.get(t, p.challenge())
				},
				func() map[string]any { return a.get(t, "bm90LWl0") },
				func() map[string]any {
					g := a.get(t, p.challenge())
					g["sig"] = a.get(t, "b3RoZXI")["sig"]
					return g
				},
			}
			for i, f := range bad {
				if code := p.cmd(map[string]any{"op": "unlock", "cred": f()}); code != http.StatusForbidden {
					t.Fatalf("bad unlock %d: %d", i, code)
				}
			}
			good := a.get(t, p.challenge())
			if code := p.cmd(map[string]any{"op": "unlock", "cred": good}); code != http.StatusNoContent {
				t.Fatalf("unlock: %d", code)
			}
			if code := p.cmd(map[string]any{"op": "unlock", "cred": good}); code != http.StatusForbidden {
				t.Fatalf("a replayed unlock: %d", code)
			}
			hello = next(t, ch2, "hello")
			if hello["locked"] == true || hello["clis"] == nil {
				t.Fatalf("an unlocked phone's hello: %v", hello)
			}
			cancel()
			if code := p.cmd(map[string]any{"op": "act", "act": "close", "pane": "%1"}); code != http.StatusNoContent {
				t.Fatalf("an unlocked phone's command: %d", code)
			}
			// UnlockFor passed with no request (the guard keeps the real clock).
			s.mu.Lock()
			s.unlocked[p.id] = time.Now().Add(-time.Second)
			s.mu.Unlock()
			if code := p.cmd(map[string]any{"op": "act", "act": "close", "pane": "%1"}); code != http.StatusLocked {
				t.Fatalf("after UnlockFor: %d", code)
			}
			if code := p.cmd(map[string]any{"op": "lock-off"}); code != http.StatusLocked {
				t.Fatalf("lock-off while locked: %d", code)
			}
			if code := p.cmd(map[string]any{"op": "unlock", "cred": a.get(t, p.challenge())}); code != http.StatusNoContent {
				t.Fatal(code)
			}
			if code := p.cmd(map[string]any{"op": "lock-off"}); code != http.StatusNoContent || st.Device(p.id).Lock != nil {
				t.Fatalf("lock-off: %d", code)
			}
		})
	}
}
