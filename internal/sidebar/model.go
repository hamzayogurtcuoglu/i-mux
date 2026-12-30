// Package sidebar is the sidebar pane on the left of each imux
// window (ARCHITECTURE D17, §9.3 "Sidebar"): the window's panes with their
// state, the agents the target pane can continue in, split buttons, the
// session picker, limits and keys. It draws with ANSI escapes and reads keys
// and SGR mouse events itself; actions run imux subcommands.
package sidebar

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/agentname"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitinfo"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/skills"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/termfont"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textfmt"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
	"github.com/hamzayogurtcuoglu/i-mux/internal/update"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

// engine options of the sidebar.
const (
	OptRole      = "@imux_role"        // pane: "sidebar" on sidebar panes
	RoleSidebar  = "sidebar"           // value of OptRole
	RoleEmpty    = "empty"             // value of OptRole: "No agents" where a project's last agent closed
	OptPID       = "@imux_sidebar_pid" // pane: the sidebar process, signaled to redraw
	OptLast      = "@imux_last"        // window: the agent pane actions apply to
	OptEnv       = "@imux_env"         // pane: the environment its programs run with (D84)
	OptState     = "@imux_state"       // pane: "working", "idle" or "blocked", set by the watcher
	OptStateAt   = "@imux_state_at"    // pane: when the state last changed (unix seconds)
	OptDoneAt    = "@imux_done_at"     // pane: when its work last ended (unix seconds)
	OptSeen      = "@imux_seen"        // pane: when the user last looked at it (unix seconds)
	OptApproved  = "@imux_approved"    // pane: prompts i-mux answered since it was last looked at (D112)
	OptTabAuto   = "@imux_tab_auto"    // window: the tab's name from its agent (tab bar)
	OptTabState  = "@imux_tab_state"   // window: the tab's state glyph with its style (tab bar)
	OptRank      = "@imux_rank"        // pane: its place among its project's agents, from 1 (D205)
	OptCommander = "@imux_commander"   // pane: "1" when it runs the Commander (D224)
)

// TabName is a tab's name from its panes: the target pane's name (# escaped
// for the status line).
func TabName(panes []PaneRow) string {
	for _, p := range panes {
		if p.Target {
			return strings.ReplaceAll(p.Display("shell"), "#", "##")
		}
	}
	return ""
}

// TabState is the most urgent state of a tab's panes as a styled glyph for
// the tab bar ("" when all are idle).
func TabState(panes []PaneRow) string {
	st, ok := rollup(panes)
	if !ok {
		return ""
	}
	p := theme.Current() // the option keeps a color, not a format (D68)
	if p.Classic {
		switch {
		case st.State == StateBlocked:
			return "#[fg=colour214]!"
		case st.Limited != "":
			return "#[fg=colour203]◆"
		}
		return "#[fg=colour75]●"
	}
	switch {
	case st.State == StateBlocked:
		return "#[fg=" + p.Yellow.Engine() + "]!"
	case st.Limited != "":
		return "#[fg=" + p.Red.Engine() + "]◆"
	}
	return "#[fg=" + p.Blue.Engine() + "]●"
}

// Pane states shown in the sidebar.
const (
	StateWorking = "working"
	StateIdle    = "idle"
	StateBlocked = "blocked" // the agent asks the user something: "Needs you"
	StateDone    = "done"    // work ended while the user looked elsewhere
	StateExited  = "exited"
	StateShell   = "shell"
)

// PaneRow is one agent (or shell) pane of a project.
type PaneRow struct {
	ID      string
	Agent   session.AgentID
	Name    string    // the user's name for the pane (@imux_name), or ""
	Title   string    // the terminal title the agent set, cleaned ("" if none)
	Label   string    // "Claude · opus"; "" for a shell
	State   string    // working | blocked | done | idle | exited | shell
	Since   time.Time // when the state began (zero if unknown)
	Limited string    // reset clock when the agent is limited, e.g. "15:00"
	// Approved is how many of the agent's prompts i-mux answered (D112),
	// since the pane was last looked at.
	Approved int
	Target   bool
	// Rank is the agent's place among its project's agents, as the user
	// dragged it (OptRank, D205); 0 for none.
	Rank int
	// Commander is the Commander's pane (D224), marked CommanderMark.
	Commander bool
}

// CommanderMark marks the Commander wherever agents are listed.
const CommanderMark = "🎙️"

// Display is the row's name: the user's name, else the agent's title, else
// the agent (or "Shell"). A name i-mux gave a fork ("Claude ⑂ 2", D208) is
// not the user's: the agent's title shows, with the mark.
func (p PaneRow) Display(shell string) string {
	if p.Commander {
		return CommanderMark + " " + cmp.Or(agentname.Name(p.Name, p.Title, p.Agent), "Commander")
	}
	if n := agentname.Name(p.Name, p.Title, p.Agent); n != "" {
		return n
	}
	if p.Agent == "" {
		return shell
	}
	return session.ShortName(p.Agent)
}

// DefaultName reports whether name is one i-mux gives a fork of an agent
// the user never named (agentname.DefaultName).
func DefaultName(name string, agent session.AgentID) bool {
	return agentname.DefaultName(name, agent)
}

// MachineView is another computer as the sidebar shows it (D73): its name
// and what the watcher last heard from it.
type MachineView struct {
	Name  string
	State machine.State
	// Peer: a computer linked with its i-mux's link (D161), not over SSH;
	// ReadOnly: it lets this i-mux watch only; CanAct: it lets this i-mux
	// start agents there (connected, not a guest's, not read only: D171).
	Peer, ReadOnly, CanAct bool
}

// ProjectRow is one imux session: a project directory and its panes.
type ProjectRow struct {
	Session string
	// Worktree: a linked worktree shown under its repository's project
	// (D72).
	Worktree bool
	Name     string // directory name
	Dir      string // its folder, which project_order names it by (D205)
	Branch   string // "" outside git
	Dirty    bool   // uncommitted changes
	Current  bool
	Panes    []PaneRow
}

