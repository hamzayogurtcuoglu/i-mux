package desktop

import (
	"context"
	"testing"
	"time"
)

// TestIdleOf (T201.2): each system's own number.
func TestIdleOf(t *testing.T) {
	for _, c := range []struct {
		s    string
		unit time.Duration
		want time.Duration
	}{{"1.5\n", time.Second, 1500 * time.Millisecond}, {"0", time.Second, 0}, {" 2500 ", time.Millisecond, 2500 * time.Millisecond}} {
		if d, err := idleOf(c.s, c.unit); err != nil || d != c.want {
			t.Errorf("idleOf(%q) = %v, %v", c.s, d, err)
		}
	}
	for _, s := range []string{"", "-1", "no display"} {
		if d, err := idleOf(s, time.Second); err == nil {
			t.Errorf("idleOf(%q) = %v", s, d)
		}
	}
}

// TestIdleHere asks this system, where it can tell.
func TestIdleHere(t *testing.T) {
	t.Setenv("IMUX_DESKTOP_FAKE", "")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d, err := Open(ctx)
	if err != nil {
		t.Skip(err)
	}
	defer d.Close()
	if _, ok := d.(*x11); ok {
		t.Skip("xprintidle may not be installed")
	}
	if idle, err := d.Idle(ctx); err != nil || idle < 0 {
		t.Errorf("Idle = %v, %v", idle, err)
	} else {
		t.Log(idle)
	}
	if locked, err := d.Locked(ctx); err != nil {
		t.Errorf("Locked: %v", err)
	} else {
		t.Log("locked", locked)
	}
}
