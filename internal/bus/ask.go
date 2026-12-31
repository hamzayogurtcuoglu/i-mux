package bus

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

// Agents ask each other (D122): a question or a task goes to another live
// agent as the bus delivers a message, and its reply is read from its own
// session file, after the request.

// Kinds of request.
const (
	KindAsk  = "ask"
	KindTask = "task"
)

// Statuses of a reply.
const (
	StatusDone       = "done"
	StatusPending    = "pending"          // not answered yet
	StatusPermission = "needs_permission" // the target waits for its user
	StatusRefused    = "refused"          // the user refused it
	StatusTimeout    = "timeout"
)

// Pane options the requests use: the watcher's state (sidebar.OptState)
// and a task chain's depth.
const (
	optState     = "@imux_state"
	OptTaskDepth = "@imux_task_depth"
)

// MaxTaskDepth is how deep a task chain may go: a task's target may give a
// task once more, no further.
const MaxTaskDepth = 2

// MaxReply is the most of a reply returned.
const MaxReply = 30000

// Errors of a request.
var (
	ErrNotAgent  = errors.New("the target runs no agent")
	ErrCrossOff  = errors.New("requests to another project are off")
	ErrChain     = errors.New("task chain too deep")
	ErrEmptyText = errors.New("empty request")
)

// AskReq is one question or task.
type AskReq struct {
	From      string          // the asking pane (from the environment); "" outside i-mux
	FromAgent session.AgentID // its agent ($IMUX_AGENT)
	Target    string
	Text      string
	Kind      string // KindAsk or KindTask
}

// Request is a request on its way: queued until the target is idle, then
// waiting for the user across projects, then sent and waiting for the
// reply.
type Request struct {
	ID      string
	Kind    string
	Pane    string
	Address string
	Agent   session.AgentID
	CWD     string

	b       *Bus
	finder  *sources.Finder
	text    string // as typed into the target
	stage   string // queued, confirm, sent, final
	confirm bool   // the user must deliver it first
	from    SendReq
	parked  string // the parked file while the user decides
	depth   int    // the target's task depth once a task is sent
	sent    time.Time

	lastHash uint64
	changed  time.Time
	final    *Reply
}

// Reply is what came back, or how far it got.
type Reply struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Target  string `json:"target"`
	Pane    string `json:"pane"`
	Text    string `json:"reply,omitempty"`
	Diff    string `json:"diff_stat,omitempty"` // a task's git diff --stat
	Note    string `json:"note,omitempty"`
	Partial bool   `json:"partial,omitempty"` // read from the screen: no session file
}

// Ask checks a request and queues it (D122): the bus's guards, the target
// an agent and not the caller, a task chain at most MaxTaskDepth deep, and
// across projects `bus.cross_project`. Wait moves it on.
func (b *Bus) Ask(ctx context.Context, req AskReq) (*Request, error) {
	cfg := b.W.Cfg.Bus
	if !cfg.Enabled {
		return nil, fmt.Errorf("%w: %s", ErrDisabled, i18n.T("bus.disabled"))
	}
	if strings.TrimSpace(req.Text) == "" {
		return nil, ErrEmptyText
	}
	if n := len(req.Text); n > cfg.MaxMessageBytes {
		return nil, fmt.Errorf("%w: %s", ErrTooLarge, i18n.T("bus.too_large", n, cfg.MaxMessageBytes))
	}
	if req.Kind != KindTask {
		req.Kind = KindAsk
	}
	p, err := b.Resolve(ctx, req.Target, req.From)
	if err != nil {
		return nil, err
	}
	if p.ID == req.From {
		return nil, fmt.Errorf("%w: %s", ErrSelf, i18n.T("bus.self"))
	}
	if err := b.commanders(ctx, p, req.From, req.FromAgent); err != nil {
		return nil, err
	}
	if p.Agent == "" {
		return nil, fmt.Errorf("%w: %s", ErrNotAgent, req.Target)
	}
	depth := 0
	callerSession, callerProject := "", ""
	projects := b.projects(ctx)
	if req.From != "" {
		if all, err := b.W.Panes(ctx); err == nil {
			for _, c := range all {
				if c.ID == req.From {
					callerSession, callerProject = c.Session, projects.of(c.Session)
				}
			}
		}
		depth = b.taskDepth(ctx, req.From)
	}
	if req.Kind == KindTask && depth >= MaxTaskDepth {
		return nil, fmt.Errorf("%w: %s", ErrChain, i18n.T("ask.chain", MaxTaskDepth))
	}
	cross := callerSession != "" && callerSession != p.Session
	if cross && cfg.CrossProject == "off" {
		return nil, fmt.Errorf("%w: %s", ErrCrossOff, i18n.T("ask.cross_off"))
	}
	if err := b.takeRate(req.From); err != nil {
		return nil, err
	}
	var id [4]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	r := &Request{
		ID: hex.EncodeToString(id[:]), Kind: req.Kind, Pane: p.ID, Address: Address(projects.of(p.Session), p),
		Agent: p.Agent, CWD: p.CWD, b: b, finder: sources.New(b.W.Cfg), stage: "queued",
		confirm: cross && cfg.CrossProject == "ask" || cfg.Confirm,
		from:    SendReq{From: req.From, FromAgent: req.FromAgent, Target: p.ID},
		depth:   depth + 1,
	}
	if r.Address == "" {
		r.Address = p.ID
	}
	who := callerProject
	if who == "" {
		who = req.From
	}
	intro := i18n.T("ask.intro_ask", r.ID)
	if req.Kind == KindTask {
		intro = i18n.T("ask.intro_task", r.ID)
	}
	r.text = Prefix(req.FromAgent, who) + intro + " " + req.Text
	return r, nil
}

