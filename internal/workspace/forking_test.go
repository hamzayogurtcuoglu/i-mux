package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/launch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session/claude"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// forkBins makes every agent the fork tests use installed.
func forkBins(w *WS) {
	w.SetBins(map[session.AgentID]agent.Resolved{
		"claude":      {Agent: "claude", Installed: true, Path: "/opt/bin/claude", PathEnv: "/opt/bin"},
		"antigravity": {Agent: "antigravity", Installed: true, Path: "/opt/bin/agy", PathEnv: "/opt/bin"},
		"copilot":     {Agent: "copilot", Installed: true, Path: "/opt/bin/copilot", PathEnv: "/opt/bin"},
		"codex":       {Agent: "codex", Installed: true, Path: "/opt/bin/codex", PathEnv: "/opt/bin"},
		"opencode":    {Agent: "opencode", Installed: true, Path: "/opt/bin/opencode", PathEnv: "/opt/bin"},
	})
}

// forkSpec is the launch spec of the fork's new pane.
func forkSpec(t *testing.T, f *fakeEngine) *launch.Spec {
	t.Helper()
	for _, c := range f.calls {
		if slices.Contains(c, "split-window") || slices.Contains(c, "new-window") {
			return execSpec(t, c)
		}
	}
	t.Fatalf("no new pane in %q", f.calls)
	return nil
}

// createCall is the engine call that made the fork's pane, joined.
func createCall(f *fakeEngine) string {
	for _, c := range f.calls {
		if slices.Contains(c, "split-window") || slices.Contains(c, "new-window") {
			return strings.Join(c, " ")
		}
	}
	return ""
}

