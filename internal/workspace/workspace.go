// Package workspace runs agents in imux's the engine workspace: starting and
// attaching sessions, launching agents into panes through launch specs, the
// per-pane options and trail (§9.4), switching, menus and pane lifecycle.
//
// Only this package, watch and bus talk to the engine.
package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/agenthook"
	"github.com/hamzayogurtcuoglu/i-mux/internal/commander"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/launch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// Pane options (§9.4).
const (
	OptAgent    = "@imux_agent"
	OptStart    = "@imux_start"
	OptCWD      = "@imux_cwd"
	OptLabel    = "@imux_label"
	OptFlag     = "@imux_flag"
	OptTrail    = "@imux_trail"
	OptFallback = "@imux_fallback"
	OptLock     = "@imux_lock"
	// OptEnv is the environment the pane's programs run with (D84).
	OptEnv = sidebar.OptEnv
)

// MaxTrail is the number of runs kept in a pane's trail.
const MaxTrail = 10

// TrailEntry is one run of an agent in a pane.
type TrailEntry struct {
	Agent     session.AgentID `json:"a"`
	Start     int64           `json:"s"`           // unix ms
	End       int64           `json:"e,omitempty"` // unix ms; 0 = current
	SessionID string          `json:"id,omitempty"`
	File      string          `json:"f,omitempty"`
	Handoff   string          `json:"h,omitempty"` // handoff file that seeded this run
	Resumed   bool            `json:"r,omitempty"`
	// ForkOf is the conversation ("agent:id") this run is a fork of (D154).
	ForkOf string `json:"fo,omitempty"`
	// Commander is a run locked to the Commander's tools (D224).
	Commander bool `json:"c,omitempty"`
}

// StartTime returns Start as a time.
func (e TrailEntry) StartTime() time.Time { return time.UnixMilli(e.Start) }

// EndTime returns End as a time (zero while the run is current).
func (e TrailEntry) EndTime() time.Time {
	if e.End == 0 {
		return time.Time{}
	}
	return time.UnixMilli(e.End)
}

// Trail is a pane's run history, oldest first.
type Trail []TrailEntry

// ParseTrail decodes @imux_trail; garbage yields an empty trail.
func ParseTrail(s string) Trail {
	var t Trail
	if s == "" || json.Unmarshal([]byte(s), &t) != nil {
		return nil
	}
	return t
}

// String encodes the trail for the pane option.
func (t Trail) String() string {
	if len(t) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(t)
	return string(b)
}

// Last returns the newest entry, or nil.
func (t Trail) Last() *TrailEntry {
	if len(t) == 0 {
		return nil
	}
	return &t[len(t)-1]
}

// Push closes the current run at end and appends e, keeping MaxTrail entries.
func (t Trail) Push(e TrailEntry, end time.Time) Trail {
	out := append(Trail{}, t...)
	if l := out.Last(); l != nil && l.End == 0 {
		l.End = end.UnixMilli()
	}
	out = append(out, e)
	if len(out) > MaxTrail {
		out = out[len(out)-MaxTrail:]
	}
	return out
}

// Close ends the current run at end.
func (t Trail) Close(end time.Time) Trail {
	out := append(Trail{}, t...)
	if l := out.Last(); l != nil && l.End == 0 {
		l.End = end.UnixMilli()
	}
	return out
}

// WS is the workspace for one invocation.
type WS struct {
	Cfg  *config.Config
	T    *engine.Client
	Self string // absolute path of the imux binary (symlinks resolved)
	Now  func() time.Time

	st   *state.State
	bins map[session.AgentID]agent.Resolved
}

// New returns a workspace for cfg on imux's socket.
func New(cfg *config.Config) (*WS, error) {
	self, err := Self()
	if err != nil {
		return nil, err
	}
	return &WS{Cfg: cfg, T: engine.New(paths.EngineConf()), Self: self, Now: time.Now}, nil
}

// Self returns the absolute, symlink-resolved path of the running binary.
func Self() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p, nil
}

// State returns state.json (read once per invocation).
func (w *WS) State() *state.State {
	if w.st == nil {
		st, err := state.Read()
		if err != nil || st == nil {
			st = &state.State{Version: state.SchemaVersion}
		}
		w.st = st
	}
	return w.st
}

