package sidebar

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
)

// longExplorer is a sidebar on an explorer of 50 files in 20 rows (the
// title and 19 rows of the list).
func longExplorer() *sidebar {
	m := model()
	m.View = ViewExplorer
	for i := range 50 {
		name := "f" + strconv.Itoa(100+i) + ".go"
		m.Tree = append(m.Tree, TreeRow{Path: name, Name: name})
	}
	var out bytes.Buffer
	s := &sidebar{o: Options{Out: &out}, model: m, win: Window{Width: 43, Height: 20}, sel: NoItem, noTip: NoItem}
	s.draw()
	return s
}

// selectedPath is the file the keyboard selection is on ("" for none).
func (s *sidebar) selectedPath() string {
	return s.screen.ActionOf(s.sel).Path
}

// TestWheelStopsAtTheEnd (T71.4): the wheel goes no further than the last
// page, so the first turn back up scrolls at once.
func TestWheelStopsAtTheEnd(t *testing.T) {
	i18n.SetLocale("en")
	s := longExplorer()
	l := s.screen.List
	if l.Start != 1 || l.N != 19 || l.Len != 50 || l.Top != 0 {
		t.Fatalf("list %+v", l)
	}
	ctx := context.Background()
	for range 40 {
		s.handle(ctx, Event{Kind: EvScroll, Key: "down", X: 20, Y: 5})
	}
	if s.scroll != 31 || s.screen.List.Top != 31 {
		t.Fatalf("scrolled to %d (drawn %d), want the last page 31", s.scroll, s.screen.List.Top)
	}
	s.handle(ctx, Event{Kind: EvScroll, Key: "up", X: 20, Y: 5})
	if s.screen.List.Top != 31-scrollStep {
		t.Fatalf("one turn up: top %d, want %d", s.screen.List.Top, 31-scrollStep)
	}
	// A model scrolled past the end (the list got shorter): up moves from
	// what is drawn.
	s.scroll, s.model.Scroll = 400, 400
	s.draw()
	s.handle(ctx, Event{Kind: EvScroll, Key: "up", X: 20, Y: 5})
	if s.screen.List.Top != 31-scrollStep {
		t.Fatalf("up from past the end: top %d", s.screen.List.Top)
	}
	// Agents that fit have no list: the wheel does nothing.
	s.model.View = ViewAgents
	s.draw()
	s.handle(ctx, Event{Kind: EvScroll, Key: "down", X: 20, Y: 5})
	if s.scroll != 0 {
		t.Fatalf("agents scrolled to %d", s.scroll)
	}
}

// TestKeysScrollTheList (T71.4): ↓ at the last row shown scrolls the list a
// row and selects the next file, down to the last one; ↑ comes back up the
// same way; past the end the selection goes around the screen.
func TestKeysScrollTheList(t *testing.T) {
	i18n.SetLocale("en")
	s := longExplorer()
	// Onto the list: down until a file is selected.
	for range 20 {
		if s.move(1); s.selectedPath() != "" {
			break
		}
	}
	if s.selectedPath() != "f100.go" {
		t.Fatalf("first file selected: %q", s.selectedPath())
	}
	for i := 1; i < 50; i++ {
		s.move(1)
		if want := "f" + strconv.Itoa(100+i) + ".go"; s.selectedPath() != want {
			t.Fatalf("down %d: %q, want %q (top %d)", i, s.selectedPath(), want, s.screen.List.Top)
		}
		if !s.screen.List.Holds(s.sel.Row) {
			t.Fatalf("down %d: the selection is off the list's rows", i)
		}
	}
	if s.screen.List.Top != 31 {
		t.Fatalf("at the last file the top is %d", s.screen.List.Top)
	}
	for i := 48; i >= 0; i-- {
		s.move(-1)
		if want := "f" + strconv.Itoa(100+i) + ".go"; s.selectedPath() != want {
			t.Fatalf("up to %d: %q, want %q", i, s.selectedPath(), want)
		}
	}
	if s.screen.List.Top != 0 {
		t.Fatalf("back at the first file the top is %d", s.screen.List.Top)
	}
	// Up from the first file leaves the list (the title, the rail).
	s.move(-1)
	if s.selectedPath() != "" && s.screen.List.Holds(s.sel.Row) && s.sel.Cell != 0 {
		t.Fatalf("up from the first file stayed on the list: %q", s.selectedPath())
	}
}

