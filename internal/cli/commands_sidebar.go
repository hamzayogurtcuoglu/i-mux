package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/folders"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/picker"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/usage"
	"github.com/hamzayogurtcuoglu/i-mux/internal/watch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:    "sidebar",
		Args:    "[on|off|toggle] [--pane %N]",
		Summary: "cmd.sidebar",
		Run:     runSidebarToggle,
	})
	register(&command{
		Name:    "__sidebar",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runSidebar,
	})
	register(&command{
		Name:    "__empty",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runEmpty,
	})
	register(&command{
		Name:    "__sidebar-refresh",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runSidebarRefresh,
	})
	register(&command{
		Name:    "__pane-moved",
		Args:    "<old window> [<pane>]",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runPaneMoved,
	})
}

// runPaneMoved is the engine's pane-moved hook (D141): a pane was dragged out
// of the window @N; a tab left with only its sidebar closes, as when its
// last agent closes; the pane, moved into a new tab of its own (dropped on
// the tab bar, D152), gives that tab its sidebar; and the sidebars redraw.
func runPaneMoved(e *Env, args []string) error {
	ctx := context.Background()
	t := engine.New(paths.EngineConf())
	old := ""
	if len(args) > 0 && strings.HasPrefix(args[0], "@") {
		old = args[0]
		if out, err := t.Run(ctx, engine.Cmd{"list-panes", "-t", old, "-F", "#{@imux_role}"}); err == nil && OnlySidebars(out) {
			_, _ = t.Run(ctx, engine.Cmd{"kill-window", "-t", old})
		}
	}
	if len(args) > 1 && strings.HasPrefix(args[1], "%") && old != "" {
		movedToNewTab(ctx, e, t, old, args[1])
	}
	sidebar.RefreshAll(ctx, t)
	return nil
}

// movedToNewTab gives pane, moved out of window old, its tab's sidebar when
// it is alone in a window of its own: a tab the engine made for it, as it
// was dropped on the tab bar outside the tabs (D152). An editor alone there
// makes it an Editor tab first (D143), so its sidebar does not take it for
// a tab whose agents are gone. A pane moved within its window, or into a
// tab with other panes, gets nothing: a hidden sidebar stays hidden.
func movedToNewTab(ctx context.Context, e *Env, t *engine.Client, old, pane string) {
	out, err := t.Run(ctx, engine.Cmd{"list-panes", "-t", pane, "-F", "#{pane_id}\t#{@imux_role}\t#{window_id}"})
	rows := engine.Rows(out, 3)
	if err != nil || len(rows) != 1 || rows[0][0] != pane || rows[0][2] == old || rows[0][1] == sidebar.RoleSidebar {
		return
	}
	if rows[0][1] == editpane.RoleEditor {
		_, _ = t.Run(ctx,
			engine.Cmd{"set-option", "-w", "-t", pane, editpane.OptEditorTab, "1"},
			engine.Cmd{"set-option", "-w", "-t", pane, editpane.OptEditor, pane})
	}
	w, _, err := newWorkspace(e, false)
	if err != nil || !w.Cfg.Workspace.Sidebar {
		return
	}
	_, _ = w.AddSidebar(ctx, pane)
}

// OnlySidebars reports whether the roles of a window's panes, one a line,
// are its sidebars' alone: no agent, terminal or editor is left in it.
func OnlySidebars(roles string) bool {
	n := 0
	for _, r := range strings.Split(strings.TrimSuffix(roles, "\n"), "\n") {
		if r != sidebar.RoleSidebar {
			return false
		}
		n++
	}
	return n > 0
}

// runSidebar is the sidebar process in its pane (§9.3 "Sidebar").
func runSidebar(e *Env, args []string) error {
	pane := engine.PaneOfEnv()
	if pane == "" {
		return &UsageError{Msg: i18n.T("cli.no_pane")}
	}
	cfg, err := loadConfig(e)
	if err != nil {
		return err
	}
	self, err := workspace.Self()
	if err != nil {
		return err
	}
	src := &sidebar.Source{T: engine.New(paths.EngineConf()), Cfg: cfg, CfgPath: paths.Config(), Now: time.Now}
	return sidebar.Run(context.Background(), sidebar.Options{
		Source: src, Self: self, Pane: pane, Width: cfg.Workspace.SidebarWidth, In: os.Stdin, Out: os.Stdout,
		// This sidebar is what brings the watcher back when it died with the
		// server living on (D86): waking a running one would only poll it.
		EnsureWatch: func() {
			if running, _ := watch.Status(); !running {
				_ = watch.Ensure(self)
			}
		},
	})
}