// ChangeRow is one `git status --short` entry.
type ChangeRow struct {
	Status  string // "M", "A", "D", "R", "?" ...
	Path    string
	Added   int // lines (git diff --numstat HEAD); 0 when unknown
	Removed int
	Letter  string // the letter shown instead of Status (Source Control: U, !)
	Name    string // the name shown instead of the path's (a tree's row)
	Indent  int    // levels of a tree
}

// AgentRow is one agent the target pane can continue in.
type AgentRow struct {
	ID        session.AgentID
	Name      string // short name, "Claude"
	Vendor    string // "Anthropic"
	Key       string // menu mnemonic
	Installed bool
	Limited   string // reset clock, or ""
	Current   bool   // running in the target pane
}

// Model is everything the sidebar shows.
type Model struct {
	Project   string // directory name of the target pane
	CWD       string // its directory (diff popups run there)
	Branch    string // "" outside a git repository
	Changed   int    // files with uncommitted changes
	Git       bool
	Changes   []ChangeRow
	Projects  []ProjectRow // in the user's order, then by name (D187, D205)
	Moving    Move         // the row a drag moves now (D205), drawn on the selection's background
	Panes     []PaneRow    // the current window's panes (also inside Projects)
	Agents    []AgentRow
	Target    string          // pane id actions apply to; "" when the window has none
	NoAgents  bool            // the target is the "No agents" pane: nothing to continue
	Now       time.Time       // for the times shown
	Tick      int             // spinner frame
	Fold      map[string]bool // folded sections (@imux_fold)
	View      string          // the view on the activity rail (@imux_view)
	Closed    bool            // the panel is closed: only the rail shows (@imux_collapsed)
	Update    string          // a newer i-mux release ("0.27.0"), "" when up to date
	Tree      []TreeRow       // the explorer's rows (Explorer view)
	SCM       *gitops.Status  // the Source Control view's repository (nil outside git)
	SCMView   string          // "tree" or "" (a list): @imux_scm_view
	SCMSort   string          // "name", "status" or "" (the path): @imux_scm_sort
	SCMClosed map[string]bool // folded folders of the tree ("side:path"), per sidebar
	Auto      []AutoItem      // the project's agents and skills with their schedules (Scheduler view)
	Machines  []MachineView   // other computers and their projects (D73)
	Access    AccessView      // this computer's remote access (Remote view, D155)
	Envs      []EnvRow        // the environments (Env view, D84)
	MCP       []MCPRow        // every CLI's MCP servers (MCP view, D123)
	MCPCLIs   []string        // the installed CLIs, the MCP view's columns
	// PluginRows are the installed plugins, Plugins the view's box and
	// DISCOVER (Plugins view, D192).
	PluginRows []PluginRow
	Plugins    PluginsState
	// PluginRail is the plugins' icons on the rail (D201).
	PluginRail []PluginRailItem
	TargetEnv  string // the target pane's environment (@imux_env)
	AutoRoot   string // the Scheduler's project root
	// AutoRunning counts the scheduled runs going on, in every project (the
	// rail's badge).
	AutoRunning int
	Icons       string      // the rail's icon theme (IconsNerd, IconsEmoji)
	Scroll      int         // first row of the view's list
	Selected    string      // the explorer's selected row (a path relative to CWD)
	Tip         string      // the label of the title button under the pointer, shown in the title (D63)
	Commit      CommitBox   // the Git view's commit message box (D65)
	Search      SearchState // the Search view (D140)
	OpenFiles   []OpenGroup // the project's editor panes and their files (OPEN FILES, D142)
	OpenCur     string      // the editor pane whose shown file is on the selection's background
	HotFile     string      // the OPEN FILES row under the pointer (openKey): its × shows
}

// Window is what a refresh learned about the sidebar's own window.
type Window struct {
	ID      string
	Self    string // the sidebar's pane id
	Width   int    // the sidebar pane's width
	WinW    int    // the window's width
	Height  int
	Client  string // the client showing the session (most recently active)
	Session string
	Alone   bool   // no other pane is left in the window (an editor's aside)
	Editor  string // the window's editor pane (D138), when Alone
	// EditorTab is the project's Editor tab (D143): its editor is the
	// target, and it is never alone while the editor is there.
	EditorTab bool
	Windows   int    // the session's windows (tabs)
	Panes     string // the window's panes (ids), to tell a drag from a closed pane
	Last      string
	Reveal    string // OptReveal: a path to reveal in the explorer
	Visible   bool   // the active window of a session a client shows
	// CommitAsk is OptCommitAsk: a menu's commit that asks its message in
	// the commit box (D65).
	CommitAsk string
	// Appearance is the terminal's light or dark as the engine keeps it
	// (@imux_appearance, D68).
	Appearance string
	// SearchIn is OptSearchIn (Find in Folder…), SearchSaved OptSearch
	// (the Search view's query, for a restart; D140).
	SearchIn, SearchSaved string
}

const paneFormat = "#{pane_id}\t#{@imux_role}\t#{@imux_agent}\t#{@imux_label}\t#{@imux_state}\t#{pane_active}\t#{pane_dead}\t#{@imux_cwd}\t#{pane_current_path}\t#{session_name}\t#{@imux_name}\t#{window_id}\t#{window_active}\t#{pane_width}\t#{pane_height}\t#{@imux_state_at}\t#{@imux_done_at}\t#{@imux_seen}\t#{@imux_start}\t#{session_attached}\t#{pane_title}\t#{@imux_env}\t#{@imux_approved}" +
	// An editor pane's tabs, its tab's name as the tab bar shows it, and
	// its window's editor used last (OPEN FILES, D142).
	"\t#{" + editpane.OptFiles + "}\t#{?@imux_tab,#{@imux_tab},#{?@imux_tab_auto,#{@imux_tab_auto},#W}}\t#{" + editpane.OptEditor + "}" +
	// A view of another computer (D167): kept for its window, not listed.
	"\t#{@imux_peer}#{@imux_remote}" +
	// Its place among its project's agents (D205).
	"\t#{" + OptRank + "}\t#{" + OptCommander + "}"

const paneFields = 29

// OptRenamePane and OptRename carry a rename through the command prompt:
// the pane to name and the answer. A prompt's template turns "%1" into the
// answer, so a pane id like %14 must not be in it (it became "<name>4":
// "no such pane").
const (
	OptRenamePane = "@imux_rename_pane"
	OptRename     = "@imux_rename"
)

