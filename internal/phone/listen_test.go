package phone

import (
	"context"
	"net"
	"testing"
	"time"
)

// TestListenHost (D132): this computer alone while a relay or Tailscale's
// https reaches the server, every interface otherwise.
func TestListenHost(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	if h := st.ListenHost(); h != "" {
		t.Fatalf("nothing set up: %q", h)
	}
	if _, err := st.SetRelay("https://relay.example.com", "s"); err != nil {
		t.Fatal(err)
	}
	if h := st.ListenHost(); h != "127.0.0.1" {
		t.Errorf("a relay: %q", h)
	}
	if err := st.ClearRelay(); err != nil {
		t.Fatal(err)
	}
	if err := st.SetHTTPS(true); err != nil {
		t.Fatal(err)
	}
	if h := st.ListenHost(); h != "127.0.0.1" {
		t.Errorf("Tailscale's https: %q", h)
	}
}

// TestFollow (D132): setting a relay up moves the listener to 127.0.0.1 on
// the same port, and removing it moves it back to every interface.
func TestFollow(t *testing.T) {
	fastRelay(t)
	st := &Store{Dir: t.TempDir()}
	ln, err := listen("", 0)
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	got := make(chan net.Listener, 2)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { follow(ctx, st, ln, "", port, func(l net.Listener) { got <- l }); close(done) }()
	defer func() { cancel(); <-done }()
	wait := func() *net.TCPAddr {
		t.Helper()
		select {
		case l := <-got:
			t.Cleanup(func() { _ = l.Close() })
			return l.Addr().(*net.TCPAddr)
		case <-time.After(5 * time.Second):
			t.Fatal("the listener did not move")
			return nil
		}
	}

	if _, err := st.SetRelay("https://relay.example.com", "s"); err != nil {
		t.Fatal(err)
	}
	if a := wait(); !a.IP.IsLoopback() || a.Port != port {
		t.Errorf("with a relay: %v", a)
	}
	if err := st.ClearRelay(); err != nil {
		t.Fatal(err)
	}
	if a := wait(); !a.IP.IsUnspecified() || a.Port != port {
		t.Errorf("without one: %v", a)
	}
}
