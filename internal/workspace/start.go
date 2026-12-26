package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/nerdfont"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/termfont"
)

// launchNew starts a run in a new pane created by create (new-session,
// new-window or split-window with -P -F '#{pane_id}'), setting the pane
// options in the same exec so a fast-exiting agent cannot race them. A
// split or a window made without -d is the current pane for the options
// that follow (target ""); new-session -d is not, and imux run inside a
// pane would set them on that pane, so a new session's are given its
// target (sessionTarget).
func (w *WS) launchNew(ctx context.Context, l Launch, target string, create func(cmd []string) engine.Cmd) (string, error) {
	pane, _, err := w.launchNewEntry(ctx, l, target, create)
	return pane, err
}

// launchNewEntry is launchNew that also gives the run's trail entry.
func (w *WS) launchNewEntry(ctx context.Context, l Launch, target string, create func(cmd []string) engine.Cmd) (string, TrailEntry, error) {
	spec, te, err := w.Spec(l)
	if err != nil {
		return "", te, err
	}
	p, err := writeSpec(spec)
	if err != nil {
		return "", te, err
	}
	opts := func(target string) []engine.Cmd {
		cmds := optCmds(target, te, append(append(Trail{}, l.Before...), te), l.CWD, w.runLabel(te))
		if l.Env != "" && envfile.Exists(l.Env) {
			c := engine.Cmd{"set-option", "-p"}
			if target != "" {
				c = append(c, "-t", target)
			}
			cmds = append(cmds, append(c, OptEnv, l.Env))
		}
		return cmds
	}
	if target == afterCreate {
		out, err := w.T.Run(ctx, create(w.execCmd(p)))
		if err != nil {
			os.Remove(p)
			return "", te, err
		}
		pane, err := newPaneID(out)
		if err != nil {
			return "", te, err
		}
		_, err = w.T.Run(ctx, opts(pane)...)
		return pane, te, err
	}
	out, err := w.T.Run(ctx, append([]engine.Cmd{create(w.execCmd(p))}, opts(target)...)...)
	if err != nil {
		os.Remove(p)
		return "", te, err
	}
	pane, err := newPaneID(out)
	return pane, te, err
}

// afterCreate, as launchNew's target, sets the new pane's options by its id
// once create printed it: a tab opened behind (new-window -d) is not the
// current pane, which options without -t would land on (D116).
const afterCreate = "{created}"

// newPaneID is the pane id a create command printed first.
func newPaneID(out string) (string, error) {
	pane := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
	if !strings.HasPrefix(pane, "%") {
		return "", fmt.Errorf("engine: unexpected new pane id %q", pane)
	}
	return pane, nil
}

// sessionTarget is the pane of session name that new-session made: its
// window and pane are the current ones.
func sessionTarget(name string) string { return "=" + name + ":" }

// HasSession reports whether the named session exists.
func (w *WS) HasSession(ctx context.Context, name string) (bool, error) {
	_, err := w.T.Run(ctx, engine.Cmd{"has-session", "-t", "=" + name})
	if err == nil {
		return true, nil
	}
	if errors.Is(err, engine.ErrNoServer) || errors.Is(err, engine.ErrNoSession) {
		return false, nil
	}
	return false, err
}

// StartResult says what Start did.
type StartResult struct {
	Session string
	Pane    string // the new pane ("" when an existing session was found)
	Created bool
}

// Start creates the project's session with agent id in cwd, or finds the
// existing one. The caller attaches afterwards.
func (w *WS) Start(ctx context.Context, id session.AgentID, cwd string) (*StartResult, error) {
	return w.StartEnv(ctx, id, cwd, "")
}