// runEmpty is the "No agents" pane of a project whose last agent closed
// (§9.3 "A project without agents").
func runEmpty(e *Env, args []string) error {
	pane := engine.PaneOfEnv()
	if pane == "" {
		return &UsageError{Msg: i18n.T("cli.no_pane")}
	}
	cfg, err := loadConfig(e)
	if err != nil {
		return err
	}
	self, err := workspace.Self()
	if err != nil {
		return err
	}
	t := engine.New(paths.EngineConf())
	ctx := context.Background()
	dir := ""
	if out, err := t.Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{?@imux_cwd,#{@imux_cwd},#{session_path}}"}); err == nil {
		dir = strings.TrimSpace(out)
	}
	st, _ := state.Read()
	if st == nil {
		st = &state.State{}
	}
	bins := agent.ResolveAll(cfg, st)
	var agents []sidebar.AgentRow
	for _, a := range agent.Ordered(cfg) {
		agents = append(agents, sidebar.AgentRow{ID: a.ID, Name: a.Short, Key: a.Key, Installed: bins[a.ID].Installed})
	}
	return sidebar.RunEmpty(ctx, sidebar.EmptyOptions{
		T: t, Self: self, Pane: pane, Project: filepath.Base(dir), Agents: agents, In: os.Stdin, Out: os.Stdout,
	})
}

// runSidebarRefresh signals every sidebar to redraw (engine hooks).
func runSidebarRefresh(e *Env, args []string) error {
	sidebar.RefreshAll(context.Background(), engine.New(paths.EngineConf()))
	return nil
}

// runSidebarToggle shows or hides the sidebar of the pane's window.
func runSidebarToggle(e *Env, args []string) error {
	fs := newFlags(e, "sidebar")
	paneF := fs.String("pane", "", "a pane of the window (default: this pane)")
	clientF := fs.String("client", "", "client for the message")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	mode := "toggle"
	if len(pos) == 1 {
		mode = pos[0]
	}
	if len(pos) > 1 || (mode != "on" && mode != "off" && mode != "toggle") {
		return &UsageError{Msg: i18n.T("cli.usage", "sidebar [on|off|toggle]")}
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
	shown, err := w.ToggleSidebar(ctx, pane, mode)
	if err != nil {
		w.Message(ctx, *clientF, pane, err.Error())
		return err
	}
	msg := i18n.T("sidebar.toggled_off")
	if shown {
		msg = i18n.T("sidebar.toggled_on")
	}
	if *clientF != "" {
		w.Message(ctx, *clientF, pane, msg)
	}
	return nil
}

func init() {
	register(&command{
		Name:    "rename",
		Args:    "<name> [--pane %N]",
		Summary: "cmd.rename",
		Run:     runRename,
	})
	register(&command{
		Name:    "close",
		Args:    "[--session S | --pane %N] [--client C]",
		Summary: "cmd.close",
		Run:     runClose,
	})
	register(&command{
		Name:   "__close-tab",
		Args:   "--pane %N [--client C]",
		Hidden: true,
		Run:    runCloseTab,
	})
	register(&command{
		Name:   "__close-pane",
		Args:   "--pane %N [--client C]",
		Hidden: true,
		Run:    runClosePane,
	})
	register(&command{
		Name:   "__statusline",
		Args:   "claude",
		Hidden: true,
		Run:    runStatusline,
	})
	register(&command{
		Name:   "__open-picker",
		Args:   "[--client C]",
		Hidden: true,
		Run:    runOpenPicker,
	})
	register(&command{
		Name:    "tab",
		Args:    "<agent|shell> [--pane %N] [--client C] [--behind]",
		Summary: "cmd.tab",
		Run:     runTab,
	})
	register(&command{
		Name:    "open",
		Args:    "[<folder>] [-d] [--client C]",
		Summary: "cmd.open",
		Run:     runOpen,
	})
}

// runRename names a pane ("" clears the name); the sidebar and the pane
// border show it.
func runRename(e *Env, args []string) error {
	fs := newFlags(e, "rename")
	paneF := fs.String("pane", "", "pane to name (default: this pane)")
	clientF := fs.String("client", "", "client for the message")
	fromOpt := fs.Bool("from-option", false, "take the pane and the name from the rename prompt's options")
	slotF := fs.String("slot", "", "the prompt's own options (D124)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(strings.Join(pos, " "))
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	if *fromOpt {
		// The prompt left both in global options (sidebar.RenamePrompt).
		slot := promptSlot(*slotF)
		out, _ := w.T.Run(ctx,
			engine.Cmd{"show-options", "-gqv", slot.Name(sidebar.OptRenamePane)},
			engine.Cmd{"show-options", "-gqv", slot.Name(sidebar.OptRename)})
		_, _ = w.T.Run(ctx,
			engine.Cmd{"set-option", "-gu", slot.Name(sidebar.OptRenamePane)},
			engine.Cmd{"set-option", "-gu", slot.Name(sidebar.OptRename)})
		lines := strings.SplitN(out, "\n", 3)
		if len(lines) < 2 || strings.TrimSpace(lines[0]) == "" {
			return errors.New("rename: no pane in " + sidebar.OptRenamePane)
		}
		*paneF, name = strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1])
	}
	pane, err := targetPane(*paneF)
	if err != nil {
		return err
	}
	p, err := w.PaneTarget(ctx, pane)
	if err != nil {
		return err
	}
	asked := name
	if name, err = w.SetName(ctx, p.ID, name); err != nil {
		return err
	}
	// The agent's name is its conversation's in History too; a name taken
	// away leaves the conversation's (names.go).
	f := sources.New(w.Cfg)
	if name != "" {
		w.RememberNames(ctx, f, func(q *workspace.Pane) bool { return q.ID == p.ID })
	} else if r, ok := w.CurrentConversation(ctx, f, p); ok {
		_ = w.NameConversation(ctx, f, r.Key(), "")
	}
	w.RefreshSidebars(ctx)
	if *clientF != "" {
		msg := i18n.T("rename.done", name)
		if !strings.EqualFold(name, asked) {
			msg = i18n.T("rename.taken", asked, name) // D149
		}
		w.Message(ctx, *clientF, p.ID, msg)
	}
	return nil
}

