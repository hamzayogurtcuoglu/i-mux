package cli

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// PeerRetry is how long the watcher waits before asking a linked computer
// that could not be reached again (D161).
var PeerRetry = 10 * time.Second

// keepPeers follows every linked computer that is not disconnected, each on
// its own, and the list as computers are linked, disconnected and removed.
func keepPeers(t *engine.Client, cfg config.Notify, logger *log.Logger) {
	type run struct {
		stop context.CancelFunc
		id   string
	}
	running := map[string]run{}
	for {
		ps, err := peer.Load()
		if err != nil {
			logger.Printf("peers: %v", err)
		}
		want := map[string]peer.Peer{}
		for _, p := range ps {
			if !p.Off {
				want[p.Name] = p
			}
		}
		for name, r := range running {
			if p, ok := want[name]; !ok || p.ID != r.id {
				r.stop()
				delete(running, name)
			}
		}
		for _, p := range want {
			if _, ok := running[p.Name]; !ok {
				ctx, stop := context.WithCancel(context.Background())
				running[p.Name] = run{stop, p.ID}
				go watchPeer(ctx, p, t, cfg, logger)
			}
		}
		time.Sleep(machinesReload)
	}
}

// watchPeer follows p until ctx ends: a long poll after another (the
// computer answers when something changed, else after 20 s); its state
// written for the sidebars when it changed, its agents' questions and
// finished work notified as a machine's (D73).
func watchPeer(ctx context.Context, p peer.Peer, t *engine.Client, cfg config.Notify, logger *log.Logger) {
	cl, err := p.Client()
	if err != nil {
		logger.Printf("peer %s: %v", p.Name, err)
		return
	}
	prev := peer.ReadState(p.Name)
	cur := prev
	seen := false // the first agents are no news
	first := true
	nt := &remoteNotices{cfg: cfg, t: t, working: map[string]time.Time{}}
	write := func(st peer.State) {
		st.At = time.Now()
		if changed(prev.State, st.State) || prev.ReadOnly != st.ReadOnly || prev.Guest != st.Guest || prev.Term != st.Term || len(prev.Clis) != len(st.Clis) {
			if err := peer.WriteStateOf(p, st); errors.Is(err, peer.ErrNone) {
				return // removed: its state with it (D177)
			} else if err != nil {
				logger.Printf("peer %s: %v", p.Name, err)
			}
			sidebar.RefreshAll(ctx, t)
		}
	}
	for ctx.Err() == nil {
		ms, err := cl.Poll(ctx, first)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			st := cur
			st.Status, st.Error = machine.StatusOffline, peer.Describe(err)
			if peer.IsRefused(err) || errors.Is(err, peer.ErrLocked) {
				st.Status = peer.StatusRefused
			}
			if prev.Status == machine.StatusOK {
				logger.Printf("peer %s: %s %s", p.Name, st.Status, st.Error)
			}
			write(st)
			prev, first, seen = st, true, false
			select {
			case <-ctx.Done():
			case <-time.After(PeerRetry):
			}
			continue
		}
		first = false
		st := cur
		st.Status, st.Error = machine.StatusOK, ""
		for _, m := range ms {
			switch m.T {
			case "hello":
				st.ReadOnly, st.Guest, st.Version = m.ReadOnly, m.Guest, machine.Clean(m.Version)
				st.Term = m.Term && !m.Guest
				st.Clis = peer.CleanClis(m.Clis)
				if m.Locked {
					st.Status, st.Error = peer.StatusRefused, peer.Describe(peer.ErrLocked)
				}
			case "agents":
				st.Projects = peer.Projects(m.Projects)
			}
		}
		write(st)
		if st.Status == machine.StatusOK && prev.Status == machine.StatusOK {
			for _, n := range nt.compare(p.Name, prev.State, st.State, seen, time.Now()) {
				nt.send(ctx, n.title, p.Name, n.project)
			}
			seen = true
		}
		prev, cur = st, st
	}
}
