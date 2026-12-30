//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	core "github.com/hamzayogurtcuoglu/i-mux-core/engine"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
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
	// The agent's cursor is in the tab where it is there, below the status
	// line (D173).
	h.waitFor("the agent's cursor in the tab", 15*time.Second, func() bool {
		var ax, ay, vx, vy, vh int
		var shown string
		_, _ = fmt.Sscanf(h.paneOpt(agent, "#{cursor_x} #{cursor_y}"), "%d %d", &ax, &ay)
		_, _ = fmt.Sscanf(h.paneOpt(view, "#{cursor_x} #{cursor_y} #{pane_height} #{cursor_flag}"), "%d %d %d %s", &vx, &vy, &vh, &shown)
		return ay+1 < vh && vx == ax && vy == ay+1 && shown == "1"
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

// TestLinkedProjectWhole (T151.3, D168): a computer that offers the whole
// window (one of its owner's devices, not a guest) opens its project in a
// tab running __peer-attach: the other engine's own window, its agent's
// screen in it; what is typed there reaches the agent; closing the tab ends
// the stream client there.
func TestLinkedProjectWhole(t *testing.T) {
	h := newH(t, sidebarConfig)
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	old := engine.EngineAttach
	engine.EngineAttach = func(ctx context.Context, args []string, name string, cols, rows int, out io.Writer) (engine.Stream, error) {
		c, err := core.Attach(ctx, args, core.Terminal{Name: name, Cols: cols, Rows: rows}, out)
		if err != nil {
			return nil, err
		}
		return c, nil
	}
	t.Cleanup(func() { engine.EngineAttach = old })
	st := &phone.Store{Dir: t.TempDir()}
	srv := &phone.Server{Store: st, Engine: &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin}, Computer: "Other Box"}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { close(srv.Done); ts.Close() })
	p, err := st.NewPairing(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.mustImux("peer", "add", ts.URL+"/#p="+p.Token+"."+p.Key)
	stateFile := filepath.Join(h.Homes.Imux, "peers", "other-box.json")
	h.waitFor("the whole window offered", 20*time.Second, func() bool {
		return strings.Contains(h.readFile(stateFile), `"term":true`)
	})
	session := h.paneOpt(agent, "#{session_name}")

	h.mustImux("peer", "open", "other-box", agent)
	var view string
	h.waitFor("the project's tab", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_peer}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "other-box/="+session {
				view = f[0]
			}
		}
		return view != ""
	})
	// Its own left panel is the other computer's: none of this one's.
	if strings.TrimSpace(h.mustEngine("show-options", "-wqv", "-t", view, "@imux_sidebar_off")) != "1" {
		t.Error("the project's tab is not sidebar-off")
	}
	clients := func() string { return h.mustEngine("list-clients", "-F", "#{client_name}") }
	h.waitFor("the stream client there", 15*time.Second, func() bool { return strings.Contains(clients(), "peer-") })
	want := strings.TrimSpace(lastLine(h.capture(agent)))
	h.waitFor("the agent's screen in the window", 15*time.Second, func() bool {
		return want != "" && strings.Contains(h.capture(view), want)
	})

	// Typed in the tab: it reaches the agent there.
	h.mustEngine("send-keys", "-t", view, "-l", "whole-window-typing")
	h.waitFor("typing reaches the agent", 10*time.Second, func() bool {
		return strings.Contains(h.capture(agent), "whole-window-typing")
	})

	// The tab closed: its stream client there ends.
	h.mustEngine("kill-pane", "-t", view)
	h.waitFor("the stream client gone", 15*time.Second, func() bool { return !strings.Contains(clients(), "peer-") })
}