// runTab opens a new tab (engine window) in the pane's project with an agent,
// right after the pane's tab, and shows it (§9.3 "Tabs").
func runTab(e *Env, args []string) error {
	fs := newFlags(e, "tab")
	paneF := fs.String("pane", "", "a pane of the project (default: this pane)")
	clientF := fs.String("client", "", "client for messages")
	envF := fs.String("env", "", "start it with this environment (imux env ls)")
	commanderF := fs.Bool("commander", false, "open it as the Commander (claude only)")
	behindF := fs.Bool("behind", false, "open it behind the current tab, which stays shown (the phone's +)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "tab <agent|shell> [--env <name>]")}
	}
	env := *envF
	if err := checkEnvName(env); err != nil {
		return err
	}
	var id session.AgentID
	shell := pos[0] == workspace.ShellAgent
	if !shell {
		if id, err = parseAgentFlag("agent", pos[0]); err != nil {
			return err
		}
	}
	if *commanderF && !workspace.CanCommand(id) {
		return &UsageError{Msg: i18n.T("cli.usage", "tab claude [--env <name>] --commander")}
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
	if err := checkEnv(env); err != nil {
		w.Message(ctx, *clientF, p.ID, err.Error())
		return err
	}
	if shell {
		np, err := w.NewShellWindow(ctx, p.ID, p.CWD, env, *behindF)
		if err != nil {
			w.Message(ctx, *clientF, p.ID, err.Error())
			return err
		}
		fmt.Fprintln(e.Stdout, np)
		return nil
	}
	if !w.Installed(id) {
		err := &workspace.NotInstalledError{Agent: id}
		w.Message(ctx, *clientF, p.ID, err.Error())
		return err
	}
	var np string
	if *commanderF {
		np, err = w.NewCommanderWindow(ctx, p, id, env, *behindF)
	} else {
		np, err = w.NewWindow(ctx, p.ID, id, p.CWD, env, *behindF)
	}
	if err != nil {
		w.Message(ctx, *clientF, p.ID, err.Error())
		return err
	}
	fmt.Fprintln(e.Stdout, np)
	return nil
}

// runOpen opens a folder as a project (its own session, with the default
// agent and a sidebar) and switches the client to it. --from-option takes
// the folder from @imux_open, where the sidebar's prompt put it (the answer
// never goes through a shell).
func runOpen(e *Env, args []string) error {
	fs := newFlags(e, "open")
	clientF := fs.String("client", "", "client to switch to the project")
	fromOpt := fs.Bool("from-option", false, "read the folder from the @imux_open option")
	detach := fs.Bool("d", false, "open the project but do not show it")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	dir := strings.Join(pos, " ")
	if *fromOpt {
		out, _ := w.T.Run(ctx, engine.Cmd{"show-options", "-gqv", "@imux_open"})
		_, _ = w.T.Run(ctx, engine.Cmd{"set-option", "-gu", "@imux_open"})
		dir = strings.TrimSpace(out)
	}
	if dir == "" && !*fromOpt && isTerminal(os.Stdin) {
		// No folder given: pick one.
		c, ok, err := pickFolder(ctx, w, "")
		if err != nil || !ok {
			return err
		}
		return openChoice(ctx, w, c, *clientF)
	}
	if dir == "" {
		return &UsageError{Msg: i18n.T("cli.usage", "open <folder>")}
	}
	if *detach {
		return openDetached(ctx, w, dir, e)
	}
	return openFolder(ctx, w, dir, *clientF)
}

// runClose closes a project: its session, after moving the clients that
// show it to another project (§9.3 "Open and close projects").
func runClose(e *Env, args []string) error {
	fs := newFlags(e, "close")
	sessionF := fs.String("session", "", "the project's session (default: this pane's, or this folder's)")
	paneF := fs.String("pane", "", "a pane of the project")
	clientF := fs.String("client", "", "client for messages")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	s := *sessionF
	if s == "" {
		pane := *paneF
		if pane == "" {
			pane = engine.PaneOfEnv()
		}
		if pane != "" {
			out, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{session_name}"})
			if err != nil {
				return err
			}
			s = strings.TrimSpace(out)
		} else {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			s = workspace.SessionName(cwd)
		}
	}
	pi, err := w.Project(ctx, s)
	if err != nil {
		return err
	}
	if err := w.CloseProject(ctx, s); err != nil {
		if *clientF != "" {
			w.Message(ctx, *clientF, "", err.Error())
		}
		return err
	}
	if *clientF != "" {
		w.Message(ctx, *clientF, "", i18n.T("close.done", pi.Name))
	} else {
		fmt.Fprintln(e.Stderr, i18n.T("close.done", pi.Name))
	}
	return nil
}

// runCloseTab closes the tab of --pane (the × of the tab bar, confirmed).
func runCloseTab(e *Env, args []string) error {
	fs := newFlags(e, "__close-tab")
	paneF := fs.String("pane", "", "a pane of the tab")
	clientF := fs.String("client", "", "client for messages")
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
	if err := w.CloseTab(ctx, p); err != nil {
		w.Message(ctx, *clientF, "", err.Error())
		return err
	}
	return nil
}

// runClosePane closes the agent of --pane (the agent menu, confirmed).
func runClosePane(e *Env, args []string) error {
	fs := newFlags(e, "__close-pane")
	paneF := fs.String("pane", "", "the agent's pane")
	clientF := fs.String("client", "", "client for messages")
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
	if err := w.CloseAgent(ctx, &workspace.Pane{ID: pane}); err != nil {
		w.Message(ctx, *clientF, "", err.Error())
		return err
	}
	return nil
}

// StatuslineTimeout bounds the user's own status-line command.
var StatuslineTimeout = 3 * time.Second

// runStatusline is Claude Code's status line when imux starts it (D25): it
// records the plan percentages in Claude's input, then prints the user's own
// status line (run with the same input) or a short usage line. The user's
// line is also kept when it shows a budget (D139).
func runStatusline(e *Env, args []string) error {
	in, _ := io.ReadAll(io.LimitReader(e.Stdin, 1<<20))
	t := now()
	snap, dir := usage.ParseClaudeStatusline(in, t)
	file := paths.ClaudeUsageOf(statuslineEnv()) // the pane's account (D214)
	if cmd := usage.UserStatusLine(paths.UserHome(), dir); cmd != "" {
		ctx, cancel := context.WithTimeout(context.Background(), StatuslineTimeout)
		defer cancel()
		argv := sysx.UserShell(cmd) // as Claude runs it: sh, or Git Bash or PowerShell (§7.9)
		c := exec.CommandContext(ctx, argv[0], argv[1:]...)
		out := &headBuffer{max: 16 << 10}
		c.Stdin, c.Stdout, c.Stderr = bytes.NewReader(in), io.MultiWriter(e.Stdout, out), io.Discard
		c.WaitDelay = time.Second // a child that keeps the output open does not hold Claude
		if dir != "" {
			c.Dir = dir
		}
		_ = c.Run()
		_ = usage.Record(file, snap, usage.BudgetLine(out.Bytes()), t)
		return nil
	}
	_ = usage.Record(file, snap, "", t)
	if snap != nil {
		var parts []string
		if w := snap.FiveHour; w != nil {
			parts = append(parts, i18n.T("statusline.five_hour", int(w.UsedPercent+0.5)))
		}
		if w := snap.Weekly; w != nil {
			parts = append(parts, i18n.T("statusline.weekly", int(w.UsedPercent+0.5)))
		}
		if w := snap.Spend; w != nil {
			parts = append(parts, i18n.T("statusline.spend", int(w.UsedPercent+0.5)))
		}
		fmt.Fprintln(e.Stdout, strings.Join(parts, " · "))
	}
	return nil
}

// statuslineEnv is the environment of the Claude that runs the status line
// (D214): IMUX_ENV, which i-mux sets at launch, else (a Claude started
// before i-mux set it) its pane's @imux_env; "" for none. A name that is
// not an environment's is none.
func statuslineEnv() string {
	env, ok := os.LookupEnv(workspace.EnvVar)
	if !ok {
		if pane := engine.PaneOfEnv(); pane != "" && machine.ValidPane(pane) {
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			out, err := engine.New(paths.EngineConf()).Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{@imux_env}"})
			if err == nil {
				env = strings.TrimSpace(out)
			}
		}
	}
	if !envfile.ValidName(env) {
		return ""
	}
	return env
}

// headBuffer keeps the first max bytes written to it.
type headBuffer struct {
	bytes.Buffer
	max int
}

func (b *headBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// runOpenPicker is the folder picker in a popup (the sidebar's + and o):
// the chosen folder opens as a project on the client.
func runOpenPicker(e *Env, args []string) error {
	fs := newFlags(e, "__open-picker")
	clientF := fs.String("client", "", "client to switch to the project")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	c, ok, err := pickFolder(ctx, w, "")
	if err != nil || !ok {
		return err
	}
	return openChoice(ctx, w, c, *clientF)
}

// pickFolder runs the folder picker on this terminal: the restore row,
// open and recent projects (with their saved tabs), then git folders; the
// git scan runs while the list is shown (§9.3).
func pickFolder(ctx context.Context, w *workspace.WS, here string) (folders.Cand, bool, error) {
	home := paths.UserHome()
	t := now()
	openSet := map[string]bool{}
	var openC []folders.Cand
	if out, err := w.T.Run(ctx, engine.Cmd{"list-sessions", "-F", "#{session_path}"}); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if l = strings.TrimSpace(l); l != "" && l != home && !openSet[l] {
				openSet[l] = true
				openC = append(openC, folders.Cand{Path: l, Kind: folders.KindOpen})
			}
		}
	}
	snaps := workspace.LoadSnapshots()
	type rec struct {
		c  folders.Cand
		at int64
	}
	var recs []rec
	for _, p := range snaps.Projects {
		if openSet[p.Dir] || p.Dir == home {
			continue
		}
		d := ageText(t, time.Unix(p.At, 0))
		if p.Agents() > 0 {
			d = projectSummary(p) + " · " + d
		}
		recs = append(recs, rec{folders.Cand{Path: p.Dir, Kind: folders.KindRecent, Detail: d}, p.At})
	}
	if st, _ := state.Read(); st != nil {
		for _, r := range st.Recent {
			if !openSet[r.Path] && r.Path != home && snaps.Find(r.Path) == nil {
				recs = append(recs, rec{folders.Cand{Path: r.Path, Kind: folders.KindRecent, Detail: ageText(t, time.Unix(r.At, 0))}, r.At})
			}
		}
	}
	sort.SliceStable(recs, func(i, j int) bool { return recs[i].at > recs[j].at })
	recentC := make([]folders.Cand, len(recs))
	for i, r := range recs {
		recentC[i] = r.c
	}
	var restore *folders.Cand
	if n := len(snaps.Interrupted(w.ServerID(ctx), openSet)); n > 0 {
		restore = &folders.Cand{Kind: folders.KindRestore, Label: i18n.T("folders.restore"), Detail: i18n.T("folders.restore_n", n)}
	}
	asGit := func(ps []string) []folders.Cand {
		out := make([]folders.Cand, len(ps))
		for i, p := range ps {
			out[i] = folders.Cand{Path: p, Kind: folders.KindGit}
		}
		return out
	}
	cached, fresh := folders.Cached(paths.FoldersCache(), t)
	var more chan []folders.Cand
	if !fresh {
		more = make(chan []folders.Cand, 1)
		go func() {
			repos := folders.Scan(home, folders.ScanOptions{})
			_ = folders.Store(paths.FoldersCache(), repos, now())
			more <- folders.MergeCands(openC, recentC, asGit(repos))
		}()
	}
	return picker.Run(picker.Options{
		In: os.Stdin, Out: os.Stdout, Home: home, Restore: restore, Here: here,
		Cands: folders.MergeCands(openC, recentC, asGit(cached)), More: more,
	})
}

