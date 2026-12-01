package phone

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Web Push (D117): the computer sends a notification to a phone's browser
// itself, through the browser's push service, the payload encrypted for
// that browser alone (RFC 8291) and the request signed with the server's
// VAPID key (RFC 8292). No module (D13): ECDH, ECDSA, HKDF and AES-GCM are
// the standard library's.

// Subscription is a browser's push subscription (PushSubscription.toJSON).
type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"` // the browser's P-256 public key, uncompressed, base64url
	Auth     string `json:"auth"`   // its 16-byte auth secret, base64url
	Lang     string `json:"lang,omitempty"`
	// Many says the phone is paired with other computers too: what is
	// sent then names this one (D130).
	Many bool `json:"many,omitempty"`
	// NoDone turns off the notifications of agents that finished (D137).
	NoDone bool `json:"no_done,omitempty"`
}

var b64u = base64.RawURLEncoding

// decodeB64u takes base64url with or without padding.
func decodeB64u(s string) ([]byte, error) { return b64u.DecodeString(strings.TrimRight(s, "=")) }

// Check reports whether s can be sent to: an https endpoint, a P-256 key
// and a 16-byte secret.
func (s Subscription) Check() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(s.Endpoint) > 2048 {
		return errors.New("phone: a push endpoint must be an https URL")
	}
	if !atPushService(u) {
		return errors.New("phone: a push endpoint must be a browser's push service")
	}
	pub, err := decodeB64u(s.P256dh)
	if err != nil {
		return err
	}
	if _, err := ecdh.P256().NewPublicKey(pub); err != nil {
		return err
	}
	auth, err := decodeB64u(s.Auth)
	if err != nil || len(auth) != 16 {
		return errors.New("phone: a push auth secret has 16 bytes")
	}
	return nil
}

// VAPID is the server's push key pair, made once.
type VAPID struct{ Key *ecdsa.PrivateKey }

// Public is its public key as the browser takes it (applicationServerKey):
// uncompressed, base64url.
func (v *VAPID) Public() string {
	pub, _ := v.Key.PublicKey.ECDH()
	return b64u.EncodeToString(pub.Bytes())
}

// VAPID reads the server's key pair, making it the first time
// (vapid.json, 0600).
func (s *Store) VAPID() (*VAPID, error) {
	var rec struct {
		Key string `json:"key"` // PKCS #8, base64url
	}
	if err := s.read("vapid.json", &rec); err != nil {
		return nil, err
	}
	if rec.Key != "" {
		der, err := decodeB64u(rec.Key)
		if err != nil {
			return nil, err
		}
		k, err := x509.ParsePKCS8PrivateKey(der)
		if err != nil {
			return nil, err
		}
		if ek, ok := k.(*ecdsa.PrivateKey); ok && ek.Curve == elliptic.P256() {
			return &VAPID{Key: ek}, nil
		}
		return nil, errors.New("phone: vapid.json holds no P-256 key")
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, err
	}
	rec.Key = b64u.EncodeToString(der)
	if err := s.write("vapid.json", rec); err != nil {
		return nil, err
	}
	return &VAPID{Key: k}, nil
}

// SetPush stores a device's subscription, or drops it (nil).
func (s *Store) SetPush(id string, sub *Subscription) error {
	return s.update(id, func(d *Device) { d.Push = sub })
}

// VAPIDSubject is the contact push services see in the VAPID token: the
// project's page, never the user's address.
const VAPIDSubject = "https://github.com/hamzayogurtcuoglu/i-mux"

// jwt is the VAPID token for the push service at aud, valid 12 hours.
func (v *VAPID) jwt(aud string, now time.Time) (string, error) {
	head := b64u.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{"aud": aud, "exp": now.Add(12 * time.Hour).Unix(), "sub": VAPIDSubject})
	in := head + "." + b64u.EncodeToString(claims)
	sum := sha256.Sum256([]byte(in))
	r, s, err := ecdsa.Sign(rand.Reader, v.Key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return in + "." + b64u.EncodeToString(sig), nil
}

