package workspace

import (
	"context"
	"errors"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/handoff"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
)

// ForkKind is how an agent forks a conversation (D154).
type ForkKind int

const (
	// ForkSummary starts a new conversation of the same CLI seeded with
	// i-mux's handoff of the source: the CLI has no fork of its own.
	ForkSummary ForkKind = iota
	// ForkArgs starts the CLI with its fork_args (claude --fork-session,
	// codex fork).
	ForkArgs
	// ForkCommand resumes the source and types the CLI's fork_command
	// (Copilot's /fork).
	ForkCommand
)

// ForkKindOf is how agent id forks, from its config.
func (w *WS) ForkKindOf(id session.AgentID) ForkKind {
	ac := w.Cfg.Agent(string(id))
	switch {
	case len(ac.ForkArgs) > 0:
		return ForkArgs
	case ac.ForkCommand != "" && len(ac.ResumeArgs) > 0:
		return ForkCommand
	}
	return ForkSummary
}

// The places a fork opens (PlaceMenu's).
const (
	PlaceRight = "right"
	PlaceLeft  = "left"
	PlaceDown  = "down"
	PlaceUp    = "up"
	PlaceTab   = "tab"
)

// ValidPlace reports whether place is one of the places a fork opens.
func ValidPlace(place string) bool {
	switch place {
	case PlaceRight, PlaceLeft, PlaceDown, PlaceUp, PlaceTab:
		return true
	}
	return false
}

// ErrNothingToFork is returned when the pane has no conversation yet.
var ErrNothingToFork = errors.New("nothing to fork")

// ForkReq asks for a fork of pane Pane's conversation, or of From (a
// conversation picked in History), opened at Place beside Pane or in a new
// tab.
type ForkReq struct {
	Pane   string
	From   *session.Ref
	Place  string // PlaceRight (default), PlaceLeft, PlaceDown, PlaceUp, PlaceTab
	Client string
}

// ForkResult says what Fork did.
type ForkResult struct {
	Pane  string // the fork's pane
	Agent session.AgentID
	Kind  ForkKind
	Name  string // the fork pane's name
}

// Fork opens a second conversation of the source's CLI that starts from the
// source (D154): the CLI's own fork where it has one, else a summary. The
// source pane is not touched.
func (w *WS) Fork(ctx context.Context, f *sources.Finder, req ForkReq) (*ForkResult, error) {
	if req.Place == "" {
		req.Place = PlaceRight
	}
	if !ValidPlace(req.Place) {
		return nil, errors.New("fork: unknown place " + req.Place)
	}
	p, err := w.Pane(ctx, req.Pane)
	if err != nil {
		return nil, err
	}
	var ref session.Ref
	env := ""
	if req.From != nil {
		ref = *req.From
	} else {
		if p.IsCommander() {
			return nil, ErrCommanderFork
		}
		if p.Agent == "" || p.Dead {
			return nil, ErrNothingToFork
		}
		r, ok := w.CurrentConversation(ctx, f, p)
		if !ok || r.ID == "" {
			return nil, ErrNothingToFork
		}
		ref, env = r, p.Env
	}
	if !w.Installed(ref.Agent) {
		return nil, &NotInstalledError{Agent: ref.Agent}
	}
	cwd := p.CWD
	if ref.CWD != "" {
		cwd = ref.CWD
	}
	if isCommanderRun(Launch{Agent: ref.Agent, CWD: cwd}) {
		return nil, ErrCommanderFork
	}
	kind := w.ForkKindOf(ref.Agent)
	l := Launch{Agent: ref.Agent, CWD: cwd, Env: env, ForkOf: ref.Key()}
	switch kind {
	case ForkArgs:
		l.ResumeID, l.Fork = ref.ID, true
	case ForkCommand:
		l.ResumeID = ref.ID
	default:
		built, err := w.BuildHandoff(ctx, f, HandoffReq{Pane: p, To: ref.Agent, From: &ref})
		if err != nil {
			return nil, err
		}
		path, err := handoff.Save(built.Doc.Text, built.From, ref.Agent, w.Now())
		if err != nil {
			return nil, err
		}
		l.Prompt, l.Handoff = w.firstMessage(built.Doc.Text, path, built.From, ref.Agent, false, false), path
	}

	var np string
	var te TrailEntry
	if req.Place == PlaceTab {
		win, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", p.ID, "#{window_id}"})
		if err != nil {
			return nil, err
		}
		np, te, err = w.launchNewEntry(ctx, l, "", func(cmd []string) engine.Cmd {
			return append(newWindowCmd(strings.TrimSpace(win), cwd, false), cmd...)
		})
		if err != nil {
			return nil, err
		}
		w.maybeSidebar(ctx, np)
	} else {
		horizontal := req.Place == PlaceRight || req.Place == PlaceLeft
		before := req.Place == PlaceLeft || req.Place == PlaceUp
		np, te, err = w.launchNewEntry(ctx, l, "", func(cmd []string) engine.Cmd {
			return append(splitCmd(p.ID, cwd, horizontal, before), cmd...)
		})
		if err != nil {
			return nil, err
		}
	}
	res := &ForkResult{Pane: np, Agent: ref.Agent, Kind: kind}

	// Named after the source, so the two are told apart (D149 makes it
	// unique in the project).
	base := w.NameOf(ref.Key())
	if req.From == nil && p.Name != "" {
		base = p.Name
	}
	if base == "" {
		base = session.ShortName(ref.Agent)
	}
	res.Name, _ = w.SetName(ctx, np, base+" "+ForkMark)
	if te.SessionID != "" {
		// The fork's id is known (claude --session-id): History marks it at
		// once; others' when it is found (RememberNames).
		w.rememberFork(session.Ref{Agent: ref.Agent, ID: te.SessionID}.Key(), ref.Key())
	}
	w.RefreshSidebars(ctx)

	switch {
	case kind == ForkCommand:
		// The CLI forks from inside: its command once it has resumed the
		// source and its screen is still, typed as the user would.
		if err := w.WaitStable(ctx, np); err != nil {
			return res, err
		}
		cmd := w.Cfg.Agent(string(ref.Agent)).ForkCommand
		if _, err := w.T.Run(ctx, engine.Cmd{"send-keys", "-t", np, "-l", cmd}, engine.Cmd{"send-keys", "-t", np, "Enter"}); err != nil {
			return res, err
		}
	case kind == ForkSummary && w.pasteMode(l):
		if err := w.WaitStable(ctx, np); err != nil {
			return res, err
		}
		if err := w.Paste(ctx, np, l.Prompt, true); err != nil {
			return res, err
		}
	}
	return res, nil
}

