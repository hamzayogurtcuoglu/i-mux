package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
	"github.com/hamzayogurtcuoglu/i-mux/internal/commander"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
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
		Name:   "__commander",
		Args:   "[--pane P] [--client C]",
		Hidden: true,
		Run:    runCommanderBar,
	})
	register(&command{
		Name:   "__commander-mcp",
		Args:   "--plan FILE [--client C]",
		Hidden: true,
		Run:    runCommanderMCP,
	})
}

// commanderRows is the bar's height: the agents stay in sight above it.
const commanderRows = "12"

// runCommander opens the Commander's bar (D220) over the bottom of the
// client's window.
func runCommander(e *Env, args []string) error {
	fs := newFlags(e, "commander")
	paneF := fs.String("pane", "", "the pane it was opened from")
	clientF := fs.String("client", "", "the client to open it on")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	if err := paths.EnsureDir(commander.Dir()); err != nil {
		return err
	}
	c := engine.Cmd{"display-popup"}
	if *clientF != "" {
		c = append(c, "-c", *clientF)
	}
	// -y is the popup's bottom line, kept on screen: a large one is the
	// window's bottom.
	c = append(c, "-E", "-w", "100%", "-h", commanderRows, "-x", "0", "-y", "9999", "-d", engine.EscapeFormat(commander.Dir()))
	prog := []string{"__commander"}
	if *paneF != "" {
		prog = append(prog, "--pane", *paneF)
	}
	if *clientF != "" {
		prog = append(prog, "--client", *clientF)
	}
	return w.T.Spawn(append(c, engine.Program(append([]string{w.Self}, prog...)...)...))
}

// runCommanderBar is the bar itself, in the popup.
func runCommanderBar(e *Env, args []string) error {
	fs := newFlags(e, "__commander")
	_ = fs.String("pane", "", "the pane it was opened from")
	clientF := fs.String("client", "", "the client it shows on")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	w, cfg, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	k := newCommanderBackend(w, cfg, *clientF)
	bin := w.Bin(session.Claude)
	missing := ""
	if !bin.Installed {
		missing = i18n.T("commander.no_claude")
	}
	return commander.Run(commander.Options{
		In: os.Stdin, Out: os.Stdout, Doer: k,
		Who: func(ctx context.Context) map[string]string {
			out := map[string]string{}
			as, _ := k.Agents(ctx)
			for _, a := range as {
				out[a.Pane] = a.Who()
			}
			return out
		},
		Desktop: desktop.Open,
		Command: func(ctx context.Context, r commander.RunArgs) (*exec.Cmd, error) {
			return commanderCmd(ctx, w, cfg, bin, *clientF, r)
		},
		Unmark:  k.Unmark,
		Session: commander.LastSession(time.Now()),
		Missing: missing,
	})
}

// commanderCmd is one request's Claude, locked to the commander's tools
// (commander.Argv), in the Commander's folder, away from any pane.
func commanderCmd(ctx context.Context, w *workspace.WS, cfg *config.Config, bin agent.Resolved, client string, r commander.RunArgs) (*exec.Cmd, error) {
	conf, err := commander.MCPConfig(w.Self, r.Plan, client, r.Gate)
	if err != nil {
		return nil, err
	}
	file := commander.MCPFile(r.Plan)
	if err := paths.WriteFile(file, conf); err != nil {
		return nil, err
	}
	prompt := commander.Prompt
	if r.Gate != "" {
		prompt = commander.ComputerPrompt // D221
	}
	argv := commander.Argv(commander.Spec{
		Bin: binPath(bin, session.Claude), Model: cfg.Commander.Model, MCPConfig: file, Resume: r.Resume, SessionID: r.Session, Prompt: prompt,
	})
	argv = sysx.Command(argv[0], argv[1:]...) // an npm shim's program (§7.9)
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	c.Dir, c.Env = commander.Dir(), autoEnv(bin.PathEnv)
	sysx.KillGroupOnCancel(c)
	c.WaitDelay = 2 * time.Second
	return c, nil
}

// runCommanderMCP is the commander's tools as an MCP server on stdin and
// stdout (D220): Claude starts it for one request, with its plan file.
func runCommanderMCP(e *Env, args []string) error {
	fs := newFlags(e, "__commander-mcp")
	planF := fs.String("plan", "", "the request's plan file")
	gateF := fs.String("gate", "", "Computer mode's gate folder (D221)")
	clientF := fs.String("client", "", "the client show_agent shows on")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	if !commander.IsPlanFile(*planF) {
		return &UsageError{Msg: "--plan: not a plan file of the Commander"}
	}
	if *gateF != "" && !commander.IsGateDir(*gateF) {
		return &UsageError{Msg: "--gate: not a gate folder of the Commander"}
	}
	w, cfg, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	k := newCommanderBackend(w, cfg, *clientF)
	defer k.marks.Wait() // the tints go before it ends
	s := &commander.Server{Backend: k, Plan: *planF, Gate: *gateF}
	return s.Serve(context.Background(), version.Version, e.Stdin, e.Stdout)
}

// commanderBackend is the commander's tools and steps on the agent bus.
type commanderBackend struct {
	w      *workspace.WS
	b      *bus.Bus
	cfg    *config.Config
	client string
	marks  sync.WaitGroup

	mu     sync.Mutex
	cached []commander.Agent
	at     time.Time
}

func newCommanderBackend(w *workspace.WS, cfg *config.Config, client string) *commanderBackend {
	return &commanderBackend{w: w, b: bus.New(w), cfg: cfg, client: client}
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
	out, err := k.w.T.Run(ctx, engine.Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{" + workspace.OptHook + "}\t#{@imux_env}\t#{@imux_name}"})
	if err != nil {
		return nil, err
	}
	extra := map[string][]string{}
	for _, r := range engine.Rows(out, 4) {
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
			hook, a.Env, a.Name = r[1], r[2], r[3]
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
	var cmds []engine.Cmd
	if k.client != "" {
		cmds = append(cmds, engine.Cmd{"switch-client", "-c", k.client, "-t", pane})
	}
	cmds = append(cmds, engine.Cmd{"select-window", "-t", pane}, engine.Cmd{"select-pane", "-t", pane})
	_, err := k.w.T.Run(ctx, cmds...)
	return err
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

// Unmark takes every agent's tint away (a run stopped while one was on).
func (k *commanderBackend) Unmark(ctx context.Context) {
	ps, err := k.w.Panes(ctx)
	if err != nil {
		return
	}
	for _, p := range ps {
		if p.Agent != "" {
			unmark(ctx, k.w, p.ID)
		}
	}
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
	np, err := k.w.NewWindow(ctx, p.ID, id, p.CWD, env, false)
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
	_, err := k.w.ApplyEnv(ctx, sources.New(k.cfg), pane, env, k.client)
	if errors.Is(err, workspace.ErrEnvBusy) {
		if p, perr := k.w.Pane(ctx, pane); perr == nil {
			return errors.New(i18n.T("env.busy", p.Command))
		}
	}
	return err
}
