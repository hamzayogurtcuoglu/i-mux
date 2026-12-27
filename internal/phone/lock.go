package phone

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/url"
	"time"
)

// The lock (D117): a device can be locked with a passkey made on the phone
// (WebAuthn, the phone's Face ID, fingerprint or PIN). The server checks the
// unlock itself, so a phone in someone else's hands shows and does nothing.

// Passkey is a device's lock: the WebAuthn credential that unlocks it.
type Passkey struct {
	ID     string `json:"id"`     // the credential id, base64url
	Key    string `json:"key"`    // its public key, SPKI DER, base64url
	Alg    int    `json:"alg"`    // COSE: -7 ES256, -257 RS256
	Origin string `json:"origin"` // the page's origin it was made on
	RPID   string `json:"rp_id"`  // the relying party id (the origin's host)
}

// COSE algorithms the lock takes.
const (
	AlgES256 = -7
	AlgRS256 = -257
)

// Cred is what the app sends from navigator.credentials: a new passkey
// (Key, Alg) or an assertion (Sig); all base64url.
type Cred struct {
	ID     string `json:"id"`
	Key    string `json:"key,omitempty"`
	Alg    int    `json:"alg,omitempty"`
	Client string `json:"client"` // clientDataJSON
	Auth   string `json:"auth"`   // authenticatorData
	Sig    string `json:"sig,omitempty"`
}

// UnlockFor is how long an unlock lasts after the device's last request;
// ChallengeFor how long a challenge can be answered.
var (
	UnlockFor    = 10 * time.Minute
	ChallengeFor = 2 * time.Minute
)

// SetLock stores a device's passkey, or drops it (nil).
func (s *Store) SetLock(id string, p *Passkey) error {
	return s.update(id, func(d *Device) { d.Lock = p })
}

type challenge struct {
	value []byte
	until time.Time
}

// newChallenge makes the challenge id, a device's (or a question's for it,
// askPurpose), replacing any other of that name.
func (s *Server) newChallenge(id string) []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.challenges == nil {
		s.challenges = map[string]challenge{}
	}
	s.challenges[id] = challenge{value: b, until: s.now().Add(ChallengeFor)}
	return b
}

// takeChallenge is the device's challenge if got is it and in time; it is
// used once either way.
func (s *Server) takeChallenge(id, got string) bool {
	s.mu.Lock()
	c, ok := s.challenges[id]
	delete(s.challenges, id)
	s.mu.Unlock()
	return ok && s.now().Before(c.until) && subtle.ConstantTimeCompare([]byte(b64u.EncodeToString(c.value)), []byte(got)) == 1
}

// isLocked reports whether d has a lock and no live unlock.
func (s *Server) isLocked(d *Device) bool {
	if d == nil || d.Lock == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.now().Before(s.unlocked[d.ID])
}

// keepUnlocked extends a live unlock from now.
func (s *Server) keepUnlocked(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unlocked == nil {
		s.unlocked = map[string]time.Time{}
	}
	s.unlocked[id] = s.now().Add(UnlockFor)
}

// relock ends the device's unlock.
func (s *Server) relock(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.unlocked, id)
}

var errCred = errors.New("phone: the passkey did not check out")

type clientData struct {
	Type        string `json:"type"`
	Challenge   string `json:"challenge"`
	Origin      string `json:"origin"`
	CrossOrigin bool   `json:"crossOrigin"`
}

// checkClient opens clientDataJSON: its type, its challenge (the device's,
// used once) and its origin, which must be a secure one.
func (s *Server) checkClient(id string, c Cred, typ string) (clientData, []byte, error) {
	raw, err := decodeB64u(c.Client)
	if err != nil {
		return clientData{}, nil, errCred
	}
	var cd clientData
	if json.Unmarshal(raw, &cd) != nil || cd.Type != typ || cd.CrossOrigin || !s.takeChallenge(id, cd.Challenge) {
		return clientData{}, nil, errCred
	}
	u, err := url.Parse(cd.Origin)
	if err != nil || u.Host == "" || !secureOrigin(u) {
		return clientData{}, nil, errCred
	}
	return cd, raw, nil
}

// secureOrigin is an origin where WebAuthn works: https, or the machine's
// own http.
func secureOrigin(u *url.URL) bool {
	if u.Scheme == "https" {
		return true
	}
	return u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
}

// checkAuth checks authenticatorData: the RP id's hash and both the
// user-present and user-verified flags.
func checkAuth(auth []byte, rpID string) error {
	if len(auth) < 37 {
		return errCred
	}
	want := sha256.Sum256([]byte(rpID))
	if subtle.ConstantTimeCompare(auth[:32], want[:]) != 1 || auth[32]&0x01 == 0 || auth[32]&0x04 == 0 {
		return errCred
	}
	return nil
}

// register checks a new passkey made for the device's challenge.
func (s *Server) register(id string, c Cred) (*Passkey, error) {
	cd, _, err := s.checkClient(id, c, "webauthn.create")
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(cd.Origin)
	auth, err := decodeB64u(c.Auth)
	if err != nil || checkAuth(auth, u.Hostname()) != nil {
		return nil, errCred
	}
	if _, err := publicKey(c.Key, c.Alg); err != nil || c.ID == "" || len(c.ID) > 1024 {
		return nil, errCred
	}
	return &Passkey{ID: c.ID, Key: c.Key, Alg: c.Alg, Origin: cd.Origin, RPID: u.Hostname()}, nil
}

// assert checks an unlock: the device's passkey signed its challenge, on
// the origin it was made on, with the user verified.
func (s *Server) assert(id string, p *Passkey, c Cred) error {
	if subtle.ConstantTimeCompare([]byte(c.ID), []byte(p.ID)) != 1 {
		return errCred
	}
	cd, raw, err := s.checkClient(id, c, "webauthn.get")
	if err != nil || cd.Origin != p.Origin {
		return errCred
	}
	auth, err := decodeB64u(c.Auth)
	if err != nil || checkAuth(auth, p.RPID) != nil {
		return errCred
	}
	sig, err := decodeB64u(c.Sig)
	if err != nil {
		return errCred
	}
	pub, err := publicKey(p.Key, p.Alg)
	if err != nil {
		return errCred
	}
	ch := sha256.Sum256(raw)
	sum := sha256.Sum256(append(append([]byte{}, auth...), ch[:]...))
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(k, sum[:], sig) {
			return errCred
		}
	case *rsa.PublicKey:
		if rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], sig) != nil {
			return errCred
		}
	default:
		return errCred
	}
	return nil
}

// publicKey parses a passkey's SPKI for its algorithm: P-256 for ES256, RSA
// of at least 2048 bits for RS256.
func publicKey(spki string, alg int) (crypto.PublicKey, error) {
	der, err := decodeB64u(spki)
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	switch k := k.(type) {
	case *ecdsa.PublicKey:
		if alg == AlgES256 && k.Curve == elliptic.P256() {
			return k, nil
		}
	case *rsa.PublicKey:
		if alg == AlgRS256 && k.N.BitLen() >= 2048 {
			return k, nil
		}
	}
	return nil, errCred
}