// TestLinkedToSelfScreenOnly (D169): this computer linked to itself (its own
// phone server's device) opens an agent's screen alone, beside the left
// panel, never the project whole, which would show the tab itself.
func TestLinkedToSelfScreenOnly(t *testing.T) {
	h := newH(t, sidebarConfig)
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	old := engine.EngineAttach
	engine.EngineAttach = func(ctx context.Context, args []string, name string, cols, rows int, out io.Writer) (engine.Stream, error) {
		c, err := core.Attach(ctx, args, core.Terminal{Name: name, Cols: cols, Rows: rows}, out)
		if err != nil {
			return nil, err
		}
		return c, nil
	}
	t.Cleanup(func() { engine.EngineAttach = old })
	st := &phone.Store{Dir: filepath.Join(h.Homes.Imux, "phone")} // this computer's own
	srv := &phone.Server{Store: st, Engine: &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin}, Computer: "Here"}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { close(srv.Done); ts.Close() })
	p, err := st.NewPairing(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.mustImux("peer", "add", ts.URL+"/#p="+p.Token+"."+p.Key)
	h.waitFor("the whole window offered", 20*time.Second, func() bool {
		return strings.Contains(h.readFile(filepath.Join(h.Homes.Imux, "peers", "here.json")), `"term":true`)
	})
	h.mustImux("peer", "open", "here", agent)
	var view string
	h.waitFor("the agent's tab", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_peer}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && strings.HasPrefix(f[1], "here/") {
				view = f[0]
				if f[1] != "here/"+agent {
					t.Fatalf("this computer opened %s, not the agent's screen", f[1])
				}
			}
		}
		return view != ""
	})
	win := h.paneOpt(view, "#{window_id}")
	h.waitFor("the tab's left panel", 15*time.Second, func() bool {
		return strings.Contains(h.mustEngine("list-panes", "-t", win, "-F", "#{@imux_role}"), "sidebar")
	})
	if strings.Contains(h.mustEngine("list-clients", "-F", "#{client_name}"), "peer-") {
		t.Fatal("a stream client attached to this computer's own project")
	}
}

// TestLinkedNewAgent (T153.3, D170): New agent… for a linked computer's
// project: --there starts its CLI in the project there (act new); --here
// makes the folder under ~/.imux/remote with its marker and instructions,
// registers i-mux's MCP server in the CLI, and starts the agent there as a
// project of its own.
func TestLinkedNewAgent(t *testing.T) {
	h := newH(t, sidebarConfig)
	t.Setenv("IMUX_HOME", h.Homes.Imux) // the phone server here finds ~/.imux/remote as imux does
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	st := &phone.Store{Dir: t.TempDir()}
	srv := &phone.Server{Store: st, Engine: &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin, CLIs: []phone.CLI{{ID: "claude", Name: "Claude"}}}, Computer: "Other Box"}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { close(srv.Done); ts.Close() })
	p, err := st.NewPairing(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.mustImux("peer", "add", ts.URL+"/#p="+p.Token+"."+p.Key)
	stateFile := filepath.Join(h.Homes.Imux, "peers", "other-box.json")
	h.waitFor("its CLIs and a pane for new ones", 20*time.Second, func() bool {
		s := h.readFile(stateFile)
		return strings.Contains(s, `"clis":[{"id":"claude"`) && strings.Contains(s, `"new_in"`)
	})
	session := h.paneOpt(agent, "#{session_name}")
	claudes := func() int {
		return strings.Count(h.mustEngine("list-panes", "-s", "-t", "="+session, "-F", "#{@imux_agent}"), "claude")
	}
	before := claudes()

	// There: one Claude more in the project, by its own command.
	h.mustImux("peer", "agent", "other-box", session, "claude", "--there")
	h.waitFor("a new agent there", 15*time.Second, func() bool { return claudes() > before })
	if _, _, err := h.imux("peer", "agent", "other-box", session, "codex", "--there"); err == nil {
		t.Error("a CLI not installed there was started")
	}

	// Here: its folder, the marker, the instructions, i-mux's MCP server.
	// Run as from a plain terminal, not from a pane (none to show it on).
	if out, errOut, err := h.imuxEnv([]string{"TMUX=", "TMUX_PANE=", "IMUX_PANE="}, "peer", "agent", "other-box", session, "claude", "--here"); err != nil {
		t.Fatalf("--here: %v\n%s%s", err, out, errOut)
	}
	var dir string
	h.waitFor("the here agent's project", 15*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{session_path}\t#{@imux_agent}"), "\n") {
			if f := strings.Split(l, "\t"); len(f) == 2 && strings.Contains(f[0], filepath.Join("remote", "other-box")) && f[1] == "claude" {
				dir = f[0]
			}
		}
		return dir != ""
	})
	if !strings.HasSuffix(dir, "@other-box") {
		t.Errorf("folder %s", dir)
	}
	if m := h.readFile(filepath.Join(dir, ".imux-remote")); !strings.Contains(m, `"peer": "other-box"`) || !strings.Contains(m, `"session": "`+session+`"`) {
		t.Errorf("marker %q", m)
	}
	if a := h.readFile(filepath.Join(dir, "CLAUDE.md")); !strings.Contains(a, "remote_read") {
		t.Errorf("CLAUDE.md %q", a)
	}
	if got := h.readFile(filepath.Join(h.Log, "claude.mcp")); !strings.Contains(got, "mcp add") || !strings.Contains(got, "serve") {
		t.Errorf("i-mux's MCP server not registered: %q", got)
	}
	// The here agent's folder is not one of the linked computer's projects
	// (D172): it is listed once, here.
	time.Sleep(3 * time.Second) // the watcher's polls
	if st := h.readFile(stateFile); !strings.Contains(st, `"session":"`+session+`"`) || strings.Contains(st, "@other-box") {
		t.Errorf("the here agent's folder among the linked computer's projects:\n%s", st)
	}

	// Removed (D176): the here agent's project closes, its folder goes;
	// the projects of this computer stay.
	here := ""
	for _, l := range strings.Split(h.mustEngine("list-sessions", "-F", "#{session_name}\t#{session_path}"), "\n") {
		if f := strings.Split(l, "\t"); len(f) == 2 && f[1] == dir {
			here = f[0]
		}
	}
	if here == "" {
		t.Fatal("no session for the here agent's folder")
	}
	h.mustImux("peer", "rm", "other-box")
	h.waitFor("the here agent's project closed", 15*time.Second, func() bool {
		return !strings.Contains("\n"+h.mustEngine("list-sessions", "-F", "#{session_name}")+"\n", "\n"+here+"\n")
	})
	if !strings.Contains(h.mustEngine("list-sessions", "-F", "#{session_name}"), session) {
		t.Error("this computer's own project closed")
	}
	if _, err := os.Stat(filepath.Join(dir, ".imux-remote")); !os.IsNotExist(err) {
		t.Errorf("the marker stayed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Errorf("CLAUDE.md stayed: %v", err)
	}
}

