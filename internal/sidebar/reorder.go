package sidebar

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
)

// Agents and projects in the order the user drags them (D205): a row of
// PROJECTS or AGENTS pressed and moved up or down takes its place under the
// pointer, the list moving as it goes; the order is set on release. An
// agent moves among its project's agents, a project among the projects
// (with its agents and its worktrees' projects), a worktree's project among
// those of its repository.

// Move is what a row of PROJECTS or AGENTS moves when it is dragged: an
// agent (Pane, of project Session) or a project (Session alone), in section
// Sec. The zero Move: the row does not move.
type Move struct {
	Sec     string // SecProjects or SecAgents
	Session string
	Pane    string
}

// moving is a drag of a row in progress: what it moves, the rows as they
// were when it began (the pointer's row is looked up in them, so the list
// moving under the pointer does not move the target), and the order it
// gives now.
type moving struct {
	what  Move
	rows  []Move   // the screen's rows' moves when the drag began
	base  []string // the projects' sessions, or the project's panes, in their order then
	order []string // ... in the order the drag gives now
}

// movable reports whether a press on a row with action a may start a drag:
// its click runs when the button comes up instead (D205).
func movable(m Move, a Action) bool {
	if m.Session == "" {
		return false
	}
	switch a.Kind {
	case ActFocus, ActAgentMenu, ActProject, ActProjectMenu, ActNone:
		return true
	}
	return false
}

// startMove begins dragging what, from the screen as drawn.
func (s *sidebar) startMove(what Move) *moving {
	mv := &moving{what: what}
	for _, l := range s.screen.Lines {
		mv.rows = append(mv.rows, l.Move)
	}
	if what.Pane != "" {
		for _, pr := range s.model.Projects {
			if pr.Session == what.Session {
				for _, p := range pr.Panes {
					mv.base = append(mv.base, p.ID)
				}
			}
		}
	} else {
		for _, pr := range s.model.Projects {
			mv.base = append(mv.base, pr.Session)
		}
	}
	mv.order = slices.Clone(mv.base)
	return mv
}

// dragTo moves the dragged row to the place of what is under row y (1-based):
// the order the list shows from now on.
func (mv *moving) dragTo(m Model, y int) {
	if mv.what.Pane != "" {
		mv.order = mv.agentOrder(y)
		return
	}
	mv.order = mv.projectOrder(m.Projects, y)
}