// renameTemplate is the prompt's template: the answer goes to OptRename,
// then `imux rename --from-option` names the pane in OptRenamePane.
func renameTemplate(self, client string, slot engine.Slot) string {
	args := append([]string{"rename", "--from-option"}, slot.Flag()...)
	if client != "" {
		args = append(args, "--client", client)
	}
	return "set-option -g " + slot.Name(OptRename) + " \"%%%\" ; " + engine.RunShell(self, args...)
}

// RenamePrompt is the command line (for a menu item) that asks on client
// for pane's new name, cur being the current one.
func RenamePrompt(self, pane, client, cur, label string) string {
	slot := engine.NewSlot() // the prompt's own options (D124)
	c := slot.StampLine(time.Now()) + " ; set-option -g " + slot.Name(OptRenamePane) + " " + pane + " ; command-prompt"
	if client != "" {
		c += " -t " + engine.Quote(client)
	}
	return c + " -I " + engine.Quote(cur) + " -p " + engine.Quote(label) + " " + engine.Quote(renameTemplate(self, client, slot))
}

// RenameCmds is RenamePrompt as engine commands.
func RenameCmds(self, pane, client, cur, label string) []engine.Cmd {
	c := engine.Cmd{"command-prompt"}
	if client != "" {
		c = append(c, "-t", client)
	}
	slot := engine.NewSlot()
	return []engine.Cmd{
		slot.Stamp(time.Now()),
		{"set-option", "-g", slot.Name(OptRenamePane), pane},
		append(c, "-I", cur, "-p", label, renameTemplate(self, client, slot)),
	}
}

// OptName is the user's name for a pane.
const OptName = "@imux_name"

// Source gathers the model; it caches git information per directory.
type Source struct {
	T   *engine.Client
	Cfg *config.Config
	// CfgPath is the config file Reload watches ("" = never reload).
	CfgPath string
	cfgMod  time.Time
	nerd    map[string]bool // terminal program → it draws Nerd Font icons
	Now     func() time.Time
	// Resolve reports installed agents; nil = agent.ResolveAll.
	Resolve func(cfg *config.Config, st *state.State) map[session.AgentID]agent.Resolved
	// Git reads a directory's repository state; nil = gitinfo.Status.
	Git func(ctx context.Context, dir string) gitinfo.Info
	// Numstat returns `git diff --numstat HEAD` of a directory's paths, and
	// whether git answered; nil runs git.
	Numstat func(ctx context.Context, dir string, paths []string) (string, bool)
	// Timed says the next Gather comes from a ticker, not from something
	// that happened: Source Control then rests too (D249).
	Timed bool
	// Expanded holds the explorer's open folders (paths relative to the
	// project folder); the sidebar process keeps it.
	Expanded map[string]bool
	// SCMClosed holds Source Control's folded tree folders ("side:path").
	SCMClosed map[string]bool
	// Host is this machine's name (a terminal title equal to it is not a
	// name); nil = os.Hostname.
	Host func() string

	mu  sync.Mutex
	git map[string]gitCache
	scm scmCache
	// bins are the agents' programs as looked up last, for binsCfg and the
	// programs state recorded then (binsKey), at binsAt (D184).
	bins    map[session.AgentID]agent.Resolved
	binsCfg *config.Config
	binsKey string
	binsAt  time.Time
	// mains is each project folder's repository's main worktree when the
	// folder is a linked worktree ("" otherwise), asked once (D72).
	mains map[string]string
	// MainWorktree finds it; nil runs git (gitops.MainWorktree).
	MainWorktree func(ctx context.Context, dir string) string
}

type gitCache struct {
	at     time.Time // zero: read it anew
	rest   time.Duration
	info   gitinfo.Info
	num    map[string][2]int
	numAt  time.Time
	numKey string // the changed files num counts, as they were (numKey)
}

// scmCache is what Source Control shows, read last for dir.
type scmCache struct {
	dir  string
	st   *gitops.Status
	at   time.Time
	rest time.Duration
}

const gitTTL = 20 * time.Second

// anyAge takes what was read last, however old: a panel nobody sees asks
// git nothing after its first look (D249).
const anyAge = time.Duration(math.MaxInt64)

// A repository rests restFactor times as long as its last look took, maxRest
// at most (D249): git takes no more than a tenth of the time, however big
// the repository is. One whose look hit its time limit rests maxRest.
const (
	restFactor = 10
	maxRest    = time.Minute
)

func restAfter(took time.Duration) time.Duration { return min(restFactor*took, maxRest) }

// ResolveEvery is how long the agents' programs looked up stay good (D184):
// a look for one that is not installed reads every folder on PATH, under
// WSL Windows' too, over a slow bridge (97 ms an agent).
const ResolveEvery = 30 * time.Second

