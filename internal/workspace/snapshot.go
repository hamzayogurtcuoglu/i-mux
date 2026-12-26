package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
)

// PaneSnap is one agent pane or terminal of a saved tab (§9.3 "Recent and
// restore").
type PaneSnap struct {
	Agent session.AgentID `json:"agent,omitempty"` // "" for a shell
	Name  string          `json:"name,omitempty"`
	Run   *TrailEntry     `json:"run,omitempty"` // the pane's current run
	Env   string          `json:"env,omitempty"` // its environment's name (D84)
	// Shell marks a live terminal: the engine's default shell, no agent
	// (D150). Restore starts a shell in Dir, the folder its shell was in.
	Shell bool   `json:"shell,omitempty"`
	Dir   string `json:"dir,omitempty"`
	// Rank is its place among the project's agents, as the user dragged it
	// (@imux_rank, D205); Restore sets it again.
	Rank int `json:"rank,omitempty"`
}

// TabSnap is one saved tab (window).
type TabSnap struct {
	Name    string     `json:"name,omitempty"` // the user's tab name
	Layout  string     `json:"layout,omitempty"`
	Active  bool       `json:"active,omitempty"`
	Sidebar bool       `json:"sidebar,omitempty"`
	Panes   []PaneSnap `json:"panes"`
	// Editor is the tab's editor pane: its tabs, brought back with it
	// (T131.3).
	Editor *editpane.Tabs `json:"editor,omitempty"`
	// Editors are its other editor panes, side by side (D144).
	Editors []editpane.Tabs `json:"editors,omitempty"`
	// Order is its panes in the window's order, the one Layout's cells
	// take: "sidebar", "pane:<i>" (Panes[i]) and "editor:<k>" (Editor,
	// then Editors), so a restore puts them back in it (D144).
	Order []string `json:"order,omitempty"`
	// EditorTab is the project's Editor tab (D143): made again with its
	// editor's files, though it has no agent.
	EditorTab bool `json:"editor_tab,omitempty"`
}

// ProjectSnap is a saved project: its folder and tabs.
type ProjectSnap struct {
	Dir    string    `json:"dir"`
	Tabs   []TabSnap `json:"tabs"`
	Server string    `json:"server,omitempty"` // the engine server it was open in
	Open   bool      `json:"open,omitempty"`
	At     int64     `json:"at"` // unix seconds
}

// Agents counts the project's agent panes.
func (p ProjectSnap) Agents() int {
	n := 0
	for _, t := range p.Tabs {
		for _, q := range t.Panes {
			if q.Agent != "" {
				n++
			}
		}
	}
	return n
}

// Snapshots is ~/.imux/workspace.json.
type Snapshots struct {
	Projects []ProjectSnap `json:"projects"`
}

// MaxSnapshots bounds the projects kept.
const MaxSnapshots = 30

// Find returns the snapshot of dir.
func (s *Snapshots) Find(dir string) *ProjectSnap {
	for i := range s.Projects {
		if s.Projects[i].Dir == dir {
			return &s.Projects[i]
		}
	}
	return nil
}

// LoadSnapshots reads the snapshot file (empty when missing or broken).
func LoadSnapshots() *Snapshots {
	s := &Snapshots{}
	if b, err := os.ReadFile(paths.WorkspaceFile()); err == nil {
		_ = json.Unmarshal(b, s)
	}
	return s
}

// Save writes the snapshot file atomically (0600).
func (s *Snapshots) Save() error {
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	if err := paths.EnsureDir(paths.Home()); err != nil {
		return err
	}
	tmp := paths.WorkspaceFile() + ".tmp"
	if err := paths.WriteFile(tmp, b); err != nil {
		return err
	}
	return os.Rename(tmp, paths.WorkspaceFile())
}

const snapFormat = "#{session_path}\t#{window_index}\t#{@imux_tab}\t#{window_layout}\t#{window_active}\t#{@imux_role}\t#{@imux_agent}\t#{@imux_name}\t#{pane_dead}\t#{@imux_trail}\t#{@imux_env}\t#{" + editpane.OptFiles + "}\t#{" + editpane.OptEditorTab + "}" +
	// A terminal's folder and the command a pane was started with (D150), its place (D205).
	"\t#{pane_current_path}\t#{pane_start_command}\t#{" + sidebar.OptRank + "}"

