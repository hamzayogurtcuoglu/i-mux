package cli

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// noEngine is an engine that is not running.
type noEngine struct{}

func (noEngine) Run(context.Context, string, []string) ([]byte, []byte, error) {
	return nil, nil, errors.New("no server")
}
func (noEngine) Spawn(string, []string) error { return errors.New("no server") }

// TestWatchPeer (D161): the watcher writes a linked computer's projects as
// a machine's state, and "refused" once the pairing is removed there.
func TestWatchPeer(t *testing.T) {
	testutil.Isolate(t)
	old := PeerRetry
	oldWait := phone.PollWait
	PeerRetry, phone.PollWait = 20*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() { PeerRetry, phone.PollWait = old, oldWait })
	st := &phone.Store{Dir: t.TempDir()}
	s := &phone.Server{Store: st, Engine: otherEngine{}, Computer: "box", Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { close(s.Done); srv.Close() })
	p, _ := st.NewPairing(time.Now())
	name, _, err := addPeer(context.Background(), srv.URL+"/#p="+p.Token+"."+p.Key)
	if err != nil {
		t.Fatal(err)
	}
	pr, _ := peer.Get(name)
	_ = peer.WriteState(name, peer.State{State: machine.State{Status: machine.StatusConnecting}})
	ctx, cancel := context.WithCancel(context.Background())
	tc := &engine.Client{Bin: "imux-core", Socket: "none", Runner: noEngine{}}
	done := make(chan struct{})
	go func() {
		watchPeer(ctx, pr, tc, config.Notify{}, log.New(io.Discard, "", 0))
		close(done)
	}()
	// The watcher ends before the waits it reads are put back.
	defer func() { cancel(); <-done }()
	wait := func(what string, ok func(peer.State) bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if ok(peer.ReadState(name)) {
				return
			}
		}
		t.Fatalf("%s: %+v", what, peer.ReadState(name))
	}
	wait("connected", func(s peer.State) bool {
		return s.Status == machine.StatusOK && len(s.Projects) == 1 && s.Projects[0].Panes[0].ID == "%1"
	})
	if err := st.Forget(pr.ID); err != nil {
		t.Fatal(err)
	}
	wait("refused", func(s peer.State) bool { return s.Status == peer.StatusRefused && len(s.Projects) == 1 })
}
