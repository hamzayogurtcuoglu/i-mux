package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/handoff"
	"github.com/hamzayogurtcuoglu/i-mux/internal/handoff/clean"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// ErrBusy means another switch of the same pane is in progress.
var ErrBusy = errors.New("switch in progress")

// paneLock serializes switches of one pane: an flock (atomic, released when
// the process dies) plus @imux_lock with our pid, which other invocations
// check for liveness.
type paneLock struct {
	f    *os.File
	w    *WS
	pane string
}

func lockPath(pane string) string {
	return filepath.Join(paths.Home(), "locks", "pane-"+strings.TrimPrefix(pane, "%")+".lock")
}

// lockPane takes the pane's switch lock or returns ErrBusy.
func (w *WS) lockPane(ctx context.Context, p *Pane) (*paneLock, error) {
	if pid, err := strconv.Atoi(p.Lock); err == nil && pid > 0 && pid != os.Getpid() && alive(pid) {
		return nil, ErrBusy
	}
	if err := paths.EnsureDir(filepath.Dir(lockPath(p.ID))); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(lockPath(p.ID), os.O_RDWR|os.O_CREATE, paths.FileMode)
	if err != nil {
		return nil, err
	}
	if ok, _ := sysx.Lock(f, false); !ok {
		f.Close()
		return nil, ErrBusy
	}
	if _, err := w.T.Run(ctx, engine.Cmd{"set-option", "-p", "-t", p.ID, OptLock, strconv.Itoa(os.Getpid())}); err != nil {
		f.Close()
		return nil, err
	}
	return &paneLock{f: f, w: w, pane: p.ID}, nil
}

func (l *paneLock) release(ctx context.Context) {
	_, _ = l.w.T.Run(ctx, engine.Cmd{"set-option", "-p", "-u", "-t", l.pane, OptLock})
	l.f.Close()
}

func alive(pid int) bool { return sysx.Alive(pid) }

// SwitchReq is one `imux switch`.
type SwitchReq struct {
	Pane     string
	To       session.AgentID
	Reason   string       // "", "manual" or "limit"
	NoResume bool         // never resume natively (M6)
	From     *session.Ref // a conversation picked in the session picker
	Client   string       // client to show messages on ("" = the engine picks)
	// NewPane opens the target in a new pane split from Pane (side by side)
	// instead of replacing Pane's agent. Used with From.
	NewPane bool
	// Env is the environment the new pane, or the "No agents" pane that
	// Pane is, starts with ("" none, or that pane's own; D101).
	Env string
}

// SwitchResult says what happened.
type SwitchResult struct {
	Pane     string
	From, To session.AgentID
	Handoff  string // handoff file ("" when started fresh)
	Runes    int
	Fresh    bool // no previous conversation: started without context
	Resumed  bool // a picked conversation continued natively in its own agent
	Pasted   bool // the handoff was pasted into the agent (inject = "paste")
	Delta    bool // Resumed with a delta handoff of what happened elsewhere
	// Reconstructed: no session file; the context came from the scrollback.
	Reconstructed bool
	Warnings      []string
	// Restarted: the same agent started again in place, with the pane's
	// environment Env (D84).
	Restarted bool
	Env       string
}