// encrypt is RFC 8291's aes128gcm body of plain for sub, with the sender's
// ephemeral key and the salt given (tests give them; Push makes them).
func encrypt(sub Subscription, plain []byte, eph *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	uaRaw, err := decodeB64u(sub.P256dh)
	if err != nil {
		return nil, err
	}
	ua, err := ecdh.P256().NewPublicKey(uaRaw)
	if err != nil {
		return nil, err
	}
	auth, err := decodeB64u(sub.Auth)
	if err != nil {
		return nil, err
	}
	shared, err := eph.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asRaw := eph.PublicKey().Bytes()
	// IKM from the shared secret and the auth secret, bound to both keys.
	prkKey, err := hkdf.Extract(sha256.New, shared, auth)
	if err != nil {
		return nil, err
	}
	ikm, err := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(uaRaw)+string(asRaw), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// One record: the payload and its last-record delimiter.
	ct := g.Seal(nil, nonce, append(append([]byte{}, plain...), 2), nil)
	var b bytes.Buffer
	b.Write(salt)
	_ = binary.Write(&b, binary.BigEndian, uint32(4096))
	b.WriteByte(byte(len(asRaw)))
	b.Write(asRaw)
	b.Write(ct)
	return b.Bytes(), nil
}

// ErrGone means the push service no longer knows the subscription: drop it.
var ErrGone = errors.New("phone: the push subscription is gone")

// MaxPayload is the most a push carries (push services take 4 KB).
const MaxPayload = 3000

// Push sends payload to sub: encrypted, signed, TTL 1 h, urgency high,
// topic one per agent so a newer one replaces an older.
func (v *VAPID) Push(ctx context.Context, c *http.Client, sub Subscription, payload []byte, topic string, now time.Time) error {
	if len(payload) > MaxPayload {
		return errors.New("phone: push payload too large")
	}
	if err := sub.Check(); err != nil {
		return err
	}
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	body, err := encrypt(sub, payload, eph, salt)
	if err != nil {
		return err
	}
	u, _ := url.Parse(sub.Endpoint)
	tok, err := v.jwt(u.Scheme+"://"+u.Host, now)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(3600))
	req.Header.Set("Urgency", "high")
	if topic != "" {
		t := sha256.Sum256([]byte(topic))
		req.Header.Set("Topic", b64u.EncodeToString(t[:24])) // 32 characters
	}
	req.Header.Set("Authorization", "vapid t="+tok+", k="+v.Public())
	nc := *c
	nc.CheckRedirect = noRedirect
	resp, err := nc.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	case resp.StatusCode >= 300:
		return fmt.Errorf("phone: the push service answered %s", resp.Status)
	}
	return nil
}

// pushClient is the client pushes go out with: the environment's proxy,
// bounded.
func pushClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
}

// pushServices are the browsers' push services, the only hosts a push goes
// to (D132): Google's (Chrome, Android and most others), Mozilla's
// (Firefox), Apple's (Safari) and Microsoft's (Edge on Windows). A leading
// dot takes the names under it.
var pushServices = []string{"fcm.googleapis.com", "android.googleapis.com", ".push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"}

// testPushHost lets a test's push service (host:port) in; nil otherwise.
var testPushHost func(hostport string) bool

// atPushService reports whether u is at a browser's push service: on port
// 443, a name on the list, never an IP address.
func atPushService(u *url.URL) bool {
	if testPushHost != nil && testPushHost(u.Host) {
		return true
	}
	if p := u.Port(); p != "" && p != "443" {
		return false
	}
	h := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if net.ParseIP(h) != nil {
		return false
	}
	for _, s := range pushServices {
		if h == s || (strings.HasPrefix(s, ".") && strings.HasSuffix(h, s)) {
			return true
		}
	}
	return false
}

// noRedirect keeps a push where its endpoint is: a push service answers,
// it does not send the computer elsewhere (D132).
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