// taskDepth is a pane's task depth (0 when it is no task's target).
func (b *Bus) taskDepth(ctx context.Context, pane string) int {
	out, err := b.W.T.Run(ctx, engine.Cmd{"show-options", "-pqv", "-t", pane, OptTaskDepth})
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n
}

// Wait moves the request on until it is answered, refused or until (a
// zero until: one step). The reply's Status says where it stands.
func (r *Request) Wait(ctx context.Context, until time.Time) *Reply {
	for {
		if rep := r.step(ctx); rep != nil {
			return rep
		}
		if !until.IsZero() && !r.b.W.Now().Before(until) || ctx.Err() != nil {
			return r.reply(StatusPending, "", r.pendingNote())
		}
		if until.IsZero() {
			return r.reply(StatusPending, "", r.pendingNote())
		}
		r.b.Sleep(time.Second)
	}
}

func (r *Request) pendingNote() string {
	switch r.stage {
	case "queued":
		return i18n.T("ask.note_queued")
	case "confirm":
		return i18n.T("ask.note_confirm")
	}
	return i18n.T("ask.note_working")
}

// Cancel ends a request that is not answered (a timeout): a task's depth
// goes, a parked message too.
func (r *Request) Cancel(ctx context.Context) {
	if r.parked != "" {
		_ = os.Remove(r.parked)
		_ = os.Remove(r.parked + ".ask")
		_ = os.Remove(r.parked + ".result")
	}
	if r.Kind == KindTask && !r.sent.IsZero() {
		_, _ = r.b.W.T.Run(ctx, engine.Cmd{"set-option", "-p", "-u", "-t", r.Pane, OptTaskDepth})
	}
	r.stage = "final"
}

func (r *Request) reply(status, text, note string) *Reply {
	if len(text) > MaxReply {
		text = text[:MaxReply] + "\n…"
	}
	return &Reply{ID: r.ID, Status: status, Target: r.Address, Pane: r.Pane, Text: text, Note: note}
}

// look is the target's screen hash, state and whether it ended.
func (r *Request) look(ctx context.Context) (hash uint64, state string, dead bool, err error) {
	out, err := r.b.W.T.Run(ctx,
		engine.Cmd{"display-message", "-p", "-t", r.Pane, "#{" + optState + "}\t#{pane_dead}"},
		engine.DelimCmd("screen"), engine.Cmd{"capture-pane", "-p", "-J", "-t", r.Pane})
	if err != nil {
		return 0, "", false, err
	}
	head, _, _ := strings.Cut(out, "\n")
	f := strings.Split(head, "\t")
	if len(f) == 2 {
		state, dead = f[0], f[1] == "1"
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(engine.Sections(out)["screen"]))
	return h.Sum64(), state, dead, nil
}

// idle reports whether the target's screen has not changed for
// bus.idle_after and it is not working.
func (r *Request) idle(hash uint64, state string) bool {
	now := r.b.W.Now()
	if hash != r.lastHash || r.changed.IsZero() {
		r.lastHash, r.changed = hash, now
	}
	return state != "working" && now.Sub(r.changed) >= r.b.W.Cfg.Bus.IdleAfter.Duration
}

