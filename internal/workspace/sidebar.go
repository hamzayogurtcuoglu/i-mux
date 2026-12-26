package workspace

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitinfo"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// IsSidebar reports whether p is a sidebar pane.
func (p *Pane) IsSidebar() bool { return p.Role == sidebar.RoleSidebar }

// IsEditor reports whether p is an editor pane (D138): i-mux's editor, not
// an agent or a terminal.
func (p *Pane) IsEditor() bool { return p.Role == editpane.RoleEditor }

// Target returns the pane commands given p act on: p itself, or for a
// sidebar the agent pane last focused in its window (@imux_last), else the
// window's first other pane.
func (w *WS) Target(ctx context.Context, p *Pane) (*Pane, error) {
	if !p.IsSidebar() {
		return p, nil
	}
	out, err := w.T.Run(ctx,
		engine.DelimCmd("panes"), engine.Cmd{"list-panes", "-t", p.ID, "-F", paneFormat},
		engine.DelimCmd("last"), engine.Cmd{"display-message", "-p", "-t", p.ID, "#{" + sidebar.OptLast + "}"})
	if err != nil {
		return nil, err
	}
	sec := engine.Sections(out)
	last := strings.TrimSpace(sec["last"])
	var first *Pane
	for _, r := range engine.Rows(sec["panes"], paneFields) {
		q := parsePane(r)
		if q.IsSidebar() || q.IsEditor() {
			continue
		}
		if q.ID == last {
			return q, nil
		}
		if first == nil {
			first = q
		}
	}
	if first == nil {
		return p, nil
	}
	return first, nil
}

// PaneTarget reads pane id and resolves it with Target.
func (w *WS) PaneTarget(ctx context.Context, id string) (*Pane, error) {
	p, err := w.Pane(ctx, id)
	if err != nil {
		return nil, err
	}
	return w.Target(ctx, p)
}

// sidebarCmd creates a sidebar left of the window of pane, full height,
// without taking the focus.
func (w *WS) sidebarCmd(pane string) engine.Cmd {
	width := w.Cfg.Workspace.SidebarWidth
	if width <= 0 {
		width = 30
	}
	return engine.Cmd{
		"split-window", "-h", "-b", "-f", "-d", "-l", strconv.Itoa(width), "-t", pane,
		"-P", "-F", "#{pane_id}", w.Self, "__sidebar",
	}
}

// EditorTarget is where a file opened from pane goes (D138, D143): beside
// the agent, or with editor_open = "tab" in the project's Editor tab, which
// gets a sidebar when the config wants them.
func (w *WS) EditorTarget(pane, root, client string) editpane.Target {
	t := editpane.Target{Pane: pane, Root: root, Client: client}
	if w.Cfg.EditorInTab() {
		t.Tab = true
		if w.Cfg.Workspace.Sidebar {
			if t.Sidebar = w.Cfg.Workspace.SidebarWidth; t.Sidebar <= 0 {
				t.Sidebar = 30
			}
		}
	}
	return t
}

// AddSidebar opens a sidebar in pane's window (when the config wants one).
func (w *WS) AddSidebar(ctx context.Context, pane string) (string, error) {
	out, err := w.T.Run(ctx, w.sidebarCmd(pane))
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
	_, err = w.T.Run(ctx,
		engine.Cmd{"set-option", "-p", "-t", id, sidebar.OptRole, sidebar.RoleSidebar},
		engine.Cmd{"set-option", "-p", "-t", id, "remain-on-exit", "off"},
		engine.Cmd{"set-option", "-p", "-t", id, "@imux_label", "i-mux"},
		engine.Cmd{"set-option", "-w", "-t", pane, sidebar.OptLast, pane},
		// Neither dragged nor dropped onto (D141); quiet for an older engine.
		engine.Cmd{"set-option", "-pq", "-t", id, engine.OptDragDrop, "off"})
	return id, err
}

// maybeSidebar adds a sidebar to a new window when configured; a failure
// only costs the sidebar.
func (w *WS) maybeSidebar(ctx context.Context, pane string) {
	if w.Cfg.Workspace.Sidebar {
		_, _ = w.AddSidebar(ctx, pane)
	}
}

// windowPanes lists the panes of pane's window.
func (w *WS) windowPanes(ctx context.Context, pane string) ([]*Pane, error) {
	out, err := w.T.Run(ctx, engine.Cmd{"list-panes", "-t", pane, "-F", paneFormat})
	if err != nil {
		return nil, err
	}
	var ps []*Pane
	for _, r := range engine.Rows(out, paneFields) {
		ps = append(ps, parsePane(r))
	}
	return ps, nil
}