// Switch moves pane req.Pane to agent req.To with the conversation as
// context (§9.5): the source is parsed and the handoff file written before
// the old agent is killed, so any failure leaves it running.
func (w *WS) Switch(ctx context.Context, f *sources.Finder, req SwitchReq) (*SwitchResult, error) {
	if !w.Installed(req.To) {
		return nil, &NotInstalledError{Agent: req.To}
	}
	p, err := w.Pane(ctx, req.Pane)
	if err != nil {
		return nil, err
	}
	if p.IsEditor() {
		// An editor pane is never replaced (its files, its unsaved edits):
		// the agent opens beside it (the Editor tab's target, D143).
		req.NewPane = true
	}
	if p.IsCommander() {
		req.NewPane = true // nor is the Commander: it is no conversation to hand over (D224)
	}
	if !req.NewPane {
		lock, err := w.lockPane(ctx, p)
		if err != nil {
			return nil, err
		}
		defer lock.release(ctx)
	}
	if req.Env != "" && !req.NewPane && p.IsEmpty() && req.Env != p.Env {
		// The "No agents" pane takes it first, as FillEmpty (D101).
		if err := w.setEnvOpt(ctx, p.ID, req.Env); err != nil {
			return nil, err
		}
		p.Env = req.Env
	}

	all, err := w.Panes(ctx)
	if err != nil {
		return nil, err
	}
	src := p
	if p.Agent == "" || p.Dead {
		src = shellSource(p) // context from the pane's last run, if any
	}
	if p.IsCommander() {
		src = &Pane{ID: p.ID, CWD: p.CWD}
	}
	res := &SwitchResult{Pane: p.ID, From: src.Agent, To: req.To}
	var reason *handoff.Reason
	switch req.Reason {
	case "limit":
		reason = &handoff.Reason{Limit: true}
		if l := w.State().ActiveLimit(state.LimitKey(string(src.Agent), p.Env), w.Now()); l != nil {
			reason.ResetAt = l.ResetAt
		}
	case "manual":
		reason = &handoff.Reason{}
	}
	l := Launch{Agent: req.To, CWD: p.CWD, Pane: p.ID}
	trail := p.Trail
	var built *HandoffResult
	native := req.From != nil && req.From.Agent == req.To
	if native {
		l.ResumeID, res.Resumed = req.From.ID, true // continue it natively
		if req.From.CWD != "" {
			l.CWD = req.From.CWD
		}
		if isCommanderRun(l) {
			l.CWD, l.Commander = p.CWD, true // the Commander's conversation, locked still
		}
	} else if src.Agent != "" || req.From != nil {
		built, err = w.BuildHandoff(ctx, f, HandoffReq{Pane: src, All: all, To: req.To, Reason: reason, From: req.From})
		switch {
		case errors.Is(err, ErrNoSource) && req.From == nil && p.Agent == "":
			built = nil // a shell pane whose old run left nothing: start fresh
		case err != nil:
			return nil, err
		}
	}
	if built != nil {
		res.From = built.From
		res.Warnings = built.Warnings
		res.Reconstructed = built.Reconstructed
		path, err := handoff.Save(built.Doc.Text, built.From, req.To, w.Now())
		if err != nil {
			return nil, err
		}
		res.Handoff, res.Runes = path, built.Doc.Runes
		l.Prompt, l.Handoff = w.firstMessage(built.Doc.Text, path, built.From, req.To, built.Limit, false), path
		if req.From == nil && built.Ref.Path != "" {
			trail = recordSource(trail, built.Ref)
		}
	} else if !native {
		res.Fresh = true
	}
	// A conversation picked in History and continued in another agent joins
	// the trail: going back to its agent later resumes it, not an older run
	// of that agent in this pane.
	if req.From != nil && !native && req.From.ID != "" {
		now := w.Now().UnixMilli()
		picked := TrailEntry{Agent: req.From.Agent, SessionID: req.From.ID, File: req.From.Path, Start: now, End: now}
		if req.NewPane {
			l.Before = []TrailEntry{picked}
		} else {
			trail = append(trail.Close(w.Now()), picked)
		}
	}
	// Returning to an agent that already ran in this pane resumes its session
	// natively with a delta handoff; the full handoff becomes the fallback
	// for a resume that fails fast (§8.6, §9.5).
	fallback := ""
	if !native && !req.NoResume && !req.NewPane && req.From == nil {
		if r, ok := w.FindResumable(ctx, f, p, req.To); ok {
			var cur *session.Ref
			if built != nil && built.Ref.Path != "" {
				cur = &built.Ref
			}
			delta, _, err := w.BuildDelta(ctx, f, p, r, req.To, cur)
			if err != nil {
				return nil, err
			}
			if built != nil {
				spec, _, err := w.Spec(Launch{Agent: req.To, CWD: p.CWD, Prompt: w.firstMessage(built.Doc.Text, res.Handoff, built.From, req.To, built.Limit, false), Handoff: res.Handoff, Pane: p.ID, Env: p.Env})
				if err != nil {
					return nil, err
				}
				if fallback, err = writeSpec(spec); err != nil {
					return nil, err
				}
			}
			l.ResumeID, l.Prompt, l.Handoff = r.Ref.ID, "", ""
			res.Resumed, res.Fresh, res.Runes = true, false, 0
			if delta != nil {
				path, err := handoff.Save(delta.Text, res.From, req.To, w.Now())
				if err != nil {
					return nil, err
				}
				l.Prompt, l.Handoff = w.firstMessage(delta.Text, path, res.From, req.To, false, true), path
				res.Handoff, res.Runes, res.Delta = path, delta.Runes, true
			}
		}
	}
	target := p.ID
	if req.NewPane {
		l.Pane, l.Env = "", req.Env
		np, err := w.launchNew(ctx, l, "", func(cmd []string) engine.Cmd {
			return append(engine.Cmd{"split-window", "-h", "-t", p.ID, "-c", l.CWD, "-P", "-F", "#{pane_id}"}, cmd...)
		})
		if err != nil {
			return nil, err
		}
		target, res.Pane = np, np
	} else if err := w.respawn(ctx, p, l, trail, fallback); err != nil {
		if fallback != "" {
			os.Remove(fallback)
		}
		return nil, err
	}
	if req.From != nil {
		// A named conversation picked in History names its agent again.
		w.nameFromConversation(ctx, target, req.From.Key())
	}
	w.notifySwitch(ctx, req.Client, target, res)
	if w.pasteMode(l) {
		res.Pasted = true
		if err := w.WaitStable(ctx, target); err != nil {
			return res, err
		}
		if err := w.Paste(ctx, target, l.Prompt, true); err != nil {
			return res, err
		}
	}
	return res, nil
}

// shellSource turns a plain-shell pane into the pane its last run was in.
func shellSource(p *Pane) *Pane {
	last := p.Trail.Last()
	if last == nil || last.Commander {
		return &Pane{ID: p.ID, CWD: p.CWD}
	}
	q := *p
	q.Agent = last.Agent
	q.Dead = false
	return &q
}