// Refresh drops the per-invocation caches (state and binaries); the
// long-running watcher calls it before each use.
func (w *WS) Refresh() { w.st, w.bins = nil, nil }

// SetBins replaces the resolved agent binaries (after a cache refresh).
func (w *WS) SetBins(b map[session.AgentID]agent.Resolved) { w.bins = b }

// Bins resolves every agent (cached per invocation). Menus and hooks run
// with the engine server's environment and rely on state.json's bin cache.
func (w *WS) Bins() map[session.AgentID]agent.Resolved {
	if w.bins == nil {
		w.bins = agent.ResolveAll(w.Cfg, w.State())
	}
	return w.bins
}

// Bin returns one agent's resolution.
func (w *WS) Bin(id session.AgentID) agent.Resolved { return w.Bins()[id] }

// Installed reports whether agent id can be launched.
func (w *WS) Installed(id session.AgentID) bool { return w.Bin(id).Installed }

// NotInstalledError is returned when launching an agent that is not installed.
type NotInstalledError struct{ Agent session.AgentID }

func (e *NotInstalledError) Error() string {
	a := agent.MustGet(e.Agent)
	return i18n.T("agent.not_installed", a.Name, a.InstallHint)
}

// DefaultAgent picks the agent for a plain `imux`: config default_agent,
// else the first installed agent in order.
func (w *WS) DefaultAgent() (session.AgentID, error) {
	if d := w.Cfg.DefaultAgent; d != "" {
		return session.AgentID(d), nil
	}
	for _, a := range agent.Ordered(w.Cfg) {
		if w.Installed(a.ID) {
			return a.ID, nil
		}
	}
	var hints []string
	for _, a := range agent.Ordered(w.Cfg) {
		hints = append(hints, "  "+a.InstallHint)
	}
	return "", errors.New(i18n.T("start.no_agent", strings.Join(hints, "\n")))
}

// SessionName is the engine session for a project directory:
// <sanitized basename>-<first 4 hex of sha256(cwd)> (the engine forbids . and :).
func SessionName(cwd string) string {
	// One name per folder: on Windows, however its case is typed (§7.8).
	key := sysx.PathKey(cwd)
	base := filepath.Base(filepath.Clean(key))
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" {
		name = "root"
	}
	if len(name) > 32 {
		name = name[:32]
	}
	sum := sha256.Sum256([]byte(key))
	return name + "-" + hex.EncodeToString(sum[:])[:4]
}

// Label is the pane border label: "Claude", or "Claude · opus" when the
// configured args pick a model.
func (w *WS) Label(id session.AgentID) string {
	name := session.ShortName(id)
	args := w.Cfg.Agent(string(id)).Args
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--model" || args[i] == "-m" {
			return name + " · " + args[i+1]
		}
	}
	return name
}

// Launch describes one agent run in a pane.
type Launch struct {
	Agent    session.AgentID
	CWD      string
	Prompt   string // initial prompt (a handoff); "" = none
	ResumeID string // resume this native session instead of starting a new one
	Handoff  string // handoff file that seeded the run (recorded in the trail)
	Pane     string // pane id when known (respawn); "" for a new pane
	// Before starts a new pane's trail (a conversation picked in History
	// that this run continues).
	Before []TrailEntry
	// Env is the environment the run gets (D84): the pane's, "" for none.
	// respawn takes the pane's own.
	Env string
	// ForkOf is the conversation ("agent:id") this run forks (D154). With
	// Fork the CLI starts with its fork_args on ResumeID; without it, a
	// ResumeID resumes the source for its fork_command, else the run is a
	// summary's (Prompt).
	ForkOf string
	Fork   bool
	// Commander starts it locked to the Commander's tools, in the
	// Commander's folder (D224); CWD stays the project's.
	Commander bool
}

