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
	up, err := untilUpgraded(context.Background(), replaced.Load, 5*time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	})
	if !up || err != nil {
		t.Fatalf("upgrade not seen: %v %v", up, err)
	}
	boom := errors.New("port taken")
	up, err = untilUpgraded(context.Background(), func() bool { return false }, time.Millisecond, func(context.Context) error { return boom })
	if up || !errors.Is(err, boom) {
		t.Fatalf("own end: %v %v", up, err)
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