// projectSummary is "3 tabs · 4 agents".
func projectSummary(p workspace.ProjectSnap) string {
	plural := func(n int, one, many string) string {
		if n == 1 {
			return i18n.T(one)
		}
		return i18n.T(many, n)
	}
	return p.Summary(func(n int) string { return plural(n, "folders.tab", "folders.tabs") },
		func(n int) string { return plural(n, "folders.agent", "folders.agents") })
}

// ageText is how long ago t was: "<1m", "9m", "2h", "3d".
func ageText(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "<1m"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	}
	return strconv.Itoa(int(d/(24*time.Hour))) + "d"
}

// openChoice opens what the picker returned: a folder, or every project of
// the last session.
func openChoice(ctx context.Context, w *workspace.WS, c folders.Cand, client string) error {
	if c.Kind != folders.KindRestore {
		return openFolder(ctx, w, c.Path, client)
	}
	open := map[string]bool{}
	if out, err := w.T.Run(ctx, engine.Cmd{"list-sessions", "-F", "#{session_path}"}); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			open[strings.TrimSpace(l)] = true
		}
	}
	snaps := workspace.LoadSnapshots()
	f := sources.New(w.Cfg)
	if err := w.EnsureConf(ctx); err != nil {
		return err
	}
	first := ""
	for _, p := range snaps.Interrupted(w.ServerID(ctx), open) {
		res, err := w.Restore(ctx, f, &p)
		if err != nil {
			continue
		}
		if first == "" {
			first = res.Session
		}
	}
	if first == "" {
		return errors.New(i18n.T("folders.restore_failed"))
	}
	return showSession(ctx, w, first, client)
}