// Spec builds the launch spec and the trail entry of a run.
func (w *WS) Spec(l Launch) (*launch.Spec, TrailEntry, error) {
	r := w.Bin(l.Agent)
	if !r.Installed {
		return nil, TrailEntry{}, &NotInstalledError{Agent: l.Agent}
	}
	if isCommanderRun(l) {
		return w.commanderSpec(l, r)
	}
	ac := w.Cfg.Agent(string(l.Agent))
	tpl := ac.NewArgs
	vars := agent.Vars{Prompt: l.Prompt, UUID: agent.NewUUID()}
	if w.pasteMode(l) {
		vars.Prompt = "" // pasted after start (paste.go)
	}
	if l.ResumeID != "" {
		tpl, vars.ID = ac.ResumeArgs, l.ResumeID
	}
	if l.Fork {
		tpl, vars.ID = ac.ForkArgs, l.ResumeID
	}
	var argv []string
	if l.Handoff != "" && w.Cfg.Handoff.Deliver != "inline" {
		argv = agent.ReadDirArgs(l.Agent, filepath.Dir(l.Handoff)) // the agent reads the file itself
	}
	if l.Agent == session.Claude && (w.Cfg.Limits.ClaudeStatusline || w.Cfg.Hooks.Enabled) {
		if p, err := w.claudeSettings(); err == nil {
			argv = append(argv, "--settings="+p)
		}
	}
	// Codex tells i-mux when a turn ends (D71), unless the user's own
	// notify program would be replaced.
	if l.Agent == session.Codex && w.Cfg.Hooks.Enabled && !agenthook.CodexHasNotify(agenthook.CodexHome(paths.UserHome())) {
		argv = append(argv, agenthook.CodexArgs(w.Self)...)
	}
	argv = append(append(argv, ac.Args...), agent.Expand(tpl, vars)...)
	te := TrailEntry{Agent: l.Agent, Start: w.Now().UnixMilli(), Handoff: l.Handoff, Resumed: l.ResumeID != "", ForkOf: l.ForkOf}
	switch {
	case l.ForkOf != "" && hasPlaceholder(tpl, "{uuid}"):
		// A fork whose new id i-mux gives (claude --fork-session
		// --session-id): known at once, never discovered.
		for _, a := range tpl {
			if strings.Contains(a, "{uuid}") {
				te.SessionID = strings.ReplaceAll(a, "{uuid}", vars.UUID)
				break
			}
		}
		te.Resumed = false
	case l.ForkOf != "":
		// The fork's id is the CLI's: found as a resumed run's fork
		// (forkOf), never taken for the source's.
	case l.ResumeID != "":
		te.SessionID = l.ResumeID
	case hasPlaceholder(tpl, "{uuid}"):
		// Pre-assigned (claude --session-id, opencode --session ses_imux…):
		// the argument that holds {uuid}, expanded.
		for _, a := range tpl {
			if strings.Contains(a, "{uuid}") {
				te.SessionID = strings.ReplaceAll(a, "{uuid}", vars.UUID)
				break
			}
		}
	}
	spec, err := w.launchSpec(l, r, argv, l.CWD)
	if err != nil {
		return nil, TrailEntry{}, err
	}
	return spec, te, nil
}

// launchSpec is the launch spec of run l: its CLI r with argv in dir.
func (w *WS) launchSpec(l Launch, r agent.Resolved, argv []string, dir string) (*launch.Spec, error) {
	pathEnv := r.PathEnv
	if pathEnv == "" {
		pathEnv = os.Getenv("PATH")
	}
	env := map[string]string{"PATH": pathEnv}
	if l.Agent == session.Claude {
		w.claudeFullscreen(env) // before the pane's environment, which may set its own (D148)
	}
	spec := &launch.Spec{
		Agent: l.Agent, Bin: r.Path, Args: argv, Dir: dir,
		Env: envWith(env, l.Env), Pane: l.Pane, MaxArgBytes: w.Cfg.Handoff.MaxArgBytes,
	}
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	return spec, nil
}

// envWith adds environment name's variables to env (D84); reserved ones
// never get in (envfile.Parse leaves them out). A name whose file is gone
// adds nothing. IMUX_ENV is the environment's name, "" for none: the
// account Claude's status-line hook records for (D214).
func envWith(env map[string]string, name string) map[string]string {
	if env == nil {
		env = map[string]string{}
	}
	env[EnvVar] = ""
	if name == "" {
		return env
	}
	e, err := envfile.Read(name)
	if err != nil {
		return env
	}
	env[EnvVar] = name
	for _, v := range e.Vars {
		env[v.Key] = v.Value
	}
	return env
}

// EnvVar names the environment a program runs with (D214): set by i-mux
// beside the environment's own variables, "" for none.
const EnvVar = "IMUX_ENV"