// ToggleSidebar shows (on), hides (off) or flips (toggle) the sidebar of
// pane's window. It reports whether a sidebar is shown afterwards.
func (w *WS) ToggleSidebar(ctx context.Context, pane, mode string) (bool, error) {
	ps, err := w.windowPanes(ctx, pane)
	if err != nil {
		return false, err
	}
	var bars []string
	target := ""
	for _, p := range ps {
		if p.IsSidebar() {
			bars = append(bars, p.ID)
		} else if target == "" || p.ID == pane {
			target = p.ID
		}
	}
	show := len(bars) == 0
	switch mode {
	case "on":
		show = true
	case "off":
		show = false
	}
	if !show {
		// Remembered, so the watcher does not bring it back.
		_, _ = w.T.Run(ctx, engine.Cmd{"set-option", "-w", "-t", pane, OptSidebarOff, "1"})
		for _, id := range bars {
			_, _ = w.T.Run(ctx, engine.Cmd{"kill-pane", "-t", id})
		}
		return false, nil
	}
	_, _ = w.T.Run(ctx, engine.Cmd{"set-option", "-w", "-u", "-t", pane, OptSidebarOff})
	if len(bars) > 0 || target == "" {
		return len(bars) > 0, nil
	}
	_, err = w.AddSidebar(ctx, target)
	return err == nil, err
}

// RefreshSidebars makes every sidebar redraw.
func (w *WS) RefreshSidebars(ctx context.Context) { sidebar.RefreshAll(ctx, w.T) }

// SplitMenu asks which agent the new pane next to p starts with; with
// environment env ("" none) it starts with it (D101).
func (w *WS) SplitMenu(p *Pane, client string, horizontal, before bool, env string) *Menu {
	dir, title := "-v", i18n.T("split.down")
	if horizontal {
		dir, title = "-h", i18n.T("split.right")
	}
	args := func(id string) []string {
		a := []string{"split", id, dir}
		if before { // left or up (Ctrl+Alt+← ↑, D67)
			a = append(a, "--before")
		}
		return append(withEnv(a, env), uiTarget(p.ID, client)...)
	}
	if before {
		title = i18n.T("split.up")
		if horizontal {
			title = i18n.T("split.left")
		}
	}
	m := &Menu{Title: envTitle(title, env)}
	for _, a := range agent.Ordered(w.Cfg) {
		it := MenuItem{Name: a.Short, Key: a.Key, Cmd: w.ui(args(string(a.ID))...)}
		if !w.Installed(a.ID) {
			it.Name += " " + i18n.T("menu.not_installed")
			it.Disabled, it.Key = true, ""
		} else if until := w.LimitedUntilIn(a.ID, env); until != "" { // the new pane's account (D214)
			it.Name += " " + i18n.T("sidebar.limited", until)
		}
		m.Items = append(m.Items, it)
	}
	m.Items = append(m.Items, Separator(), MenuItem{
		Name: i18n.T("menu.terminal"), Key: "t",
		Cmd: w.ui(args(ShellAgent)...),
	})
	m.Items = append(m.Items, envItems(env, func(e string) string {
		a := []string{"__menu", "--split", dir[1:]}
		if before {
			a = append(a, "--before")
		}
		return w.ui(append(withEnv(a, e), uiTarget(p.ID, client)...)...)
	})...)
	return m
}

// NewAgentMenu asks which agent a new pane starts with (the sidebar's "+"
// of Agents); PlaceMenu then asks where it opens, and lists the
// environments. In the project's "No agents" pane the agent starts in its
// place. With env (the Env view's New agent with it…) the agent starts
// with that environment (D101).
func (w *WS) NewAgentMenu(p *Pane, client, env string) *Menu {
	if p.IsEmpty() {
		m := w.SplitMenu(p, client, true, false, env)
		if w.Installed(session.Claude) {
			// There is no place to choose: the Commander has its own row.
			it := MenuItem{Name: sidebar.CommanderMark + " Commander", Key: "m", Cmd: w.ui(append(commanderArg(withEnv([]string{"split", string(session.Claude), "-h"}, env), true), uiTarget(p.ID, client)...)...)}
			at := slices.IndexFunc(m.Items, func(i MenuItem) bool { return i.Name == "" })
			m.Items = slices.Insert(m.Items, max(at, 0), it)
		}
		return m
	}
	place := func(id string) string {
		return w.ui(append(withEnv([]string{"__menu", "--place", id}, env), uiTarget(p.ID, client)...)...)
	}
	m := &Menu{Title: envTitle(i18n.T("new_agent.title"), env)}
	for _, a := range agent.Ordered(w.Cfg) {
		it := MenuItem{Name: a.Short, Key: a.Key, Cmd: place(string(a.ID))}
		if !w.Installed(a.ID) {
			it.Name += " " + i18n.T("menu.not_installed")
			it.Disabled, it.Key = true, ""
		} else if until := w.LimitedUntilIn(a.ID, env); until != "" { // the new pane's account (D214)
			it.Name += " " + i18n.T("sidebar.limited", until)
		}
		m.Items = append(m.Items, it)
	}
	m.Items = append(m.Items, Separator(), MenuItem{Name: i18n.T("menu.terminal"), Key: "t", Cmd: place(ShellAgent)})
	if env == "" {
		// A page in the browser: a dev server's address, or a file (D47).
		m.Items = append(m.Items, MenuItem{Name: i18n.T("menu.web_page"), Key: "w", Cmd: w.WebPrompt(p.ID, client)})
	}
	return m
}

