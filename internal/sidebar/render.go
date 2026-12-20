package sidebar

import (
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// ActionKind is what activating a sidebar row does.
type ActionKind int

// Actions.
const (
	ActNone           ActionKind = iota
	ActFocus                     // focus pane Pane (switching project if needed)
	ActSwitch                    // continue the target pane in Agent (with context)
	ActSplitH                    // split the target pane side by side (agent chooser)
	ActSplitV                    // split it one above the other
	ActSessions                  // session picker
	ActLimits                    // limits popup
	ActRemoteConnect             // the Connect dialog: pair a device (D156)
	ActRemoteSettings            // the Connect dialog's Connection page (D156)
	ActRemoteToggle              // remote access on or off (D155)
	ActDeviceMenu                // the menu of paired device Path (D155)
	ActKeys                      // keys help
	ActProject                   // switch the client to project Session
	ActOpen                      // ask for a folder and open it as a project
	ActRename                    // ask for a name for the target pane
	ActNewAgent                  // split the target pane (direction by its shape) with an agent chooser
	ActChanges                   // menu of the changed files, each opening its diff
	ActProjectMenu               // menu of project Session (go to it, close it)
	ActAgentMenu                 // menu of agent Pane (go to it, rename it, close it)
	ActAccountMenu               // account menu of Claude pane Pane (D217)
	ActFold                      // fold or unfold section Section
	ActDiff                      // show the diff of Path
	ActView                      // show view Section on the activity rail
	ActToggleDir                 // open or close folder Path in the explorer
	ActOpenFile                  // show file Path
	ActSearch                    // the Search view, the cursor in its query box (D140)
	ActGit                       // run git action Section on Path (Status "?" = untracked)
	ActGitConfirm                // ask, then run git action Section (discards)
	ActCommit                    // commit the commit box's message, or ask for one in the box (D65)
	ActGitPopup                  // run git action Section in a popup (push, pull, sync, show Path)
	ActFileMenu                  // the menu of file Path (edit, view, VS Code)
	ActRefresh                   // redraw
	ActCommitBox                 // the commit box: the cursor goes in, at Section's row ("from:to" of its text) where clicked (D65)
	ActSettings                  // the Settings menu
	ActGoto                      // Go to File (the editor's Ctrl+P)
	ActSkillNew                  // the New skill dialog: an agent writes a skill, or a blank SKILL.md (D32)
	ActSkillMenu                 // the menu of skill Path (open, view, add, improve, share, delete)
	ActScroll                    // scroll the list to row Section (a click on its scroll bar)
	ActSCM                       // Source Control: `imux __scm Section Path` (a menu, a Quick Pick, a prompt; D58)
	ActSCMDir                    // fold or unfold a folder of Source Control's tree ("side:path" in Path)
	ActSCMMenuAt                 // Source Control's menu of file Path (side Section, Status) or commit Path (Section "commit") at the pointer
	ActAuto                      // the Scheduler: `imux __auto Section Path` (run, log, stop; D61)
	ActAutoMenu                  // the Scheduler's menu of definition Path at the pointer
	ActFileOp                    // the explorer title's `imux __file Section` (new-file, new-folder) in the selected folder (D63)
	ActCollapse                  // close every folder of the explorer (D63)
	ActMachineMenu               // the menu of machine Path (D73)
	ActMachineOpen               // open machine Path's project Session (its pane Pane) here (D73)
	ActMachineAdd                // add a machine: a popup asks its destination (D74)
	ActEnvApply                  // apply environment Path to the target pane (D84)
	ActEnvMenu                   // the menu of environment Path (D84)
	ActEnvNew                    // a new environment: the New environment dialog asks its name (D84, T89.7)
	ActMCPMenu                   // the menu of MCP server Path (Section: its scope) (D123)
	ActMCPAdd                    // add an MCP server: the dialog in a popup (D123)
	ActSearchOpen                // the Search view: open match Section ("line:col:len") of file Path (D140)
	ActSearchFold                // ... fold or unfold file Path's matches
	ActSearchDo                  // ... a button: Section (refresh, clear, case, replace-all, dismiss …)
	ActSearchBox                 // ... the cursor into a box, where clicked (Section "box:first rune:column")
	ActEditorShow                // OPEN FILES: show file Path in editor pane Pane (Status "preview": a preview tab) (D142)
	ActEditorClose               // ... close it there (the editor asks when it has edits)
	ActEditorMenu                // ... the menu of file Path of editor pane Pane, at the pointer
	ActEditorAll                 // ... the title's buttons: operation Section in every editor pane
	ActEditorMore                // ... "+N more…": a menu of the files the section has no room for
	ActEditorFocus               // ... a group's row: focus editor pane Pane
	ActPluginBox                 // the Plugins view: the cursor into its search box, where clicked (Section "first rune:column") (D192)
	ActPluginOpen                // ... the details of plugin Path (Section "installed": its id; "found": owner/repo) in a dialog
	ActPluginMenu                // ... the menu of installed plugin Path (⋯)
	ActPluginLink                // ... Install from a link…: the dialog asks for a GitHub address
	ActPluginRail                // a plugin's rail icon: run command Section of plugin Path for the target pane (D201)
)

// Action is a row's action.
type Action struct {
	Kind    ActionKind
	Pane    string
	Agent   session.AgentID
	Session string
	Path    string
	Status  string
	Section string // ActFold: "projects", "agents" or "changes"
}

// ANSI attributes; the colors are the theme's (colors.go, D68).
const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	italic = "\x1b[3m"
	rev    = "\x1b[7m"
)

