package phone

import (
	"errors"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestTurnOffCommand (D133): a phone turns phone access off: answered
// first, then Off; a read-only phone may not, a locked one must unlock,
// and a server that cannot stop itself says so.
func TestTurnOffCommand(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	offs := make(chan struct{}, 4)
	s := &Server{Store: st, Engine: &fakeEngine{}, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond, Off: func() { offs <- struct{}{} }}
	p := pairWith(t, s)
	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if code := p.cmd(map[string]any{"op": "off"}); code != http.StatusForbidden {
		t.Errorf("a read-only phone: %d", code)
	}
	if err := st.SetReadOnly(p.id, false); err != nil {
		t.Fatal(err)
	}
	if err := st.update(p.id, func(d *Device) { d.Lock = &Passkey{ID: "x"} }); err != nil {
		t.Fatal(err)
	}
	if code := p.cmd(map[string]any{"op": "off"}); code != http.StatusLocked {
		t.Errorf("a locked phone: %d", code)
	}
	if err := st.update(p.id, func(d *Device) { d.Lock = nil }); err != nil {
		t.Fatal(err)
	}
	if len(offs) != 0 {
		t.Fatal("turned off for a phone that may not")
	}
	if code := p.cmd(map[string]any{"op": "off"}); code != http.StatusNoContent {
		t.Fatalf("off: %d", code)
	}
	select {
	case <-offs:
	case <-time.After(2 * time.Second):
		t.Fatal("not turned off")
	}
	s.Off = nil
	if code := p.cmd(map[string]any{"op": "off"}); code != http.StatusNotImplemented {
		t.Errorf("a server that cannot stop itself: %d", code)
	}
}

// TestTurnOff (D133): off as `imux phone off` leaves it: the setting off
// and no pending pairing.
func TestTurnOff(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	if err := st.SetOn(true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.NewPairing(time.Now()); err != nil {
		t.Fatal(err)
	}
	st.TurnOff(t.Context())
	if st.Settings().On {
		t.Error("still on")
	}
	if _, err := st.NewPairing(time.Now()); err != nil {
		t.Fatal(err)
	}
	st.TurnOff(t.Context())
	if _, err := os.Stat(st.file("pending.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a pairing left: %v", err)
	}
}