// StartEnv is Start with environment env ("" none) for the agent it starts
// (D101); a session that exists is found as it is.
func (w *WS) StartEnv(ctx context.Context, id session.AgentID, cwd, env string) (*StartResult, error) {
	name := SessionName(cwd)
	ok, err := w.HasSession(ctx, name)
	if err != nil {
		return nil, err
	}
	if ok {
		EnsureWatcher(w)
		_ = state.Update(func(s *state.State) error { s.AddRecent(cwd, w.Now()); return nil })
		return &StartResult{Session: name}, nil
	}
	if id == "" {
		// Opened before: bring its tabs and agents back as they were (D24);
		// with no agent to bring back, it starts as a new project (D75).
		if snap := LoadSnapshots().Find(cwd); snap != nil && w.startsAgent(snap) {
			if res, err := w.Restore(ctx, sources.New(w.Cfg), snap); err == nil {
				_ = state.Update(func(s *state.State) error { s.AddRecent(cwd, w.Now()); return nil })
				return res, nil
			}
		}
		if id, err = w.DefaultAgent(); err != nil {
			return nil, err
		}
	}
	pane, err := w.launchNew(ctx, Launch{Agent: id, CWD: cwd, Env: env}, sessionTarget(name), func(cmd []string) engine.Cmd {
		return append(engine.Cmd{"new-session", "-d", "-s", name, "-c", cwd, "-P", "-F", "#{pane_id}"}, cmd...)
	})
	if err != nil {
		return nil, err
	}
	w.maybeSidebar(ctx, pane)
	EnsureWatcher(w)
	_ = state.Update(func(s *state.State) error { s.AddRecent(cwd, w.Now()); return nil })
	return &StartResult{Session: name, Pane: pane, Created: true}, nil
}

// NewWindow opens a window with agent id next to the caller's pane (imux
// invoked inside the workspace), with environment env ("" none, D101).
func (w *WS) NewWindow(ctx context.Context, fromPane string, id session.AgentID, cwd, env string, behind bool) (string, error) {
	if id == "" {
		var err error
		if id, err = w.DefaultAgent(); err != nil {
			return "", err
		}
	}
	return w.newWindow(ctx, fromPane, Launch{Agent: id, CWD: cwd, Env: env}, behind)
}

// newWindow opens a window with run l next to fromPane's.
func (w *WS) newWindow(ctx context.Context, fromPane string, l Launch, behind bool) (string, error) {
	win, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", fromPane, "#{window_id}"})
	if err != nil {
		return "", err
	}
	target := ""
	if behind {
		target = afterCreate
	}
	pane, err := w.launchNew(ctx, l, target, func(cmd []string) engine.Cmd {
		return append(newWindowCmd(strings.TrimSpace(win), l.CWD, behind), cmd...)
	})
	if err == nil {
		w.maybeSidebar(ctx, pane)
		EnsureWatcher(w) // as Start: a window opened inside the engine revives a dead watcher (D86)
	}
	return pane, err
}

// Split opens a pane with agent id next to pane, in the same directory,
// with environment env ("" none, D101).
func (w *WS) Split(ctx context.Context, pane string, id session.AgentID, cwd string, horizontal, before bool, env string) (string, error) {
	return w.split(ctx, pane, Launch{Agent: id, CWD: cwd, Env: env}, horizontal, before)
}

// split opens run l in a pane next to pane.
func (w *WS) split(ctx context.Context, pane string, l Launch, horizontal, before bool) (string, error) {
	return w.launchNew(ctx, l, "", func(cmd []string) engine.Cmd {
		return append(splitCmd(pane, l.CWD, horizontal, before), cmd...)
	})
}

// splitCmd splits pane: side by side or one above the other, the new pane
// after it (right, below) or before it (left, above).
func splitCmd(pane, cwd string, horizontal, before bool) engine.Cmd {
	c := engine.Cmd{"split-window", "-v"}
	if horizontal {
		c[1] = "-h"
	}
	if before {
		c = append(c, "-b")
	}
	return append(c, "-t", pane, "-c", cwd, "-P", "-F", "#{pane_id}")
}

// SideBySide is the narrowest pane a new agent opens beside rather than
// below: each half keeps 60 columns.
const SideBySide = 120

// StartPrompt opens agent id with prompt as its first message, named name
// (an agent writing a skill, §9.3 "Skills"): beside p (below it when p is
// narrower than SideBySide), or in p's place when p is the project's "No
// agents" pane. It returns the agent's pane.
func (w *WS) StartPrompt(ctx context.Context, p *Pane, id session.AgentID, prompt, name string) (string, error) {
	l := Launch{Agent: id, CWD: p.CWD, Prompt: prompt}
	pane := p.ID
	if p.IsEmpty() {
		if err := w.respawn(ctx, p, l, nil, ""); err != nil {
			return "", err
		}
	} else {
		dir := "-h"
		if out, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", p.ID, "#{pane_width}"}); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(out)); err == nil && n < SideBySide {
				dir = "-v"
			}
		}
		np, err := w.launchNew(ctx, l, "", func(cmd []string) engine.Cmd {
			return append(engine.Cmd{"split-window", dir, "-t", p.ID, "-c", p.CWD, "-P", "-F", "#{pane_id}"}, cmd...)
		})
		if err != nil {
			return "", err
		}
		pane = np
	}
	if name != "" {
		_, _ = w.SetName(ctx, pane, name)
	}
	w.RefreshSidebars(ctx)
	if w.pasteMode(l) {
		if err := w.WaitStable(ctx, pane); err != nil {
			return pane, err
		}
		if err := w.Paste(ctx, pane, prompt, true); err != nil {
			return pane, err
		}
	}
	return pane, nil
}

