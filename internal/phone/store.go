package phone

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// Device is a paired phone.
type Device struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Key      string `json:"key"`
	ReadOnly bool   `json:"read_only,omitempty"`
	Added    int64  `json:"added"`          // unix seconds
	Seen     int64  `json:"seen,omitempty"` // unix seconds of its last message
	// Push is its notifications' subscription (D117); nil when off.
	Push *Subscription `json:"push,omitempty"`
	// Lock is its passkey (D117); nil when it is not locked.
	Lock *Passkey `json:"lock,omitempty"`
	// Relay: it was paired through a relay, with the app from GitHub Pages;
	// through a relay only such a phone is taken (D136).
	Relay bool `json:"relay,omitempty"`
	// Guest: someone else's (D160): the agents only, read only at first.
	Guest bool `json:"guest,omitempty"`
}

// Pending is a pairing the QR code offers: its token and key, until
// Expires (unix seconds); it is used once.
type Pending struct {
	Token   string `json:"token"`
	Key     string `json:"key"`
	Expires int64  `json:"expires"`
	Guest   bool   `json:"guest,omitempty"` // for someone else (D160)
}

// PairFor is how long a QR code can pair.
const PairFor = 2 * time.Minute

// Store keeps the devices and the pending pairing in Dir (0700, files
// 0600). The server reads it at every request, so `imux phone forget` and
// `readonly` take effect at once.
type Store struct{ Dir string }

// DefaultStore is ~/.imux/phone.
func DefaultStore() *Store { return &Store{Dir: filepath.Join(paths.Home(), "phone")} }

func (s *Store) file(name string) string { return filepath.Join(s.Dir, name) }

func (s *Store) read(name string, v any) error {
	b, err := os.ReadFile(s.file(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (s *Store) write(name string, v any) error {
	if err := paths.EnsureDir(s.Dir); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return paths.WriteFile(s.file(name), b)
}

// Devices lists the paired devices.
func (s *Store) Devices() ([]Device, error) {
	var ds []Device
	err := s.read("devices.json", &ds)
	return ds, err
}

// Device is the paired device id, or nil.
func (s *Store) Device(id string) *Device {
	d, _ := s.Lookup(id)
	return d
}

// Lookup is the paired device id: nil and no error when the devices file,
// read whole, does not have it; an error when it could not be read (on
// Windows while another process replaces it), which says nothing of the
// device (D164).
func (s *Store) Lookup(id string) (*Device, error) {
	ds, err := s.Devices()
	if err != nil {
		return nil, err
	}
	for i := range ds {
		if subtle.ConstantTimeCompare([]byte(ds[i].ID), []byte(id)) == 1 {
			return &ds[i], nil
		}
	}
	return nil, nil
}

// locked runs fn holding devices.lock (D163): every change to the devices
// (and the pending pairing) reads and writes them one at a time, the
// server's and imux's alike, so none undoes another (a device removed
// while it polled came back with its last-seen time).
func (s *Store) locked(fn func() error) error {
	if err := paths.EnsureDir(s.Dir); err != nil {
		return err
	}
	f, err := os.OpenFile(s.file("devices.lock"), os.O_RDWR|os.O_CREATE, paths.FileMode)
	if err != nil {
		return err
	}
	defer f.Close() // closing lets go of the lock
	if _, err := sysx.Lock(f, true); err != nil {
		return err
	}
	return fn()
}

func (s *Store) update(id string, f func(*Device)) error {
	visible := false
	err := s.locked(func() error {
		ds, err := s.Devices()
		if err != nil {
			return err
		}
		for i := range ds {
			if ds[i].ID == id {
				was := ds[i]
				f(&ds[i])
				if err := s.write("devices.json", ds); err != nil {
					return err
				}
				// When it was seen last is no one's stream's business.
				now := ds[i]
				was.Seen, now.Seen = 0, 0
				visible = !reflect.DeepEqual(was, now)
				return nil
			}
		}
		return ErrNoDevice
	})
	if err == nil && visible {
		s.changed()
	}
	return err
}

// ErrNoDevice means no paired device has that id.
var ErrNoDevice = errors.New("phone: no such device")

// Forget removes a device: its key opens nothing any more, and what it has
// open ends at once (D164).
func (s *Store) Forget(id string) error {
	err := s.locked(func() error {
		ds, err := s.Devices()
		if err != nil {
			return err
		}
		for i := range ds {
			if ds[i].ID == id {
				return s.write("devices.json", append(ds[:i], ds[i+1:]...))
			}
		}
		return ErrNoDevice
	})
	if err == nil {
		s.changed()
	}
	return err
}

// SetReadOnly makes a device only watch, or lets it send again.
func (s *Store) SetReadOnly(id string, ro bool) error {
	return s.update(id, func(d *Device) { d.ReadOnly = ro })
}

// Touch records a device's last message.
func (s *Store) Touch(id string, now time.Time) {
	_ = s.update(id, func(d *Device) { d.Seen = now.Unix() })
}

// NewPairing makes the pairing a QR code offers, replacing any other.
func (s *Store) NewPairing(now time.Time) (Pending, error) { return s.NewPairingFor(now, false) }

// NewPairingFor is NewPairing for one of the user's devices, or for a
// guest (D160).
func (s *Store) NewPairingFor(now time.Time, guest bool) (Pending, error) {
	k, err := NewKey()
	if err != nil {
		return Pending{}, err
	}
	p := Pending{Token: randomID(16), Key: k.String(), Expires: now.Add(PairFor).Unix(), Guest: guest}
	return p, s.write("pending.json", p)
}

// ErrPairing means the token is not the pending pairing's, or it expired
// or was used.
var ErrPairing = errors.New("phone: this pairing code is not valid any more")

// Pair makes the device the pending pairing names, once and in time;
// relay says it paired through a relay (D136).
func (s *Store) Pair(token, name string, relay bool, now time.Time) (d Device, err error) {
	// The pending pairing is taken once, and the device added, under the
	// lock (D163).
	err = s.locked(func() error {
		d, err = s.pair(token, name, relay, now)
		return err
	})
	return d, err
}

func (s *Store) pair(token, name string, relay bool, now time.Time) (Device, error) {
	var p Pending
	if err := s.read("pending.json", &p); err != nil || p.Token == "" {
		return Device{}, ErrPairing
	}
	if subtle.ConstantTimeCompare([]byte(p.Token), []byte(token)) != 1 || now.Unix() > p.Expires {
		return Device{}, ErrPairing
	}
	_ = sysx.Remove(s.file("pending.json")) // once
	if len(name) > 60 {
		name = name[:60]
	}
	// A guest starts read only: its owner allows control (D160).
	d := Device{ID: randomID(12), Name: name, Key: p.Key, Added: now.Unix(), Relay: relay, Guest: p.Guest, ReadOnly: p.Guest}
	ds, err := s.Devices()
	if err != nil {
		return Device{}, err
	}
	return d, s.write("devices.json", append(ds, d))
}

// CancelPairing drops the pending pairing.
func (s *Store) CancelPairing() { _ = sysx.Remove(s.file("pending.json")) }

func randomID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b64.EncodeToString(b)
}