// Each kind's launch: the CLI's fork from the command line with the new id
// known (Claude) or not (Codex), a resume for a fork from inside (Copilot),
// a new conversation for a summary; the trail entry never holds the source.
func TestForkSpec(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, _, h := testWS(t)
	forkBins(w)

	s, te, err := w.Spec(Launch{Agent: "claude", CWD: h.Project, ResumeID: "src", Fork: true, ForkOf: "claude:src"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Args, []string{"--resume", "src", "--fork-session", "--session-id", te.SessionID}) ||
		te.SessionID == "" || te.SessionID == "src" || te.Resumed || te.ForkOf != "claude:src" {
		t.Fatalf("claude: %q %+v", s.Args, te)
	}

	s, te, _ = w.Spec(Launch{Agent: "codex", CWD: h.Project, ResumeID: "x1", Fork: true, ForkOf: "codex:x1"})
	if !reflect.DeepEqual(s.Args, []string{"fork", "x1"}) || te.SessionID != "" || !te.Resumed || te.ForkOf != "codex:x1" {
		t.Fatalf("codex: %q %+v", s.Args, te)
	}

	s, te, _ = w.Spec(Launch{Agent: "copilot", CWD: h.Project, ResumeID: "cp1", ForkOf: "copilot:cp1"})
	if !reflect.DeepEqual(s.Args, []string{"--resume", "cp1"}) || te.SessionID != "" || !te.Resumed {
		t.Fatalf("copilot: %q %+v", s.Args, te)
	}

	s, te, _ = w.Spec(Launch{Agent: "opencode", CWD: h.Project, Prompt: "the summary", ForkOf: "opencode:ses_a"})
	if len(s.Args) != 4 || s.Args[1] != te.SessionID || !strings.HasPrefix(te.SessionID, "ses_imux") || te.Resumed || s.Args[3] != "the summary" {
		t.Fatalf("opencode summary: %q %+v", s.Args, te)
	}
}

func TestForkKindOf(t *testing.T) {
	w, _, _ := testWS(t)
	for id, want := range map[session.AgentID]ForkKind{
		"claude": ForkArgs, "codex": ForkArgs, "copilot": ForkCommand, "antigravity": ForkSummary, "opencode": ForkSummary,
	} {
		if got := w.ForkKindOf(id); got != want {
			t.Errorf("%s: %v, want %v", id, got, want)
		}
	}
	if w.ForkItemName("antigravity") != "⑂ Fork (summary)…" || w.ForkItemName("codex") != "⑂ Fork…" {
		t.Fatalf("items %q %q", w.ForkItemName("antigravity"), w.ForkItemName("codex"))
	}
	w.Cfg.Agents["copilot"].ForkCommand = ""
	w.Cfg.Agents["claude"].ForkArgs = nil
	if w.ForkKindOf("copilot") != ForkSummary || w.ForkKindOf("claude") != ForkSummary {
		t.Fatal("without fork_args or fork_command a fork is a summary")
	}
}

// A Claude pane forks into the place asked, with the CLI's own fork; the
// fork is named after the pane and marked in History at once.
func TestForkClaudePane(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, f, h := testWS(t)
	forkBins(w)
	writeClaudeSession(t, h, claudeA, "build the parser", testutil.FrozenTime.Add(-time.Hour))
	cp := filepath.Join(h.Claude, "projects", claude.EncodeCWD(h.Project), claudeA+".jsonl")
	p := &Pane{ID: "%1", Agent: "claude", CWD: h.Project, Trail: Trail{{Agent: "claude", Start: testutil.FrozenTime.Add(-2 * time.Hour).UnixMilli(), SessionID: claudeA, File: cp}}}
	f.replies["display-message"] = paneRow(p)
	f.replies["list-panes"] = paneRow(p)
	f.replies["split-window"] = "%9\n"

	res, err := w.Fork(context.Background(), sources.New(config.Default()), ForkReq{Pane: "%1", Place: PlaceDown, Client: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Pane != "%9" || res.Kind != ForkArgs || res.Agent != "claude" || res.Name != "Claude ⑂" {
		t.Fatalf("result %+v", res)
	}
	call := createCall(f)
	if !strings.Contains(call, "split-window -v -t %1 -c "+h.Project) || strings.Contains(call, " -b ") {
		t.Fatalf("split %s", call)
	}
	s := forkSpec(t, f)
	if len(s.Args) != 5 || s.Args[0] != "--resume" || s.Args[1] != claudeA || s.Args[2] != "--fork-session" {
		t.Fatalf("argv %q", s.Args)
	}
	fork := session.Ref{Agent: "claude", ID: s.Args[4]}.Key()
	if w.ForkOf(fork) != "claude:"+claudeA {
		t.Fatalf("forks %v", w.State().Forks)
	}
	var named bool
	for _, c := range f.calls {
		if strings.HasSuffix(strings.Join(c, " "), "set-option -p -t %9 @imux_name Claude ⑂") {
			named = true
		}
	}
	if !named {
		t.Fatalf("not named: %q", f.calls)
	}
	// The source pane is not touched.
	for _, c := range f.calls {
		if slices.Contains(c, "respawn-pane") || slices.Contains(c, "send-keys") {
			t.Fatalf("source touched: %q", c)
		}
	}
}

// Every place: a side of the pane, or a new tab.
func TestForkPlaces(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	for place, want := range map[string]string{
		PlaceRight: "split-window -h -t %1",
		PlaceLeft:  "split-window -h -b -t %1",
		PlaceDown:  "split-window -v -t %1",
		PlaceUp:    "split-window -v -b -t %1",
		PlaceTab:   "new-window -a -t",
	} {
		w, f, h := testWS(t)
		forkBins(w)
		f.replies["display-message"] = paneRow(&Pane{ID: "%1", Agent: "claude", CWD: h.Project})
		f.replies["split-window"], f.replies["new-window"] = "%9\n", "%9\n"
		ref := session.Ref{Agent: "claude", ID: claudeA, CWD: h.Project}
		if _, err := w.Fork(context.Background(), sources.New(config.Default()), ForkReq{Pane: "%1", From: &ref, Place: place}); err != nil {
			t.Fatalf("%s: %v", place, err)
		}
		if call := createCall(f); !strings.Contains(call, want) {
			t.Errorf("%s: %s, want %s", place, call, want)
		}
	}
	w, _, _ := testWS(t)
	if _, err := w.Fork(context.Background(), sources.New(config.Default()), ForkReq{Pane: "%1", Place: "middle"}); err == nil {
		t.Fatal("an unknown place must fail")
	}
}

// Nothing to fork: a shell, or an agent with no conversation yet. No pane
// is made.
func TestForkNothing(t *testing.T) {
	w, f, h := testWS(t)
	forkBins(w)
	ctx := context.Background()
	for _, p := range []*Pane{
		{ID: "%1", CWD: h.Project},
		{ID: "%1", Agent: "claude", CWD: h.Project, Trail: Trail{{Agent: "claude", Start: testutil.FrozenTime.UnixMilli(), SessionID: "never-written"}}},
	} {
		f.replies["display-message"] = paneRow(p)
		f.replies["list-panes"] = paneRow(p)
		if _, err := w.Fork(ctx, sources.New(config.Default()), ForkReq{Pane: "%1"}); !errors.Is(err, ErrNothingToFork) {
			t.Fatalf("%+v: %v", p, err)
		}
	}
	if call := createCall(f); call != "" {
		t.Fatalf("a pane was made: %s", call)
	}
	if ForkError("claude", ErrNothingToFork) != "Nothing to fork yet: this agent has no conversation" {
		t.Fatal(ForkError("claude", ErrNothingToFork))
	}
}

// Antigravity has no fork: the fork is a new conversation seeded with the
// handoff of the one picked in History.
func TestForkSummary(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, f, h := testWS(t)
	forkBins(w)
	gp := writeAgy(t, h, agyG, testutil.FrozenTime.Add(-time.Hour), testutil.FrozenTime.Add(-30*time.Minute))
	fs := sources.New(config.Default())
	ref, err := fs.Resolve(context.Background(), "antigravity", gp, h.Project)
	if err != nil {
		t.Fatal(err)
	}
	f.replies["display-message"] = paneRow(&Pane{ID: "%1", Agent: "claude", CWD: h.Project})
	f.replies["split-window"] = "%9\n"
	res, err := w.Fork(context.Background(), fs, ForkReq{Pane: "%1", From: &ref})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != ForkSummary || res.Agent != "antigravity" || res.Name != "Antigravity ⑂" {
		t.Fatalf("result %+v", res)
	}
	s := forkSpec(t, f)
	if s.Agent != "antigravity" || !slices.Contains(s.Args, "-i") || !strings.Contains(strings.Join(s.Args, " "), "handoffs") {
		t.Fatalf("argv %q", s.Args)
	}
	if !strings.Contains(ForkMessage(res), "summary") {
		t.Fatal(ForkMessage(res))
	}
}

// Copilot forks from inside: it resumes the source, then gets /fork typed
// once its screen is still.
func TestForkCommandCopilot(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, f, h := testWS(t)
	forkBins(w)
	old := StableFor
	StableFor = 0
	defer func() { StableFor = old }()
	f.replies["display-message"] = paneRow(&Pane{ID: "%1", Agent: "copilot", CWD: h.Project})
	f.replies["split-window"] = "%9\n"
	ref := session.Ref{Agent: "copilot", ID: "cp-1", CWD: h.Project}
	res, err := w.Fork(context.Background(), sources.New(config.Default()), ForkReq{Pane: "%1", From: &ref, Place: PlaceRight})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != ForkCommand {
		t.Fatalf("result %+v", res)
	}
	if s := forkSpec(t, f); !reflect.DeepEqual(s.Args, []string{"--resume", "cp-1"}) {
		t.Fatalf("argv %q", s.Args)
	}
	var typed []string
	for _, c := range f.calls {
		if i := slices.Index(c, "send-keys"); i >= 0 {
			typed = append(typed, strings.Join(c[i:], " "))
		}
	}
	if !slices.Equal(typed, []string{"send-keys -t %9 -l /fork ; send-keys -t %9 Enter"}) {
		t.Fatalf("typed %q", typed)
	}
}

// A fork whose id the CLI makes is found as its own conversation once
// written, never taken for the one it forked, even while only that one is
// written.
func TestDiscoverFork(t *testing.T) {
	w, _, h := testWS(t)
	f := sources.New(config.Default())
	start := testutil.FrozenTime
	writeAgy(t, h, "aaaaaaaa-0000-4000-8000-000000000001", start.Add(-time.Hour), start.Add(time.Minute))
	p := &Pane{ID: "%2", Agent: "antigravity", CWD: h.Project, Trail: Trail{{
		Agent: "antigravity", Start: start.UnixMilli(), Resumed: true, ForkOf: "antigravity:aaaaaaaa-0000-4000-8000-000000000001",
	}}}
	ctx := context.Background()
	if r, err := w.Discover(ctx, f, p, []*Pane{p}); !errors.Is(err, sources.ErrNotFound) {
		t.Fatalf("only the source written: %+v %v", r, err)
	}
	// The fork keeps its source's first step (start time) but is written now.
	fork := writeAgy(t, h, "bbbbbbbb-0000-4000-8000-000000000002", start.Add(-time.Hour), start.Add(2*time.Minute))
	if r, err := w.Discover(ctx, f, p, []*Pane{p}); err != nil || r.Path != fork {
		t.Fatalf("fork: %+v %v, want %s", r.Path, err, fork)
	}
}

// The menus: ⑂ Fork… in the agent's and the pane's menu, not for a shell;
// the places, each running imux fork.
func TestForkMenus(t *testing.T) {
	w, f, h := testWS(t)
	forkBins(w)
	p := &Pane{ID: "%1", Agent: "claude", CWD: h.Project}
	f.replies["display-message"] = paneRow(p)
	f.replies["list-panes"] = paneRow(p)
	has := func(m *Menu) *MenuItem {
		for i := range m.Items {
			if strings.HasPrefix(m.Items[i].Name, "⑂") {
				return &m.Items[i]
			}
		}
		return nil
	}
	am, err := w.AgentMenu(context.Background(), p, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if it := has(am); it == nil || it.Key != "f" || !strings.Contains(it.Cmd, "__menu --fork --pane %1 --client c1") {
		t.Fatalf("agent menu %+v", am.Items)
	}
	if it := has(w.PaneMenu(p, "c1")); it == nil || !strings.Contains(it.Cmd, "__menu --fork") {
		t.Fatal("pane menu has no fork")
	}
	if has(w.PaneMenu(&Pane{ID: "%1", CWD: h.Project}, "c1")) != nil {
		t.Fatal("a shell has no fork")
	}
	m := w.ForkMenu(p, "c1", "")
	if m.Title != "Fork Claude: open where?" || len(m.Items) != 6 || !strings.Contains(m.Items[3].Cmd, "fork --place up --pane %1 --client c1") ||
		!strings.Contains(m.Items[5].Cmd, "fork --place tab") {
		t.Fatalf("places %q %+v", m.Title, m.Items)
	}
	m = w.ForkMenu(p, "", "antigravity:g-1")
	if !strings.HasPrefix(m.Title, "Fork Antigravity with a summary") || !strings.Contains(m.Items[0].Cmd, "fork --place right --from-session antigravity:g-1 --pane %1") {
		t.Fatalf("from History %q %+v", m.Title, m.Items[0])
	}
}

// History marks a fork, whose first request is its source's, with ⑂.
func TestHistoryMarksForks(t *testing.T) {
	w, _, h := testWS(t)
	forkBins(w)
	f := sources.New(config.Default())
	a := "aaaaaaaa-0000-4000-8000-000000000001"
	b := "bbbbbbbb-0000-4000-8000-000000000002"
	writeAgy(t, h, a, testutil.FrozenTime.Add(-time.Hour), testutil.FrozenTime.Add(-time.Hour))
	writeAgy(t, h, b, testutil.FrozenTime.Add(-time.Hour), testutil.FrozenTime.Add(-time.Minute))
	w.rememberFork("antigravity:"+b, "antigravity:"+a)
	marked := map[string]bool{}
	for _, c := range w.History(context.Background(), f, h.Project) {
		marked[c.Ref.ID] = strings.HasPrefix(c.Title, ForkMark+" ")
	}
	if !marked[b] || marked[a] {
		t.Fatalf("marks %v", marked)
	}
	ref := session.Ref{Agent: "antigravity", ID: b, UpdatedAt: testutil.FrozenTime}
	if m := w.SessionMenu(ref, &Pane{ID: "%1", CWD: h.Project}, ""); !strings.HasPrefix(m.Title, ForkMark+" ") {
		t.Fatalf("session menu title %q", m.Title)
	}
}