// ForkMark marks forks: in their names and in History.
const ForkMark = "⑂"

// ForkMessage is what the client is told after a fork.
func ForkMessage(r *ForkResult) string {
	name := session.ShortName(r.Agent)
	if r.Kind == ForkSummary {
		return i18n.T("fork.done_summary", name)
	}
	return i18n.T("fork.done", name)
}

// ForkError formats a failed fork for display-message.
func ForkError(id session.AgentID, err error) string {
	if errors.Is(err, ErrNothingToFork) {
		return i18n.T("fork.nothing")
	}
	if errors.Is(err, ErrCommanderFork) {
		return i18n.T("commander.no_fork")
	}
	var ni *NotInstalledError
	if errors.As(err, &ni) {
		return err.Error()
	}
	return i18n.T("fork.failed", session.ShortName(id), err.Error())
}

// rememberFork records that conversation key is a fork of src (History's ⑂).
func (w *WS) rememberFork(key, src string) {
	if key == src || w.State().Forks[key] == src {
		return
	}
	_ = state.Update(func(s *state.State) error { s.SetFork(key, src); return nil })
	w.st = nil // read again
}

// ForkOf is the conversation key was forked from ("" when it is not a fork).
func (w *WS) ForkOf(key string) string { return w.State().Forks[key] }

// ForkItemName is the menu item that forks agent id's conversation: "⑂
// Fork…", or "⑂ Fork (summary)…" when its CLI has no fork of its own.
func (w *WS) ForkItemName(id session.AgentID) string {
	if w.ForkKindOf(id) == ForkSummary {
		return i18n.T("fork.item_summary")
	}
	return i18n.T("fork.item")
}

// ForkMenu asks where the fork of pane p's conversation (or of from, a
// conversation picked in History: "agent:id") opens: beside p on any side,
// or in a new tab (D154).
func (w *WS) ForkMenu(p *Pane, client, from string) *Menu {
	id := p.Agent
	if a, _, ok := strings.Cut(from, ":"); ok {
		id = session.AgentID(a)
	}
	title := i18n.T("fork.title", session.ShortName(id))
	if w.ForkKindOf(id) == ForkSummary {
		title = i18n.T("fork.title_summary", session.ShortName(id))
	}
	fork := func(place string) string {
		args := []string{"fork", "--place", place}
		if from != "" {
			args = append(args, "--from-session", from)
		}
		return w.ui(append(args, uiTarget(p.ID, client)...)...)
	}
	return &Menu{Title: title, Items: []MenuItem{
		{Name: i18n.T("place.right"), Key: "r", Cmd: fork(PlaceRight)},
		{Name: i18n.T("place.left"), Key: "l", Cmd: fork(PlaceLeft)},
		{Name: i18n.T("place.down"), Key: "d", Cmd: fork(PlaceDown)},
		{Name: i18n.T("place.up"), Key: "u", Cmd: fork(PlaceUp)},
		Separator(),
		{Name: i18n.T("place.tab"), Key: "t", Cmd: fork(PlaceTab)},
	}}
}

// forkItem is the ⑂ Fork… item of pane p's menus, or false when p runs no
// agent (a shell, an agent that exited).
func (w *WS) forkItem(p *Pane, client string) (MenuItem, bool) {
	if p.Agent == "" || p.Dead || p.IsCommander() || !w.Installed(p.Agent) {
		return MenuItem{}, false
	}
	return MenuItem{
		Name: w.ForkItemName(p.Agent), Key: "f",
		Cmd: w.ui(append([]string{"__menu", "--fork"}, uiTarget(p.ID, client)...)...),
	}, true
}
