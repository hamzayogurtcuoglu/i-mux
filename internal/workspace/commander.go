package workspace

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/agenthook"
	"github.com/hamzayogurtcuoglu/i-mux/internal/commander"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/handoff/clean"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/launch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpconf"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// The Commander (D220, D224, D225) is an agent opened with the place menu's 🎙️
// row: its CLI locked to i-mux's own tools. The pane's trail says a run is
// one, so whatever starts it again keeps it locked.

// OptCommanderMode is the Commander's permission mode at its last acting
// call, written by its hook and taken by its tools.
const OptCommanderMode = "@imux_commander_mode"

// OptCommanderAuto is "1" on a Commander that goes on by itself (D225): one
// whose CLI does not ask, so i-mux does. Unset at every start.
const OptCommanderAuto = "@imux_commander_auto"

// OptCommanderWatch is the program a Commander watches (D227). Its server
// sets it and ends the watch once it is gone. Unset at every start.
const OptCommanderWatch = "@imux_commander_watch"

// CanCommand reports whether agent id can be the Commander: a CLI that can
// be kept from its own shell and files.
func CanCommand(id session.AgentID) bool { return slices.Contains(commander.CLIs, id) }

// AsksItself reports whether Commander p's CLI asks for each step in its
// own way, with modes of its own (Claude Code); for the others i-mux does.
func (p *Pane) AsksItself() bool { return p.Agent == session.Claude }

// IsCommander reports whether p runs a Commander.
func (p *Pane) IsCommander() bool {
	l := p.Trail.Last()
	return p.Agent != "" && !p.Dead && l != nil && l.Commander && l.Agent == p.Agent
}

// runDir is the folder p's agent runs in, where its conversations are: the
// Commander's own, else the pane's.
func (p *Pane) runDir() string {
	if l := p.Trail.Last(); l != nil {
		return l.dir(p.CWD)
	}
	return p.CWD
}

// dir is the folder run e ran in, of a pane in cwd.
func (e TrailEntry) dir(cwd string) string {
	if e.Commander {
		return commander.Dir()
	}
	return cwd
}

// isCommanderRun reports whether l starts a Commander: asked for, or in the
// Commander's folder, whose conversations are never started unlocked.
func isCommanderRun(l Launch) bool {
	return l.Commander || CanCommand(l.Agent) && session.SameDir(l.CWD, commander.Dir())
}

// ErrCommanderFork is a fork of the Commander's conversation.
var ErrCommanderFork = errors.New("the Commander's conversation cannot be forked")

// OldCodexError is a Codex that cannot be kept to the Commander's tools.
type OldCodexError struct{ Version string }

func (e *OldCodexError) Error() string {
	return i18n.T("commander.old_codex", cmp.Or(e.Version, "?"), commander.CodexMin)
}

// codexFeatureList is what `codex features list` prints; tests replace it.
var codexFeatureList = func(r agent.Resolved) string {
	return string(agent.Probe(context.Background(), r.Path, r.PathEnv, false, "features", "list"))
}

// commanderSpec is Spec for the Commander: its CLI with the arguments that
// lock it alone (none of the user's own, one of which could skip
// permissions), in the Commander's folder.
func (w *WS) commanderSpec(l Launch, r agent.Resolved) (*launch.Spec, TrailEntry, error) {
	switch {
	case !CanCommand(l.Agent):
		return nil, TrailEntry{}, errors.New(string(l.Agent) + " cannot be the Commander")
	case l.Fork || l.ForkOf != "" || l.Prompt != "" || l.Handoff != "":
		return nil, TrailEntry{}, ErrCommanderFork
	}
	var features []string
	if l.Agent == session.Codex {
		v := r.Version
		if v == "" || agent.Older(v, commander.CodexMin) { // the cache can be a day old
			v = agent.ProbeVersion(r.Path, r.PathEnv)
		}
		ok := !agent.Older(v, commander.CodexMin)
		if ok {
			features, ok = commander.CodexFeatures(codexFeatureList(r))
		}
		if !ok {
			return nil, TrailEntry{}, &OldCodexError{Version: v}
		}
	}
	if err := paths.EnsureDir(commander.Dir()); err != nil {
		return nil, TrailEntry{}, err
	}
	te := TrailEntry{Agent: l.Agent, Start: w.Now().UnixMilli(), SessionID: l.ResumeID, Resumed: l.ResumeID != "", Commander: true}
	if l.ResumeID == "" {
		switch l.Agent { // the ones that take a new conversation's id
		case session.Claude:
			te.SessionID = agent.NewUUID()
		case session.OpenCode:
			te.SessionID = "ses_imux" + agent.NewUUID()
		}
	}
	argv, err := w.commanderArgs(l, te.SessionID, features)
	if err != nil {
		return nil, TrailEntry{}, err
	}
	spec, err := w.launchSpec(l, r, argv, commander.Dir())
	return spec, te, err
}