// SessionInfo is one imux engine session.
type SessionInfo struct {
	Name     string
	Attached int
	Activity int64
	Panes    []*Pane
}

// Sessions lists sessions with their panes, most recently active first. A
// server that is not running yields none.
func (w *WS) Sessions(ctx context.Context) ([]*SessionInfo, error) {
	out, err := w.T.Run(ctx, engine.Cmd{"list-sessions", "-F", "#{session_name}\t#{session_attached}\t#{session_activity}"})
	if errors.Is(err, engine.ErrNoServer) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	byName := map[string]*SessionInfo{}
	var list []*SessionInfo
	for _, r := range engine.Rows(out, 3) {
		s := &SessionInfo{Name: r[0]}
		s.Attached, _ = strconv.Atoi(r[1])
		s.Activity, _ = strconv.ParseInt(r[2], 10, 64)
		byName[s.Name] = s
		list = append(list, s)
	}
	panes, err := w.Panes(ctx)
	if err != nil && !errors.Is(err, engine.ErrNoServer) {
		return nil, err
	}
	for _, p := range panes {
		if p.IsSidebar() || p.IsEmpty() || p.IsEditor() {
			continue // part of the UI, not a pane of the project
		}
		if s := byName[p.Session]; s != nil {
			s.Panes = append(s.Panes, p)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Activity > list[j].Activity })
	return list, nil
}

// consoleTerminal names the Windows console window (conhost) this client
// runs in, with its font ("conhost:<font>"), for the sidebars' icons; ""
// anywhere else. When `imux font install` made a Nerd Font the console's
// (the registry) but this window opened with another one (a shortcut's own
// font wins over the registry), the window switches to it.
func consoleTerminal() string {
	face, ok := sysx.ConsoleFont()
	if !ok {
		return ""
	}
	if !termfont.IsNerdName(face) && nerdfont.WindowsConsole != nil {
		if want := nerdfont.WindowsConsole.Font(); termfont.IsNerdName(want) && sysx.SetConsoleFont(want) {
			face = want
		}
	}
	return termfont.Conhost + face
}

// AttachArgv returns the engine command line that attaches to name.
func (w *WS) AttachArgv(name string) []string {
	return append(append([]string{w.T.Bin}, w.T.BaseArgs()...), "attach-session", "-t", "="+name)
}

// ExecAttach replaces the process with `attach-session`. EnvSocket is cleared so that
// attaching from inside another the engine works (nesting is intentional then).
func (w *WS) ExecAttach(name string) error {
	// The terminal this client runs in: the sidebars pick their icons for
	// it (termfont). Inside the engine TERM_PROGRAM is the engine's, not the terminal's.
	// Windows Terminal sets no TERM_PROGRAM, only WT_SESSION (passed to WSL).
	prog := os.Getenv("TERM_PROGRAM")
	if prog == "" && os.Getenv("WT_SESSION") != "" {
		// With the profile it runs in: its font decides the icons (D94).
		prog = "WindowsTerminal"
		if id := os.Getenv("WT_PROFILE_ID"); id != "" {
			prog += ":" + id
		}
	}
	if prog == "" && engine.SocketOfEnv() == "" {
		prog = consoleTerminal()
	}
	if prog != "" && engine.SocketOfEnv() == "" && prog != engine.TermProgram {
		_, _ = w.T.Run(context.Background(), engine.Cmd{"set-option", "-g", "@imux_terminal", prog})
	}
	if engine.SocketOfEnv() == "" {
		// VS Code's terminal (also over a tunnel): pages open where VS Code
		// runs, through its BROWSER helper (D47); another terminal: not.
		b, ipc := VSCodeBrowser(os.Getenv)
		set := func(opt, v string) engine.Cmd {
			if v == "" {
				return engine.Cmd{"set-option", "-gu", opt}
			}
			return engine.Cmd{"set-option", "-g", opt, v}
		}
		_, _ = w.T.Run(context.Background(), set(OptBrowser, b), set(OptVSCodeIPC, ipc))
	}
	argv := w.AttachArgv(name)
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return fmt.Errorf("%w: %s", ErrEngineMissing, i18n.T("engine.missing"))
	}
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, engine.EnvSocket+"=") && !strings.HasPrefix(kv, engine.EnvPane+"=") {
			env = append(env, kv)
		}
	}
	return execFunc(bin, argv, env)
}

