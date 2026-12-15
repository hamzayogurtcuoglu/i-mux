package sidebar

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
)

// moveModel: projects api (agents %1 %2 %3, current, %1 the target), its
// worktree api-login (%4), docs (%5) and web (%6), in that order.
func moveModel() Model {
	m := model()
	dir := func(name string) string { return filepath.Join(string(filepath.Separator)+"src", name) }
	m.Projects = []ProjectRow{
		{Session: "api", Name: "api", Dir: dir("api"), Current: true, Panes: []PaneRow{
			{ID: "%1", Agent: "claude", Name: "one", State: StateIdle, Target: true},
			{ID: "%2", Agent: "claude", Name: "two", State: StateIdle},
			{ID: "%3", Agent: "codex", Name: "three", State: StateIdle},
		}},
		{Session: "api-login", Name: "api-login", Dir: dir("api-login"), Worktree: true, Panes: []PaneRow{{ID: "%4", Name: "four", State: StateIdle}}},
		{Session: "docs", Name: "docs", Dir: dir("docs"), Panes: []PaneRow{{ID: "%5", Name: "five", State: StateIdle}}},
		{Session: "web", Name: "web", Dir: dir("web"), Panes: []PaneRow{{ID: "%6", Name: "six", State: StateIdle}}},
	}
	m.Panes = m.Projects[0].Panes
	m.Fold = map[string]bool{}
	return m
}

// rowOf is the 1-based row of the line moving mv.
func rowOf(t *testing.T, sc Screen, mv Move) int {
	t.Helper()
	for i, l := range sc.Lines {
		if l.Move == mv {
			return i + 1
		}
	}
	t.Fatalf("no row moves %+v", mv)
	return 0
}

// shown is the agents of project sess, or the projects of section sec, in
// the order the screen shows them.
func shown(sc Screen, sec, sess string) []string {
	var out []string
	for _, l := range sc.Lines {
		switch {
		case l.Move.Sec != sec:
		case sess != "" && l.Move.Session == sess && l.Move.Pane != "":
			out = append(out, l.Move.Pane)
		case sess == "" && l.Move.Pane == "" && l.Move.Session != "":
			out = append(out, l.Move.Session)
		}
	}
	return out
}

func moveSidebar(t *testing.T) (*sidebar, *spawnRunner) {
	t.Helper()
	t.Setenv("IMUX_HOME", t.TempDir())
	s, r := openSidebar(t)
	s.model = moveModel()
	s.win.Height = 40
	s.clicks = make(chan Action, 4)
	s.draw()
	return s, r
}

