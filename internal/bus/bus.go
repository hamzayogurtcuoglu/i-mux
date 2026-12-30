// Package bus lets agents talk to each other through the engine (§12): list
// panes, read a pane's screen, send it a message and wait until it is idle.
// Agents call these commands from their own shell tool; targets are always
// panes on imux's socket.
package bus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

// Bus runs bus commands for one invocation.
type Bus struct {
	W *workspace.WS
	// Sleep pauses between screen samples; tests replace it.
	Sleep func(time.Duration)
}

// New returns a bus on w.
func New(w *workspace.WS) *Bus { return &Bus{W: w, Sleep: time.Sleep} }

// ErrAmbiguous means an agent name matched several panes.
var ErrAmbiguous = errors.New("ambiguous target")

// ErrNoTarget means nothing matched.
var ErrNoTarget = errors.New("no such pane")

// Resolve turns a target into a pane (D122): "%N"; "<project>/<agent>" or
// "<project>/<name>" (the project is its folder's name); a pane's name; an
// agent name, the unique live pane running it in the caller's session, then
// server-wide.
func (b *Bus) Resolve(ctx context.Context, target, caller string) (*workspace.Pane, error) {
	all, err := b.agentPanes(ctx)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(target, "%") {
		for _, p := range all {
			if p.ID == target {
				return p, nil
			}
		}
		return nil, fmt.Errorf("%w: %s", ErrNoTarget, target)
	}
	if proj, who, ok := strings.Cut(target, "/"); ok {
		projects := b.projects(ctx)
		var set []*workspace.Pane
		for _, p := range all {
			if p.Dead || !strings.EqualFold(projects.of(p.Session), proj) {
				continue
			}
			if p.Agent != "" && string(p.Agent) == who || p.Name != "" && strings.EqualFold(p.Name, who) {
				set = append(set, p)
			}
		}
		return one(target, set)
	}
	if !session.Known(target) {
		// A pane's name (the sidebar's Rename).
		var set []*workspace.Pane
		for _, p := range all {
			if !p.Dead && p.Name != "" && strings.EqualFold(p.Name, target) {
				set = append(set, p)
			}
		}
		if len(set) > 0 {
			return one(target, set)
		}
		return nil, fmt.Errorf("%w: %s", ErrNoTarget, i18n.T("bus.bad_target", target))
	}
	var callerSession string
	for _, p := range all {
		if p.ID == caller {
			callerSession = p.Session
		}
	}
	var local, global []*workspace.Pane
	for _, p := range all {
		if string(p.Agent) != target || p.Dead {
			continue
		}
		global = append(global, p)
		if callerSession != "" && p.Session == callerSession {
			local = append(local, p)
		}
	}
	for _, set := range [][]*workspace.Pane{local, global} {
		switch len(set) {
		case 0:
			continue
		case 1:
			return set[0], nil
		default:
			var c []string
			for _, p := range set {
				c = append(c, p.ID+" ("+p.Session+")")
			}
			return nil, fmt.Errorf("%w: %s", ErrAmbiguous, i18n.T("bus.ambiguous", target, strings.Join(c, ", ")))
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrNoTarget, i18n.T("bus.no_agent_pane", target))
}

// one is the single pane of set, or why there is none or several.
func one(target string, set []*workspace.Pane) (*workspace.Pane, error) {
	switch len(set) {
	case 0:
		return nil, fmt.Errorf("%w: %s", ErrNoTarget, i18n.T("bus.no_agent_pane", target))
	case 1:
		return set[0], nil
	}
	var c []string
	for _, p := range set {
		c = append(c, p.ID+" ("+p.Session+")")
	}
	return nil, fmt.Errorf("%w: %s", ErrAmbiguous, i18n.T("bus.ambiguous", target, strings.Join(c, ", ")))
}

// projectNames maps a session to its project's name: its folder's name.
type projectNames map[string]string

func (n projectNames) of(sess string) string {
	if name := n[sess]; name != "" {
		return name
	}
	return sess
}

// projects reads every session's folder.
func (b *Bus) projects(ctx context.Context) projectNames {
	out, err := b.W.T.Run(ctx, engine.Cmd{"list-sessions", "-F", "#{session_name}\t#{session_path}"})
	n := projectNames{}
	if err != nil {
		return n
	}
	for _, f := range engine.Rows(out, 2) {
		if f[1] != "" {
			n[f[0]] = filepath.Base(f[1])
		}
	}
	return n
}

// Address is how a request names pane (D122): "<project>/<name or agent>",
// "" for a plain shell without a name.
func Address(project string, p *workspace.Pane) string {
	who := p.Name
	if who == "" {
		who = string(p.Agent)
	}
	if who == "" {
		return ""
	}
	return project + "/" + who
}

// Info is one pane as `imux panes` shows it.
type Info struct {
	Pane    string          `json:"pane"`
	Address string          `json:"address,omitempty"` // "<project>/<agent>" (D122)
	Project string          `json:"project,omitempty"`
	Agent   session.AgentID `json:"agent,omitempty"`
	Label   string          `json:"label,omitempty"`
	CWD     string          `json:"cwd"`
	Session string          `json:"session"`
	State   string          `json:"state"` // idle | busy | exited
	// IdleSeconds is how long the screen has not changed (a lower bound
	// when measured by sampling).
	IdleSeconds int `json:"idle_seconds"`
}

// Activity is what the watcher publishes about screen changes.
type Activity struct {
	At      int64            `json:"at"`      // unix ms of the tick that wrote it
	Changed map[string]int64 `json:"changed"` // pane → unix ms of the last change seen
}

// ReadActivity returns the watcher's activity file when it is fresh
// (written within maxAge).
func ReadActivity(now time.Time, maxAge time.Duration) *Activity {
	b, err := os.ReadFile(paths.Activity())
	if err != nil {
		return nil
	}
	var a Activity
	if json.Unmarshal(b, &a) != nil || now.Sub(time.UnixMilli(a.At)) > maxAge {
		return nil
	}
	return &a
}

// WriteActivity stores the watcher's view of screen changes.
func WriteActivity(a *Activity) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return paths.WriteScratch(paths.Activity(), b) // every few seconds, and as short-lived
}

