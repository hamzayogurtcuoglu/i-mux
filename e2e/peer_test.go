//go:build e2e

package e2e

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// TestLinkedComputer (T145.3, T145.4, D161, D162): a computer's phone
// server (here this i-mux's own, served by the test) gives a guest's link;
// `imux peer add` links it; the watcher lists its agent under OTHER
// COMPUTERS with 🔗; `imux peer open` shows the agent's screen in a tab;
// typing there is refused while the guest only watches, then reaches the
// agent once allowed; Disconnect closes the tab.
func TestLinkedComputer(t *testing.T) {
	h := newH(t, sidebarConfig)
	agent, bar := h.startWithSidebar()
	h.run("claude", 1)
	st := &phone.Store{Dir: t.TempDir()}
	core := &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin}
	srv := &phone.Server{Store: st, Engine: core, Computer: "Other Box"}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { close(srv.Done); ts.Close() })
	p, err := st.NewPairingFor(time.Now(), true)
	if err != nil {
		t.Fatal(err)
	}
	out := h.mustImux("peer", "add", ts.URL+"/#p="+p.Token+"."+p.Key)
	_ = out
	if ls := h.mustImux("peer", "ls"); !strings.Contains(ls, "other-box") || !strings.Contains(ls, "watching only") {
		t.Fatalf("ls:\n%s", ls)
	}
	ds, _ := st.Devices()
	if len(ds) != 1 || !ds[0].Guest {
		t.Fatalf("devices there: %+v", ds)
	}

	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	// In the Agents view (D165): its title, its project and its agent under
	// this computer's.
	h.waitFor("the linked computer in Agents", 20*time.Second, func() bool {
		s := h.screen(bar)
		i := strings.Index(s, "🔗 other-box")
		return i > 0 && strings.Contains(s[i:], "● connected") && strings.Contains(s[i:], "Claude")
	})
	// In Remote: one row, no agents.
	h.openView(c, bar, "📡", "remote")
	h.waitFor("the linked computer's row in Remote", 10*time.Second, func() bool {
		s := h.screen(bar)
		i := strings.Index(s, "🔗 other-box")
		return i > 0 && !strings.Contains(s[i:], "Claude")
	})

	h.mustImux("peer", "open", "other-box", agent)
	var view string
	h.waitFor("the agent's tab", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_peer}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "other-box/"+agent {
				view = f[0]
			}
		}
		return view != ""
	})
	h.waitFor("the agent's screen in the tab", 15*time.Second, func() bool {
		s := h.capture(view)
		return strings.Contains(s, "🔗 other-box") && strings.Contains(s, strings.TrimSpace(lastLine(h.capture(agent))))
	})
	// The tab is no terminal (D167): neither among the computer's terminals,
	// where a click opened a view of the view, nor in this one's AGENTS.
	ps, err := core.Projects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, pr := range ps {
		for _, sh := range pr.Shells {
			if sh.Pane == view {
				t.Fatalf("the tab listed as a terminal: %+v", pr.Shells)
			}
		}
		if pr.Pane == view {
			t.Fatalf("the tab offered for new agents: %+v", pr)
		}
	}
	time.Sleep(time.Second) // the sidebars redrawn
	if s := h.screen(bar); strings.Contains(s, "Terminal") {
		t.Fatalf("the tab in AGENTS:\n%s", s)
	}
	// The tab keeps the left panel (D165).
	win := h.paneOpt(view, "#{window_id}")
	h.waitFor("the tab's left panel", 15*time.Second, func() bool {
		return strings.Contains(h.mustEngine("list-panes", "-t", win, "-F", "#{@imux_role}"), "sidebar")
	})

	// Watching only: typing is refused and said.
	h.mustEngine("send-keys", "-t", view, "-l", "hello there")
	h.waitFor("refused while watching", 10*time.Second, func() bool {
		return strings.Contains(h.capture(view), "Watching only")
	})
	if strings.Contains(h.capture(agent), "hello there") {
		t.Fatal("a watching guest typed into the agent")
	}
	// Allowed: what is typed reaches the agent.
	if err := st.SetReadOnly(ds[0].ID, false); err != nil {
		t.Fatal(err)
	}
	h.waitFor("allowed", 15*time.Second, func() bool {
		h.mustEngine("send-keys", "-t", view, "-l", "x")
		time.Sleep(300 * time.Millisecond)
		return strings.Contains(h.capture(agent), "x")
	})

	// Disconnect: the tab closes, the computer shows disconnected.
	h.mustImux("peer", "disconnect", "other-box")
	h.waitFor("the tab closed", 10*time.Second, func() bool {
		return !strings.Contains(h.mustEngine("list-panes", "-a", "-F", "#{@imux_peer}"), "other-box/")
	})
	h.waitFor("disconnected in Remote", 10*time.Second, func() bool { return strings.Contains(h.screen(bar), "○ disconnected") })
}

// lastLine is the last line of s with text on it.
func lastLine(s string) string {
	ls := strings.Split(strings.TrimRight(s, "\n "), "\n")
	for i := len(ls) - 1; i >= 0; i-- {
		if strings.TrimSpace(ls[i]) != "" {
			return ls[i]
		}
	}
	return ""
}