// commanderArgs writes the files that lock l's CLI and returns its
// arguments; id is a new conversation's, where the CLI takes one, features
// Codex's to turn off.
func (w *WS) commanderArgs(l Launch, id string, features []string) ([]string, error) {
	if l.Agent == session.Claude {
		conf, err := commander.MCPConfig(w.Self)
		if err != nil {
			return nil, err
		}
		if err := writeIfChanged(commander.MCPFile(), conf); err != nil {
			return nil, err
		}
		settings, err := w.writeClaudeSettings(commander.SettingsFile(), true)
		if err != nil {
			return nil, err
		}
		s := commander.Spec{Settings: settings, MCPConfig: commander.MCPFile(), Model: w.Cfg.Commander.Model, Resume: l.ResumeID}
		if l.ResumeID == "" {
			s.SessionID = id
		}
		return commander.Args(s), nil
	}
	run := commander.Run{Self: w.Self, Resume: l.ResumeID, SessionID: id, Servers: w.ownServers(l), Features: features}
	files, err := commander.Files(l.Agent, run)
	if err != nil {
		return nil, err
	}
	for name, b := range files {
		file := filepath.Join(commander.Dir(), name)
		if err := paths.EnsureDir(filepath.Dir(file)); err != nil {
			return nil, err
		}
		if err := writeIfChanged(file, b); err != nil {
			return nil, err
		}
	}
	switch l.Agent {
	case session.Codex:
		var argv []string
		if w.Cfg.Hooks.Enabled && !agenthook.CodexHasNotify(agenthook.CodexHome(paths.UserHome())) {
			argv = agenthook.CodexArgs(w.Self) // when a turn ends (D71)
		}
		return append(argv, commander.CodexArgs(run)...), nil
	case session.Copilot:
		return commander.CopilotArgs(run), nil
	case session.Antigravity:
		return commander.AntigravityArgs(run), nil
	default:
		return commander.OpenCodeArgs(run), nil
	}
}

// ownServers are the names of the user's MCP servers in l's CLI, read where
// l's environment has it keep them.
func (w *WS) ownServers(l Launch) []string {
	env := envWith(nil, l.Env)
	st := &mcpconf.Store{
		Home: paths.UserHome(), Bins: map[string]string{string(l.Agent): "x"}, // its files alone
		CodexHome: w.Cfg.Agent(string(session.Codex)).Home, CopilotHome: w.Cfg.Agent(string(session.Copilot)).Home,
		Env: func(k string) string {
			if v, ok := env[k]; ok {
				return v
			}
			return os.Getenv(k)
		},
	}
	var names []string
	for _, s := range st.List()[string(l.Agent)] {
		names = append(names, s.Name)
	}
	return names
}

// writeIfChanged writes b to file, private to the user, unless it is there.
func writeIfChanged(file string, b []byte) error {
	if old, err := os.ReadFile(file); err == nil && string(old) == string(b) {
		return nil
	}
	return paths.WriteFile(file, b)
}

// runLabel is the pane label of run te.
func (w *WS) runLabel(te TrailEntry) string {
	if te.Commander {
		return commanderLabel(te.Agent, false, "")
	}
	return w.Label(te.Agent)
}