// ServerID identifies the running engine server ("" when none runs).
func (w *WS) ServerID(ctx context.Context) string {
	out, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "#{pid}-#{start_time}"})
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Capture reads every open project of the server.
func (w *WS) Capture(ctx context.Context) ([]ProjectSnap, error) {
	out, err := w.T.Run(ctx, engine.Cmd{"list-panes", "-a", "-F", snapFormat})
	if err != nil {
		return nil, err
	}
	var projects []ProjectSnap
	byDir := map[string]int{}
	tabOf := map[string]int{} // dir + window index → tab
	for _, r := range engine.Rows(out, 16) {
		dir := r[0]
		pi, ok := byDir[dir]
		if !ok {
			pi = len(projects)
			byDir[dir] = pi
			projects = append(projects, ProjectSnap{Dir: dir})
		}
		pr := &projects[pi]
		key := dir + "\x00" + r[1]
		ti, ok := tabOf[key]
		if !ok {
			ti = len(pr.Tabs)
			tabOf[key] = ti
			pr.Tabs = append(pr.Tabs, TabSnap{Name: r[2], Layout: r[3], Active: r[4] == "1"})
		}
		tab := &pr.Tabs[ti]
		tab.EditorTab = tab.EditorTab || strings.TrimSpace(r[12]) == "1"
		if r[5] == sidebar.RoleSidebar {
			tab.Sidebar = true
			tab.Order = append(tab.Order, "sidebar")
			continue
		}
		if r[5] == editpane.RoleEditor {
			// The editor (D138): its tabs, not a pane to start.
			if t, ok := editpane.ParseTabs(r[11]); ok {
				if tab.Editor == nil {
					tab.Editor = &t
					tab.Order = append(tab.Order, "editor:0")
				} else {
					tab.Editors = append(tab.Editors, t)
					tab.Order = append(tab.Order, "editor:"+strconv.Itoa(len(tab.Editors)))
				}
			}
			continue
		}
		if r[5] == sidebar.RoleEmpty {
			continue // "No agents": nothing to bring back
		}
		tab.Order = append(tab.Order, "pane:"+strconv.Itoa(len(tab.Panes)))
		ps := PaneSnap{Name: r[7], Env: r[10]}
		ps.Rank, _ = strconv.Atoi(strings.TrimSpace(r[15]))
		switch {
		case r[8] == "1":
		case r[6] != "":
			ps.Agent = session.AgentID(r[6])
			if l := ParseTrail(r[9]).Last(); l != nil && l.Agent == ps.Agent {
				e := *l
				ps.Run = &e
			}
		case strings.TrimSpace(r[14]) == "":
			// A terminal: the engine's default shell (D150), not a program
			// i-mux or the user started in the pane.
			ps.Shell, ps.Dir, ps.Env = true, r[13], ""
		}
		tab.Panes = append(tab.Panes, ps)
	}
	return projects, nil
}

// Merge records the open projects of server at now: they replace their
// folders' snapshots; projects of this server that are gone were closed;
// those of an earlier server stay as they were (they died with it).
func (s *Snapshots) Merge(open []ProjectSnap, server string, now time.Time) {
	seen := map[string]bool{}
	for _, p := range open {
		p.Open, p.Server, p.At = true, server, now.Unix()
		seen[p.Dir] = true
		if old := s.Find(p.Dir); old != nil {
			*old = p
		} else {
			s.Projects = append(s.Projects, p)
		}
	}
	for i := range s.Projects {
		p := &s.Projects[i]
		if !seen[p.Dir] && p.Open && p.Server == server {
			p.Open = false
		}
	}
	sort.SliceStable(s.Projects, func(i, j int) bool { return s.Projects[i].At > s.Projects[j].At })
	if len(s.Projects) > MaxSnapshots {
		s.Projects = s.Projects[:MaxSnapshots]
	}
}

// SaveSnapshot captures the open projects into the snapshot file.
func (w *WS) SaveSnapshot(ctx context.Context) error {
	server := w.ServerID(ctx)
	if server == "" {
		return nil
	}
	open, err := w.Capture(ctx)
	if err != nil {
		return err
	}
	s := LoadSnapshots()
	s.Merge(open, server, w.Now())
	return s.Save()
}

// markClosed records that the project of dir was closed on purpose.
func markClosed(dir string) {
	s := LoadSnapshots()
	if p := s.Find(dir); p != nil && p.Open {
		p.Open = false
		_ = s.Save()
	}
}

// Interrupted lists the projects that were open in an earlier engine server
// (it went away, e.g. with a reboot or a quit) and are not open now, with
// or without agents (D75).
func (s *Snapshots) Interrupted(server string, open map[string]bool) []ProjectSnap {
	var out []ProjectSnap
	for _, p := range s.Projects {
		if p.Open && p.Server != server && !open[p.Dir] {
			out = append(out, p)
		}
	}
	return out
}

