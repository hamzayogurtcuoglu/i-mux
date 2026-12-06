package cli

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// otherEngine is another computer's workspace: a project with one agent.
type otherEngine struct{}

func (otherEngine) Projects(context.Context) ([]phone.Project, error) {
	return []phone.Project{{Name: "api", Session: "api-1", Agents: []phone.Agent{{Pane: "%1", CLI: "claude", State: "working"}}}}, nil
}

func (otherEngine) Screen(context.Context, string, int) (phone.Screen, error) {
	return phone.Screen{Text: "hi", Width: 80, Height: 24}, nil
}
func (otherEngine) Send(context.Context, string, string, []string) error { return nil }

// TestPeerCommands (D161): add with a guest's link links the computer under
// the name it gives itself, with its projects and "watching only"; ls lists
// it; disconnect and connect; rm forgets it; a used link is refused.
func TestPeerCommands(t *testing.T) {
	testutil.Isolate(t)
	i18n.SetLocale("en")
	st := &phone.Store{Dir: t.TempDir()}
	s := &phone.Server{Store: st, Engine: otherEngine{}, Computer: "Ahmet's PC", Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { close(s.Done); srv.Close() })
	p, err := st.NewPairingFor(time.Now(), true)
	if err != nil {
		t.Fatal(err)
	}
	link := srv.URL + "/#p=" + p.Token + "." + p.Key

	_, errOut, code := runCLI(t, "peer", "add", link)
	if code != ExitOK || !strings.Contains(errOut, "Linked: ahmet-s-pc (1 projects, 1 agents)") || !strings.Contains(errOut, "watch only") {
		t.Fatalf("add: %d %q", code, errOut)
	}
	pr, err := peer.Get("ahmet-s-pc")
	if err != nil || pr.Computer != "Ahmet's PC" || pr.Base != srv.URL+"/" {
		t.Fatalf("peer %+v %v", pr, err)
	}
	if d := st.Device(pr.ID); d == nil || !d.Guest || !strings.HasPrefix(d.Name, "i-mux") {
		t.Fatalf("device there %+v", d)
	}
	if ps := peer.ReadState("ahmet-s-pc"); ps.Status != machine.StatusOK || !ps.ReadOnly || len(ps.Projects) != 1 {
		t.Fatalf("state %+v", ps)
	}
	if out, _, _ := runCLI(t, "peer", "ls"); !strings.Contains(out, "ahmet-s-pc") || !strings.Contains(out, "watching only") {
		t.Errorf("ls %q", out)
	}
	if _, _, code := runCLI(t, "peer", "disconnect", "ahmet-s-pc"); code != ExitOK {
		t.Fatal("disconnect")
	}
	if pr, _ := peer.Get("ahmet-s-pc"); !pr.Off || peer.ReadState("ahmet-s-pc").Status != peer.StatusOff {
		t.Error("not off")
	}
	if _, _, code := runCLI(t, "peer", "connect", "ahmet-s-pc"); code != ExitOK {
		t.Fatal("connect")
	}
	if pr, _ := peer.Get("ahmet-s-pc"); pr.Off {
		t.Error("still off")
	}
	if _, errOut, code := runCLI(t, "peer", "add", link); code == ExitOK || !strings.Contains(errOut, "no longer valid") {
		t.Errorf("a used link: %d %q", code, errOut)
	}
	if _, _, code := runCLI(t, "peer", "rm", "ahmet-s-pc"); code != ExitOK {
		t.Fatal("rm")
	}
	if _, err := peer.Get("ahmet-s-pc"); err != peer.ErrNone {
		t.Errorf("rm: %v", err)
	}
}

// TestLinkedToSelf (D169): a linked computer whose pairing is one of this
// computer's own phone devices is this computer: its projects never open
// whole; another one's do when offered.
func TestLinkedToSelf(t *testing.T) {
	testutil.Isolate(t)
	own := phone.DefaultStore()
	p, _ := own.NewPairing(time.Now())
	d, err := own.Pair(p.Token, "i-mux · here", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	st := peer.State{Term: true}
	if wholeWindow(peer.Peer{ID: d.ID}, st) || !linkedToSelf(peer.Peer{ID: d.ID}, own) {
		t.Error("this computer opened whole")
	}
	if !wholeWindow(peer.Peer{ID: "another"}, st) {
		t.Error("another computer not opened whole")
	}
	if wholeWindow(peer.Peer{ID: "another"}, peer.State{Term: true, Guest: true}) || wholeWindow(peer.Peer{ID: "another", Off: true}, st) {
		t.Error("a guest's or a disconnected one opened whole")
	}
}