// commanderLabel is a Commander's label; watch is the program it watches.
func commanderLabel(id session.AgentID, auto bool, watch string) string {
	l := sidebar.CommanderMark + " Commander · " + session.ShortName(id)
	if auto {
		l += " · " + i18n.T("commander.auto")
	}
	if watch != "" {
		l += " · 👁 " + clean.OneLine(watch, 24)
	}
	return l
}

// CommanderWatch is the program pane's Commander watches (D227), "" none.
func (w *WS) CommanderWatch(ctx context.Context, pane string) (string, error) {
	out, err := w.T.Run(ctx, engine.Cmd{"show-options", "-pqv", "-t", pane, OptCommanderWatch})
	return strings.TrimSpace(out), err
}

// SetCommanderWatch marks Commander p as watching the program name, "" not
// any more, and says so on its label.
func (w *WS) SetCommanderWatch(ctx context.Context, p *Pane, name string) error {
	if !p.IsCommander() {
		return nil
	}
	opt := engine.Cmd{"set-option", "-p", "-q", "-u", "-t", p.ID, OptCommanderWatch}
	if name != "" {
		opt = engine.Cmd{"set-option", "-p", "-q", "-t", p.ID, OptCommanderWatch, clean.OneLine(name, 60)}
	}
	_, err := w.T.Run(ctx, opt, engine.Cmd{"set-option", "-p", "-t", p.ID, OptLabel, commanderLabel(p.Agent, w.CommanderAuto(ctx, p.ID), name)})
	return err
}

// watchItem is the menus' row that ends Commander p's watch.
func (w *WS) watchItem(p *Pane, client string) (MenuItem, bool) {
	if !p.IsCommander() {
		return MenuItem{}, false
	}
	name, err := w.CommanderWatch(context.Background(), p.ID)
	if err != nil || name == "" {
		return MenuItem{}, false
	}
	return MenuItem{Name: i18n.T("commander.unwatch", clean.OneLine(name, 24)), Key: "w", Cmd: w.ui(append([]string{"__commander-watch", "off"}, uiTarget(p.ID, client)...)...)}, true
}

// CommanderAuto reports whether i-mux lets pane's Commander go on by itself.
func (w *WS) CommanderAuto(ctx context.Context, pane string) bool {
	out, err := w.T.Run(ctx, engine.Cmd{"show-options", "-pqv", "-t", pane, OptCommanderAuto})
	return err == nil && strings.TrimSpace(out) == "1"
}

// SetCommanderAuto turns Commander p's Auto on or off, and says so on its
// label.
func (w *WS) SetCommanderAuto(ctx context.Context, p *Pane, on bool) error {
	if !p.IsCommander() || p.AsksItself() {
		return errors.New(i18n.T("commander.no_auto"))
	}
	watch, _ := w.CommanderWatch(ctx, p.ID)
	opt := engine.Cmd{"set-option", "-p", "-q", "-u", "-t", p.ID, OptCommanderAuto}
	if on {
		opt = engine.Cmd{"set-option", "-p", "-q", "-t", p.ID, OptCommanderAuto, "1"}
	}
	_, err := w.T.Run(ctx, opt, engine.Cmd{"set-option", "-p", "-t", p.ID, OptLabel, commanderLabel(p.Agent, on, watch)})
	return err
}

// autoItem is the menus' row that switches Commander p's Auto.
func (w *WS) autoItem(p *Pane, client string) (MenuItem, bool) {
	if !p.IsCommander() || p.AsksItself() {
		return MenuItem{}, false
	}
	name, to := i18n.T("commander.auto_off"), "on"
	if w.CommanderAuto(context.Background(), p.ID) {
		name, to = i18n.T("commander.auto_on"), "off"
	}
	return MenuItem{Name: name, Key: "o", Cmd: w.ui(append([]string{"__commander-auto", to}, uiTarget(p.ID, client)...)...)}, true
}