// resolved is the agents' programs: looked up again after ResolveEvery,
// and at once when the config or the programs state records changed (an
// install from i-mux records its program).
func (s *Source) resolved(st *state.State) map[session.AgentID]agent.Resolved {
	resolve := s.Resolve
	if resolve == nil {
		resolve = agent.ResolveAll
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	key := recordedBins(st)
	s.mu.Lock()
	if s.bins != nil && s.binsCfg == s.Cfg && s.binsKey == key && now().Sub(s.binsAt) < ResolveEvery {
		bins := s.bins
		s.mu.Unlock()
		return bins
	}
	s.mu.Unlock()
	bins := resolve(s.Cfg, st)
	s.mu.Lock()
	s.bins, s.binsCfg, s.binsKey, s.binsAt = bins, s.Cfg, key, now()
	s.mu.Unlock()
	return bins
}

// recordedBins names the agents' programs st records, in order.
func recordedBins(st *state.State) string {
	ids := make([]string, 0, len(st.Bins))
	for id, b := range st.Bins {
		if b != nil {
			ids = append(ids, id+"="+b.Path)
		}
	}
	sort.Strings(ids)
	return strings.Join(ids, "\n")
}

// FreshTTL keeps the git status of the project a sidebar shows while a
// client shows it (it gathers every FreshEvery then): new and changed files
// appear within a few seconds.
const FreshTTL = 2 * time.Second

// longestDue is the directory of dirs whose repository was read longest ago,
// more than gitTTL and its rest; "" for none. A look refreshes only that one
// of the other projects (D249): a panel just switched to does not wait for
// every repository.
func (s *Source) longestDue(dirs []string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	due, at := "", time.Time{}
	for _, d := range dirs {
		c, ok := s.git[d]
		if !ok || s.Now().Sub(c.at) < max(gitTTL, c.rest) {
			continue
		}
		if due == "" || c.at.Before(at) {
			due, at = d, c.at
		}
	}
	return due
}

// gitInfoTTL is dir's repository state, read again when it is older than ttl
// and than its rest (restAfter). A read that hits its time limit keeps what
// was known.
func (s *Source) gitInfoTTL(ctx context.Context, dir string, ttl time.Duration) gitinfo.Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.git == nil {
		s.git = map[string]gitCache{}
	}
	c, ok := s.git[dir]
	if ok && (ttl == anyAge || s.Now().Sub(c.at) < max(ttl, c.rest)) {
		return c.info
	}
	collect := s.Git
	if collect == nil {
		collect = gitinfo.Status
	}
	start := s.Now()
	info := collect(ctx, dir)
	c.at = s.Now()
	c.rest = restAfter(c.at.Sub(start))
	if info.State == gitinfo.TimedOut {
		c.rest = maxRest
	}
	if info.State != gitinfo.TimedOut || c.info.State != gitinfo.OK || !ok {
		c.info = info
	}
	s.git[dir] = c
	return c.info
}

func (s *Source) host() string {
	if s.Host != nil {
		return s.Host()
	}
	h, _ := os.Hostname()
	return h
}

// unix parses a unix-seconds option ("" or junk is zero).
func unix(v string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n
}

// CleanTitle turns a terminal title into a pane name (agentname.CleanTitle).
func CleanTitle(title, host string, agentID session.AgentID) string {
	return agentname.CleanTitle(title, host, agentID)
}