// TestDragAgentInItsProject (D205): an agent row pressed and dragged moves
// among its project's agents, the list moving with the pointer; above or
// below its project it goes first or last, never into another project; on
// release each agent gets its place, every sidebar is told, and the click
// does not run.
func TestDragAgentInItsProject(t *testing.T) {
	s, r := moveSidebar(t)
	ctx := context.Background()
	agent := func(id string) Move { return Move{Sec: SecAgents, Session: "api", Pane: id} }
	from := rowOf(t, s.screen, agent("%3"))
	one := rowOf(t, s.screen, agent("%1"))
	docs := rowOf(t, s.screen, Move{Sec: SecAgents, Session: "docs"})

	s.handle(ctx, Event{Kind: EvClick, X: 20, Y: from})
	s.handle(ctx, Event{Kind: EvDrag, X: 21, Y: from}) // sideways on its row: nothing yet
	if s.press == nil || s.press.moving != nil {
		t.Fatalf("a drag along the row moved it: %+v", s.press)
	}
	s.handle(ctx, Event{Kind: EvDrag, X: 20, Y: one})
	if got := shown(s.screen, SecAgents, "api"); !slices.Equal(got, []string{"%3", "%1", "%2"}) {
		t.Errorf("dragged onto the first agent: %v", got)
	}
	if !strings.Contains(s.screen.Lines[rowOf(t, s.screen, agent("%3"))-1].Text, selBg) {
		t.Error("the dragged row is not marked")
	}
	s.handle(ctx, Event{Kind: EvDrag, X: 20, Y: docs}) // into another project: last of its own
	if got := shown(s.screen, SecAgents, "api"); !slices.Equal(got, []string{"%1", "%2", "%3"}) {
		t.Errorf("dragged below its project: %v", got)
	}
	if got := shown(s.screen, SecAgents, "docs"); !slices.Equal(got, []string{"%5"}) {
		t.Errorf("another project's agents: %v", got)
	}
	s.handle(ctx, Event{Kind: EvDrag, X: 20, Y: 1}) // above: first
	s.handle(ctx, Event{Kind: EvRelease, X: 20, Y: 1})
	got := strings.Join(r.calls, "\n")
	for _, want := range []string{"set-option -p -q -t %3 " + OptRank + " 1", "-t %1 " + OptRank + " 2", "-t %2 " + OptRank + " 3", "list-panes -a"} {
		if !strings.Contains(got, want) {
			t.Errorf("calls %q lack %q", got, want)
		}
	}
	if got := shown(s.screen, SecAgents, "api"); !slices.Equal(got, []string{"%3", "%1", "%2"}) {
		t.Errorf("after the release: %v", got)
	}
	select {
	case a := <-s.clicks:
		t.Errorf("a dragged agent was clicked: %+v", a)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestPressWithoutDragClicks (D205): a press that stays on its row clicks
// when the button comes up, and sets no order.
func TestPressWithoutDragClicks(t *testing.T) {
	s, r := moveSidebar(t)
	ctx := context.Background()
	y := rowOf(t, s.screen, Move{Sec: SecAgents, Session: "docs", Pane: "%5"})
	s.handle(ctx, Event{Kind: EvClick, X: 20, Y: y})
	select {
	case a := <-s.clicks:
		t.Fatalf("clicked before the release: %+v", a)
	case <-time.After(30 * time.Millisecond):
	}
	s.handle(ctx, Event{Kind: EvDrag, X: 24, Y: y})
	s.handle(ctx, Event{Kind: EvRelease, X: 24, Y: y})
	select {
	case a := <-s.clicks:
		if a.Kind != ActFocus || a.Pane != "%5" {
			t.Errorf("the click ran %+v", a)
		}
	case <-time.After(time.Second):
		t.Fatal("no click on release")
	}
	if strings.Contains(strings.Join(r.calls, "\n"), OptRank) {
		t.Errorf("an order set: %q", r.calls)
	}
}

// TestDragProject (D205): a project dragged in PROJECTS moves with its
// worktree's project; one dragged onto a worktree's row takes its
// repository's place; the order is saved by folder, the folders saved
// before that are not open after.
func TestDragProject(t *testing.T) {
	s, _ := moveSidebar(t)
	ctx := context.Background()
	if err := state.Update(func(st *state.State) error {
		st.ProjectOrder = []string{"/gone", filepath.Join(string(filepath.Separator)+"src", "web")}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	proj := func(sess string) Move { return Move{Sec: SecProjects, Session: sess} }
	s.handle(ctx, Event{Kind: EvClick, X: 20, Y: rowOf(t, s.screen, proj("web"))})
	s.handle(ctx, Event{Kind: EvDrag, X: 20, Y: rowOf(t, s.screen, proj("api-login"))})
	if got := shown(s.screen, SecProjects, ""); !slices.Equal(got, []string{"web", "api", "api-login", "docs"}) {
		t.Errorf("dragged onto a worktree: %v", got)
	}
	if got := shown(s.screen, SecAgents, ""); !slices.Equal(got, []string{"web", "api", "api-login", "docs"}) {
		t.Errorf("AGENTS follows: %v", got)
	}
	s.handle(ctx, Event{Kind: EvRelease, X: 20, Y: 2})
	st, err := state.Read()
	if err != nil {
		t.Fatal(err)
	}
	dir := func(n string) string { return filepath.Join(string(filepath.Separator)+"src", n) }
	want := []string{dir("web"), dir("api"), dir("api-login"), dir("docs"), filepath.Clean("/gone")}
	if !slices.Equal(st.ProjectOrder, want) {
		t.Errorf("saved %v, want %v", st.ProjectOrder, want)
	}
}

// TestDragWorktreeAmongItsOwn (D205): a worktree's project moves only among
// its repository's worktrees; the projects of the AGENTS section move as in
// PROJECTS.
func TestDragWorktreeAmongItsOwn(t *testing.T) {
	m := moveModel()
	m.Projects = slices.Insert(m.Projects, 2, ProjectRow{Session: "api-pay", Name: "api-pay", Dir: "/src/api-pay", Worktree: true})
	rows := []Move{}
	for _, pr := range m.Projects {
		rows = append(rows, Move{Sec: SecProjects, Session: pr.Session})
	}
	mv := &moving{what: Move{Sec: SecProjects, Session: "api-pay"}, rows: rows}
	for _, pr := range m.Projects {
		mv.base = append(mv.base, pr.Session)
	}
	mv.order = slices.Clone(mv.base)
	for _, c := range []struct {
		y    int
		want []string
	}{
		{2, []string{"api", "api-pay", "api-login", "docs", "web"}}, // onto its sibling
		{5, []string{"api", "api-login", "api-pay", "docs", "web"}}, // onto web: still among its own, last
		{1, []string{"api", "api-pay", "api-login", "docs", "web"}}, // onto its repository: first of its own
	} {
		mv.dragTo(m, c.y)
		if !slices.Equal(mv.order, c.want) {
			t.Errorf("row %d: %v, want %v", c.y, mv.order, c.want)
		}
	}
}

// TestOrderFromRanksAndPlaces (D205): agents with a place come first in it,
// the others after in their panes' order; projects the user placed come
// first, the others by name, worktrees under their repository in the same
// rule.
func TestOrderFromRanksAndPlaces(t *testing.T) {
	ps := []PaneRow{{ID: "%1"}, {ID: "%2", Rank: 2}, {ID: "%3"}, {ID: "%4", Rank: 1}}
	SortPanes(ps)
	var ids []string
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []string{"%4", "%2", "%1", "%3"}) {
		t.Errorf("panes %v", ids)
	}
	place := projectPlaces([]string{"/src/zeta", "/src/api/"})
	rows := []*ProjectRow{
		{Session: "b", Name: "beta", Dir: "/src/beta"},
		{Session: "a", Name: "api", Dir: "/src/api"},
		{Session: "z", Name: "zeta", Dir: "/src/zeta"},
		{Session: "c", Name: "alpha", Dir: "/src/alpha"},
	}
	slices.SortStableFunc(rows, func(x, y *ProjectRow) int {
		switch {
		case projectBefore(x, y, place):
			return -1
		case projectBefore(y, x, place):
			return 1
		}
		return 0
	})
	var names []string
	for _, r := range rows {
		names = append(names, r.Name)
	}
	if !slices.Equal(names, []string{"zeta", "api", "alpha", "beta"}) {
		t.Errorf("projects %v", names)
	}
	c := filepath.Clean
	if got := ProjectOrder([]string{"/b", "/a"}, []string{"/a", "/c", "/b/"}); !slices.Equal(got, []string{c("/b"), c("/a"), c("/c")}) {
		t.Errorf("saved order %v", got)
	}
}