// linkedTab is a linked computer's project tab (D168, D178): the other
// computer is a second project of this engine (codex, with its panel), shown
// in a tab of the first's client.
type linkedTab struct {
	h                  *H
	c                  *Client
	client             string
	agent, sessA       string // this computer's agent and session
	paneB, barB, sessB string // the other project's agent, panel and session
	view               string // the tab's pane
}

// openLinkedTab opens the other project in a tab of a client of cols×rows.
func openLinkedTab(t *testing.T, cols, rows int) linkedTab {
	t.Helper()
	h := newH(t, sidebarConfig)
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	other := filepath.Join(h.Homes.Home, "otherproj")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(h.Bin, "codex", "-d")
	cmd.Dir = other
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the other project: %v %s", err, out)
	}
	h.run("codex", 1)
	paneB, barB := "", ""
	for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_agent}#{@imux_role} #{session_name}"), "\n") {
		if f := strings.Fields(l); len(f) == 3 && f[1] == "codex" {
			paneB = f[0]
		}
	}
	sessB := h.paneOpt(paneB, "#{session_name}")
	for _, l := range strings.Split(h.mustEngine("list-panes", "-t", paneB, "-F", "#{pane_id} #{@imux_role}"), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "sidebar" {
			barB = f[0]
		}
	}
	old := engine.EngineAttach
	engine.EngineAttach = func(ctx context.Context, args []string, name string, cols, rows int, out io.Writer) (engine.Stream, error) {
		c, err := core.Attach(ctx, args, core.Terminal{Name: name, Cols: cols, Rows: rows}, out)
		if err != nil {
			return nil, err
		}
		return c, nil
	}
	t.Cleanup(func() { engine.EngineAttach = old })
	st := &phone.Store{Dir: t.TempDir()}
	srv := &phone.Server{Store: st, Engine: &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin}, Computer: "Other Box"}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() { close(srv.Done); ts.Close() })
	p, err := st.NewPairing(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, client := h.attach(cols, rows)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	sessA := h.paneOpt(agent, "#{session_name}")
	h.mustEngine("switch-client", "-c", client, "-t", "="+sessA)
	h.mustImux("peer", "add", ts.URL+"/#p="+p.Token+"."+p.Key)
	h.waitFor("the whole window offered", 20*time.Second, func() bool {
		return strings.Contains(h.readFile(filepath.Join(h.Homes.Imux, "peers", "other-box.json")), `"term":true`)
	})
	h.mustImux("peer", "open", "other-box", paneB, "--client", client)
	view := ""
	h.waitFor("the project's tab", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{pane_id} #{@imux_peer}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "other-box/="+sessB {
				view = f[0]
			}
		}
		return view != ""
	})
	return linkedTab{h: h, c: c, client: client, agent: agent, sessA: sessA, paneB: paneB, barB: barB, sessB: sessB, view: view}
}