// Line is one rendered row: its text with escapes, and its action. A row of
// side-by-side buttons (the toolbar) has Cells instead of one Action.
type Line struct {
	Text   string
	Action Action
	Cells  []Cell
	Move   Move // what a drag of the row moves (D205)
	// Hot is a part of a one-action row a click on which does something
	// else (a Claude row's account opens its menu, D217); the keyboard
	// still selects the row as one.
	Hot Cell
}

// Cell is one button of a row: columns [X, X+W) of the line.
type Cell struct {
	X, W   int
	Text   string // exactly W columns, with escapes
	Action Action
	Tip    string // the button's label, shown in the title while the pointer is on it (D63)
}

// ActionAt is the action of column x (0-based) of the line.
func (l Line) ActionAt(x int) Action {
	if l.Hot.W > 0 && x >= l.Hot.X && x < l.Hot.X+l.Hot.W {
		return l.Hot.Action
	}
	if len(l.Cells) == 0 {
		return l.Action
	}
	for _, c := range l.Cells {
		if x >= c.X && x < c.X+c.W {
			return c.Action
		}
	}
	return Action{}
}

// Item is one selectable thing: a row (Cell -1) or a button of a row.
type Item struct{ Row, Cell int }

// NoItem selects nothing.
var NoItem = Item{Row: -1, Cell: -1}

// Screen is a rendered sidebar.
type Screen struct {
	Lines []Line
	List  ListView // the view's scrolling list; zero when it has none or it all shows
}

// ListView is the part of a view's list on screen: rows [Top, Top+N) of
// its Len rows, from screen row Start (§9.3 "Scroll bars").
type ListView struct {
	Start, N, Top, Len int
}

// Holds reports whether screen row r shows a row of the list.
func (l ListView) Holds(r int) bool { return l.N > 0 && r >= l.Start && r < l.Start+l.N }

// MaxTop is the last top row: the list's last page.
func (l ListView) MaxTop() int { return max(l.Len-l.N, 0) }

// Items returns what the keyboard can select, top to bottom.
func (s Screen) Items() []Item {
	var out []Item
	for i, l := range s.Lines {
		if len(l.Cells) > 0 {
			for j, c := range l.Cells {
				if c.Action.Kind != ActNone && c.Action.Kind != ActScroll {
					out = append(out, Item{i, j})
				}
			}
			continue
		}
		if l.Action.Kind != ActNone {
			out = append(out, Item{i, -1})
		}
	}
	return out
}

// TipOf is the label of item it, a title button's ("" for none).
func (s Screen) TipOf(it Item) string {
	if it.Row < 0 || it.Row >= len(s.Lines) {
		return ""
	}
	l := s.Lines[it.Row]
	if it.Cell < 0 || it.Cell >= len(l.Cells) {
		return ""
	}
	return l.Cells[it.Cell].Tip
}

// ActionOf is the action of a selected item.
func (s Screen) ActionOf(it Item) Action {
	if it.Row < 0 || it.Row >= len(s.Lines) {
		return Action{}
	}
	l := s.Lines[it.Row]
	if it.Cell >= 0 && it.Cell < len(l.Cells) {
		return l.Cells[it.Cell].Action
	}
	return l.Action
}

// runes counts display columns. The sidebar uses only narrow characters
// (no emoji such as ⛔, which many terminals draw two columns wide).
// runes is the columns plain text takes (wide emoji and CJK count two).
func runes(s string) int { return DisplayWidth(s) }

// Fit is fit for other packages' screens.
func Fit(s string, w int) string { return fit(s, w) }

// WrapWords is wrapWords for other packages' screens.
func WrapWords(text string, w int) []string { return wrapWords(text, w) }

// fit cuts s to w columns (with "…") or pads it with spaces.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	n := runes(s)
	if n > w {
		if w == 1 {
			return "…"
		}
		var b strings.Builder
		used := 0
		for _, r := range s {
			cw := runeWidth(r)
			if used+cw > w-1 {
				break
			}
			b.WriteRune(r)
			used += cw
		}
		return b.String() + strings.Repeat(" ", w-1-used) + "…"
	}
	return s + strings.Repeat(" ", w-n)
}