// PlaceMenu asks where agent id (or ShellAgent) opens: in a new pane right
// of, left of, below or above p, or in a new tab; with environment env
// ("" none), and the environments to choose another (D101). With command
// it opens as the Commander, which the 🎙️ row turns on and off (D224).
func (w *WS) PlaceMenu(p *Pane, client, id, env string, command bool) *Menu {
	can := CanCommand(session.AgentID(id))
	command = command && can
	name := i18n.T("menu.terminal")
	if a, ok := agent.Get(session.AgentID(id)); ok {
		name = a.Short
	}
	if env != "" {
		name = i18n.T("env.agent_with", name, env)
	}
	split := func(dir string, before bool) string {
		args := []string{"split", id, dir}
		if before {
			args = append(args, "--before")
		}
		return w.ui(append(commanderArg(withEnv(args, env), command), uiTarget(p.ID, client)...)...)
	}
	m := &Menu{Title: i18n.T("place.title", name), Items: []MenuItem{
		{Name: i18n.T("place.right"), Key: "r", Cmd: split("-h", false)},
		{Name: i18n.T("place.left"), Key: "l", Cmd: split("-h", true)},
		{Name: i18n.T("place.down"), Key: "d", Cmd: split("-v", false)},
		{Name: i18n.T("place.up"), Key: "u", Cmd: split("-v", true)},
		Separator(),
		{Name: i18n.T("place.tab"), Key: "t", Cmd: w.ui(append(commanderArg(withEnv([]string{"tab", id}, env), command), uiTarget(p.ID, client)...)...)},
	}}
	if can {
		m.Items = append(m.Items, Separator(), w.commanderItem(p, client, id, env, command))
	}
	if id != ShellAgent && !command {
		// An agent of its own in a worktree of the project (D72).
		m.Items = append(m.Items, Separator(), MenuItem{Name: i18n.T("place.worktree"), Key: "w", Cmd: w.WorktreePrompt(p.ID, client, id, env)})
	}
	m.Items = append(m.Items, envItems(env, func(e string) string {
		return w.ui(append(commanderArg(withEnv([]string{"__menu", "--place", id}, e), command), uiTarget(p.ID, client)...)...)
	})...)
	return m
}

// envItems are the environments a menu that starts a new agent lists
// (D101): 🔑 With <name>… for each, keys 1–9 in the Env view's order, and
// 🔑 Without <cur>… (0) when the menu is for cur. reopen is the command
// that opens the menu again for an environment ("" for none). None without
// environments.
func envItems(cur string, reopen func(env string) string) []MenuItem {
	envs := envfile.List()
	if len(envs) == 0 {
		return nil
	}
	items := []MenuItem{Separator()}
	if cur != "" {
		items = append(items, MenuItem{Name: i18n.T("env.without", cur), Key: "0", Cmd: reopen("")})
	}
	for i, e := range envs {
		if e.Name == cur {
			continue
		}
		key := ""
		if i < 9 {
			key = strconv.Itoa(i + 1)
		}
		items = append(items, MenuItem{Name: i18n.T("env.with", e.Name), Key: key, Cmd: reopen(e.Name)})
	}
	return items
}

// withEnv adds --env env to an imux command's arguments ("" adds nothing).
func withEnv(args []string, env string) []string {
	if env == "" {
		return args
	}
	return append(args, "--env", env)
}

// envTitle is a menu's title for environment env ("" leaves it).
func envTitle(title, env string) string {
	if env == "" {
		return title
	}
	return i18n.T("env.menu_title", env, title)
}