// TestLinkedProjectTabs (T160.2, D178): a linked computer's project tab
// looks like every tab: its pane reaches the top, the other window's side
// panel shows over the tab bar's first columns and our tabs start beside it;
// a click on our first tab comes back; a click on the other panel's icon
// there, through the tab bar's row, closes that panel and our tabs follow it.
// The other computer is a second project of this engine.
func TestLinkedProjectTabs(t *testing.T) {
	lt := openLinkedTab(t, 150, 36)
	h, c, client, sessA, paneB, barB, view := lt.h, lt.c, lt.client, lt.sessA, lt.paneB, lt.barB, lt.view
	// Our client's own row: display-message would take the session used last.
	pad := func() string {
		return strings.TrimSpace(h.mustEngine("list-clients", "-f", "#{==:#{client_name},"+client+"}", "-F", engine.TabsPad()))
	}
	want := strconv.Itoa(num(h, barB, "#{pane_width}") + 1)
	h.waitFor("the other panel's pad, the pane at the top", 15*time.Second, func() bool {
		return h.paneOpt(view, "#{"+engine.OptPeerPad+"}") == want && h.paneOpt(view, "#{pane_top}") == "-1" && pad() == want
	})

	// Our first tab, beside the other panel: back to this computer.
	x := h.tabCol(view, "0 Claude")
	if x-1 < num(h, barB, "#{pane_width}")+1 {
		t.Fatalf("our tabs start at %d, over the other panel (pad %s)", x, want)
	}
	// Where our client is: the other project has a tab 0 too, and its client
	// may be the one used last, which display-message answers for.
	at := func() string {
		return strings.TrimSpace(h.mustEngine("list-clients", "-f", "#{==:#{client_name},"+client+"}", "-F", "#{session_name}:#{window_index} #{pane_id}"))
	}
	c.Click(0, x+1, 1)
	h.waitSeen("this computer's tab", 5*time.Second, func() (bool, string) {
		a := at()
		return strings.HasPrefix(a, sessA+":0 "), a
	})

	// Back in the tab: the other panel's icon, on the tab bar's row, closes
	// that panel there; our tabs follow it to its rail.
	h.mustEngine("select-window", "-t", view)
	h.waitSeen("the tab again", 5*time.Second, func() (bool, string) {
		a := at()
		return strings.HasSuffix(a, " "+view), a + ", the tab " + h.paneOpt(view, "#{session_name}:#{window_index}")
	})
	time.Sleep(600 * time.Millisecond) // past the sidebar's first clicks (sidebar.PopupGuard)
	c.Click(0, 4, 1)
	rail := strconv.Itoa(sidebar.ClosedWidth + 1)
	h.waitSeen("the other panel closed, our tabs at its rail", 15*time.Second, func() (bool, string) {
		collapsed, viewPad, ours := h.paneOpt(barB, "#{@imux_collapsed}"), h.paneOpt(view, "#{"+engine.OptPeerPad+"}"), pad()
		return collapsed == "1" && viewPad == rail && ours == rail,
			fmt.Sprintf("collapsed %q, the tab's pad %q, ours %q (rail %s), at %s", collapsed, viewPad, ours, rail, at())
	})

	// This computer's project used last there (a key in its own tab, whose
	// panel is open) while the other window draws: the pad stays that
	// window's own, not the project used last's.
	h.mustEngine("select-window", "-t", "="+sessA+":0")
	c.Write("x")
	time.Sleep(300 * time.Millisecond)
	h.mustEngine("send-keys", "-t", paneB, "-l", "redraw-there")
	time.Sleep(1500 * time.Millisecond)
	if got := h.paneOpt(view, "#{"+engine.OptPeerPad+"}"); got != rail {
		t.Errorf("the pad %s after another project was used, want the other window's %s", got, rail)
	}
}

// num is pane's format f as a number.
func num(h *H, pane, f string) int {
	h.t.Helper()
	n, err := strconv.Atoi(h.paneOpt(pane, f))
	if err != nil {
		h.t.Fatalf("%s of %s: %v", f, pane, err)
	}
	return n
}