// Restore recreates a saved project: a session in its folder, a window per
// tab, a pane per agent (each resuming its conversation when it can), the
// names, sidebars and layouts (§9.3 "Recent and restore"). A project with
// no agent to start comes back with its "No agents" pane (D75).
func (w *WS) Restore(ctx context.Context, f *sources.Finder, snap *ProjectSnap) (*StartResult, error) {
	name := SessionName(snap.Dir)
	if ok, err := w.HasSession(ctx, name); err != nil {
		return nil, err
	} else if ok {
		return &StartResult{Session: name}, nil
	}
	if fi, err := os.Stat(snap.Dir); err != nil || !fi.IsDir() {
		return nil, errors.New("folder gone: " + paths.Shorten(snap.Dir))
	}
	res := &StartResult{Session: name, Created: true}
	activeWin := ""
	var later []TabSnap // Editor tabs before the first agent's (D143)
	for _, tab := range snap.Tabs {
		panes := w.panesOf(tab)
		if len(panes) == 0 {
			switch {
			case !tab.EditorTab || tab.Editor == nil:
			case res.Pane == "":
				later = append(later, tab) // made once the session is
			default:
				if pane := w.reopenEditorTab(ctx, name, snap.Dir, tab); pane != "" && tab.Active {
					activeWin = pane
				}
			}
			continue
		}
		first := ""
		ids := map[string]string{} // the panes made, by their Order keys
		made := 0
		for _, rp := range panes {
			p, i := rp.PaneSnap, rp.at
			dir := snap.Dir
			if p.Shell {
				dir = shellDir(p.Dir, snap.Dir)
			}
			var create func(cmd []string) engine.Cmd
			target := "" // a split or a window: the options' current pane
			switch {
			case first != "":
				create = func(cmd []string) engine.Cmd {
					// No -d: the options that follow in the batch go to the
					// new pane, which must be the current one.
					return append(engine.Cmd{"split-window", "-h", "-t", first, "-c", dir, "-P", "-F", "#{pane_id}"}, cmd...)
				}
			case res.Pane == "":
				target = sessionTarget(name)
				create = func(cmd []string) engine.Cmd {
					return append(engine.Cmd{"new-session", "-d", "-s", name, "-c", dir, "-P", "-F", "#{pane_id}"}, cmd...)
				}
			default:
				create = func(cmd []string) engine.Cmd {
					return append(engine.Cmd{"new-window", "-t", "=" + name + ":", "-c", dir, "-P", "-F", "#{pane_id}"}, cmd...)
				}
			}
			var pane string
			var err error
			if p.Shell {
				// The engine's default shell (D150): no command.
				var out string
				if out, err = w.T.Run(ctx, create(nil)); err == nil {
					pane, err = newPaneID(out)
				}
			} else {
				l := Launch{Agent: p.Agent, CWD: snap.Dir, ResumeID: w.resumeID(ctx, f, p, snap.Dir), Env: p.Env, Commander: p.Run != nil && p.Run.Commander}
				pane, err = w.launchNew(ctx, l, target, create)
				if err != nil && l.ResumeID != "" {
					l.ResumeID = "" // start it fresh rather than lose the tab
					pane, err = w.launchNew(ctx, l, target, create)
				}
			}
			if err != nil {
				if res.Pane == "" {
					return nil, err
				}
				continue
			}
			made++
			ids["pane:"+strconv.Itoa(i)] = pane
			if first == "" {
				first = pane
				if res.Pane == "" {
					res.Pane = pane
				}
			}
			if p.Name != "" {
				_, _ = w.SetName(ctx, pane, p.Name)
			}
			if p.Rank > 0 {
				_, _ = w.T.Run(ctx, engine.Cmd{"set-option", "-p", "-q", "-t", pane, sidebar.OptRank, strconv.Itoa(p.Rank)})
			}
		}
		if first == "" {
			continue
		}
		if tab.Name != "" {
			_, _ = w.T.Run(ctx, engine.Cmd{"set-option", "-w", "-t", first, "@imux_tab", tab.Name})
		}
		if tab.Sidebar && w.Cfg.Workspace.Sidebar {
			if bar, err := w.AddSidebar(ctx, first); err == nil {
				ids["sidebar"] = bar
			}
		}
		for k, ed := range w.reopenEditor(ctx, first, snap.Dir, tab.Editor, tab.Editors) {
			ids["editor:"+strconv.Itoa(k)] = ed
		}
		if tab.Layout != "" && made == len(tab.Panes) && (len(tab.Order) == 0 || w.arrange(ctx, first, tab.Order, ids)) {
			_, _ = w.T.Run(ctx, engine.Cmd{"select-layout", "-t", first, tab.Layout})
		}
		if tab.Active {
			activeWin = first
		}
	}
	if res.Pane == "" {
		return w.restoreEmpty(ctx, name, snap)
	}
	for _, tab := range later {
		if pane := w.reopenEditorTab(ctx, name, snap.Dir, tab); pane != "" && tab.Active {
			activeWin = pane
		}
	}
	if activeWin != "" {
		_, _ = w.T.Run(ctx, engine.Cmd{"select-window", "-t", activeWin})
	}
	EnsureWatcher(w)
	return res, nil
}