// Gather reads every pane in one the engine exec, picks the window's target pane
// (the active one, else the last one focused, else the first) and records
// it in the window option @imux_last. The pane the user is looking at (the
// active pane of an attached session's current window) is marked seen
// (@imux_seen), which turns its "Done" into idle.
func (s *Source) Gather(ctx context.Context, self string) (Model, Window, error) {
	out, err := s.T.Run(ctx,
		engine.DelimCmd("me"), engine.Cmd{"display-message", "-p", "-t", self, "#{window_id}\t#{@imux_last}\t#{pane_width}\t#{pane_height}\t#{session_name}\t#{window_width}\t#{@imux_tab_auto}\t#{@imux_tab_state}\t#{@imux_fold}\t#{@imux_view}\t#{@imux_collapsed}\t#{@imux_terminal}\t#{@imux_reveal}\t" + PanesFormat + "\t#{session_windows}\t#{window_active}\t#{session_attached}\t#{" + OptSCMView + "}\t#{" + OptSCMSort + "}\t#{" + OptCommitAsk + "}\t#{" + engine.OptAppearance + "}\t#{" + OptSearchIn + "}\t#{" + OptSearch + "}\t#{" + editpane.OptEditorTab + "}"},
		engine.DelimCmd("clients"), engine.Cmd{"list-clients", "-F", "#{client_name}\t#{client_session}\t#{client_activity}\t#{client_control_mode}\t#{client_termname}"},
		engine.DelimCmd("panes"), engine.Cmd{"list-panes", "-a", "-F", paneFormat})
	if err != nil {
		return Model{}, Window{}, err
	}
	sec := engine.Sections(out)
	win := Window{Self: self}
	var tabAuto, tabState string
	fold := map[string]bool{}
	view := ViewAgents
	closed, program := false, ""
	scmView, scmSort := "", ""
	if rows := engine.Rows(sec["me"], 24); len(rows) > 0 {
		win.EditorTab = strings.TrimSpace(rows[0][23]) == "1"
		scmView, scmSort, win.CommitAsk = rows[0][17], rows[0][18], rows[0][19]
		win.Appearance = strings.TrimSpace(rows[0][20])
		win.SearchIn, win.SearchSaved = strings.TrimSpace(rows[0][21]), strings.TrimSpace(rows[0][22])
		if v := rows[0][9]; v == "skills" {
			view = ViewAuto // the Skills view went into Jobs (v0.56, D66)
		} else if v == ViewExplorer || v == ViewSearch || v == ViewChanges || v == ViewAuto || v == ViewRemote || v == ViewEnv || v == ViewMCP || v == ViewPlugins {
			view = v
		}
		closed, program = rows[0][10] == "1", rows[0][11]
		win.Reveal, win.Panes = rows[0][12], rows[0][13]
		win.Windows, _ = strconv.Atoi(rows[0][14])
		win.Visible = rows[0][15] == "1" && rows[0][16] != "" && rows[0][16] != "0"
		r := rows[0]
		tabAuto, tabState = r[6], r[7]
		for _, f := range strings.Split(r[8], ",") {
			if f = strings.TrimSpace(f); f != "" {
				fold[f] = true
			}
		}
		win.ID, win.Last, win.Session = r[0], r[1], r[4]
		win.Width, _ = strconv.Atoi(r[2])
		win.Height, _ = strconv.Atoi(r[3])
		win.WinW, _ = strconv.Atoi(r[5])
	}
	var best int64 = -1
	term := ""
	for _, r := range engine.Rows(sec["clients"], 5) {
		if r[1] != win.Session || r[3] == "1" {
			continue
		}
		act, _ := strconv.ParseInt(r[2], 10, 64)
		if act > best {
			best, win.Client, term = act, r[0], r[4]
		}
	}

	now := s.Now()
	host := s.host()
	type raw struct {
		row     PaneRow
		active  bool // active pane of its window's active window
		looked  bool // ... of an attached session: the user sees it
		cwd     string
		session string
		window  string
		empty   bool   // the "No agents" pane
		env     string // @imux_env (D84)
		view    bool   // a view of another computer: not listed (D167)
	}
	var all []raw
	var seen []engine.Cmd
	var open []OpenGroup // the project's editor panes (OPEN FILES, D142)
	usedEditor, editorCwd := "", ""
	// This window's editor panes' tabs (OptFiles): the Editor tab is named
	// after its file (D153).
	editorFiles := map[string]string{}
	var editorOnly []raw // a session's editor panes: its project stays listed with them alone (D143)
	for _, r := range engine.Rows(sec["panes"], paneFields) {
		if r[1] == RoleSidebar {
			continue
		}
		if r[1] == editpane.RoleEditor {
			// Not an agent, never the target (D138).
			if r[11] == win.ID && r[6] != "1" {
				win.Editor = r[0]
				editorFiles[r[0]] = r[23]
				usedEditor = strings.TrimSpace(r[25])
				if editorCwd = r[7]; editorCwd == "" {
					editorCwd = r[8]
				}
			}
			if r[6] != "1" {
				e := raw{session: r[9], cwd: r[7], window: r[11]}
				if e.cwd == "" {
					e.cwd = r[8]
				}
				editorOnly = append(editorOnly, e)
			}
			if r[9] == win.Session && r[6] != "1" {
				if g, ok := openGroup(r[0], r[23]); ok {
					if r[11] != win.ID {
						g.Tab = strings.TrimSpace(r[24])
					}
					open = append(open, g)
				}
			}
			continue
		}
		p := raw{
			row:    PaneRow{ID: r[0], Agent: session.AgentID(r[2]), Label: r[3], Name: r[10]},
			active: r[5] == "1" && r[12] == "1", cwd: r[7], session: r[9], window: r[11],
			empty: r[1] == RoleEmpty, env: r[21], view: r[26] != "",
		}
		p.row.Approved, _ = strconv.Atoi(strings.TrimSpace(r[22]))
		p.row.Rank, _ = strconv.Atoi(strings.TrimSpace(r[27]))
		p.row.Commander = p.row.Agent != "" && strings.TrimSpace(r[28]) == "1"
		p.looked = p.active && r[19] != "" && r[19] != "0"
		if p.cwd == "" {
			p.cwd = r[8]
		}
		stateAt, doneAt, seenAt, start := unix(r[15]), unix(r[16]), unix(r[17]), unix(r[18])
		if p.row.Agent != "" {
			p.row.Title = CleanTitle(r[20], host, p.row.Agent)
		}
		switch {
		case stateAt > 0:
			p.row.Since = time.Unix(stateAt, 0)
		case start > 0:
			p.row.Since = time.UnixMilli(start)
		}
		switch {
		case r[6] == "1":
			p.row.State = StateExited
		case p.row.Agent == "":
			p.row.State = StateShell
		case r[4] == StateWorking:
			p.row.State = StateWorking
		case r[4] == StateBlocked:
			p.row.State = StateBlocked
		case doneAt > seenAt && !p.looked:
			p.row.State = StateDone
		default:
			p.row.State = StateIdle
		}
		if p.looked && doneAt > seenAt {
			seen = append(seen, engine.Cmd{"set-option", "-p", "-q", "-t", p.row.ID, OptSeen, strconv.FormatInt(now.Unix(), 10)})
		}
		// The user looks at the pane: the "✓ N" it gathered while they were
		// away starts over (D112).
		if p.looked && p.row.Approved > 0 {
			seen = append(seen, engine.Cmd{"set-option", "-p", "-q", "-t", p.row.ID, OptApproved, "0"})
		}
		all = append(all, p)
	}
	if len(seen) > 0 {
		_, _ = s.T.Run(ctx, seen...)
	}
	var panes []raw // this window's
	for _, p := range all {
		if p.window == win.ID {
			panes = append(panes, p)
		}
	}
	editorTab := len(panes) == 0 && win.EditorTab && win.Editor != ""
	if len(panes) == 0 && !editorTab {
		win.Alone = true
		return Model{}, win, nil
	}
	m := Model{
		Now: now, Fold: fold, View: view, Closed: closed, Icons: s.iconTheme(term, program),
		SCMView: scmView, SCMSort: scmSort, SCMClosed: s.SCMClosed,
	}
	var cur session.AgentID // the target's agent ("" for none)
	cwd := editorCwd
	if editorTab {
		// The project's Editor tab (D143): its editor is the target (+
		// starts an agent beside it, files open there); no chat to go on.
		m.Target, m.NoAgents = win.Editor, true
	} else {
		// The target: the active pane, else the one focused last, else the
		// first; an agent or terminal before the "No agents" pane.
		target := -1
		for i, p := range panes {
			if p.active && !p.empty {
				target = i
			}
		}
		if target < 0 {
			for i, p := range panes {
				if p.row.ID == win.Last && !p.empty {
					target = i
				}
			}
		}
		for i, p := range panes {
			if target < 0 && !p.empty {
				target = i
			}
		}
		if target < 0 {
			target = 0
		}
		panes[target].row.Target = true
		m.Target, m.NoAgents, m.TargetEnv = panes[target].row.ID, panes[target].empty, panes[target].env
		cwd = panes[target].cwd
		if panes[target].row.State != StateExited && !m.NoAgents {
			cur = panes[target].row.Agent
		}
	}
	m.OpenCur, m.OpenFiles = openGroups(open, usedEditor)
	if m.Target != win.Last && win.ID != "" {
		_, _ = s.T.Run(ctx, engine.Cmd{"set-option", "-w", "-t", win.ID, OptLast, m.Target})
		win.Last = m.Target
	}

	st, _ := state.Read()
	if st == nil {
		st = &state.State{}
	}
	if update.Newer(st.Latest, version.Version) {
		m.Update = st.Latest
	}
	limited := func(id session.AgentID, env string) string {
		l := st.ActiveLimit(state.LimitKey(string(id), env), now) // the pane's account (D214)
		if l == nil || !l.Blocking() {
			return ""
		}
		t := l.ResetAt
		if t.IsZero() {
			t = l.ExpiresAt
		}
		return textfmt.Clock(now, t)
	}
	fill := func(row PaneRow, env string) PaneRow {
		if row.Agent != "" {
			row.Limited = limited(row.Agent, env)
			if row.Label == "" {
				row.Label = session.ShortName(row.Agent)
			}
		}
		return row
	}
	for _, p := range panes {
		if !p.empty {
			m.Panes = append(m.Panes, fill(p.row, p.env))
		}
	}
	// The tab bar shows this window's name and state (§9.3 "Tabs").
	if win.ID != "" {
		var set []engine.Cmd
		name := TabName(m.Panes)
		switch {
		case editorTab:
			// Named after the file its editor used last shows (D153); kept
			// until that editor has recorded its tabs.
			ed := usedEditor
			if _, ok := editorFiles[ed]; !ok {
				ed = win.Editor
			}
			name = tabAuto
			if t, ok := editpane.ParseTabs(editorFiles[ed]); ok && t.Title() != "" {
				name = t.Title()
			}
		case m.NoAgents:
			name = i18n.T("sidebar.no_agents")
		}
		if name != tabAuto {
			set = append(set, engine.Cmd{"set-option", "-w", "-q", "-t", win.ID, OptTabAuto, name})
		}
		if st := TabState(m.Panes); st != tabState {
			set = append(set, engine.Cmd{"set-option", "-w", "-q", "-t", win.ID, OptTabState, st})
		}
		if len(set) > 0 {
			_, _ = s.T.Run(ctx, set...)
		}
	}
	// Projects: one per session, by name, then by session, whichever is
	// current: moving to a project leaves the list as it was (D187).
	bySession := map[string]*ProjectRow{}
	cwdOf := map[string]string{}
	var order []string
	for _, p := range all {
		pr := bySession[p.session]
		if pr == nil {
			pr = &ProjectRow{Session: p.session, Name: filepath.Base(p.cwd), Dir: p.cwd, Current: p.session == win.Session}
			bySession[p.session] = pr
			cwdOf[p.session] = p.cwd
			order = append(order, p.session)
		}
		if p.empty || p.view {
			continue // the project stays listed, without agents; a view of another computer is not one of its panes (D167)
		}
		row := fill(p.row, p.env)
		row.Target = p.row.ID == m.Target
		pr.Panes = append(pr.Panes, row)
	}
	for _, e := range editorOnly {
		// A project whose agents are all gone but its Editor tab's editor
		// stays listed, as with the "No agents" pane (D143).
		if bySession[e.session] == nil {
			bySession[e.session] = &ProjectRow{Session: e.session, Name: filepath.Base(e.cwd), Dir: e.cwd, Current: e.session == win.Session}
			cwdOf[e.session] = e.cwd
			order = append(order, e.session)
		}
	}
	// In the user's order (D205), then by name.
	place := projectPlaces(st.ProjectOrder)
	sort.SliceStable(order, func(i, j int) bool {
		return projectBefore(bySession[order[i]], bySession[order[j]], place)
	})
	order = s.nestWorktrees(ctx, order, bySession, cwdOf, place)
	for _, pr := range bySession {
		SortPanes(pr.Panes)
	}
	if ms, err := machine.Load(); err == nil {
		for _, x := range ms {
			m.Machines = append(m.Machines, MachineView{Name: x.Name, State: machine.ReadState(x.Name)})
		}
	}
	if ps, err := peer.Load(); err == nil {
		for _, x := range ps {
			st := peer.ReadState(x.Name)
			if x.Off {
				st.Status = peer.StatusOff
			}
			can := !x.Off && st.Status == machine.StatusOK && !st.Guest && !st.ReadOnly
			m.Machines = append(m.Machines, MachineView{Name: x.Name, State: st.State, Peer: true, ReadOnly: st.ReadOnly, CanAct: can})
		}
	}
	due := "" // the other project whose repository this look reads again
	if win.Visible {
		var dirs []string
		for _, name := range order {
			if dir := cwdOf[name]; dir != "" && !bySession[name].Current {
				dirs = append(dirs, dir)
			}
		}
		due = s.longestDue(dirs)
	}
	for _, name := range order {
		pr := bySession[name]
		if dir := cwdOf[name]; dir != "" && !pr.Current {
			ttl := anyAge
			if dir == due {
				ttl = gitTTL
			}
			if gi := s.gitInfoTTL(ctx, dir, ttl); gi.State == gitinfo.OK {
				pr.Branch, pr.Dirty = gi.Branch, gi.StatusTotal > 0
			}
		}
		m.Projects = append(m.Projects, *pr)
	}

	bins := s.resolved(st)
	for _, a := range agent.Ordered(s.Cfg) {
		m.Agents = append(m.Agents, AgentRow{
			ID: a.ID, Name: a.Short, Vendor: a.Vendor, Key: a.Key, Installed: bins[a.ID].Installed,
			Limited: limited(a.ID, m.TargetEnv), Current: a.ID == cur, // the target pane's account (D214)
		})
	}

	m.Project, m.CWD = filepath.Base(cwd), cwd
	ttl := anyAge // nobody sees it: a switch to it gathers again
	if win.Visible {
		ttl = FreshTTL // what the user sees: files an agent or editor wrote show soon
	}
	if cwd != "" {
		gi := s.gitInfoTTL(ctx, cwd, ttl)
		if gi.State == gitinfo.OK {
			m.Git, m.Branch, m.Changed = true, gi.Branch, gi.StatusTotal
			m.Changes = ParseStatus(gi.Status)
			if len(m.Changes) > 0 {
				ns := s.numstat(ctx, cwd, gi.Status, ttl)
				for i := range m.Changes {
					if n, ok := ns[m.Changes[i].Path]; ok {
						m.Changes[i].Added, m.Changes[i].Removed = n[0], n[1]
					}
				}
			}
			for i := range m.Projects {
				if m.Projects[i].Current {
					m.Projects[i].Branch, m.Projects[i].Dirty = gi.Branch, gi.StatusTotal > 0
				}
			}
		}
	}
	if m.View == ViewExplorer && cwd != "" {
		m.Tree = BuildTree(cwd, s.Expanded, m.Changes, s.ShowHidden())
	}
	if m.View == ViewChanges && cwd != "" {
		m.SCM = s.scmStatus(ctx, cwd, win.Visible)
	}
	gatherAuto(&m, cwd, skills.Root)
	if m.View == ViewRemote {
		m.Access = readAccess(phone.DefaultStore())
	}
	if m.View == ViewEnv {
		m.Envs = gatherEnvs()
	}
	if m.View == ViewMCP {
		m.MCP, m.MCPCLIs = gatherMCP(s.Cfg, bins, cwd)
	}
	if m.View == ViewPlugins {
		m.PluginRows = gatherPlugins()
	}
	m.PluginRail = gatherPluginRail()
	return m, win, nil
}