// spinner frames for working agents (narrow braille glyphs).
var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// icon is an agent's glyph and color.
func icon(a session.AgentID) (string, string) {
	switch a {
	case session.Claude:
		return "✻", agentFg[0]
	case session.Antigravity:
		return "▲", agentFg[1]
	case session.Codex:
		return "◎", agentFg[2]
	case session.Copilot:
		return "◉", agentFg[3]
	case session.OpenCode:
		return "▣", agentFg[4]
	}
	return "›", faint
}

// AgentIcon is an agent's glyph and its color (other packages' screens).
func AgentIcon(a session.AgentID) (string, string) { return icon(a) }

// avatar is a project's letter on its color c (3 columns).
func avatar(name string, c int) string {
	r := []rune(strings.TrimLeft(name, ".-_ "))
	letter := "?"
	if len(r) > 0 {
		letter = strings.ToUpper(string(r[0]))
	}
	return avatars[c%len(avatars)] + bold + " " + letter + " " + reset
}

// projectFg is color c as text: the bar of a project's agents (T95.1).
func projectFg(c int) string { return avatarFg[c%len(avatarFg)] }

// projectColors gives every project its color (T95.1): the one its name
// hashes to, or, when a project above it in the list has that one, the next
// free one, so open projects differ while there are colors enough and a
// project keeps its color. A worktree takes its repository's (D72).
func projectColors(ps []ProjectRow) []int {
	n := len(avatars)
	out := make([]int, len(ps))
	used := make([]bool, n)
	free := n
	for i, pr := range ps {
		if pr.Worktree && i > 0 {
			out[i] = out[i-1]
			continue
		}
		var h uint32
		for _, c := range pr.Name {
			h = h*31 + uint32(c)
		}
		c := int(h % uint32(n))
		for free > 0 && used[c] {
			c = (c + 1) % n
		}
		if !used[c] {
			used[c], free = true, free-1
		}
		out[i] = c
	}
	return out
}