// ChangesMenu lists the target project's changed files (git status); each
// opens its diff in a popup. nil when nothing changed.
func (w *WS) ChangesMenu(ctx context.Context, p *Pane, client string) *Menu {
	gi := gitinfo.Collect(ctx, p.CWD)
	if gi.State != gitinfo.OK {
		return nil
	}
	rows := sidebar.ParseStatus(gi.Status)
	if len(rows) == 0 {
		return nil
	}
	title := i18n.T("sidebar.changes")
	if gi.Branch != "" {
		title += " · " + gi.Branch
	}
	m := &Menu{Title: title}
	for _, r := range rows {
		c := "display-popup"
		if client != "" {
			c += " -c " + engine.Quote(client)
		}
		c += " -E -w 90% -h 90% -d " + engine.Quote(p.CWD) + " " + engine.QuoteProgram(sidebar.DiffArgv(w.Self, r.Status, r.Path)...)
		m.Items = append(m.Items, MenuItem{Name: r.Status + "  " + r.Path, Cmd: c})
	}
	if more := gi.StatusTotal - len(rows); more > 0 {
		m.Items = append(m.Items, MenuItem{Name: i18n.T("menu.more", more), Disabled: true})
	}
	return m
}

// TabMenu asks which agent a new tab starts with; with environment env
// ("" none) it starts with it (D101).
func (w *WS) TabMenu(p *Pane, client, env string) *Menu {
	tab := func(id string) string {
		return w.ui(append(withEnv([]string{"tab", id}, env), uiTarget(p.ID, client)...)...)
	}
	m := &Menu{Title: envTitle(i18n.T("tab.title"), env)}
	for _, a := range agent.Ordered(w.Cfg) {
		it := MenuItem{Name: a.Short, Key: a.Key, Cmd: tab(string(a.ID))}
		if !w.Installed(a.ID) {
			it.Name += " " + i18n.T("menu.not_installed")
			it.Disabled, it.Key = true, ""
		} else if until := w.LimitedUntilIn(a.ID, env); until != "" { // the new pane's account (D214)
			it.Name += " " + i18n.T("sidebar.limited", until)
		}
		m.Items = append(m.Items, it)
	}
	m.Items = append(m.Items, Separator(), MenuItem{Name: i18n.T("menu.terminal"), Key: "t", Cmd: tab(ShellAgent)})
	m.Items = append(m.Items, envItems(env, func(e string) string {
		return w.ui(append(withEnv([]string{"__menu", "--tab"}, e), uiTarget(p.ID, client)...)...)
	})...)
	return m
}

// ShowLimits opens the limits popup on client.
func (w *WS) ShowLimits(client string) error {
	c := engine.Cmd{"display-popup"}
	if client != "" {
		c = append(c, "-c", client)
	}
	c = append(c, "-E", "-w", "80%", "-h", "60%")
	return w.T.Spawn(append(c, engine.Program(w.Self, "limits", "--pager")...))
}

// ShowInstall opens the popup for agent id, which is not installed: what
// installs it, a button that does, then the chat in pane can continue in it
// (§9.3 "Not installed").
func (w *WS) ShowInstall(id session.AgentID, pane, client string) error {
	c := engine.Cmd{"display-popup"}
	if client != "" {
		c = append(c, "-c", client)
	}
	args := append([]string{w.Self, "__install", string(id)}, uiTarget(pane, client)...)
	return w.T.Spawn(append(append(c, "-E", "-w", "72", "-h", "13"), engine.Program(args...)...))
}

// OptSidebarOff marks a window whose sidebar was turned off (prefix b): the
// watcher leaves it without one.
const OptSidebarOff = "@imux_sidebar_off"

// WindowsWithoutSidebar lists the windows that should have a sidebar and
// have none (it was killed: §9.3 "Sidebars come back"), each with the pane
// to add it next to: a live one first. None when sidebars are off in the
// config.
func (w *WS) WindowsWithoutSidebar(ctx context.Context) (map[string]string, error) {
	if !w.Cfg.Workspace.Sidebar {
		return nil, nil
	}
	out, err := w.T.Run(ctx, engine.Cmd{
		"list-panes", "-a", "-F",
		"#{window_id}\t#{pane_id}\t#{" + sidebar.OptRole + "}\t#{" + OptSidebarOff + "}\t#{pane_dead}",
	})
	if err != nil {
		return nil, err
	}
	type win struct {
		bar, off   bool
		live, dead string
	}
	wins := map[string]*win{}
	for _, r := range engine.Rows(out, 5) {
		x := wins[r[0]]
		if x == nil {
			x = &win{}
			wins[r[0]] = x
		}
		switch {
		case r[2] == sidebar.RoleSidebar:
			x.bar = true
		case r[4] == "1":
			if x.dead == "" {
				x.dead = r[1]
			}
		default:
			if x.live == "" {
				x.live = r[1]
			}
		}
		if r[3] == "1" {
			x.off = true
		}
	}
	missing := map[string]string{}
	for id, x := range wins {
		if x.bar || x.off {
			continue
		}
		target := x.live
		if target == "" {
			target = x.dead
		}
		if target != "" {
			missing[id] = target
		}
	}
	return missing, nil
}