// RefreshAll signals every sidebar on the server to redraw (one the engine exec).
// Hooks, imux commands and the watcher call it after something changed.
func RefreshAll(ctx context.Context, t *engine.Client) {
	out, err := t.Run(ctx, engine.Cmd{"list-panes", "-a", "-F", "#{" + OptPID + "}"})
	if err != nil {
		return
	}
	var pids []int
	for _, line := range strings.Split(out, "\n") {
		if pid, err := strconv.Atoi(strings.TrimSpace(line)); err == nil && pid > 1 {
			pids = append(pids, pid)
		}
	}
	sort.Ints(pids)
	for _, pid := range pids {
		signalRedraw(pid)
	}
}

// ParseStatus turns `git status --short` lines into rows: "?? notes.md" is
// "?", "R  a -> b" keeps b.
func ParseStatus(lines []string) []ChangeRow {
	var out []ChangeRow
	for _, l := range lines {
		if len(l) < 4 {
			continue
		}
		st := strings.TrimSpace(l[:2])
		if st == "??" {
			st = "?"
		}
		if len(st) > 1 {
			st = st[:1]
		}
		path := strings.TrimSpace(l[3:])
		if _, after, ok := strings.Cut(path, " -> "); ok {
			path = after
		}
		out = append(out, ChangeRow{Status: st, Path: unquotePath(path)})
	}
	return out
}