// age is the time since since: "<1m", "9m", "2h", "3d" ("" if unknown).
func age(now, since time.Time) string {
	if since.IsZero() || now.IsZero() {
		return ""
	}
	d := now.Sub(since)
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

// badge is a pane's state indicator and its width. compact draws the pills
// as one "!" (narrow rows).
func badge(p PaneRow, tick int, compact bool) (string, int) {
	pill := func(style, text string) (string, int) {
		if compact {
			return style + "!" + reset, 1
		}
		return style + " " + text + " " + reset, runes(text) + 2
	}
	switch {
	case p.Limited != "":
		return pill(limitPill, p.Limited)
	case p.State == StateBlocked:
		return pill(needPill, i18n.T("sidebar.needs_you"))
	case p.Approved > 0 && p.State != StateExited && p.State != StateShell:
		// Prompts i-mux answered for this agent since the pane was last
		// looked at (D112); the work it did is in the pane.
		if compact {
			return approvedPill + "✓" + reset, 1
		}
		return pill(approvedPill, "✓ "+strconv.Itoa(p.Approved))
	case p.State == StateWorking:
		return spinFg + spinner[tick%len(spinner)] + reset, 1
	case p.State == StateExited:
		return red + "✕" + reset, 1
	case p.State == StateIdle, p.State == StateDone:
		// A finished agent is idle: no "Done" dot (D56).
		return faint + "○" + reset, 1
	}
	return "", 0
}

// urgency orders states for a project's roll-up.
func urgency(p PaneRow) int {
	switch {
	case p.State == StateBlocked:
		return 5
	case p.Limited != "":
		return 4
	case p.State == StateWorking:
		return 2
	}
	return 0 // idle, and done (D56)
}

// rollup is the most urgent pane of a project (ok false when all are idle).
func rollup(panes []PaneRow) (PaneRow, bool) {
	var best PaneRow
	for _, p := range panes {
		if urgency(p) > urgency(best) {
			best = p
		}
	}
	return best, urgency(best) > 0
}

// spread lays out left (lw columns) and right (rw columns) on a w-column row.
func spread(left string, lw int, right string, rw, w int) string {
	return left + strings.Repeat(" ", max(w-lw-rw, 0)) + right
}

// withBg draws a whole row on the highlight background.
func withBg(t string) string {
	return selBg + strings.ReplaceAll(t, reset, reset+selBg) + reset
}

// Section names (the fold state, @imux_fold).
const (
	SecProjects = "projects"
	SecAgents   = "agents"
	SecChanges  = "changes"
)

// foldable are the sections a click on their title folds, in every view
// (@imux_fold keeps the folded ones).
var foldable = []string{SecProjects, SecAgents, SecOpenFiles, SecChanges, SecMerge, SecStaged, SecUnstaged, SecHistory, SecAutoScheduled, SecAutoAgents, SecAutoSkills}

// header is a section title that folds the section on click, with an
// optional count and a "+" button on the right.
func header(name, text string, folded bool, count string, w int, plus Action, ic Icons) Line {
	right := ""
	if count != "" {
		right = muted + count + reset
	}
	return headerWith(name, text, folded, right, runes(count), w, plus, ic)
}

// headerWith is header with a drawn right part rw columns wide.
func headerWith(name, text string, folded bool, right string, rw, w int, plus Action, ic Icons) Line {
	arrow := ic.fold(folded)
	add := button(ic.Add, muted, plus)
	tw := w
	if plus.Kind != ActNone {
		tw = w - add.W
	}
	if rw > 0 {
		right, rw = right+" ", rw+1
	}
	lw := tw - 1 - rw
	cells := []Cell{{
		X: 0, W: tw, Text: " " + muted + arrow + reset + " " + title + fit(text, max(lw-2, 1)) + reset + right,
		Action: Action{Kind: ActFold, Section: name},
	}}
	if plus.Kind != ActNone {
		add.X = w - add.W
		cells = append(cells, add)
	}
	return Line{Text: compose(cells, w), Cells: cells}
}

// agentsCount is the right part of the AGENTS title: how many agents work
// (a spinner and "2 working"; "2" alone when the panel is narrow) and,
// folded, how many panes there are.
func agentsCount(m Model, w int) (string, int) {
	panes, working := 0, workingCount(m)
	for _, pr := range m.Projects {
		panes += len(pr.Panes)
	}
	right, rw := "", 0
	if working > 0 {
		n := strconv.Itoa(working)
		text := i18n.T("sidebar.working_count", working)
		if w < 30 {
			text = n
		}
		right, rw = spinFg+spinner[m.Tick%len(spinner)]+" "+text+reset, 2+runes(text)
	}
	if m.Fold[SecAgents] {
		if rw > 0 {
			right, rw = right+muted+" · "+reset, rw+3
		}
		n := strconv.Itoa(panes)
		right, rw = right+muted+n+reset, rw+runes(n)
	}
	return right, rw
}

// workingCount is how many agents work now, in every project (a limited
// one does not).
func workingCount(m Model) int {
	n := 0
	for _, pr := range m.Projects {
		for _, p := range pr.Panes {
			if p.State == StateWorking && p.Limited == "" {
				n++
			}
		}
	}
	return n
}

// projectRow: avatar, name, branch and the roll-up state (no dot for
// uncommitted changes, D56).
func projectRow(pr ProjectRow, w, tick, color int) Line {
	var right []string
	rw := 0
	add := func(t string, n int) {
		if n == 0 {
			return
		}
		if rw > 0 {
			right, rw = append(right, " "), rw+1
		}
		right, rw = append(right, t), rw+n
	}
	st, ok := rollup(pr.Panes)
	lead := 5 // " ", the avatar, " "
	if pr.Worktree {
		lead = 6 // "   🌿 ": under its repository's project (D72)
	}
	room := func() int { return w - lead - rw - 2 }
	branch := pr.Branch
	build := func(compact bool) {
		right, rw = nil, 0
		if branch != "" {
			add(muted+branch+reset, runes(branch))
		}
		if ok {
			add(badge(st, tick, compact))
		}
	}
	build(false)
	if room() < 8 {
		build(true)
	}
	if room() < 6 && branch != "" {
		branch = ""
		build(true)
	}
	if room() < 6 {
		right, rw = nil, 0
	}
	name := pr.Name
	style := ""
	if pr.Current {
		style = bold
	}
	nw := min(runes(name), max(room(), 1))
	left := " " + avatar(pr.Name, color) + " " + style + fit(name, nw) + reset
	if pr.Worktree {
		left = "   🌿 " + style + fit(name, nw) + reset
	}
	text := spread(left, lead+nw, strings.Join(right, "")+" ", rw+1, w)
	a := Action{Kind: ActProject, Session: pr.Session}
	if pr.Current {
		return Line{Text: withBg(text), Action: Action{Kind: ActProjectMenu, Session: pr.Session}}
	}
	return Line{Text: text, Action: a}
}

// agentRow: icon, name, time since the state changed and the state; bar,
// when set, is the project's color for the row's first column (T95.1).
func agentRow(p PaneRow, w int, now time.Time, tick int, bar string) Line {
	sym, color := icon(p.Agent)
	name := p.Display(i18n.T("sidebar.shell"))
	nameStyle := ""
	if p.State == StateIdle || p.State == StateShell || p.State == StateExited {
		nameStyle = muted
	}
	if p.Target {
		nameStyle = bold
	}
	b, bw := badge(p, tick, false)
	t := age(now, p.Since)
	if p.State == StateShell {
		t = ""
	}
	right, rw := "", 0
	// The account (D217): "👤 Work 72%" at the left of the right part.
	acct, accUse := p.Account, p.AccountUse
	accW := 0
	layout := func() {
		right, rw, accW = "", 0, 0
		if acct != "" {
			text := "👤 " + acct
			if accUse != "" {
				text += " " + accUse
			}
			accW = runes(text)
			right, rw = muted+text+reset, accW
		}
		if t != "" {
			if rw > 0 {
				right, rw = right+" ", rw+1
			}
			right, rw = right+muted+t+reset, rw+runes(t)
		}
		if bw > 0 {
			if rw > 0 {
				right, rw = right+" ", rw+1
			}
			right, rw = right+b, rw+bw
		}
	}
	layout()
	room := func() int { return w - 4 - rw - 2 }
	if room() < 8 && accUse != "" {
		accUse = "" // first the use, then the account, give way to the name
		layout()
	}
	if room() < 8 && acct != "" {
		acct = ""
		layout()
	}
	if room() < 8 && bw > 1 {
		b, bw = badge(p, tick, true)
		layout()
	}
	if room() < 6 {
		t = ""
		layout()
	}
	nw := min(runes(name), max(room(), 1))
	lead := " "
	if bar != "" {
		lead = bar + "▎" + reset
	}
	left := lead + color + sym + reset + "  " + nameStyle + fit(name, nw) + reset
	text := spread(left, 4+nw, right+" ", rw+1, w)
	var hot Cell
	if accW > 0 {
		// A click on the account opens the account menu (D217).
		hot = Cell{X: w - rw - 1, W: accW, Action: Action{Kind: ActAccountMenu, Pane: p.ID}}
	}
	if p.Target {
		// The selected agent: a click opens its menu (go, rename, close).
		return Line{Text: withBg(text), Action: Action{Kind: ActAgentMenu, Pane: p.ID}, Hot: hot}
	}
	return Line{Text: text, Action: Action{Kind: ActFocus, Pane: p.ID}, Hot: hot}
}

// groupRow is a project's avatar and name above its agents; collapsed, it
// also shows how many agents it has and their roll-up state.
func groupRow(pr ProjectRow, w, tick, color int, collapsed bool) Line {
	a := Action{}
	if !pr.Current {
		a = Action{Kind: ActProject, Session: pr.Session}
	}
	const lead = 5 // " ", the avatar, " "
	if w < lead+2 {
		return Line{Text: muted + fit(" "+pr.Name, w) + reset, Action: a}
	}
	right, rw := "", 0
	if collapsed {
		right, rw = muted+strconv.Itoa(len(pr.Panes))+reset, runes(strconv.Itoa(len(pr.Panes)))
		if st, ok := rollup(pr.Panes); ok {
			b, bw := badge(st, tick, true)
			right, rw = right+" "+b, rw+1+bw
		}
	}
	nw := min(runes(pr.Name), max(w-lead-rw-2, 1))
	left := " " + avatar(pr.Name, color) + " " + muted + fit(pr.Name, nw) + reset
	return Line{Text: spread(left, lead+nw, right+" ", rw+1, w), Action: a}
}

// continueRows: the agents the chat can move to, two buttons per row.
func continueRows(m Model, w int) []Line {
	cw := w / 2
	var cells []Cell
	for _, a := range m.Agents {
		if a.Current {
			continue
		}
		sym, color := icon(a.ID)
		style := ""
		switch {
		case !a.Installed:
			style, color = faint, faint
		case a.Limited != "":
			style = red
		}
		cells = append(cells, Cell{W: cw, Text: " " + color + sym + reset + " " + style + fit(a.Name, cw-3) + reset, Action: Action{Kind: ActSwitch, Agent: a.ID}})
	}
	var out []Line
	for i := 0; i < len(cells); i += 2 {
		row := []Cell{cells[i]}
		row[0].X = 0
		if i+1 < len(cells) {
			c := cells[i+1]
			c.X = cw
			row = append(row, c)
		}
		out = append(out, Line{Text: compose(row, w), Cells: row})
	}
	return out
}

// toolbar is the bottom block: History (D57: no Image button; Ctrl+V and
// Alt+V paste images). Renaming is on the agent's row (its menu), which
// names the pane the user means.
func toolbar(m Model, w int) []Line {
	btn := func(x, cw int, sym, label string, a Action) Cell {
		return Cell{X: x, W: cw, Text: muted + sym + reset + " " + fit(label, cw-1-DisplayWidth(sym)), Action: a}
	}
	ic := m.icons()
	half := (w - 1) / 2
	cells := []Cell{
		btn(1, half, ic.History, i18n.T("sidebar.history"), Action{Kind: ActSessions}),
	}
	return []Line{{Text: compose(cells, w), Cells: cells}}
}

// changeRow is one changed file: status, path, added and removed lines.
func changeRow(c ChangeRow, w int) Line {
	color := yellow
	switch c.Status {
	case "A":
		color = green
	case "D":
		color = red
	case "?":
		color = muted
	case "R":
		color = cyan
	}
	letter := c.Status
	switch c.Letter {
	case "U":
		letter, color = "U", green
	case "!":
		letter, color = "!", red
	}
	right, rw := "", 0
	if c.Added > 0 || c.Removed > 0 {
		var parts []string
		if c.Added > 0 {
			parts = append(parts, green+"+"+strconv.Itoa(c.Added)+reset)
			rw += 1 + len(strconv.Itoa(c.Added))
		}
		if c.Removed > 0 {
			parts = append(parts, red+"−"+strconv.Itoa(c.Removed)+reset)
			rw += 1 + len(strconv.Itoa(c.Removed))
		}
		right = strings.Join(parts, " ")
		rw += len(parts) - 1
	}
	// "   M  name folder +12 −3 ": indent, status, gap, path, counts, margin.
	indent := 2 * min(c.Indent, 8)
	pw := w - 7 - indent
	if rw > 0 {
		pw -= rw + 1
	}
	pw = max(pw, 1)
	label := fileLabel(c.Path, pw)
	if c.Name != "" {
		label = fitMiddle(c.Name, pw)
	}
	text := "   " + strings.Repeat(" ", indent) + color + fit(letter, 1) + reset + "  " + label
	if rw > 0 {
		text += " " + right
	}
	return Line{Text: text + " ", Action: Action{Kind: ActDiff, Path: c.Path, Status: c.Status}}
}

// minFolder is the fewest columns worth showing a file's folder in.
const minFolder = 4

// fileLabel lays out a changed file's path in w columns the way an editor's
// source control does: the file's name first and whole, then its folder in
// gray. A short row cuts the folder first (at its end), then the middle of
// the name, so the name's start and its extension stay. An untracked
// folder ("docs/") is a name with its slash.
func fileLabel(path string, w int) string {
	if w <= 0 {
		return ""
	}
	name, dir := path, ""
	if i := strings.LastIndex(strings.TrimSuffix(path, "/"), "/"); i >= 0 {
		name, dir = path[i+1:], path[:i]
	}
	nw := DisplayWidth(name)
	if nw >= w {
		return fitMiddle(name, w)
	}
	if dir == "" || w-nw-1 < minFolder {
		return name + strings.Repeat(" ", w-nw)
	}
	return name + " " + muted + fit(dir, w-nw-1) + reset
}

// fitMiddle is fit, but a text too long loses its middle: "blim_s…tor.py".
func fitMiddle(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if DisplayWidth(s) <= w || w < 3 {
		return fit(s, w)
	}
	r := []rune(s)
	tailW := (w - 1) / 2
	tail, used := len(r), 0
	for tail > 0 && used+runeWidth(r[tail-1]) <= tailW {
		tail--
		used += runeWidth(r[tail])
	}
	// The head is longer than its columns: fit cuts it and adds the "…".
	return fit(string(r[:tail]), w-used) + string(r[tail:])
}

// onSelection reports whether mv is a row already on the selection's
// background: the current project's in PROJECTS, the target agent's.
func onSelection(m Model, mv Move) bool {
	for _, pr := range m.Projects {
		if pr.Session != mv.Session {
			continue
		}
		if mv.Pane == "" {
			return pr.Current && mv.Sec == SecProjects
		}
		for _, p := range pr.Panes {
			if p.ID == mv.Pane {
				return p.Target
			}
		}
	}
	return false
}

// top is the PROJECTS, AGENTS and SOURCE CONTROL sections (folded ones show
// only their title). Without blanks there are no empty rows; collapse shows
// the other projects' agents as one row each; maxChanges caps the file rows
// (-1: up to 10).
func top(m Model, w int, blanks, collapse bool, maxChanges int, withChanges bool) []Line {
	var out []Line
	gap := func() {
		if blanks && len(out) > 0 {
			out = append(out, Line{Text: strings.Repeat(" ", w)})
		}
	}
	folded := func(name string) bool { return m.Fold[name] }

	count := ""
	if folded(SecProjects) {
		count = strconv.Itoa(len(m.Projects))
	}
	out = append(out, header(SecProjects, i18n.T("sidebar.projects"), folded(SecProjects), count, w, Action{Kind: ActOpen}, m.icons()))
	colors := projectColors(m.Projects)
	// A row a drag moves (D205): on the selection's background while it moves.
	moves := func(l Line, mv Move) Line {
		l.Move = mv
		if m.Moving.Session != "" && m.Moving == mv && !onSelection(m, mv) {
			l.Text = withBg(l.Text)
		}
		return l
	}
	if !folded(SecProjects) {
		for i, pr := range m.Projects {
			out = append(out, moves(projectRow(pr, w, m.Tick, colors[i]), Move{Sec: SecProjects, Session: pr.Session}))
		}
	}

	gap()
	right, rw := agentsCount(m, w)
	out = append(out, headerWith(SecAgents, i18n.T("sidebar.agents"), folded(SecAgents), right, rw, w, Action{Kind: ActNewAgent}, m.icons()))
	if !folded(SecAgents) {
		for i, pr := range m.Projects {
			if len(pr.Panes) == 0 {
				if pr.Current {
					// Its last agent was closed: the project stays.
					out = append(out, moves(groupRow(pr, w, m.Tick, colors[i], false), Move{Sec: SecAgents, Session: pr.Session}), Line{
						Text:   muted + fit("   "+i18n.T("sidebar.no_agents_hint"), w) + reset,
						Action: Action{Kind: ActNewAgent},
					})
				}
				continue
			}
			fold := collapse && !pr.Current
			out = append(out, moves(groupRow(pr, w, m.Tick, colors[i], fold), Move{Sec: SecAgents, Session: pr.Session}))
			if fold {
				continue
			}
			for _, p := range pr.Panes {
				out = append(out, moves(agentRow(p, w, m.Now, m.Tick, projectFg(colors[i])), Move{Sec: SecAgents, Session: pr.Session, Pane: p.ID}))
			}
		}
	}

	// The linked computers' projects, agents and terminals (D165).
	out = linkedSections(m, w, out)

	if m.Git && withChanges {
		gap()
		text := i18n.T("sidebar.source_control")
		if m.Branch != "" {
			text += " · " + m.Branch
		}
		count = ""
		if m.Changed > 0 {
			count = strconv.Itoa(m.Changed)
		}
		out = append(out, header(SecChanges, text, folded(SecChanges), count, w, Action{}, m.icons()))
		if !folded(SecChanges) {
			if m.Changed == 0 {
				out = append(out, Line{Text: muted + fit("   "+i18n.T("sidebar.no_changes"), w) + reset})
			}
			limit := 10
			if maxChanges >= 0 {
				limit = maxChanges
			}
			for i, c := range m.Changes {
				if i >= limit {
					break
				}
				out = append(out, changeRow(c, w))
			}
			if more := m.Changed - min(len(m.Changes), limit); more > 0 {
				out = append(out, Line{Text: muted + fit("   "+i18n.T("sidebar.more_files", more), w) + reset, Action: Action{Kind: ActChanges}})
			}
		}
	}
	return out
}

// bottom is the "Continue this chat in" block and the toolbar.
func bottom(m Model, w int) []Line {
	rule := Line{Text: faint + strings.Repeat("─", w) + reset}
	var out []Line
	if m.Target != "" && !m.NoAgents {
		if rows := continueRows(m, w); len(rows) > 0 {
			out = append(out, rule, Line{Text: muted + fit(" "+i18n.T("sidebar.continue_in"), w) + reset})
			out = append(out, rows...)
		}
	}
	out = append(out, rule)
	return append(out, toolbar(m, w)...)
}

// Render draws the sidebar for w columns and h rows (0 = no limit) with sel
// selected (keyboard; NoItem for none), §9.3 "Sidebar v4": Projects and
// Agents at the top, "Continue this chat in" and the toolbar at the bottom.
// When the rows do not fit, blank rows go first, then the other projects'
// agents fold into one row each, then the top scrolls (renderAgents).
func Render(m Model, w, h int, sel Item) Screen {
	if m.Closed {
		return Screen{Lines: withRail(nil, m, w, h)}
	}
	cw := w - railW
	var content []Line
	var list ListView
	switch m.View {
	case ViewExplorer:
		content, list = renderExplorer(m, cw, h)
	case ViewChanges:
		content, list = renderChanges(m, cw, h)
	case ViewAuto:
		content, list = renderAuto(m, cw, h)
	case ViewRemote:
		content, list = renderRemote(m, cw, h)
	case ViewEnv:
		content, list = renderEnv(m, cw, h)
	case ViewMCP:
		content, list = renderMCP(m, cw, h)
	case ViewPlugins:
		content, list = renderPlugins(m, cw, h)
	case ViewSearch:
		content, list = renderSearch(m, cw, h)
	default:
		content, list = renderAgents(m, cw, h)
	}
	sc := Screen{Lines: withRail(content, m, w, h), List: list}
	highlight(sc, sel, w)
	return sc
}

// renderAgents is the Agents view: PROJECTS, AGENTS and OPEN FILES (D142)
// at the top, "Continue this chat in" and the toolbar at the bottom. When
// the rows do not fit, blank rows go first, then the other projects' agents
// fold into one row each, then OPEN FILES keeps openFilesMin rows and
// "+N more…"; rows that still do not fit scroll (D146): the top, drawn a
// column narrower, under a scroll bar, is the view's list.
func renderAgents(m Model, w, h int) ([]Line, ListView) {
	upper := func(w int, blanks, collapse bool, limit int) []Line {
		up := top(m, w, blanks, collapse, -1, false)
		open := openFilesRows(m, w, limit)
		if blanks && len(open) > 0 {
			up = append(up, Line{Text: strings.Repeat(" ", w)})
		}
		return append(up, open...)
	}
	up, down := upper(w, true, false, -1), bottom(m, w)
	var list ListView
	if h > 0 && len(up)+len(down) > h {
		collapse, limit := false, -1
		up = upper(w, false, collapse, limit)
		if len(up)+len(down) > h {
			collapse = true
			up = upper(w, false, collapse, limit)
		}
		if over := len(up) + len(down) - h; over > 0 {
			if body := len(openFilesRows(m, w, -1)) - 1; body > openFilesMin+1 {
				limit = max(body-over, openFilesMin+1)
				up = upper(w, false, collapse, limit)
			}
		}
		if len(down) > h {
			down = down[len(down)-h:]
		}
		if n := h - len(down); len(up) > n {
			if n > 1 {
				up, list = withList(nil, upper(w-1, false, collapse, limit), m.Scroll, n, w)
			} else {
				up = up[:max(n, 0)]
			}
		}
	}
	lines := append([]Line{}, up...)
	if h > 0 {
		for len(lines)+len(down) < h {
			lines = append(lines, Line{Text: strings.Repeat(" ", w)})
		}
	}
	return append(lines, down...), list
}

// highlight draws the keyboard selection in reverse video.
func highlight(sc Screen, sel Item, w int) {
	if sel.Row < 0 || sel.Row >= len(sc.Lines) {
		return
	}
	l := &sc.Lines[sel.Row]
	revd := func(t string) string { return rev + strings.ReplaceAll(t, reset, reset+rev) + reset }
	if len(l.Cells) == 0 {
		if l.Action.Kind != ActNone {
			l.Text = revd(l.Text)
		}
		return
	}
	if sel.Cell < 0 || sel.Cell >= len(l.Cells) {
		return
	}
	cells := append([]Cell{}, l.Cells...)
	cells[sel.Cell].Text = revd(cells[sel.Cell].Text)
	l.Text = compose(cells, w)
}

// onBg draws text on background bg (kept across its resets).
func onBg(t, bg string) string { return bg + strings.ReplaceAll(t, reset, reset+bg) + reset }

// HoverAt is the item under the pointer at column x, row y (1-based, as
// reported) of a w-column sidebar: one with an action. The first and last
// columns are the edges the pointer leaves by: nothing there.
func (s Screen) HoverAt(x, y, w int) Item {
	row := y - 1
	if x <= 1 || x >= w || row < 0 || row >= len(s.Lines) {
		return NoItem
	}
	l := s.Lines[row]
	if len(l.Cells) == 0 {
		if l.Action.Kind != ActNone {
			return Item{Row: row, Cell: -1}
		}
		return NoItem
	}
	for j, c := range l.Cells {
		if x-1 >= c.X && x-1 < c.X+c.W && c.Action.Kind != ActNone {
			return Item{Row: row, Cell: j}
		}
	}
	return NoItem
}

// Paint draws item it on background bg. The cells right above and below
// with the same action and place go with it: a rail item is its icon and
// its label.
func Paint(sc Screen, it Item, bg string, w int) {
	if it.Row < 0 || it.Row >= len(sc.Lines) {
		return
	}
	l := &sc.Lines[it.Row]
	if len(l.Cells) == 0 {
		if l.Action.Kind != ActNone {
			l.Text = onBg(l.Text, bg)
		}
		return
	}
	if it.Cell < 0 || it.Cell >= len(l.Cells) {
		return
	}
	c := l.Cells[it.Cell]
	for _, r := range []int{it.Row - 1, it.Row, it.Row + 1} {
		if r < 0 || r >= len(sc.Lines) {
			continue
		}
		ln := &sc.Lines[r]
		cells := append([]Cell{}, ln.Cells...)
		changed := false
		for j := range cells {
			if cells[j].X == c.X && cells[j].W == c.W && cells[j].Action == c.Action {
				cells[j].Text = onBg(cells[j].Text, bg)
				changed = true
			}
		}
		if changed {
			ln.Cells, ln.Text = cells, compose(cells, w)
		}
	}
}

// compose lays out cells on a w-column row.
func compose(cells []Cell, w int) string {
	var b strings.Builder
	at := 0
	for _, c := range cells {
		if c.X > at {
			b.WriteString(strings.Repeat(" ", c.X-at))
		}
		b.WriteString(c.Text)
		at = c.X + c.W
	}
	if w > at {
		b.WriteString(strings.Repeat(" ", w-at))
	}
	return b.String()
}

// Animated reports whether the screen shows a spinner (a working agent, a
// scheduled run).
func (m Model) Animated() bool {
	if m.autoRunning() {
		return true
	}
	for _, pr := range m.Projects {
		for _, p := range pr.Panes {
			if p.State == StateWorking && p.Limited == "" {
				return true
			}
		}
	}
	return false
}

// Frame turns a screen into the bytes that draw it on an h-row terminal:
// cursor home, each line erased to its end, the rest of the screen cleared.
func Frame(sc Screen, w, h int) string {
	var b strings.Builder
	b.WriteString("\x1b[H")
	for i, l := range sc.Lines {
		if h > 0 && i >= h {
			break
		}
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString(paint(clip(l.Text, w)))
		b.WriteString("\x1b[K") // the rest of the row in its background
	}
	b.WriteString(paneBase + "\x1b[J")
	return b.String()
}

// Plain strips escapes from rendered text (tests, hit-testing by text).
func Plain(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