// Panes lists every pane with its idle/busy state: from the watcher's
// activity when it is fresh, else from two screen samples 1 s apart.
func (b *Bus) Panes(ctx context.Context) ([]Info, error) {
	all, err := b.agentPanes(ctx)
	if err != nil {
		return nil, err
	}
	now := b.W.Now()
	idleAfter := b.W.Cfg.Bus.IdleAfter.Duration
	act := ReadActivity(now, 2*b.W.Cfg.Limits.PollInterval.Duration+time.Second)
	var sampled map[string]bool
	if act == nil {
		ids := make([]string, 0, len(all))
		for _, p := range all {
			if !p.Dead {
				ids = append(ids, p.ID)
			}
		}
		h1, err := b.hashes(ctx, ids)
		if err != nil {
			return nil, err
		}
		b.Sleep(time.Second)
		h2, err := b.hashes(ctx, ids)
		if err != nil {
			return nil, err
		}
		sampled = map[string]bool{}
		for _, id := range ids {
			sampled[id] = h1[id] != h2[id]
		}
	}
	var out []Info
	projects := b.projects(ctx)
	for _, p := range all {
		proj := projects.of(p.Session)
		in := Info{Pane: p.ID, Address: Address(proj, p), Project: proj, Agent: p.Agent, Label: p.Label, CWD: p.CWD, Session: p.Session}
		switch {
		case p.Dead:
			in.State = "exited"
		case act != nil:
			changed, ok := act.Changed[p.ID]
			idle := now.Sub(time.UnixMilli(changed))
			if !ok {
				idle = now.Sub(p.Start)
			}
			in.IdleSeconds = int(idle / time.Second)
			in.State = "busy"
			if idle >= idleAfter {
				in.State = "idle"
			}
		case sampled[p.ID]:
			in.State = "busy"
		default:
			in.State, in.IdleSeconds = "idle", 1
		}
		out = append(out, in)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Session < out[j].Session })
	return out, nil
}

// hashes captures the visible screens of panes in one exec.
func (b *Bus) hashes(ctx context.Context, ids []string) (map[string]uint64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var cmds []engine.Cmd
	for _, id := range ids {
		cmds = append(cmds, engine.DelimCmd(id), engine.Cmd{"capture-pane", "-p", "-J", "-t", id})
	}
	out, err := b.W.T.Run(ctx, cmds...)
	if err != nil {
		return nil, err
	}
	res := map[string]uint64{}
	for id, screen := range engine.Sections(out) {
		h := fnv.New64a()
		_, _ = h.Write([]byte(screen))
		res[id] = h.Sum64()
	}
	return res, nil
}

// ErrCommander is a message from an agent to a Commander (D224).
var ErrCommander = errors.New("the Commander works for its user only")

// commanders refuses what another agent sends to a Commander: it acts on
// the user's agents and computer, for the user alone. A person's own shell
// may (from is no agent's pane).
func (b *Bus) commanders(ctx context.Context, p *workspace.Pane, from string, fromAgent session.AgentID) error {
	if !p.IsCommander() {
		return nil
	}
	if fromAgent == "" && from != "" {
		if c, err := b.W.Pane(ctx, from); err != nil || c.Agent == "" {
			return nil
		}
	} else if fromAgent == "" {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrCommander, i18n.T("commander.no_reach", p.ID))
}

// agentPanes lists the server's panes without the sidebars and the editors
// (D138): they are part of the UI, not something to message or wait for.
func (b *Bus) agentPanes(ctx context.Context) ([]*workspace.Pane, error) {
	all, err := b.W.Panes(ctx)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, p := range all {
		if !p.IsSidebar() && !p.IsEditor() {
			out = append(out, p)
		}
	}
	return out, nil
}
