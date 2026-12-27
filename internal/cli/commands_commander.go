package cli

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/approve"
	"github.com/hamzayogurtcuoglu/i-mux/internal/askbox"
	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
	"github.com/hamzayogurtcuoglu/i-mux/internal/commander"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/quickpick"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
	"github.com/hamzayogurtcuoglu/i-mux/internal/watch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:    "commander",
		Args:    "[--pane P] [--client C]",
		Summary: "cmd.commander",
		Run:     runCommander,
	})
	register(&command{
		Name:   "__commander-auto",
		Args:   "on|off --pane P [--client C]",
		Hidden: true,
		Run:    runCommanderAuto,
	})
	register(&command{
		Name:   "__commander-watch",
		Args:   "off --pane P [--client C]",
		Hidden: true,
		Run:    runCommanderWatch,
	})
	register(&command{
		Name:   "__commander-mcp",
		Hidden: true,
		Run:    runCommanderMCP,
	})
	register(&command{
		Name:   "__commander-ask",
		Args:   "ID",
		Hidden: true,
		Run:    runCommanderAsk,
	})
}

// runCommander goes to the open Commander (D224), or asks where it opens:
// the place menu, its 🎙️ row on.
func runCommander(e *Env, args []string) error {
	fs := newFlags(e, "commander")
	paneF := fs.String("pane", "", "the pane it was opened from")
	clientF := fs.String("client", "", "the client to show it on")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	pane, err := targetPane(*paneF)
	if err != nil {
		return err
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	p, err := w.PaneTarget(ctx, pane)
	if err != nil {
		return err
	}
	client := *clientF
	if client == "" {
		client = w.ClientFor(ctx, p)
	}
	open, err := w.OpenCommander(ctx, p)
	if err != nil {
		return err
	}
	if open != nil {
		return w.GoTo(ctx, open.ID, client)
	}
	m := w.CommanderMenu(p, client, "")
	if m == nil {
		err := errors.New(i18n.T("commander.no_cli"))
		w.Message(ctx, client, p.ID, err.Error())
		return err
	}
	return w.Show(ctx, m, client, p.ID)
}

// runCommanderAuto turns a Commander's Auto on or off (D225): its menu's
// row, for a CLI without modes of its own.
func runCommanderAuto(e *Env, args []string) error {
	fs := newFlags(e, "__commander-auto")
	paneF := fs.String("pane", "", "the Commander's pane")
	clientF := fs.String("client", "", "the client to show messages on")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || pos[0] != "on" && pos[0] != "off" {
		return &UsageError{Msg: i18n.T("cli.usage", "__commander-auto on|off --pane P")}
	}
	pane, err := targetPane(*paneF)
	if err != nil {
		return err
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	p, err := w.PaneTarget(ctx, pane)
	if err != nil {
		return err
	}
	if err := w.SetCommanderAuto(ctx, p, pos[0] == "on"); err != nil {
		w.Message(ctx, *clientF, p.ID, err.Error())
		return err
	}
	return nil
}

// runCommanderWatch ends a Commander's watch (D227): its menu's row. Its
// server sees the mark gone.
func runCommanderWatch(e *Env, args []string) error {
	fs := newFlags(e, "__commander-watch")
	paneF := fs.String("pane", "", "the Commander's pane")
	clientF := fs.String("client", "", "the client to show messages on")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || pos[0] != "off" {
		return &UsageError{Msg: i18n.T("cli.usage", "__commander-watch off --pane P")}
	}
	pane, err := targetPane(*paneF)
	if err != nil {
		return err
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	p, err := w.PaneTarget(ctx, pane)
	if err == nil {
		err = w.SetCommanderWatch(ctx, p, "")
	}
	if err != nil {
		w.Message(ctx, *clientF, pane, err.Error())
	}
	return err
}

// How a computer step is paced: the time Esc has to stop one nobody was
// asked about, what the window gets to react, and to come to the front.
const (
	commanderPause  = 1500 * time.Millisecond
	commanderSettle = 500 * time.Millisecond
	commanderFront  = 2 * time.Second
	// A watched window is looked at this often, and a step waits this long
	// for the user's hands to rest (D227).
	commanderLook  = 5 * time.Second
	commanderHands = 2 * time.Minute
)

// runCommanderMCP is the Commander's tools as an MCP server on stdin and
// stdout: its CLI starts it, in its pane.
func runCommanderMCP(e *Env, args []string) error {
	fs := newFlags(e, "__commander-mcp")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	pane := engine.PaneOfEnv()
	if pane == "" {
		return errors.New("__commander-mcp runs in the Commander's pane")
	}
	// An engine client started from inside a pane shows no popup on another
	// client: from here on this process is not in one.
	_ = os.Unsetenv(engine.EnvSocket)
	_ = os.Unsetenv(engine.EnvPane)
	w, cfg, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	k := newCommanderBackend(w, cfg, pane)
	defer k.marks.Wait() // the tints go before it ends
	s := &commander.Server{
		Backend: k, User: k, Pane: pane, Open: desktop.Open,
		Pause: commanderPause, Settle: commanderSettle, FrontWait: commanderFront,
		Waker: k, Look: commanderLook, HandsWait: commanderHands,
	}
	if os.Getenv("IMUX_DESKTOP_FAKE") != "" { // the tests'
		s.Look = time.Second
	}
	return s.Serve(context.Background(), version.Version, e.Stdin, e.Stdout)
}

// Ask shows q in a box on the client that shows the Commander and on the
// phones that may answer (D229), and waits for the first answer.
func (k *commanderBackend) Ask(ctx context.Context, q commander.Question) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, commander.AskWait)
	defer cancel()
	k.away.Store(false)
	p, err := k.w.Pane(ctx, k.pane)
	if err != nil {
		return -1, err
	}
	phones := phone.DefaultStore()
	if k.w.ClientFor(ctx, p) == "" && !phones.CanAnswer() {
		return -1, commander.ErrNobody
	}
	q.Pane, q.At = k.pane, time.Now()
	id, err := askbox.Save(q)
	if err != nil {
		return -1, err
	}
	defer func() { // a box still open closes
		askbox.Discard(id)
		quickpick.Discard(id)
	}()
	w, h := commander.BoxSize(q)
	for {
		client := k.w.ClientFor(ctx, p)
		var err error
		if client != "" {
			err = k.w.PopupWait(ctx, client, p.ID, w, h, commander.AskWait, "__commander-ask", id)
		}
		if r, ok := askbox.Answered(id); ok {
			if r.From != "" {
				k.away.Store(true)
				k.w.Message(context.WithoutCancel(ctx), client, p.ID, i18n.T("commander.answered_on", r.From))
			}
			return r.N, nil
		}
		if ctx.Err() != nil {
			return -1, nil // cancelled, or nobody answered
		}
		_, shown := quickpick.Chosen(id)
		gone := k.w.ClientFor(ctx, p) == ""
		switch {
		case gone && !phones.CanAnswer():
			return -1, commander.ErrNobody
		case gone: // the terminal closed, not the box: the phone's turn
			quickpick.Discard(id)
		case shown:
			return -1, nil // the box was closed
		case err != nil:
			return -1, err
		}
		// Another popup is over the client: one does not open over it.
		wait := time.Second
		if gone {
			wait = 300 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return -1, nil
		case <-time.After(wait):
		}
	}
}

// Away reports whether the last answer came from the phone.
func (k *commanderBackend) Away() bool { return k.away.Load() }

// runCommanderAsk is the box of one question, in its popup.
func runCommanderAsk(e *Env, args []string) error {
	fs := newFlags(e, "__commander-ask")
	rest, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return &UsageError{Msg: "__commander-ask takes a question's id"}
	}
	if _, _, err := newWorkspace(e, false); err != nil { // the language and the theme
		return err
	}
	return commander.RunBox(rest[0], os.Stdin, os.Stdout)
}