// agentsOf lists the panes of tab that Restore starts: its agents that are
// installed.
func (w *WS) agentsOf(tab TabSnap) []PaneSnap {
	var panes []PaneSnap
	for _, p := range tab.Panes {
		if p.Agent != "" && w.Installed(p.Agent) {
			panes = append(panes, p)
		}
	}
	return panes
}

// restorePane is a pane Restore makes and its place in its tab's Panes.
type restorePane struct {
	PaneSnap
	at int
}

// panesOf lists the panes of tab that Restore makes, in order: its agents
// that are installed and its terminals (D150).
func (w *WS) panesOf(tab TabSnap) []restorePane {
	var panes []restorePane
	for i, p := range tab.Panes {
		if p.Shell || p.Agent != "" && w.Installed(p.Agent) {
			panes = append(panes, restorePane{p, i})
		}
	}
	return panes
}

// shellDir is where a restored terminal starts: the folder its shell was
// in, else the project's (gone, or not recorded).
func shellDir(dir, project string) string {
	if dir != "" {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
	}
	return project
}

// startsAgent reports whether Restore starts an agent of snap.
func (w *WS) startsAgent(snap *ProjectSnap) bool {
	for _, t := range snap.Tabs {
		if len(w.agentsOf(t)) > 0 {
			return true
		}
	}
	return false
}

// restoreEmpty brings back a project with no agent to start (D75): its
// session with the "No agents" pane, as closing its last agent leaves it
// (§9.3 "A project without agents"), and its sidebar unless none of its
// tabs had one.
func (w *WS) restoreEmpty(ctx context.Context, name string, snap *ProjectSnap) (*StartResult, error) {
	// The options that follow in the batch name the new session's pane:
	// new-session -d does not make it the current one (launchNew).
	cmds := append([]engine.Cmd{{"new-session", "-d", "-s", name, "-c", snap.Dir, "-P", "-F", "#{pane_id}", w.Self, "__empty"}},
		sidebar.EmptyOpts(sessionTarget(name), snap.Dir)...)
	out, err := w.T.Run(ctx, cmds...)
	if err != nil {
		return nil, err
	}
	pane := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
	if !strings.HasPrefix(pane, "%") {
		return nil, fmt.Errorf("engine: unexpected new pane id %q", pane)
	}
	bar := len(snap.Tabs) == 0
	for _, t := range snap.Tabs {
		bar = bar || t.Sidebar
	}
	if bar {
		w.maybeSidebar(ctx, pane)
	}
	for _, t := range snap.Tabs {
		if t.Editor != nil {
			w.reopenEditor(ctx, pane, snap.Dir, t.Editor, t.Editors)
			break
		}
	}
	EnsureWatcher(w)
	return &StartResult{Session: name, Pane: pane, Created: true}, nil
}

// reopenEditor brings a restored tab's editor pane back beside pane, with
// those of its files that are still there (T131.3), and its other editors
// right of it, side by side (D144). It returns the editor panes made, by
// their place in Editor and Editors ("" for one not made).
func (w *WS) reopenEditor(ctx context.Context, pane, dir string, tabs *editpane.Tabs, more []editpane.Tabs) []string {
	if tabs == nil {
		return nil
	}
	t := editpane.Target{Pane: pane, Root: dir}
	made := make([]string, 1+len(more))
	ed := ""
	if first := tabs.There(); len(first.Files) > 0 {
		ed, _ = editpane.Reopen(ctx, w.T, w.Self, t, first)
		made[0] = ed
	}
	for i, m := range more {
		next := m.There()
		if len(next.Files) == 0 {
			continue
		}
		var p string
		var err error
		if ed == "" {
			p, err = editpane.Reopen(ctx, w.T, w.Self, t, next)
		} else {
			p, err = editpane.ReopenBeside(ctx, w.T, w.Self, t, ed, next)
		}
		if err == nil && strings.HasPrefix(p, "%") {
			ed, made[i+1] = p, p
		}
	}
	return made
}