func hasPlaceholder(tpl []string, p string) bool {
	for _, a := range tpl {
		if strings.Contains(a, p) {
			return true
		}
	}
	return false
}

// execCmd is the pane command that runs a spec.
func (w *WS) execCmd(specPath string) []string { return []string{w.Self, "__exec", specPath} }

// optCmds sets the pane options of a run. target "" means the pane created
// by the preceding command in the same batch.
func optCmds(target string, te TrailEntry, trail Trail, cwd, label string) []engine.Cmd {
	set := func(k, v string) engine.Cmd {
		c := engine.Cmd{"set-option", "-p"}
		if target != "" {
			c = append(c, "-t", target)
		}
		return append(c, k, v)
	}
	unset := func(k string) engine.Cmd {
		c := engine.Cmd{"set-option", "-p", "-u"}
		if target != "" {
			c = append(c, "-t", target)
		}
		return append(c, k)
	}
	mark := unset(sidebar.OptCommander)
	if te.Commander {
		mark = set(sidebar.OptCommander, "1")
	}
	return []engine.Cmd{
		set("remain-on-exit", "on"),
		set(OptAgent, string(te.Agent)),
		set(OptStart, strconv.FormatInt(te.Start, 10)),
		set(OptCWD, cwd),
		set(OptLabel, label),
		set(OptTrail, trail.String()),
		mark,
		// The previous run's state does not carry over to the new one.
		unset(sidebar.OptState), unset(sidebar.OptStateAt), unset(sidebar.OptDoneAt),
		unset(sidebar.OptApproved), unset(OptCommanderAuto), unset(OptCommanderWatch),
	}
}

// Pane is the imux state of one pane.
type Pane struct {
	ID       string
	Agent    session.AgentID // "" in a plain shell
	Start    time.Time
	CWD      string // @imux_cwd, else the pane's current path
	Label    string
	Trail    Trail
	Fallback string
	Lock     string
	Dead     bool
	Session  string
	Window   string // window id
	Command  string // pane_current_command
	Role     string // @imux_role: "sidebar" for sidebar panes
	Name     string // @imux_name: the user's name for it
	Env      string // @imux_env: the environment its programs run with (D84)
	StartCmd string // pane_start_command: "" for the default shell
}

// paneFormat reads every pane field in one display-message.
const paneFormat = "#{pane_id}\t#{@imux_agent}\t#{@imux_start}\t#{@imux_cwd}\t#{pane_current_path}\t#{@imux_label}\t" +
	"#{pane_dead}\t#{session_name}\t#{window_id}\t#{pane_current_command}\t#{@imux_fallback}\t#{@imux_lock}\t#{@imux_trail}\t#{@imux_role}\t#{@imux_name}\t#{@imux_env}\t#{pane_start_command}"

const paneFields = 17

func parsePane(f []string) *Pane {
	p := &Pane{
		ID: f[0], Agent: session.AgentID(f[1]), CWD: f[3], Label: f[5], Dead: f[6] == "1",
		Session: f[7], Window: f[8], Command: f[9], Fallback: f[10], Lock: f[11], Trail: ParseTrail(f[12]),
		Role: f[13], Name: f[14], Env: f[15], StartCmd: f[16],
	}
	if ms, err := strconv.ParseInt(f[2], 10, 64); err == nil && ms > 0 {
		p.Start = time.UnixMilli(ms)
	}
	if p.CWD == "" {
		p.CWD = f[4]
	}
	return p
}

// Pane reads the state of pane id.
func (w *WS) Pane(ctx context.Context, id string) (*Pane, error) {
	out, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", id, paneFormat})
	if err != nil {
		return nil, err
	}
	rows := engine.Rows(out, paneFields)
	if len(rows) != 1 || rows[0][0] != id {
		return nil, fmt.Errorf("%w: %s", engine.ErrNoPane, id)
	}
	return parsePane(rows[0]), nil
}

// Panes lists every pane on the server.
func (w *WS) Panes(ctx context.Context) ([]*Pane, error) {
	out, err := w.T.Run(ctx, engine.Cmd{"list-panes", "-a", "-F", paneFormat})
	if err != nil {
		return nil, err
	}
	var ps []*Pane
	for _, r := range engine.Rows(out, paneFields) {
		ps = append(ps, parsePane(r))
	}
	return ps, nil
}