// step moves the request on once; a reply when it is final.
func (r *Request) step(ctx context.Context) *Reply {
	if r.final != nil {
		return r.final
	}
	hash, state, dead, err := r.look(ctx)
	if err != nil || dead {
		return r.finish(ctx, r.reply(StatusRefused, "", i18n.T("ask.gone")))
	}
	switch r.stage {
	case "queued":
		if !r.idle(hash, state) {
			return nil
		}
		if r.confirm {
			file, err := r.b.confirm(ctx, r.paneObj(ctx), r.from, r.text)
			if err != nil {
				return r.finish(ctx, r.reply(StatusRefused, "", err.Error()))
			}
			r.parked, r.stage = file, "confirm"
			_ = os.WriteFile(file+".ask", nil, 0o600) // Deliver says what the user chose
			return nil
		}
		if err := r.send(ctx); err != nil {
			return r.finish(ctx, r.reply(StatusRefused, "", err.Error()))
		}
	case "confirm":
		res, err := os.ReadFile(r.parked + ".result")
		if err != nil {
			if _, serr := os.Stat(r.parked); serr != nil { // gone with no answer
				return r.finish(ctx, r.reply(StatusRefused, "", i18n.T("ask.refused")))
			}
			return nil
		}
		_ = os.Remove(r.parked + ".result")
		if !strings.HasPrefix(string(res), "delivered") {
			return r.finish(ctx, r.reply(StatusRefused, "", i18n.T("ask.refused")))
		}
		r.markSent(ctx)
	case "sent":
		idle := r.idle(hash, state)
		text, found := r.answer(ctx)
		switch {
		case state == "blocked":
			// Not final: the user may answer it, and the reply come later.
			return r.reply(StatusPermission, text, i18n.T("ask.permission"))
		case !idle || r.b.W.Now().Sub(r.sent) < r.b.W.Cfg.Bus.IdleAfter.Duration:
			return nil
		case found && text != "":
			return r.finish(ctx, r.done(ctx, text, false))
		case !found:
			// No session file to read (or not this request in it): the screen.
			if r.b.W.Now().Sub(r.sent) < 3*r.b.W.Cfg.Bus.IdleAfter.Duration {
				return nil
			}
			screen, _ := r.b.W.T.Run(ctx, engine.Cmd{"capture-pane", "-p", "-J", "-S", "-200", "-t", r.Pane})
			return r.finish(ctx, r.done(ctx, LastLines(StripANSI(screen), 80), true))
		}
	}
	return nil
}

func (r *Request) paneObj(ctx context.Context) *workspace.Pane {
	if p, err := r.b.W.PaneTarget(ctx, r.Pane); err == nil {
		return p
	}
	return &workspace.Pane{ID: r.Pane, Agent: r.Agent}
}

// send types the request into the target.
func (r *Request) send(ctx context.Context) error {
	if err := r.b.W.Paste(ctx, r.Pane, r.text, true); err != nil {
		return err
	}
	r.markSent(ctx)
	return nil
}

func (r *Request) markSent(ctx context.Context) {
	r.sent, r.stage = r.b.W.Now(), "sent"
	r.changed = time.Time{}
	if r.Kind == KindTask {
		_, _ = r.b.W.T.Run(ctx, engine.Cmd{"set-option", "-p", "-t", r.Pane, OptTaskDepth, strconv.Itoa(r.depth)})
	}
}

func (r *Request) finish(ctx context.Context, rep *Reply) *Reply {
	if r.Kind == KindTask && !r.sent.IsZero() {
		_, _ = r.b.W.T.Run(ctx, engine.Cmd{"set-option", "-p", "-u", "-t", r.Pane, OptTaskDepth})
	}
	r.final, r.stage = rep, "final"
	return rep
}

// done is the final reply: a task's with its project's diff stat.
func (r *Request) done(ctx context.Context, text string, partial bool) *Reply {
	rep := r.reply(StatusDone, strings.TrimSpace(text), "")
	rep.Partial = partial
	if r.Kind == KindTask && r.CWD != "" {
		rep.Diff = diffStat(ctx, r.CWD)
	}
	return rep
}

// answer is the target's last assistant text after this request in its
// session file; found is false when the request is not in it (yet).
func (r *Request) answer(ctx context.Context) (string, bool) {
	ps, err := r.b.W.Panes(ctx)
	if err != nil {
		return "", false
	}
	var p *workspace.Pane
	for _, x := range ps {
		if x.ID == r.Pane {
			p = x
		}
	}
	if p == nil {
		return "", false
	}
	ref, err := r.b.W.Discover(ctx, r.finder, p, ps)
	if err != nil {
		return "", false
	}
	s, err := r.finder.Load(ctx, ref, time.Time{})
	if err != nil {
		return "", false
	}
	return AnswerAfter(s, r.ID)
}

// AnswerAfter is the last assistant text after the user entry that holds
// the request's id; found is false when no entry holds it.
func AnswerAfter(s *session.Session, id string) (string, bool) {
	at := -1
	for i, e := range s.Entries {
		if e.Role == session.RoleUser && strings.Contains(e.Text, id) {
			at = i
		}
	}
	if at < 0 {
		return "", false
	}
	text := ""
	for _, e := range s.Entries[at+1:] {
		if e.Role == session.RoleAssistant && e.Kind == session.KindMessage && strings.TrimSpace(e.Text) != "" {
			text = e.Text
		}
	}
	return text, true
}

// diffStat is `git diff --stat` of dir against HEAD, "" outside a repository.
// It takes no lock: the agent may be committing (D250).
func diffStat(ctx context.Context, dir string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := gitops.Output(ctx, dir, "diff", "--stat", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