// arrange puts a restored tab's panes in the order they were in (Order), so
// that its layout's cells go to the same panes: ids are the panes made, by
// their keys. It reports whether the window holds exactly them, in that
// order now.
func (w *WS) arrange(ctx context.Context, pane string, order []string, ids map[string]string) bool {
	out, err := w.T.Run(ctx, engine.Cmd{"list-panes", "-t", pane, "-F", "#{pane_id}"})
	if err != nil {
		return false
	}
	cur := strings.Fields(out)
	if len(cur) != len(order) {
		return false
	}
	for i, key := range order {
		want := ids[key]
		j := slices.Index(cur, want)
		if want == "" || j < 0 {
			return false
		}
		if j == i {
			continue
		}
		if _, err := w.T.Run(ctx, engine.Cmd{"swap-pane", "-d", "-s", want, "-t", cur[i]}); err != nil {
			return false
		}
		cur[i], cur[j] = cur[j], cur[i]
	}
	return true
}

// reopenEditorTab brings a project's Editor tab back (D143) as its last
// tab, with those of its files still there and its sidebar; it returns the
// editor pane ("" when none came back).
func (w *WS) reopenEditorTab(ctx context.Context, session, dir string, tab TabSnap) string {
	files := tab.Editor.There()
	if len(files.Files) == 0 {
		return ""
	}
	t := editpane.Target{Root: dir, Tab: true}
	if tab.Sidebar && w.Cfg.Workspace.Sidebar {
		if t.Sidebar = w.Cfg.Workspace.SidebarWidth; t.Sidebar <= 0 {
			t.Sidebar = 30
		}
	}
	pane, err := editpane.ReopenTab(ctx, w.T, w.Self, t, session, files)
	if err != nil {
		return ""
	}
	if tab.Name != "" {
		_, _ = w.T.Run(ctx, engine.Cmd{"set-option", "-w", "-t", pane, "@imux_tab", tab.Name})
	}
	// Its other editors, side by side (D144), then the layout they had.
	ids := map[string]string{"editor:0": pane}
	ed := pane
	for i, m := range tab.Editors {
		if next := m.There(); len(next.Files) > 0 {
			if p, err := editpane.ReopenBeside(ctx, w.T, w.Self, t, ed, next); err == nil && strings.HasPrefix(p, "%") {
				ed, ids["editor:"+strconv.Itoa(i+1)] = p, p
			}
		}
	}
	if out, err := w.T.Run(ctx, engine.Cmd{"list-panes", "-t", pane, "-F", "#{pane_id}\t#{" + sidebar.OptRole + "}"}); err == nil {
		for _, r := range engine.Rows(out, 2) {
			if r[1] == sidebar.RoleSidebar {
				ids["sidebar"] = r[0]
			}
		}
	}
	if tab.Layout != "" && len(tab.Order) > 0 && w.arrange(ctx, pane, tab.Order, ids) {
		_, _ = w.T.Run(ctx, engine.Cmd{"select-layout", "-t", pane, tab.Layout})
	}
	return pane
}

// resumeID is the session a saved pane's agent resumes ("" = fresh): only
// the recorded session, or the one its run wrote (found by RefFor), never a
// look-alike.
func (w *WS) resumeID(ctx context.Context, f *sources.Finder, p PaneSnap, dir string) string {
	ac := w.Cfg.Agent(string(p.Agent))
	if p.Run == nil || !ac.Resume || len(ac.ResumeArgs) == 0 || f == nil {
		return ""
	}
	ref, err := w.RefFor(ctx, f, *p.Run, dir)
	if err != nil || ref.ID == "" {
		return ""
	}
	if p.Run.SessionID != "" && ref.ID != p.Run.SessionID && (p.Run.File == "" || ref.Path != p.Run.File) {
		return ""
	}
	if _, err := os.Stat(ref.Path); err != nil {
		return ""
	}
	return ref.ID
}

// Summary is "3 tabs · 4 agents" for the picker.
func (p ProjectSnap) Summary(tabs, agents func(n int) string) string {
	n := 0
	for _, t := range p.Tabs {
		for _, q := range t.Panes {
			if q.Agent != "" {
				n++
				break
			}
		}
	}
	return tabs(n) + " · " + agents(p.Agents())
}

// AbsDir cleans a folder path for comparisons.
func AbsDir(dir string) string {
	if a, err := filepath.Abs(dir); err == nil {
		return filepath.Clean(a)
	}
	return dir
}