// writeSpec stores the spec for __exec.
func writeSpec(s *launch.Spec) (string, error) { return launch.Write(s) }

// --- engine.conf ---------------------------------------------------------------

// agentBar renders status-format[1] (T2.8a); "" disables the bar.
var agentBar = func(w *WS, v engine.Version) string { return "" }

// ErrEngineMissing means the engine (imux-core) is not found.
var ErrEngineMissing = errors.New("engine missing")

// EngineVersionCheck checks that the engine is installed and recent enough.
func (w *WS) EngineVersionCheck(ctx context.Context) (engine.Version, error) {
	v, err := w.T.BinVersion(ctx)
	if errors.Is(err, engine.ErrNotFound) {
		return v, fmt.Errorf("%w: %s", ErrEngineMissing, i18n.T("engine.missing"))
	}
	if err != nil {
		return v, err
	}
	if !v.AtLeast(engine.MinVersion[0], engine.MinVersion[1]) {
		return v, errors.New(i18n.T("engine.too_old", v.String(), fmt.Sprintf("%d.%d", engine.MinVersion[0], engine.MinVersion[1])))
	}
	return v, nil
}

// EnsureConf (re)writes ~/.imux/engine.conf when its content changed and makes
// a running server reload it.
func (w *WS) EnsureConf(ctx context.Context) error {
	v, err := w.EngineVersionCheck(ctx)
	if err != nil {
		return err
	}
	if err := paths.Ensure(); err != nil {
		return err
	}
	// The engine's files under their old names (D128): the user's own is
	// sourced from its new name below.
	_ = paths.MoveOldConfs()
	in := &engine.ConfInput{
		Self: w.Self, Cfg: w.Cfg, Version: v, Terminal: engine.DefaultTerminal(),
		AgentBar: agentBar(w, v), LocalConf: paths.EngineLocal(), PluginKeys: PluginKeys(pluginCommands()),
	}
	if w.Cfg.Theme.AutoSwitch {
		in.Appearance = Appearance(ctx, w.T)
	}
	changed, err := engine.WriteConf(paths.EngineConf(), engine.GenerateConf(in), paths.WriteFile)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	if err := w.T.Reload(ctx, paths.EngineConf()); err != nil {
		return err
	}
	// terminal-overrides reach the clients that attach from now on; the
	// attached ones get the terminal's background here (D77).
	w.PaintTerminals(ctx, engine.TerminalBg(theme.Resolve(w.Cfg.Theme, in.Appearance), w.Cfg.Theme.AutoSwitch))
	return nil
}

// EnsureWatcher starts the limit watcher or wakes it (M3).
var EnsureWatcher = func(w *WS) {}

// claudeSettings writes the settings file Claude is started with: only a
// status line that runs imux (D25). It is rewritten when imux moved.
func (w *WS) claudeSettings() (string, error) {
	return w.writeClaudeSettings(paths.ClaudeSettings(), false)
}

// writeClaudeSettings writes claudeSettings to p; the Commander's have a
// hook more, which tells its tools the permission mode (D224).
func (w *WS) writeClaudeSettings(p string, commands bool) (string, error) {
	settings := map[string]any{}
	if w.Cfg.Limits.ClaudeStatusline {
		settings["statusLine"] = map[string]any{"type": "command", "command": agenthook.ClaudeStatusLine(w.Self), "padding": 0}
	}
	if w.Cfg.Hooks.Enabled {
		// Claude tells i-mux what it does (D71).
		settings["hooks"] = agenthook.ClaudeHooks(agenthook.ClaudeHook(w.Self))
	}
	if commands {
		hooks, _ := settings["hooks"].(map[string]any)
		settings["hooks"] = agenthook.CommanderHooks(hooks, agenthook.ClaudeHook(w.Self), commander.Tool(".*"))
	}
	b, err := json.Marshal(settings)
	if err != nil {
		return "", err
	}
	if old, err := os.ReadFile(p); err == nil && string(old) == string(b) {
		return p, nil
	}
	if err := paths.EnsureDir(paths.Home()); err != nil {
		return "", err
	}
	return p, paths.WriteFile(p, b)
}