// unquotePath undoes git's quoting of a path ("a\"b", "\303\274.go": C
// escapes, octal bytes), which core.quotePath=false leaves only for names
// with quotes, backslashes or control characters.
func unquotePath(p string) string {
	if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
		if u, err := strconv.Unquote(p); err == nil {
			return u
		}
		return strings.Trim(p, `"`)
	}
	return p
}

// scmStatus is what Source Control shows of dir. Actions change it and
// signal a redraw, so it is read at every one that something caused; one a
// ticker caused takes the last one while the repository rests, and one
// nobody sees always does: a switch to the panel gathers again (D249).
func (s *Source) scmStatus(ctx context.Context, dir string, visible bool) *gitops.Status {
	s.mu.Lock()
	c := s.scm
	s.mu.Unlock()
	known := c.dir == dir && (c.st != nil || c.rest == maxRest)
	if known && (!visible || s.Timed && s.Now().Sub(c.at) < c.rest) {
		return c.st
	}
	start := s.Now()
	st, err := gitops.Read(ctx, dir)
	now := s.Now()
	rest := restAfter(now.Sub(start))
	if err != nil {
		st = nil
		if now.Sub(start) >= gitops.Timeout && c.dir == dir {
			st, rest = c.st, maxRest // git did not answer: what was known
		}
	}
	s.mu.Lock()
	s.scm = scmCache{dir: dir, st: st, at: now, rest: rest}
	s.mu.Unlock()
	return st
}

// numstat returns the added and removed lines per changed file of dir
// (git diff --numstat HEAD) whose git status --short lines are status. git
// is asked again when one of the files, or the list, changed, and every
// gitTTL all the same: a commit changes the lines too.
func (s *Source) numstat(ctx context.Context, dir string, status []string, ttl time.Duration) map[string][2]int {
	paths := trackedPaths(status)
	key := numKey(dir, status, paths)
	s.mu.Lock()
	c := s.git[dir]
	s.mu.Unlock()
	if c.num != nil && (ttl == anyAge || c.numKey == key && s.Now().Sub(c.numAt) < gitTTL) {
		return c.num
	}
	num := map[string][2]int{}
	if len(paths) > 0 {
		run := s.Numstat
		if run == nil {
			run = gitNumstat
		}
		out, ok := run(ctx, dir, paths)
		if !ok {
			return c.num // git did not answer: what was known, and ask again
		}
		num = gitops.ParseNumstat(out)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c = s.git[dir]
	c.num, c.numAt, c.numKey = num, s.Now(), key
	if s.git == nil {
		s.git = map[string]gitCache{}
	}
	s.git[dir] = c
	return num
}

// trackedPaths are the paths git status --short's lines name, relative to
// the directory it ran in; a rename's both, without untracked files.
func trackedPaths(status []string) []string {
	var out []string
	for _, l := range status {
		if len(l) < 4 || l[:2] == "??" {
			continue
		}
		p := strings.TrimSpace(l[3:])
		if strings.ContainsAny(l[:2], "RC") {
			// git quotes a name with a space in it, so this is the arrow's.
			if from, to, ok := strings.Cut(p, " -> "); ok && !strings.HasPrefix(p, `"`) {
				out = append(out, from)
				p = to
			} else if i := strings.Index(p, `" -> `); i > 0 {
				out = append(out, unquotePath(p[:i+1]))
				p = p[i+len(`" -> `):]
			}
		}
		out = append(out, unquotePath(p))
	}
	return out
}

// numKey tells whether the changed files are still as they were: the status
// lines, and each file's size and time.
func numKey(dir string, status, paths []string) string {
	var b strings.Builder
	for _, l := range status {
		b.WriteString(l + "\n")
	}
	for _, p := range paths {
		if fi, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); err == nil {
			fmt.Fprintf(&b, "%d %d\n", fi.Size(), fi.ModTime().UnixNano())
		} else {
			b.WriteString("-\n")
		}
	}
	return b.String()
}

// gitNumstat runs git diff --numstat -z HEAD for paths of dir (2 s at most),
// taking no lock (gitops.NoLocksArgs): an action run meanwhile would find
// it. Without paths git would compare the whole tree (D249).
func gitNumstat(ctx context.Context, dir string, paths []string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	args := append(append([]string{"--literal-pathspecs", "-C", dir}, gitops.NoLocksArgs...), "diff", "--numstat", "-z", "HEAD", "--")
	cmd := exec.CommandContext(ctx, "git", append(args, paths...)...)
	cmd.Env = append(os.Environ(), gitops.NoLocksEnv...)
	sysx.KillTreeOnCancel(cmd)
	cmd.WaitDelay = 500 * time.Millisecond
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", false
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return "", true // no commits yet: nothing to compare with
	}
	return string(out), true
}

