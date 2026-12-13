package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peerview"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/remotedialog"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

const peerUsage = "peer add <link> | ls | connect <name> | disconnect <name> | rm <name> | open <name> <pane> | ping <name> [-n N] | agent <name> <session> <cli> --there|--here"

func init() {
	register(&command{
		Name:    "peer",
		Args:    "add <link> | ls | connect <name> | disconnect <name> | rm <name> | open <name> <pane> | ping <name> [-n N]",
		Summary: "cmd.peer",
		Run:     runPeer,
	})
	register(&command{
		Name:    "__peer-attach",
		Args:    "<name> <session> [<pane>]",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runPeerAttach,
	})
	register(&command{
		Name:    "__peer-view",
		Args:    "<name> <pane>",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runPeerView,
	})
}

// OptPeer marks a pane that shows a linked computer's agent
// ("name/pane", D162).
const OptPeer = "@imux_peer"

// runPeer manages the linked computers (D161).
func runPeer(e *Env, args []string) error {
	fs := newFlags(e, "peer")
	paneF := fs.String("pane", "", "the pane (here) it is for")
	clientF := fs.String("client", "", "the client to show it on")
	confirm := fs.Bool("confirm", false, "menu: ask before removing it")
	popup := fs.Bool("popup", false, "add: the With a link… dialog")
	screenOnly := fs.Bool("screen", false, "open: only the agent's screen, not its project's window (D162)")
	there := fs.Bool("there", false, "agent: on the other computer, its CLI and account (D170)")
	here := fs.Bool("here", false, "agent: on this computer, working on the other's files (D170)")
	count := fs.Int("n", 10, "ping: how many times (1 to 100)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	usage := &UsageError{Msg: i18n.T("cli.usage", peerUsage)}
	if len(pos) == 0 {
		pos = []string{"ls"} // alone, it lists (D177)
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	c := &machineCmd{e: e, w: w, ctx: context.Background(), client: *clientF, pane: *paneF}
	named := func() (peer.Peer, error) {
		if len(pos) < 2 {
			return peer.Peer{}, usage
		}
		p, err := peer.Get(pos[1])
		if err != nil {
			return p, c.fail(fmt.Errorf("%s: %w", pos[1], err))
		}
		return p, nil
	}
	switch pos[0] {
	case "item-menu", "project-menu":
		p, err := named()
		if err != nil {
			return err
		}
		if len(pos) != 3 {
			return usage
		}
		st := peer.ReadState(p.Name)
		can := peerCanAct(p, st)
		window := wholeWindow(p, st) // a project's whole window (D168)
		if pos[0] == "item-menu" {
			return w.Show(c.ctx, w.PeerItemMenu(p.Name, pos[2], peerItemLabel(st, pos[2]), window, can, c.pane, c.client), c.client, c.pane)
		}
		for _, pr := range st.Projects {
			if pr.Session == pos[2] {
				return w.Show(c.ctx, w.PeerProjectMenu(p.Name, pr.Session, pr.Name, pr.NewIn, window, can, c.pane, c.client), c.client, c.pane)
			}
		}
		return c.fail(errors.New(i18n.T("machine.no_project", pos[2])))
	case "agent-menu", "agent":
		// A new agent for a linked computer's project: there, or here on
		// its files (D170).
		p, err := named()
		if err != nil {
			return err
		}
		want := 3
		if pos[0] == "agent" {
			want = 4
		}
		if len(pos) != want || !machine.ValidSession(pos[2]) {
			return usage
		}
		st := peer.ReadState(p.Name)
		var pr *machine.Project
		for i := range st.Projects {
			if st.Projects[i].Session == pos[2] {
				pr = &st.Projects[i]
			}
		}
		if pr == nil {
			return c.fail(errors.New(i18n.T("machine.no_project", pos[2])))
		}
		if !peerCanAct(p, st) || pr.NewIn == "" {
			return c.fail(errors.New(i18n.T("peer.watch_only_note")))
		}
		if pos[0] == "agent-menu" {
			return w.Show(c.ctx, w.PeerNewAgentMenu(p.Name, pr.Session, pr.Name, st.Clis, c.pane, c.client), c.client, c.pane)
		}
		if *there == *here {
			return usage
		}
		if *there {
			return agentThere(c, p, st, *pr, pos[3])
		}
		return agentHere(c, p, *pr, pos[3])
	case "act":
		// An agent or a terminal closed, or a new terminal, on the other
		// computer, by its own commands (D116, D165).
		p, err := named()
		if err != nil {
			return err
		}
		if len(pos) != 4 || pos[2] != "close" && pos[2] != "new" || !machine.ValidPane(pos[3]) {
			return usage
		}
		st := peer.ReadState(p.Name)
		if *confirm {
			return w.Show(c.ctx, w.PeerCloseMenu(p.Name, pos[3], peerItemLabel(st, pos[3]), c.pane, c.client), c.client, c.pane)
		}
		if !peerCanAct(p, st) {
			return c.fail(errors.New(i18n.T("peer.watch_only_note")))
		}
		cl, err := p.Client()
		if err != nil {
			return c.fail(err)
		}
		v := map[string]any{"op": "act", "act": pos[2], "pane": pos[3]}
		if pos[2] == "new" {
			v["cli"] = "shell"
		}
		ctx, cancel := context.WithTimeout(c.ctx, 20*time.Second)
		defer cancel()
		if err := cl.Cmd(ctx, v); err != nil {
			return c.fail(err)
		}
		if pos[2] == "close" {
			closeTab(c, p.Name+"/"+pos[3])
		}
		return nil
	case "add-menu":
		return w.Show(c.ctx, w.AddComputerMenu(c.pane, c.client), c.client, c.pane)
	case "menu":
		p, err := named()
		if err != nil {
			return err
		}
		if *confirm {
			return w.Show(c.ctx, w.PeerRemoveMenu(p.Name, c.pane, c.client), c.client, c.pane)
		}
		st := peer.ReadState(p.Name)
		if p.Off {
			st.Status = peer.StatusOff
		}
		return w.Show(c.ctx, w.PeerMenu(p.Name, PeerStatus(st), p.Off, c.pane, c.client), c.client, c.pane)
	case "add":
		if *popup {
			return linkDialog(e, c)
		}
		if len(pos) != 2 {
			return usage
		}
		name, st, err := addPeer(c.ctx, pos[1])
		if err != nil {
			return c.fail(err)
		}
		sidebar.RefreshAll(c.ctx, w.T)
		c.say(peerAdded(name, st))
		return nil
	case "ls":
		return listPeers(e)
	case "ping":
		// The way there and back, measured (D197).
		p, err := named()
		if err != nil {
			return err
		}
		if len(pos) != 2 || *count < 1 || *count > 100 {
			return usage
		}
		cl, err := p.Client()
		if err != nil {
			return c.fail(err)
		}
		if err := pingPeer(c.ctx, e.Stdout, p.Name, cl, *count); err != nil {
			return c.fail(err)
		}
		return nil
	case "open":
		p, err := named()
		if err != nil {
			return err
		}
		if len(pos) != 3 || !machine.ValidPane(pos[2]) {
			return usage
		}
		// Its project's whole window, the agent or terminal selected, when
		// the other computer offers it (D168); else its screen (D162).
		if st := peer.ReadState(p.Name); wholeWindow(p, st) && !*screenOnly {
			for _, pr := range st.Projects {
				for _, x := range pr.Panes {
					if x.ID == pos[2] {
						return openPeerProject(c, p, pr.Session, pos[2])
					}
				}
			}
		}
		return openPeer(c, p, pos[2])
	case "project":
		// A linked computer's project: its whole window (D168), else its menu.
		p, err := named()
		if err != nil {
			return err
		}
		if len(pos) != 3 || !machine.ValidSession(pos[2]) {
			return usage
		}
		if st := peer.ReadState(p.Name); !wholeWindow(p, st) {
			for _, pr := range st.Projects {
				if pr.Session == pos[2] {
					return w.Show(c.ctx, w.PeerProjectMenu(p.Name, pr.Session, pr.Name, pr.NewIn, false, peerCanAct(p, st), c.pane, c.client), c.client, c.pane)
				}
			}
			return c.fail(errors.New(i18n.T("machine.no_project", pos[2])))
		}
		return openPeerProject(c, p, pos[2], "")
	case "connect", "disconnect":
		p, err := named()
		if err != nil {
			return err
		}
		off := pos[0] == "disconnect"
		if err := peer.SetOff(p.Name, off); err != nil {
			return c.fail(err)
		}
		st := peer.ReadState(p.Name)
		st.Status, st.Error = machine.StatusConnecting, ""
		if off {
			st.Status = peer.StatusOff
			closePeerTabs(c, p.Name)
		}
		_ = peer.WriteState(p.Name, st)
		sidebar.RefreshAll(c.ctx, w.T)
		if off {
			c.say(i18n.T("peer.disconnected", p.Name))
		} else {
			c.say(i18n.T("peer.connecting", p.Name))
		}
		return nil
	case "rm":
		p, err := named()
		if err != nil {
			return err
		}
		closePeerTabs(c, p.Name)
		if err := peer.Remove(p.Name); err != nil {
			return c.fail(err)
		}
		endHereWork(c, p.Name)
		sidebar.RefreshAll(c.ctx, w.T)
		c.say(i18n.T("peer.removed", p.Name))
		return nil
	}
	return usage
}

// addPeer pairs with the computer of link and keeps it (D161): its name is
// the one it gives itself, made free here; its first state is written at
// once, so the sidebar shows it before the watcher's first poll.
func addPeer(ctx context.Context, link string) (string, peer.State, error) {
	l, err := peer.ParseLink(link)
	if err != nil {
		return "", peer.State{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	me := "i-mux"
	if h := phone.ComputerName(); h != "" {
		me = "i-mux · " + h
	}
	cl, err := peer.Pair(ctx, nil, l, me)
	if errors.Is(err, peer.ErrCodeGone) {
		return "", peer.State{}, errors.New(i18n.T("peer.code_gone"))
	}
	if err != nil {
		return "", peer.State{}, err
	}
	ms, err := cl.Poll(ctx, true)
	if err != nil {
		return "", peer.State{}, err
	}
	st := peer.State{State: machine.State{Status: machine.StatusOK, At: time.Now(), Projects: []machine.Project{}}}
	computer := ""
	for _, m := range ms {
		switch m.T {
		case "hello":
			computer = machine.Clean(m.Computer)
			st.ReadOnly, st.Guest, st.Version = m.ReadOnly, m.Guest, machine.Clean(m.Version)
		case "agents":
			st.Projects = peer.Projects(m.Projects)
		}
	}
	name := computer
	if name == "" {
		if u, err := url.Parse(l.Base); err == nil {
			name = u.Hostname()
		}
	}
	name, err = peer.Add(peer.Peer{Name: name, Base: l.Base, ID: cl.ID, Key: l.Key.String(), Computer: computer, Added: time.Now()})
	if err != nil {
		return "", peer.State{}, err
	}
	_ = peer.WriteState(name, st)
	return name, st, nil
}

// peerAdded says what linking gave: the computer, its agents, what it
// lets this i-mux do.
func peerAdded(name string, st peer.State) string {
	n := 0
	for _, p := range st.Projects {
		n += len(p.Panes)
	}
	msg := i18n.T("peer.added", name, len(st.Projects), n)
	if st.ReadOnly {
		msg += " " + i18n.T("peer.read_only_note")
	}
	return msg
}

func listPeers(e *Env) error {
	ps, err := peer.Load()
	if err != nil {
		return err
	}
	if len(ps) == 0 {
		fmt.Fprintln(e.Stdout, i18n.T("peer.none"))
		return nil
	}
	for _, p := range ps {
		st := peer.ReadState(p.Name)
		line := fmt.Sprintf("%-16s %-40s %s", p.Name, strings.TrimSuffix(p.Base, "/"), PeerStatus(st))
		if st.Error != "" && st.Status != machine.StatusOK {
			line += " (" + st.Error + ")"
		}
		fmt.Fprintln(e.Stdout, line)
	}
	return nil
}

// PeerStatus is a linked computer's state in words.
func PeerStatus(st peer.State) string {
	switch st.Status {
	case machine.StatusOK:
		s := i18n.T("machine.connected")
		if st.ReadOnly {
			s += " · " + i18n.T("peer.watching")
		}
		return s
	case peer.StatusOff:
		return i18n.T("peer.off")
	case peer.StatusRefused:
		return i18n.T("peer.refused")
	case machine.StatusOffline:
		return i18n.T("machine.offline")
	}
	return i18n.T("machine.connecting")
}

// closePeerTabs closes the tabs that show the linked computer's agents.
func closePeerTabs(c *machineCmd, name string) {
	out, err := c.w.T.Run(c.ctx, engine.Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{" + OptPeer + "}"})
	if err != nil {
		return
	}
	for _, r := range engine.Rows(out, 2) {
		if strings.HasPrefix(r[1], name+"/") {
			_, _ = c.w.T.Run(c.ctx, engine.Cmd{"kill-pane", "-t", r[0]})
		}
	}
}

// linkDialog is OTHER COMPUTERS' With a link… (D161), in a popup.
func linkDialog(e *Env, c *machineCmd) error {
	in, ok := e.Stdin.(*os.File)
	out, ok2 := e.Stdout.(*os.File)
	if !ok || !ok2 || !isTerminal(in) {
		return &UsageError{Msg: i18n.T("cli.usage", peerUsage)}
	}
	m := remotedialog.NewLink(func(link string) (string, error) {
		name, st, err := addPeer(c.ctx, link)
		if err != nil {
			return "", err
		}
		sidebar.RefreshAll(c.ctx, c.w.T)
		return peerAdded(name, st), nil
	}, time.Now)
	return remotedialog.RunLink(m, in, out)
}

// openPeer shows the linked computer's agent or terminal pane in a tab here
// (D162): the tab already showing it, else a new one, beside its other
// tabs (each has a stream of its own, D165), with this window's left panel.
func openPeer(c *machineCmd, p peer.Peer, pane string) error {
	if p.Off {
		return c.fail(errors.New(i18n.T("peer.is_off", p.Name)))
	}
	key := p.Name + "/" + pane
	if out, err := c.w.T.Run(c.ctx, engine.Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{" + OptPeer + "}\t#{window_id}\t#{session_name}"}); err == nil {
		for _, r := range engine.Rows(out, 4) {
			if r[1] == key {
				return c.show(r[3], r[2])
			}
		}
	}
	label := peerItemLabel(peer.ReadState(p.Name), pane)
	target, err := c.localSession()
	if err != nil {
		return c.fail(err)
	}
	out, err := c.w.T.Run(c.ctx, engine.Cmd{"new-window", "-P", "-F", "#{pane_id}\t#{window_id}", "-t", "=" + target + ":", c.w.Self, "__peer-view", p.Name, pane})
	if err != nil {
		return c.fail(err)
	}
	f := strings.SplitN(strings.TrimSpace(out), "\t", 2)
	if len(f) != 2 {
		return errors.New("new-window: " + out)
	}
	title := "🔗 " + p.Name + " · " + label
	_, _ = c.w.T.Run(c.ctx,
		engine.Cmd{"set-option", "-p", "-t", f[0], OptPeer, key},
		// The keys i-mux binds without the prefix go on to the agent there,
		// as in a machine's tab (D73).
		engine.Cmd{"set-option", "-p", "-t", f[0], OptRemote, "peer:" + key},
		engine.Cmd{"set-option", "-w", "-t", f[1], "@imux_tab", title},
		engine.Cmd{"rename-window", "-t", f[1], title})
	if c.w.Cfg.Workspace.Sidebar {
		// This window's left panel, as i-mux's other tabs have (D165).
		_, _ = c.w.AddSidebar(c.ctx, f[0])
	}
	return c.show(target, f[1])
}

// runPeerView is the tab of a linked computer's agent (D162).
func runPeerView(e *Env, args []string) error {
	if len(args) != 2 || !machine.ValidPane(args[1]) {
		return &UsageError{Msg: i18n.T("cli.usage", "__peer-view <name> <pane>")}
	}
	p, err := peer.Get(args[0])
	if err != nil {
		return err
	}
	cl, err := p.Client()
	if err != nil {
		return err
	}
	in, ok := e.Stdin.(*os.File)
	out, ok2 := e.Stdout.(*os.File)
	if !ok || !ok2 {
		return errors.New("__peer-view needs a terminal")
	}
	if cfg, err := loadConfig(e); err == nil && cfg != nil {
		i18n.Init(cfg.Locale)
	}
	return peerview.Run(context.Background(), &peerview.View{Name: p.Name, Pane: args[1]}, cl, in, out)
}

// peerCanAct reports whether the pairing may act on the other computer
// (D160, D165): connected, not a guest's, not read only.
func peerCanAct(p peer.Peer, st peer.State) bool {
	return !p.Off && st.Status == machine.StatusOK && !st.Guest && !st.ReadOnly
}

// peerItemLabel is how an agent or a terminal of a linked computer reads:
// its project and its name.
func peerItemLabel(st peer.State, item string) string {
	for _, pr := range st.Projects {
		for _, x := range pr.Panes {
			if x.ID == item {
				who := x.Name
				if who == "" && x.Shell {
					who = i18n.T("sidebar.shell")
				}
				if who == "" {
					who = x.Agent
				}
				return pr.Name + " · " + who
			}
		}
	}
	return item
}

// closeTab closes the tab here that shows key ("name/pane").
func closeTab(c *machineCmd, key string) {
	out, err := c.w.T.Run(c.ctx, engine.Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{" + OptPeer + "}"})
	if err != nil {
		return
	}
	for _, r := range engine.Rows(out, 2) {
		if r[1] == key {
			_, _ = c.w.T.Run(c.ctx, engine.Cmd{"kill-pane", "-t", r[0]})
		}
	}
}

// openPeerProject shows the linked computer's project, whole, in a tab here
// (D168): the tab already showing it, else a new one running
// __peer-attach; pane ("" none) is selected there first. The window is
// sidebar-off: the other computer's own left panel is in it.
func openPeerProject(c *machineCmd, p peer.Peer, session, pane string) error {
	if p.Off {
		return c.fail(errors.New(i18n.T("peer.is_off", p.Name)))
	}
	key := p.Name + "/=" + session
	if out, err := c.w.T.Run(c.ctx, engine.Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{" + OptPeer + "}\t#{window_id}\t#{session_name}"}); err == nil {
		for _, r := range engine.Rows(out, 4) {
			if r[1] == key {
				return c.show(r[3], r[2])
			}
		}
	}
	label := session
	for _, pr := range peer.ReadState(p.Name).Projects {
		if pr.Session == session {
			label = pr.Name
		}
	}
	target, err := c.localSession()
	if err != nil {
		return c.fail(err)
	}
	argv := engine.Cmd{"new-window", "-P", "-F", "#{pane_id}\t#{window_id}", "-t", "=" + target + ":", c.w.Self, "__peer-attach", p.Name, session}
	if pane != "" {
		argv = append(argv, pane)
	}
	out, err := c.w.T.Run(c.ctx, argv)
	if err != nil {
		return c.fail(err)
	}
	f := strings.SplitN(strings.TrimSpace(out), "\t", 2)
	if len(f) != 2 {
		return errors.New("new-window: " + out)
	}
	title := "🔗 " + p.Name + " · " + label
	_, _ = c.w.T.Run(c.ctx,
		engine.Cmd{"set-option", "-p", "-t", f[0], OptPeer, key},
		// The keys i-mux binds without the prefix go on to the other
		// computer's engine, as in a machine's tab (D73).
		engine.Cmd{"set-option", "-p", "-t", f[0], OptRemote, "peer:" + key},
		engine.Cmd{"set-option", "-w", "-t", f[1], "@imux_sidebar_off", "1"},
		engine.Cmd{"set-option", "-w", "-t", f[1], "@imux_tab", title},
		engine.Cmd{"rename-window", "-t", f[1], title})
	return c.show(target, f[1])
}

// runPeerAttach is the tab of a linked computer's project, whole (D168).
func runPeerAttach(e *Env, args []string) error {
	if len(args) < 2 || len(args) > 3 || !machine.ValidSession(args[1]) || len(args) == 3 && !machine.ValidPane(args[2]) {
		return &UsageError{Msg: i18n.T("cli.usage", "__peer-attach <name> <session> [<pane>]")}
	}
	p, err := peer.Get(args[0])
	if err != nil {
		return err
	}
	cl, err := p.Client()
	if err != nil {
		return err
	}
	in, ok := e.Stdin.(*os.File)
	out, ok2 := e.Stdout.(*os.File)
	if !ok || !ok2 {
		return errors.New("__peer-attach needs a terminal")
	}
	// Until the other computer says its pad (D178), it is taken to be ours:
	// i-mux's side panel has the same width on both by default.
	guess := 31
	if cfg, err := loadConfig(e); err == nil && cfg != nil {
		i18n.Init(cfg.Locale)
		if cfg.Workspace.SidebarWidth > 0 {
			guess = cfg.Workspace.SidebarWidth + 1
		}
	}
	w := peerview.Window{Name: p.Name, Session: args[1], Pad: peerPad(engine.New(paths.EngineConf()), engine.PaneOfEnv()), Guess: guess}
	if len(args) == 3 {
		w.Pane = args[2]
	}
	for _, pr := range peer.ReadState(p.Name).Projects {
		if pr.Session == w.Session {
			w.Label = pr.Name
		}
	}
	t, restore, resized, err := peerview.OpenTTY(in, out)
	if err != nil {
		return err
	}
	defer restore()
	return peerview.RunWindow(context.Background(), w, cl, t, resized)
}

// peerPad gives a linked computer's project tab, pane, the other window's
// pad (D178): the engine shows that window over the status line's first show
// columns, the rest of the line being our tabs (E24), and the tabs start at
// pad (engine.OptPeerPad). An engine without E24 refuses its option first:
// the tab keeps D168's look.
func peerPad(eng *engine.Client, pane string) func(pad, show int) {
	return func(pad, show int) {
		if pane == "" {
			return
		}
		ctx := context.Background()
		if _, err := eng.Run(ctx, engine.Cmd{"set-option", "-p", "-t", pane, engine.OptOverStatusColumns, strconv.Itoa(show)}); err != nil {
			return
		}
		_, _ = eng.Run(ctx, engine.Cmd{"set-option", "-p", "-t", pane, engine.OptPeerPad, strconv.Itoa(pad)})
	}
}

// wholeWindow reports whether a linked computer's project opens whole
// (D168): the other computer offers it, the pairing is not a guest's nor
// disconnected, and it is not this computer itself (D169), whose project
// would show the tab it opens.
func wholeWindow(p peer.Peer, st peer.State) bool {
	return st.Term && !st.Guest && !p.Off && !linkedToSelf(p, phone.DefaultStore())
}

// linkedToSelf reports whether the linked computer is this one (D169): its
// pairing is one of this computer's own phone devices.
func linkedToSelf(p peer.Peer, own *phone.Store) bool {
	return p.ID != "" && own.Device(p.ID) != nil
}