// CommanderMenu asks which CLI is the Commander, then PlaceMenu where it
// opens; with one CLI installed there is nothing to ask, and in a project
// without agents it opens in their place. nil when none is installed.
func (w *WS) CommanderMenu(p *Pane, client, env string) *Menu {
	m := &Menu{Title: envTitle(i18n.T("commander.which"), env)}
	var ids []string
	for _, a := range agent.Ordered(w.Cfg) {
		if !CanCommand(a.ID) || !w.Installed(a.ID) {
			continue
		}
		args := []string{"__menu", "--place", string(a.ID)}
		if p.IsEmpty() {
			args = []string{"split", string(a.ID), "-h"}
		}
		it := MenuItem{Name: a.Short, Key: a.Key, Cmd: w.ui(append(commanderArg(withEnv(args, env), true), uiTarget(p.ID, client)...)...)}
		if until := w.LimitedUntilIn(a.ID, env); until != "" {
			it.Name += " " + i18n.T("sidebar.limited", until)
		}
		ids, m.Items = append(ids, string(a.ID)), append(m.Items, it)
	}
	switch {
	case len(ids) == 0:
		return nil
	case len(ids) == 1 && !p.IsEmpty():
		return w.PlaceMenu(p, client, ids[0], env, true)
	}
	return m
}

// SplitCommander, NewCommanderWindow and FillCommander open the Commander
// as Split, NewWindow and FillEmpty open an agent.
func (w *WS) SplitCommander(ctx context.Context, p *Pane, id session.AgentID, horizontal, before bool, env string) (string, error) {
	return w.split(ctx, p.ID, Launch{Agent: id, CWD: p.CWD, Env: env, Commander: true}, horizontal, before)
}

// NewCommanderWindow opens it in a new tab.
func (w *WS) NewCommanderWindow(ctx context.Context, p *Pane, id session.AgentID, env string, behind bool) (string, error) {
	return w.newWindow(ctx, p.ID, Launch{Agent: id, CWD: p.CWD, Env: env, Commander: true}, behind)
}

// FillCommander opens it in the "No agents" pane p.
func (w *WS) FillCommander(ctx context.Context, p *Pane, id session.AgentID, env string) error {
	return w.fillEmpty(ctx, p, Launch{Agent: id, CWD: p.CWD, Commander: true}, env)
}

// OpenCommander is the open Commander `prefix Space` goes to from p: p's
// project's, else the one opened last; nil when there is none.
func (w *WS) OpenCommander(ctx context.Context, p *Pane) (*Pane, error) {
	all, err := w.Panes(ctx)
	if err != nil {
		return nil, err
	}
	var best *Pane
	for _, q := range all {
		if !q.IsCommander() {
			continue
		}
		here, bestHere := q.Session == p.Session, best != nil && best.Session == p.Session
		if best == nil || here && !bestHere || here == bestHere && q.Start.After(best.Start) {
			best = q
		}
	}
	return best, nil
}

// GoTo shows pane on client ("" the one the engine picks).
func (w *WS) GoTo(ctx context.Context, pane, client string) error {
	var cmds []engine.Cmd
	if client != "" {
		cmds = append(cmds, engine.Cmd{"switch-client", "-c", client, "-t", pane})
	}
	_, err := w.T.Run(ctx, append(cmds, engine.Cmd{"select-window", "-t", pane}, engine.Cmd{"select-pane", "-t", pane})...)
	return err
}

// commanderArg adds --commander to an imux command's arguments.
func commanderArg(args []string, on bool) []string {
	if on {
		return append(args, "--commander")
	}
	return args
}

// commanderItem is the place menu's 🎙️ row, which opens the menu again with
// it flipped.
func (w *WS) commanderItem(p *Pane, client, id, env string, on bool) MenuItem {
	name := i18n.T("place.commander_off")
	if on {
		name = i18n.T("place.commander_on")
	}
	args := commanderArg(withEnv([]string{"__menu", "--place", id}, env), !on)
	return MenuItem{Name: name, Key: "m", Cmd: w.ui(append(args, uiTarget(p.ID, client)...)...)}
}

// TakeCommanderMode reads the permission mode the Commander's hook wrote on
// pane for the call that runs now, and forgets it; "" when none did.
func (w *WS) TakeCommanderMode(ctx context.Context, pane string) string {
	out, err := w.T.Run(ctx,
		engine.Cmd{"display-message", "-p", "-t", pane, "#{" + OptCommanderMode + "}"},
		engine.Cmd{"set-option", "-p", "-q", "-u", "-t", pane, OptCommanderMode})
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}
