package cli

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// TestUntilUpgraded (D171): the phone server runs until a new binary is
// seen, then its context ends and the caller is told to start it again; a
// server that ends on its own is not an upgrade.
func TestUntilUpgraded(t *testing.T) {
	var replaced atomic.Bool
	go func() { time.Sleep(50 * time.Millisecond); replaced.Store(true) }()
	idle := func(bool) bool { return true }
	up, err := untilUpgraded(context.Background(), replaced.Load, idle, 5*time.Millisecond, time.Hour, func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	})
	if !up || err != nil {
		t.Fatalf("upgrade not seen: %v %v", up, err)
	}
	boom := errors.New("port taken")
	up, err = untilUpgraded(context.Background(), func() bool { return false }, idle, time.Millisecond, time.Hour, func(context.Context) error { return boom })
	if up || !errors.Is(err, boom) {
		t.Fatalf("own end: %v %v", up, err)
	}
}

// TestUntilUpgradedWaits (D175): a new binary seen while a remote command
// runs waits for it; past maxWait it goes on anyway.
func TestUntilUpgradedWaits(t *testing.T) {
	var running atomic.Bool
	running.Store(true)
	var forced atomic.Bool
	idle := func(force bool) bool {
		if force {
			forced.Store(true)
		}
		return force || !running.Load()
	}
	ended := make(chan time.Time, 1)
	go func() { time.Sleep(150 * time.Millisecond); ended <- time.Now(); running.Store(false) }()
	up, err := untilUpgraded(context.Background(), func() bool { return true }, idle, 5*time.Millisecond, time.Hour, func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	})
	returned := time.Now()
	if !up || err != nil {
		t.Fatalf("upgrade: %v %v", up, err)
	}
	if done := <-ended; returned.Before(done) || forced.Load() {
		t.Fatalf("restarted before the command ended (forced %v)", forced.Load())
	}

	// Never idle: forced after maxWait, not before.
	start := time.Now()
	up, _ = untilUpgraded(context.Background(), func() bool { return true }, func(force bool) bool { return force }, 5*time.Millisecond, 100*time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	})
	if !up || time.Since(start) < 100*time.Millisecond {
		t.Fatalf("forced restart: %v after %v", up, time.Since(start))
	}
}

// TestRemoteServeName (D174): the server is `__remote-serve`, the name it
// is started and restarted under; `__phone-serve`, from before, runs it too.
func TestRemoteServeName(t *testing.T) {
	if phone.ServeCommand != "__remote-serve" {
		t.Fatalf("ServeCommand %q", phone.ServeCommand)
	}
	for _, name := range []string{"__remote-serve", "__phone-serve"} {
		c := commands[name]
		if c == nil || !c.Hidden || c.Run == nil {
			t.Errorf("%s: %+v", name, c)
		}
	}
}