// openFolder opens dir as a project (its session, with the default agent
// and a sidebar) and shows it: on client, in this engine client, or by
// attaching this terminal.
func openFolder(ctx context.Context, w *workspace.WS, dir, client string) error {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		dir = filepath.Join(paths.UserHome(), strings.TrimPrefix(dir, "~"))
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		msg := i18n.T("open.missing", paths.Shorten(dir))
		if client != "" {
			w.Message(ctx, client, "", msg)
		}
		return errors.New(msg)
	}
	if err := w.EnsureConf(ctx); err != nil {
		return err
	}
	res, err := w.Start(ctx, "", dir)
	if err != nil {
		if client != "" {
			w.Message(ctx, client, "", err.Error())
		}
		return err
	}
	if client != "" {
		w.Message(ctx, client, "", i18n.T("open.opened", paths.Shorten(dir)))
	}
	return showSession(ctx, w, res.Session, client)
}

// openDetached opens dir as a project without showing it (imux open -d).
func openDetached(ctx context.Context, w *workspace.WS, dir string, e *Env) error {
	if dir == "~" || strings.HasPrefix(dir, "~/") { // a folder typed for a machine reaches no shell
		dir = filepath.Join(paths.UserHome(), strings.TrimPrefix(dir, "~"))
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errors.New(i18n.T("open.missing", paths.Shorten(dir)))
	}
	if err := w.EnsureConf(ctx); err != nil {
		return err
	}
	res, err := w.Start(ctx, "", dir)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.Stdout, res.Session)
	return nil
}

// showSession shows session s: on client, in this engine client, or by
// attaching this terminal.
func showSession(ctx context.Context, w *workspace.WS, s, client string) error {
	var err error
	switch {
	case client != "":
		_, err = w.T.Run(ctx, engine.Cmd{"switch-client", "-c", client, "-t", "=" + s})
		return err
	case engine.SocketOfEnv() != "":
		_, err = w.T.Run(ctx, engine.Cmd{"switch-client", "-t", "=" + s})
		return err
	}
	return attachExec(w, s)
}
