package workspace

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/commander"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/launch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// The Commander (D220, D224) is an agent opened with the place menu's 🎙️
// row: its CLI locked to i-mux's own tools. The pane's trail says a run is
// one, so whatever starts it again keeps it locked.

// OptCommanderMode is the Commander's permission mode at its last acting
// call, written by its hook and taken by its tools.
const OptCommanderMode = "@imux_commander_mode"

// CanCommand reports whether agent id can be the Commander: a CLI whose own
// shell and file tools can all be taken away.
func CanCommand(id session.AgentID) bool { return id == session.Claude }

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

// commanderSpec is Spec for the Commander: Claude Code with the arguments
// of commander.Args alone (none of the user's own, one of which could skip
// permissions), in the Commander's folder.
func (w *WS) commanderSpec(l Launch, r agent.Resolved) (*launch.Spec, TrailEntry, error) {
	switch {
	case !CanCommand(l.Agent):
		return nil, TrailEntry{}, errors.New(string(l.Agent) + " cannot be the Commander")
	case l.Fork || l.ForkOf != "" || l.Prompt != "" || l.Handoff != "":
		return nil, TrailEntry{}, ErrCommanderFork
	}
	if err := paths.EnsureDir(commander.Dir()); err != nil {
		return nil, TrailEntry{}, err
	}
	conf, err := commander.MCPConfig(w.Self)
	if err != nil {
		return nil, TrailEntry{}, err
	}
	if err := writeIfChanged(commander.MCPFile(), conf); err != nil {
		return nil, TrailEntry{}, err
	}
	settings, err := w.writeClaudeSettings(commander.SettingsFile(), true)
	if err != nil {
		return nil, TrailEntry{}, err
	}
	s := commander.Spec{Settings: settings, MCPConfig: commander.MCPFile(), Model: w.Cfg.Commander.Model, Resume: l.ResumeID}
	te := TrailEntry{Agent: l.Agent, Start: w.Now().UnixMilli(), SessionID: l.ResumeID, Resumed: l.ResumeID != "", Commander: true}
	if l.ResumeID == "" {
		s.SessionID = agent.NewUUID()
		te.SessionID = s.SessionID
	}
	spec, err := w.launchSpec(l, r, commander.Args(s), commander.Dir())
	return spec, te, err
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
		return sidebar.CommanderMark + " Commander"
	}
	return w.Label(te.Agent)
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