// Mode is who approves the call that runs now. Claude Code asks, but in its
// auto mode: its mode is what the Commander's hook wrote for this call. The
// other CLIs do not ask, so i-mux does until the user turns Auto on (D225).
func (k *commanderBackend) Mode(ctx context.Context) commander.Mode {
	p, err := k.w.Pane(ctx, k.pane)
	if err != nil || !p.AsksItself() {
		if err == nil && k.w.CommanderAuto(ctx, k.pane) {
			return commander.ModeAuto
		}
		return commander.ModeAsk
	}
	switch k.w.TakeCommanderMode(ctx, k.pane) {
	case "default", "manual", "acceptEdits", "plan":
		return commander.ModeAsked
	case "auto":
		return commander.ModeAuto
	}
	return commander.ModeUnknown
}

// GoAuto turns the Commander's Auto on.
func (k *commanderBackend) GoAuto(ctx context.Context) error {
	p, err := k.w.Pane(ctx, k.pane)
	if err != nil {
		return err
	}
	return k.w.SetCommanderAuto(ctx, p, true)
}

// commanderBackend is the commander's tools and steps on the agent bus.
type commanderBackend struct {
	w     *workspace.WS
	b     *bus.Bus
	cfg   *config.Config
	pane  string // the Commander's
	marks sync.WaitGroup
	away  atomic.Bool // the last answer came from the phone (D229)

	mu     sync.Mutex
	cached []commander.Agent
	at     time.Time

	restMu sync.Mutex
	rest   string // the pane's cursor column since its last turn ended, "" while it works
}