// agentOrder: the dragged agent at the place of its project's agent under
// row y; above the project's agents it goes first, below them last.
func (mv *moving) agentOrder(y int) []string {
	first, last, at := -1, -1, ""
	for i, r := range mv.rows {
		if r.Sec != mv.what.Sec || r.Session != mv.what.Session || r.Pane == "" {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
		if i == y-1 {
			at = r.Pane
		}
	}
	switch {
	case first < 0:
		return mv.base
	case y-1 < first:
		at = mv.base[0]
	case y-1 > last:
		at = mv.base[len(mv.base)-1]
	case at == "":
		return mv.order // a row between them that moves nothing: as it was
	}
	return moveTo(mv.base, mv.what.Pane, at)
}

// projectOrder: the dragged project's group at the place of the group under
// row y, among the projects of its level: the repositories' projects (a
// worktree's row counts as its repository's), or a repository's worktrees.
func (mv *moving) projectOrder(ps []ProjectRow, y int) []string {
	parent := map[string]string{} // a worktree's project -> its repository's
	worktree := map[string]bool{}
	root := ""
	for _, pr := range ps {
		if pr.Worktree && root != "" {
			parent[pr.Session], worktree[pr.Session] = root, true
			continue
		}
		root = pr.Session
	}
	if !slices.Contains(mv.base, mv.what.Session) {
		return mv.base
	}
	// The rows of the section, and the project under the pointer, the
	// nearest one when the pointer is above or below them.
	first, last, at := -1, -1, ""
	for i, r := range mv.rows {
		if r.Sec != mv.what.Sec || r.Session == "" {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
		if i == y-1 {
			at = r.Session
		}
	}
	switch {
	case first < 0:
		return mv.base
	case y-1 < first:
		at = mv.rows[first].Session
	case y-1 > last:
		at = mv.rows[last].Session
	case at == "":
		return mv.order
	}
	// The groups of the dragged project's level, in their order.
	level := parent[mv.what.Session]
	var groups []string
	for _, sess := range mv.base {
		if parent[sess] == level && (level != "" || !worktree[sess]) {
			groups = append(groups, sess)
		}
	}
	if level == "" {
		if p, ok := parent[at]; ok {
			at = p // a worktree's row: its repository's group
		}
	} else if parent[at] != level {
		// Outside its repository's worktrees: the nearest of them.
		if slices.Index(mv.base, at) < slices.Index(mv.base, groups[0]) {
			at = groups[0]
		} else {
			at = groups[len(groups)-1]
		}
	}
	groups = moveTo(groups, mv.what.Session, at)
	if level != "" {
		// The repository's worktrees in their new order, where they were.
		out, k := make([]string, 0, len(mv.base)), 0
		for _, sess := range mv.base {
			if parent[sess] == level {
				out = append(out, groups[k])
				k++
				continue
			}
			out = append(out, sess)
		}
		return out
	}
	// Each repository's project with its worktrees' after it.
	out := make([]string, 0, len(mv.base))
	for _, g := range groups {
		out = append(out, g)
		for _, sess := range mv.base {
			if parent[sess] == g {
				out = append(out, sess)
			}
		}
	}
	return out
}

// moveTo is order with item moved to the place of at.
func moveTo(order []string, item, at string) []string {
	from, to := slices.Index(order, item), slices.Index(order, at)
	if from < 0 || to < 0 || from == to {
		return order
	}
	out := slices.Delete(slices.Clone(order), from, from+1)
	return slices.Insert(out, to, item)
}

// apply is m with the drag's order: the projects', or the project's agents'.
func (mv *moving) apply(m Model) Model {
	if mv.what.Pane == "" {
		by := map[string]ProjectRow{}
		for _, pr := range m.Projects {
			by[pr.Session] = pr
		}
		ps := make([]ProjectRow, 0, len(m.Projects))
		for _, sess := range mv.order {
			if pr, ok := by[sess]; ok {
				ps = append(ps, pr)
				delete(by, sess)
			}
		}
		for _, pr := range m.Projects {
			if _, ok := by[pr.Session]; ok {
				ps = append(ps, pr) // one that came meanwhile
			}
		}
		m.Projects = ps
	} else {
		ps := slices.Clone(m.Projects)
		for i, pr := range ps {
			if pr.Session != mv.what.Session {
				continue
			}
			panes := slices.Clone(pr.Panes)
			slices.SortStableFunc(panes, func(a, b PaneRow) int {
				return rankIn(mv.order, a.ID) - rankIn(mv.order, b.ID)
			})
			ps[i].Panes = panes
		}
		m.Projects = ps
	}
	m.Moving = mv.what
	return m
}

// rankIn is id's place in order, those it does not name after.
func rankIn(order []string, id string) int {
	if i := slices.Index(order, id); i >= 0 {
		return i
	}
	return len(order)
}

// changed reports whether the drag gives another order than the one it began with.
func (mv *moving) changed() bool { return !slices.Equal(mv.base, mv.order) }

// setOrder keeps the order a drag ended with (D205): the agents' places as
// their panes' OptRank, the projects' in state.json by folder; then every
// sidebar draws it.
func (s *sidebar) setOrder(ctx context.Context, mv *moving) {
	if !mv.changed() {
		return
	}
	s.model = mv.apply(s.model) // as it shows, until the gather that follows
	s.model.Moving = Move{}
	if mv.what.Pane != "" {
		var cmds []engine.Cmd
		for i, id := range mv.order {
			cmds = append(cmds, engine.Cmd{"set-option", "-p", "-q", "-t", id, OptRank, strconv.Itoa(i + 1)})
		}
		_, _ = s.t.Run(ctx, cmds...)
	} else {
		dirs := make([]string, 0, len(s.model.Projects))
		for _, pr := range s.model.Projects {
			if pr.Dir != "" {
				dirs = append(dirs, filepath.Clean(pr.Dir))
			}
		}
		_ = state.Update(func(st *state.State) error {
			st.ProjectOrder = ProjectOrder(dirs, st.ProjectOrder)
			return nil
		})
	}
	// Every sidebar shows it, this one too (its signal gathers again).
	RefreshAll(ctx, s.t)
}

// ProjectOrder is the saved project order after a drag: the open projects'
// folders in the order they show now, then the folders saved before that
// are not open, in their order (a project opened again later goes back
// among those).
func ProjectOrder(open, saved []string) []string {
	out := make([]string, 0, len(open)+len(saved))
	seen := map[string]bool{}
	for _, d := range open {
		if d = filepath.Clean(d); !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, d := range saved {
		if d = filepath.Clean(d); !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}