// TestLinkedTabKeepsColumns (D198, T171.1): in a linked computer's tab, a
// pane right of the other panel redraws its rows as an agent's answer does
// (a block rewritten in place, lines that wrap, more lines under it) and is
// scrolled up and down in copy mode: the other engine moves its client down
// a row with a bare line feed, which keeps the column, so none of the pane's
// text lands over the other panel.
func TestLinkedTabKeepsColumns(t *testing.T) {
	lt := openLinkedTab(t, 150, 36)
	h := lt.h
	h.waitFor("the other window in the tab", 15*time.Second, func() bool {
		s, _ := h.engine("capture-pane", "-p", "-t", lt.view)
		return strings.Contains(s, "PROJECTS") && strings.Contains(s, "History")
	})
	words := strings.Fields("⏺ Tamam, bundan sonra push ve tag işlerini kendim yapıyorum. Önce macOS hatasına bakıyorum.")
	line := func(k, n int) string {
		var b strings.Builder
		if k%3 == 0 {
			b.WriteString("⏺ ")
		} else {
			b.WriteString("  ")
		}
		for j := 0; j < n; j++ {
			if j > 0 {
				b.WriteString(" ")
			}
			b.WriteString(words[(k+j)%len(words)])
		}
		return b.String()
	}
	// Frames as an agent's TUI draws them: up over the last block, clear,
	// draw the next one; every tenth leaves lines above it.
	dir := t.TempDir()
	var script strings.Builder
	prev := 0
	for f := 0; f < 60; f++ {
		var b strings.Builder
		b.WriteString("\x1b[?2026h")
		if prev > 0 {
			b.WriteString("\r" + strings.Repeat("\x1b[1A\x1b[2K", prev) + "\x1b[2K")
		}
		prev = 0
		for k := 0; k < f%12+4; k++ {
			l := line(k+f, (k*7+f)%30+3)
			b.WriteString(l + "\r\n")
			prev += max(1, (len([]rune(l))+49)/50) // the pane is about 50 wide: a guess is enough
		}
		b.WriteString("\x1b[?2026l")
		if f%10 == 9 {
			for j := 0; j < 6; j++ {
				b.WriteString(line(f+j, 25) + "\r\n")
			}
			prev = 0
		}
		name := filepath.Join(dir, fmt.Sprintf("%02d", f))
		if err := os.WriteFile(name, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&script, "cat '%s'; sleep 0.05\n", filepath.ToSlash(name))
	}
	script.WriteString("sleep 600\n")
	run := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(run, []byte(script.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	right := strings.TrimSpace(h.mustEngine("split-window", "-h", "-d", "-P", "-F", "#{pane_id}", "-t", lt.paneB,
		"sh", filepath.ToSlash(run))) // argv: no quoting, Windows' sh is under "Program Files"
	bw := num(h, lt.barB, "#{pane_width}")
	over := func() []string {
		s, _ := h.engine("capture-pane", "-p", "-t", lt.view)
		var bad []string
		for _, l := range strings.Split(s, "\n") {
			r := []rune(l)
			if len(r) > bw {
				r = r[:bw]
			}
			if p := string(r); strings.Contains(p, "Tamam") || strings.Contains(p, "işlerini") || strings.Contains(p, "bundan") || strings.Contains(p, "macOS") {
				bad = append(bad, l)
			}
		}
		return bad
	}
	h.waitFor("the frames drawn", 30*time.Second, func() bool { return strings.Contains(h.screen(right), "bakıyorum") })
	time.Sleep(4 * time.Second) // the frames take about 3 s
	if bad := over(); len(bad) > 0 {
		t.Errorf("the pane's text over the other panel while it drew:\n%s", strings.Join(bad, "\n"))
	}
	h.mustEngine("copy-mode", "-t", right)
	for _, dirn := range []string{"scroll-up", "scroll-down"} {
		for k := 0; k < 12; k++ {
			h.mustEngine("send-keys", "-t", right, "-X", "-N", "3", dirn)
			time.Sleep(60 * time.Millisecond)
		}
	}
	time.Sleep(time.Second)
	if bad := over(); len(bad) > 0 {
		t.Errorf("the pane's text over the other panel after scrolling:\n%s", strings.Join(bad, "\n"))
	}
}