// Ready reports whether a line can be typed into the Commander's pane: it
// rests, asks nothing, and the cursor is where its last turn left it, so
// the user has no half-typed line there.
func (k *commanderBackend) Ready(ctx context.Context) bool {
	k.restMu.Lock()
	defer k.restMu.Unlock()
	k.forget()
	as, err := k.Agents(ctx)
	i := slices.IndexFunc(as, func(a commander.Agent) bool { return a.Pane == k.pane })
	if err != nil || i < 0 || as[i].State != commander.StateIdle || as[i].Limit != "" || k.Asking(ctx, k.pane) {
		k.rest = ""
		return false
	}
	col, err := k.w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", k.pane, "c#{cursor_x}"})
	if err != nil {
		return false
	}
	if k.rest == "" { // the turn just ended: the next look tells
		k.rest = strings.TrimSpace(col)
		return false
	}
	return strings.TrimSpace(col) == k.rest
}

// Wake types text into the Commander's own pane.
func (k *commanderBackend) Wake(ctx context.Context, text string) error {
	k.restMu.Lock()
	k.rest = ""
	k.restMu.Unlock()
	return k.w.Paste(ctx, k.pane, text, true)
}

func (k *commanderBackend) SetWatch(ctx context.Context, name string) error {
	p, err := k.w.Pane(ctx, k.pane)
	if err != nil {
		return err
	}
	return k.w.SetCommanderWatch(ctx, p, name)
}

func (k *commanderBackend) Watching(ctx context.Context) bool {
	name, err := k.w.CommanderWatch(ctx, k.pane)
	return err != nil || name != "" // an engine that does not answer is no end
}

func newCommanderBackend(w *workspace.WS, cfg *config.Config, pane string) *commanderBackend {
	return &commanderBackend{w: w, b: bus.New(w), cfg: cfg, pane: pane}
}