// recordSource stores the discovered session in the run's trail entry so that
// other panes never claim it (for a resumed run, the session it actually
// wrote to, whether the CLI appended or forked).
func recordSource(t Trail, ref session.Ref) Trail {
	out := append(Trail{}, t...)
	if l := out.Last(); l != nil && l.Agent == ref.Agent {
		if l.Resumed {
			// The session actually written to (a fork has a new id).
			l.File, l.SessionID = ref.Path, ref.ID
			return out
		}
		if l.File == "" {
			l.File = ref.Path
		}
		if l.SessionID == "" {
			l.SessionID = ref.ID
		}
	}
	return out
}

// respawn replaces the pane's process with run l and updates its options.
// fallback (a spec file) becomes @imux_fallback in the same exec, so a run
// that dies at once cannot race it; "" clears it. The run gets the pane's
// environment (D84).
func (w *WS) respawn(ctx context.Context, p *Pane, l Launch, trail Trail, fallback string) error {
	l.Env = p.Env
	spec, te, err := w.Spec(l)
	if err != nil {
		return err
	}
	specPath, err := writeSpec(spec)
	if err != nil {
		return err
	}
	trail = trail.Push(te, w.Now())
	cmds := []engine.Cmd{append(engine.Cmd{"respawn-pane", "-k", "-t", p.ID, "-c", l.CWD}, w.execCmd(specPath)...)}
	cmds = append(cmds, optCmds(p.ID, te, trail, l.CWD, w.runLabel(te))...)
	// A "No agents" pane that gets an agent is an agent's pane.
	cmds = append(cmds, engine.Cmd{"set-option", "-p", "-u", "-t", p.ID, sidebar.OptRole})
	if fallback != "" {
		cmds = append(cmds, engine.Cmd{"set-option", "-p", "-t", p.ID, OptFallback, fallback})
	} else {
		cmds = append(cmds, engine.Cmd{"set-option", "-p", "-u", "-t", p.ID, OptFallback})
	}
	if _, err := w.T.Run(ctx, cmds...); err != nil {
		os.Remove(specPath)
		return err
	}
	return nil
}

// notifySwitch shows the result on the client (and the one-time
// cross-provider notice on the first switch).
func (w *WS) notifySwitch(ctx context.Context, client, pane string, r *SwitchResult) {
	w.RefreshSidebars(ctx)
	var msg string
	switch {
	case r.Resumed && r.Delta:
		msg = i18n.T("switch.resumed_delta", session.ShortName(r.To), clean.Thousands(r.Runes))
	case r.Resumed:
		msg = i18n.T("switch.resumed", session.ShortName(r.To))
	case r.Fresh:
		msg = i18n.T("switch.fresh", session.ShortName(r.To))
	default:
		msg = i18n.T("switch.done", session.ShortName(r.To), clean.Thousands(r.Runes))
	}
	switch {
	case r.Reconstructed:
		msg += " · " + i18n.T("switch.reconstructed")
	case len(r.Warnings) > 0:
		msg += " · " + i18n.T("switch.warnings", len(r.Warnings))
	}
	if r.Handoff != "" && !w.State().Notices["cross_provider_ack"] {
		msg += " · " + i18n.T("notice.cross_provider", session.DisplayName(r.From), session.DisplayName(r.To))
		_ = state.Update(func(s *state.State) error { s.SetNotice("cross_provider_ack"); return nil })
	}
	w.Message(ctx, client, pane, msg)
}

// Message shows msg on client (or the client the engine picks for pane's session).
func (w *WS) Message(ctx context.Context, client, pane, msg string) {
	c := engine.Cmd{"display-message"}
	if client != "" {
		c = append(c, "-c", client)
	}
	if pane != "" {
		c = append(c, "-t", pane)
	}
	_, err := w.T.Run(ctx, append(c, engine.EscapeMessage(msg)))
	if err != nil && client != "" {
		// The client may have gone; let the engine pick one.
		_, _ = w.T.Run(ctx, engine.Cmd{"display-message", "-t", pane, engine.EscapeMessage(msg)})
	}
}

// SwitchError formats a failed switch for display-message.
func SwitchError(to session.AgentID, err error) string {
	if errors.Is(err, ErrBusy) {
		return i18n.T("switch.busy")
	}
	var ni *NotInstalledError
	if errors.As(err, &ni) {
		return err.Error()
	}
	var old *OldCodexError
	if errors.As(err, &old) {
		return err.Error()
	}
	return i18n.T("switch.failed", session.ShortName(to), err.Error())
}

// firstMessage is what the new agent receives for a saved handoff: a short
// message pointing to its file (handoff.deliver = "file", §8.2b), or the
// document itself ("inline").
func (w *WS) firstMessage(doc, path string, from, to session.AgentID, limit, delta bool) string {
	if w.Cfg.Handoff.Deliver == "inline" || path == "" {
		return doc
	}
	return handoff.Message{From: from, To: to, At: w.Now(), Path: path, Limit: limit, Delta: delta}.Text()
}