// Options a VS Code terminal leaves when it attaches (§9.3 "Live preview
// in the browser"): its BROWSER helper, which opens a page where VS Code
// runs (forwarding the port), and the IPC socket the helper needs.
const (
	OptBrowser   = "@imux_browser"
	OptVSCodeIPC = "@imux_vscode_ipc"
)

// VSCodeBrowser is what ExecAttach keeps of a terminal's environment: its
// BROWSER when it is VS Code's helper, and VSCODE_IPC_HOOK_CLI; "" for
// other terminals.
func VSCodeBrowser(getenv func(string) string) (helper, ipc string) {
	b, i := getenv("BROWSER"), getenv("VSCODE_IPC_HOOK_CLI")
	if i == "" || !strings.HasSuffix(b, "/helpers/browser.sh") {
		return "", ""
	}
	return b, i
}

// execFunc is sysx.Exec; tests replace it.
var execFunc = sysx.Exec

// ShellAgent is the name menus and commands use for a plain terminal.
const ShellAgent = "shell"

// SplitShell opens the user's shell (no agent) next to pane, in cwd, with
// environment env ("" none, D101).
func (w *WS) SplitShell(ctx context.Context, pane, cwd string, horizontal, before bool, env string) (string, error) {
	np, err := w.newShell(ctx, splitCmd(pane, cwd, horizontal, before), cwd, env, false)
	if err != nil {
		return "", err
	}
	w.RefreshSidebars(ctx)
	return np, nil
}

// NewShellWindow opens a tab with the user's shell after fromPane's tab,
// with a sidebar and environment env ("" none, D101).
func (w *WS) NewShellWindow(ctx context.Context, fromPane, cwd, env string, behind bool) (string, error) {
	win, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", fromPane, "#{window_id}"})
	if err != nil {
		return "", err
	}
	pane, err := w.newShell(ctx, newWindowCmd(strings.TrimSpace(win), cwd, behind), cwd, env, behind)
	if err != nil {
		return "", err
	}
	w.maybeSidebar(ctx, pane)
	return pane, nil
}

// newWindowCmd opens a tab after window win, in cwd, printing its pane;
// behind keeps the session's current tab (the phone's +, D116).
func newWindowCmd(win, cwd string, behind bool) engine.Cmd {
	c := engine.Cmd{"new-window", "-a"}
	if behind {
		c = append(c, "-d")
	}
	return append(c, "-t", win, "-c", cwd, "-P", "-F", "#{pane_id}")
}

// newShell runs create (a split-window or new-window that prints the new
// pane's id) for the user's shell. With environment env the shell starts
// through `imux __exec` with its variables, and the pane gets @imux_env in
// the same exec (D101), as launchNew does for an agent.
func (w *WS) newShell(ctx context.Context, create engine.Cmd, cwd, env string, behind bool) (string, error) {
	cmds, spec := []engine.Cmd{create}, ""
	if env != "" && envfile.Exists(env) {
		argv, path, err := w.shellSpec(sysx.ShellArgv(w.loginShell(ctx)), "", cwd, env)
		if err != nil {
			return "", err
		}
		cmds, spec = []engine.Cmd{append(create, argv...), {"set-option", "-p", OptEnv, env}}, path
	}
	if behind && len(cmds) > 1 {
		// A tab opened behind is not the current pane: its option by id
		// (D116).
		out, err := w.T.Run(ctx, cmds[0])
		if err != nil {
			os.Remove(spec)
			return "", err
		}
		pane, err := newPaneID(out)
		if err != nil {
			return "", err
		}
		_, err = w.T.Run(ctx, engine.Cmd{"set-option", "-p", "-t", pane, OptEnv, env})
		return pane, err
	}
	out, err := w.T.Run(ctx, cmds...)
	if err != nil {
		if spec != "" {
			os.Remove(spec)
		}
		return "", err
	}
	return strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]), nil
}
