package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peerview"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/remotedialog"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

const peerUsage = "peer add <link> | ls | connect <name> | disconnect <name> | rm <name> | open <name> <pane>"

func init() {
	register(&command{
		Name:    "peer",
		Args:    "add <link> | ls | connect <name> | disconnect <name> | rm <name> | open <name> <pane>",
		Summary: "cmd.peer",
		Run:     runPeer,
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
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	usage := &UsageError{Msg: i18n.T("cli.usage", peerUsage)}
	if len(pos) == 0 {
		return usage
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
	case "open":
		p, err := named()
		if err != nil {
			return err
		}
		if len(pos) != 3 || !machine.ValidPane(pos[2]) {
			return usage
		}
		return openPeer(c, p, pos[2])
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

// openPeer shows the linked computer's agent pane in a tab here (D162): the
// tab already showing it, else a new one; the computer's other agent's tab
// closes, as its stream watches one pane at a time.
func openPeer(c *machineCmd, p peer.Peer, pane string) error {
	if p.Off {
		return c.fail(errors.New(i18n.T("peer.is_off", p.Name)))
	}
	key := p.Name + "/" + pane
	if out, err := c.w.T.Run(c.ctx, engine.Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{" + OptPeer + "}\t#{window_id}\t#{session_name}"}); err == nil {
		for _, r := range engine.Rows(out, 4) {
			switch {
			case r[1] == key:
				return c.show(r[3], r[2])
			case strings.HasPrefix(r[1], p.Name+"/"):
				_, _ = c.w.T.Run(c.ctx, engine.Cmd{"kill-pane", "-t", r[0]})
			}
		}
	}
	label := pane
	for _, pr := range peer.ReadState(p.Name).Projects {
		for _, a := range pr.Panes {
			if a.ID == pane {
				label = pr.Name + " · " + firstNonEmpty(a.Name, a.Agent)
			}
		}
	}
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
		engine.Cmd{"set-option", "-w", "-t", f[1], "@imux_sidebar_off", "1"},
		engine.Cmd{"set-option", "-w", "-t", f[1], "@imux_tab", title},
		engine.Cmd{"rename-window", "-t", f[1], title})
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