// Agents are the live agents (no shells, sidebars or editors), with their
// hooks' state, environment and limit; read again after 2 s.
func (k *commanderBackend) Agents(ctx context.Context) ([]commander.Agent, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.cached != nil && time.Since(k.at) < 2*time.Second {
		return k.cached, nil
	}
	infos, err := k.b.Panes(ctx)
	if err != nil {
		return nil, err
	}
	out, err := k.w.T.Run(ctx, engine.Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{" + workspace.OptHook + "}\t#{@imux_env}\t#{@imux_name}\t#{" + sidebar.OptCommander + "}"})
	if err != nil {
		return nil, err
	}
	extra := map[string][]string{}
	for _, r := range engine.Rows(out, 5) {
		extra[r[0]] = r
	}
	st, _ := state.Read()
	now := k.w.Now()
	var as []commander.Agent
	for _, in := range infos {
		if in.Agent == "" {
			continue
		}
		a := commander.Agent{Pane: in.Pane, Project: in.Project, CLI: string(in.Agent), Idle: time.Duration(in.IdleSeconds) * time.Second}
		hook := ""
		if r := extra[in.Pane]; r != nil {
			hook, a.Env, a.Name, a.Commander = r[1], r[2], r[3], strings.TrimSpace(r[4]) == "1"
		}
		a.State = commanderState(in.State, hook)
		if a.State == commander.StateExited {
			continue
		}
		if l := st.ActiveRecord(state.LimitKey(a.CLI, a.Env), now); l != nil {
			a.Limit = l.Text
			if !l.ResetAt.IsZero() {
				a.Limit += " (resets " + l.ResetAt.Local().Format("Jan 2 15:04") + ")"
			}
		}
		as = append(as, a)
	}
	k.cached, k.at = as, time.Now()
	return as, nil
}

// commanderState is an agent's state: its hook's word when it has one
// (D71), else what its screen does.
func commanderState(screen, hook string) string {
	switch {
	case screen == "exited":
		return commander.StateExited
	case hook == "blocked":
		return commander.StateWaiting
	case hook == "working":
		return commander.StateWorking
	case hook == "idle":
		return commander.StateIdle
	case screen == "busy":
		return commander.StateWorking
	}
	return commander.StateIdle
}

func (k *commanderBackend) forget() {
	k.mu.Lock()
	k.cached = nil
	k.mu.Unlock()
}

func (k *commanderBackend) Read(ctx context.Context, pane string, n int) (string, error) {
	return k.b.Read(ctx, pane, n)
}

// Show brings the pane into the client's view.
func (k *commanderBackend) Show(ctx context.Context, pane string) error {
	return k.w.GoTo(ctx, pane, k.client(ctx))
}

// client is the client that shows the Commander, "" none.
func (k *commanderBackend) client(ctx context.Context) string {
	p, err := k.w.Pane(ctx, k.pane)
	if err != nil {
		return ""
	}
	return k.w.ClientFor(ctx, p)
}

// Asking reports whether the pane's screen ends in a question: a prompt
// i-mux knows, or words that ask.
func (k *commanderBackend) Asking(ctx context.Context, pane string) bool {
	screen, err := k.w.T.Run(ctx, engine.Cmd{"capture-pane", "-p", "-J", "-t", pane})
	return err != nil || approve.Find(screen) != nil || watch.Asking(screen)
}

// markFor is how long a pane looked at or acted on stays tinted.
const markFor = 1200 * time.Millisecond

// Mark tints the pane with the theme's selection color for a moment: its
// own window-style, which nothing else sets on a pane.
func (k *commanderBackend) Mark(ctx context.Context, pane string) {
	style := "bg=" + theme.Current().SelectionBg.Engine()
	if _, err := k.w.T.Run(ctx,
		engine.Cmd{"set-option", "-pq", "-t", pane, "window-style", style},
		engine.Cmd{"set-option", "-pq", "-t", pane, "window-active-style", style}); err != nil {
		return
	}
	k.marks.Add(1)
	time.AfterFunc(markFor, func() {
		defer k.marks.Done()
		unmark(context.Background(), k.w, pane)
	})
}

func unmark(ctx context.Context, w *workspace.WS, pane string) {
	_, _ = w.T.Run(ctx,
		engine.Cmd{"set-option", "-pqu", "-t", pane, "window-style"},
		engine.Cmd{"set-option", "-pqu", "-t", pane, "window-active-style"})
}

func (k *commanderBackend) Envs() []string { return envfile.Names() }

func (k *commanderBackend) CLIs() []string {
	var out []string
	for _, a := range agent.Ordered(k.cfg) {
		if k.w.Installed(a.ID) {
			out = append(out, string(a.ID))
		}
	}
	return out
}

// Send types text into the pane and presses Enter: the user approved it
// word for word, so it goes as theirs, without the bus's sender tag.
func (k *commanderBackend) Send(ctx context.Context, pane, text string) error {
	defer k.forget()
	return k.w.Paste(ctx, pane, text, true)
}

func (k *commanderBackend) Keys(ctx context.Context, pane string, keys []string) error {
	defer k.forget()
	cmds := make([]engine.Cmd, 0, len(keys))
	for _, key := range keys {
		n, ok := commander.KeyName(key)
		if !ok {
			return errors.New("key not allowed: " + key)
		}
		cmds = append(cmds, engine.Cmd{"send-keys", "-t", pane, n})
	}
	_, err := k.w.T.Run(ctx, cmds...)
	return err
}

func (k *commanderBackend) NewAgent(ctx context.Context, fromPane, cli, env, text string) error {
	defer k.forget()
	id := session.AgentID(cli)
	if _, ok := agent.Get(id); !ok || !k.w.Installed(id) {
		return &workspace.NotInstalledError{Agent: id}
	}
	if err := checkEnv(env); err != nil {
		return err
	}
	p, err := k.w.Pane(ctx, fromPane)
	if err != nil {
		return err
	}
	np, err := k.w.NewWindow(ctx, p.ID, id, p.CWD, env, true) // behind: the user stays here
	if err != nil {
		return err
	}
	if text == "" {
		return nil
	}
	if err := k.w.WaitStable(ctx, np); err != nil {
		return err
	}
	return k.w.Paste(ctx, np, text, true)
}

func (k *commanderBackend) Close(ctx context.Context, pane string) error {
	defer k.forget()
	p, err := k.w.Pane(ctx, pane)
	if err != nil {
		return err
	}
	return k.w.CloseAgent(ctx, p)
}

func (k *commanderBackend) UseEnv(ctx context.Context, pane, env string) error {
	defer k.forget()
	if err := checkEnv(env); err != nil {
		return err
	}
	_, err := k.w.ApplyEnv(ctx, sources.New(k.cfg), pane, env, k.client(ctx))
	if errors.Is(err, workspace.ErrEnvBusy) {
		if p, perr := k.w.Pane(ctx, pane); perr == nil {
			return errors.New(i18n.T("env.busy", p.Command))
		}
	}
	return err
}