// TestAgentsScroll (D146): an Agents view with more rows than fit, after the
// other projects' agents folded, scrolls under a scroll bar instead of
// cutting them: the wheel reaches the last project's row, and the toolbar
// stays at the bottom.
func TestAgentsScroll(t *testing.T) {
	i18n.SetLocale("en")
	m := model()
	for i := range 10 {
		name := "proj" + strconv.Itoa(10+i)
		m.Projects = append(m.Projects, ProjectRow{Session: name + "-s", Name: name, Branch: "main", Panes: []PaneRow{
			{ID: "%" + strconv.Itoa(20+i), Agent: "claude", Name: name + " task", State: StateIdle, Since: m.Now},
		}})
	}
	var out bytes.Buffer
	s := &sidebar{o: Options{Out: &out}, model: m, win: Window{Width: 43, Height: 20}, sel: NoItem, noTip: NoItem}
	s.draw()
	l := s.screen.List
	if len(s.screen.Lines) != 20 || l.Start != 0 || l.N < 2 || l.Len <= l.N || l.Top != 0 {
		t.Fatalf("%d lines, list %+v", len(s.screen.Lines), l)
	}
	bar := func(row int) Action {
		cells := s.screen.Lines[row].Cells
		return cells[len(cells)-1].Action
	}
	if !strings.Contains(Plain(s.screen.Lines[0].Text), "PROJECTS") || bar(0).Kind != ActScroll ||
		!strings.Contains(Plain(s.screen.Lines[19].Text), "History") {
		t.Fatalf("top:\n%s", screenText(s.screen))
	}
	ctx := context.Background()
	for range l.Len {
		s.handle(ctx, Event{Kind: EvScroll, Key: "down", X: 20, Y: 5})
	}
	l = s.screen.List
	if last := s.screen.Lines[l.Start+l.N-1].ActionAt(railW + 1); l.Top != l.MaxTop() || last.Kind != ActProject || last.Session != "proj19-s" ||
		strings.Contains(screenText(s.screen), "PROJECTS") || !strings.Contains(Plain(s.screen.Lines[19].Text), "History") {
		t.Fatalf("end (%+v):\n%s", l, screenText(s.screen))
	}
}

// TestNavigationDrawsOnly (D184): a wheel notch (its handler draws) and a
// move up or down draw from the model the sidebar has, without gathering
// it again; a key that acts gathers; in the commit box a key is typing.
func TestNavigationDrawsOnly(t *testing.T) {
	i18n.SetLocale("en")
	s := longExplorer()
	for _, c := range []struct {
		ev           Event
		gather, draw bool
	}{
		{Event{Kind: EvScroll, Key: "down", X: 20, Y: 5}, false, false},
		{Event{Kind: EvScroll, Key: "up", X: 20, Y: 5}, false, false},
		{Event{Kind: EvKey, Key: "down"}, false, true},
		{Event{Kind: EvKey, Key: "k"}, false, true},
		{Event{Kind: EvKey, Key: "tab"}, false, true},
		{Event{Kind: EvKey, Key: "backtab"}, false, true},
		{Event{Kind: EvKey, Key: "enter"}, true, false},
		{Event{Kind: EvKey, Key: "v"}, true, false},
	} {
		if g, p := s.gatherFor(c.ev); g != c.gather || p != c.draw {
			t.Errorf("%v: gather %v, draw %v; want %v, %v", c.ev, g, p, c.gather, c.draw)
		}
	}
	s.box.Focused = true
	if g, p := s.gatherFor(Event{Kind: EvKey, Key: "j"}); g || !p {
		t.Errorf("j typed into the box: gather %v, draw %v", g, p)
	}
}

// TestAgentLookupsKept (D184): the agents' programs are looked up again
// only after ResolveEvery, or at once when the config or the programs state
// records change.
func TestAgentLookupsKept(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	looks := 0
	src := &Source{
		Cfg: config.Default(), Now: func() time.Time { return now },
		Resolve: func(*config.Config, *state.State) map[session.AgentID]agent.Resolved {
			looks++
			return map[session.AgentID]agent.Resolved{"claude": {Installed: true}}
		},
	}
	st := &state.State{}
	look := func(what string, want int) {
		t.Helper()
		src.resolved(st)
		if looks != want {
			t.Fatalf("%s: %d lookups, want %d", what, looks, want)
		}
	}
	look("first", 1)
	now = now.Add(ResolveEvery - time.Second)
	look("within ResolveEvery", 1)
	now = now.Add(2 * time.Second)
	look("after ResolveEvery", 2)
	src.Cfg = config.Default() // Reload read the file again
	look("another config", 3)
	st.Bins = map[string]*state.Bin{"codex": {Path: "/usr/local/bin/codex"}}
	look("a program recorded", 4)
	look("the same again", 4)
}