// ShowHidden reports whether the explorer shows names starting with a dot
// ([explorer] show_hidden: ⋯ → Show Hidden Files, D63).
func (s *Source) ShowHidden() bool {
	return s != nil && s.Cfg != nil && s.Cfg.Explorer.ShowHidden
}

// Forget makes the next gather read dir's repository anew (Refresh). What is
// known of it stays, for a read that hits its time limit.
func (s *Source) Forget(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scm = scmCache{}
	if c, ok := s.git[dir]; ok {
		c.at, c.rest, c.numKey = time.Time{}, 0, ""
		s.git[dir] = c
	}
}

// Reload reads the config again when its file changed (Settings); it
// reports whether it did.
func (s *Source) Reload() bool {
	if s.CfgPath == "" {
		return false
	}
	mod := config.ModTime(s.CfgPath)
	if mod.Equal(s.cfgMod) {
		return false
	}
	s.cfgMod = mod
	cfg, _, err := config.Load(s.CfgPath)
	if err != nil || cfg == nil {
		return false
	}
	s.Cfg = cfg
	return true
}

// iconTheme is the rail's icon theme: the configured one, or for "auto" the
// editor's icons when the terminal draws them (termfont: Ghostty, WezTerm,
// kitty, or Terminal.app / iTerm2 / VS Code with a Nerd Font), else emoji.
// term is the client's terminal name, program the TERM_PROGRAM imux was
// started from (@imux_terminal).
func (s *Source) iconTheme(term, program string) string {
	cfg := ""
	if s.Cfg != nil {
		cfg = s.Cfg.Workspace.Icons
	}
	switch cfg {
	case IconsNerd, IconsEmoji:
		return cfg
	}
	if termfont.NerdFont(term) || s.nerdProgram(program) {
		return IconsNerd
	}
	return IconsEmoji
}

// IconTheme is the icon theme a popup draws with: the configured one, else
// the editor's icons when the terminal (TERM_PROGRAM, or Windows' under WSL)
// uses a Nerd Font.
func IconTheme(cfg *config.Config) string {
	s := &Source{Cfg: cfg}
	return s.iconTheme(os.Getenv("TERM"), os.Getenv("TERM_PROGRAM"))
}

// nerdProgram is termfont.NerdFont(program), asked once per program (it
// reads the terminal's preferences). An unknown program ("") is asked too:
// under WSL that is Windows' default terminal.
func (s *Source) nerdProgram(program string) bool {
	if s.nerd == nil {
		s.nerd = map[string]bool{}
	}
	v, ok := s.nerd[program]
	if !ok {
		v = NerdFontFor(program)
		s.nerd[program] = v
	}
	return v
}

// NerdFontFor is termfont.NerdFont; tests replace it.
var NerdFontFor = termfont.NerdFont

// mainOf is dir's repository's main worktree when dir is a linked worktree
// ("" otherwise), asked once per folder.
func (s *Source) mainOf(ctx context.Context, dir string) string {
	s.mu.Lock()
	m, ok := s.mains[dir]
	s.mu.Unlock()
	if ok {
		return m
	}
	find := s.MainWorktree
	if find == nil {
		find = gitops.MainWorktree
	}
	m = find(ctx, dir)
	s.mu.Lock()
	if s.mains == nil {
		s.mains = map[string]string{}
	}
	s.mains[dir] = m
	s.mu.Unlock()
	return m
}

// projectPlaces is each folder's place in the user's project order (D205).
func projectPlaces(order []string) map[string]int {
	place := make(map[string]int, len(order))
	for i, dir := range order {
		if d := filepath.Clean(dir); dir != "" {
			if _, ok := place[d]; !ok {
				place[d] = i
			}
		}
	}
	return place
}

// projectBefore orders projects: those the user placed first, in their
// order (D205); then by name, then by session, so two of the same name
// never swap (D187).
func projectBefore(a, b *ProjectRow, place map[string]int) bool {
	pa, oka := place[filepath.Clean(a.Dir)]
	pb, okb := place[filepath.Clean(b.Dir)]
	if a.Dir == "" {
		oka = false
	}
	if b.Dir == "" {
		okb = false
	}
	switch {
	case oka && okb && pa != pb:
		return pa < pb
	case oka != okb:
		return oka
	case a.Name != b.Name:
		return a.Name < b.Name
	}
	return a.Session < b.Session
}

// SortPanes orders a project's agents: those with a place first, in its
// order (D205), then the others in their panes' order.
func SortPanes(ps []PaneRow) {
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i].Rank, ps[j].Rank
		if a > 0 && b > 0 {
			return a < b
		}
		return a > 0 && b <= 0
	})
}

// nestWorktrees puts each project that is a linked worktree right under
// its repository's project, when that is open (D72); the group of the
// current project stays first.
func (s *Source) nestWorktrees(ctx context.Context, order []string, rows map[string]*ProjectRow, cwdOf map[string]string, place map[string]int) []string {
	byDir := map[string]string{}
	for _, name := range order {
		byDir[filepath.Clean(cwdOf[name])] = name
	}
	parent := map[string]string{}
	for _, name := range order {
		if dir := cwdOf[name]; dir != "" {
			if main := s.mainOf(ctx, dir); main != "" {
				if p, ok := byDir[filepath.Clean(main)]; ok && p != name {
					parent[name] = p
					rows[name].Worktree = true
				}
			}
		}
	}
	if len(parent) == 0 {
		return order
	}
	children := map[string][]string{}
	var roots []string
	for _, name := range order {
		if p, ok := parent[name]; ok {
			children[p] = append(children[p], name)
			continue
		}
		roots = append(roots, name)
	}
	// The groups keep the projects' order, whichever is current (D187).
	var out []string
	for _, r := range roots {
		cs := children[r]
		sort.SliceStable(cs, func(i, j int) bool {
			return projectBefore(rows[cs[i]], rows[cs[j]], place)
		})
		out = append(append(out, r), cs...)
	}
	return out
}
