package workspace

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// Capture reads tabs in order, skips sidebars, keeps names, layouts and each
// agent's current run.
func TestCapture(t *testing.T) {
	w, f, h := testWS(t)
	dir := h.Project
	row := func(win, tab, layout, active, role, agent, name, dead, trail string) string {
		return strings.Join([]string{dir, win, tab, layout, active, role, agent, name, dead, trail}, "\t")
	}
	tabs := editpane.Tabs{Active: 1, Files: []editpane.TabFile{{Path: dir + "/a.go", Line: 3}, {Path: dir + "/b.go"}}}
	f.replies = map[string]string{"list-panes": strings.Join([]string{
		row("0", "", "L0", "1", "sidebar", "", "", "0", ""),
		row("0", "", "L0", "1", "editor", "", "", "0", "") + "\t\t" + tabs.String(),
		row("0", "", "L0", "1", "", "claude", "backend fix", "0", `[{"a":"codex","s":1},{"a":"claude","s":2,"id":"c-1"}]`),
		row("0", "", "L0", "1", "", "codex", "", "0", `[{"a":"codex","s":3}]`),
		row("1", "api work", "L1", "0", "sidebar", "", "", "0", ""),
		row("1", "api work", "L1", "0", "", "", "", "0", ""),          // a shell
		row("1", "api work", "L1", "0", "", "copilot", "", "1", `[]`), // dead
	}, "\n") + "\n"}
	got, err := w.Capture(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("capture %+v %v", got, err)
	}
	p := got[0]
	if p.Dir != dir || len(p.Tabs) != 2 || p.Agents() != 2 {
		t.Fatalf("project %+v", p)
	}
	t0, t1 := p.Tabs[0], p.Tabs[1]
	if !t0.Sidebar || !t0.Active || t0.Layout != "L0" || len(t0.Panes) != 2 || t0.Panes[0].Name != "backend fix" ||
		t0.Panes[0].Run == nil || t0.Panes[0].Run.SessionID != "c-1" || t0.Panes[1].Run == nil || t0.Panes[1].Run.Start != 3 {
		t.Fatalf("tab 0 %+v", t0)
	}
	if t1.Name != "api work" || t1.Active || len(t1.Panes) != 2 || t1.Panes[0].Agent != "" || t1.Panes[1].Agent != "" {
		t.Fatalf("tab 1 %+v", t1)
	}
	// D150: the live shell is a terminal to bring back, the dead pane not.
	if !t1.Panes[0].Shell || t1.Panes[1].Shell || t0.Panes[0].Shell {
		t.Fatalf("terminals %+v", t1.Panes)
	}
	if t0.Editor == nil || t0.Editor.String() != tabs.String() || t1.Editor != nil {
		t.Errorf("the editor's tabs: %+v, %+v", t0.Editor, t1.Editor)
	}
}

// Merge: open projects replace their snapshots; one gone from this server
// was closed; one of an earlier server stays open (it died with it). The
// last session is every project of the earlier server, with or without
// agents (D75).
func TestMergeSnapshots(t *testing.T) {
	now := testutil.FrozenTime
	tab := []TabSnap{{Panes: []PaneSnap{{Agent: "claude"}}}}
	s := &Snapshots{Projects: []ProjectSnap{
		{Dir: "/a", Tabs: tab, Server: "s1", Open: true, At: now.Add(-time.Hour).Unix()},
		{Dir: "/b", Tabs: tab, Server: "s2", Open: true, At: now.Add(-time.Hour).Unix()},
		{Dir: "/c", Tabs: tab, Server: "s2", Open: true, At: now.Add(-2 * time.Hour).Unix()},
		{Dir: "/e", Tabs: []TabSnap{{Sidebar: true}}, Server: "s1", Open: true, At: now.Add(-3 * time.Hour).Unix()}, // "No agents"
	}}
	s.Merge([]ProjectSnap{{Dir: "/b", Tabs: append(tab, tab...)}, {Dir: "/d", Tabs: tab}}, "s2", now)
	get := func(d string) ProjectSnap { return *s.Find(d) }
	if a := get("/a"); !a.Open || a.Server != "s1" {
		t.Errorf("earlier server's project %+v", a)
	}
	if b := get("/b"); !b.Open || len(b.Tabs) != 2 || b.At != now.Unix() {
		t.Errorf("open project %+v", b)
	}
	if c := get("/c"); c.Open {
		t.Errorf("closed project %+v", c)
	}
	if s.Projects[0].At != now.Unix() || len(s.Projects) != 5 {
		t.Errorf("order %+v", s.Projects)
	}
	in := s.Interrupted("s2", map[string]bool{"/b": true})
	if len(in) != 2 || in[0].Dir != "/a" || in[1].Dir != "/e" {
		t.Errorf("interrupted %+v", in)
	}
	if in := s.Interrupted("s2", map[string]bool{"/a": true}); len(in) != 1 || in[0].Dir != "/e" {
		t.Errorf("an open project is not interrupted: %+v", in)
	}
}

// A project with no agent to start (only its "No agents" pane was open, or
// its agents are not installed) comes back with the "No agents" pane and
// its sidebar, starting no agent (D75); opening its folder on its own starts
// the default agent, as for a new project.
func TestRestoreWithoutAgents(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, f, h := testWS(t)
	ctx := context.Background()
	f.errs["has-session"] = "can't find session: x"
	f.replies["new-session"] = "%7\n"
	calls := func() []string {
		var out []string
		for _, c := range f.calls {
			out = append(out, strings.Join(c, " "))
		}
		f.calls = nil
		return out
	}
	// Codex is not installed (testWS).
	res, err := w.Restore(ctx, nil, &ProjectSnap{Dir: h.Project, Tabs: []TabSnap{{Sidebar: true, Panes: []PaneSnap{{Agent: "codex"}}}}})
	if err != nil || !res.Created || res.Pane != "%7" || res.Session != SessionName(h.Project) {
		t.Fatalf("restore %+v %v", res, err)
	}
	var batch, bar string
	for _, c := range calls() {
		if strings.Contains(c, "new-session") {
			batch = c
		}
		if strings.Contains(c, "-t %7") && strings.HasSuffix(c, "/opt/imux/bin/imux __sidebar") {
			bar = c
		}
	}
	for _, want := range []string{
		"new-session -d -s " + res.Session + " -c " + h.Project + " -P -F #{pane_id} /opt/imux/bin/imux __empty ;",
		"; set-option -p -t =" + res.Session + ": @imux_role empty", "; set-option -p -t =" + res.Session + ": @imux_cwd " + h.Project,
		"; set-option -p -t =" + res.Session + ": @imux_label No agents",
	} {
		if !strings.Contains(batch, want) {
			t.Errorf("batch lacks %q:\n%s", want, batch)
		}
	}
	if strings.Contains(batch, "__exec") {
		t.Errorf("an agent started: %s", batch)
	}
	if bar == "" {
		t.Error("no sidebar")
	}

	// No tab had a sidebar: none comes back.
	if _, err := w.Restore(ctx, nil, &ProjectSnap{Dir: h.Project, Tabs: []TabSnap{{}}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range calls() {
		if strings.Contains(c, "__sidebar") {
			t.Errorf("a sidebar: %s", c)
		}
	}

	// Its folder opened on its own: the default agent, no "No agents".
	if err := (&Snapshots{Projects: []ProjectSnap{{Dir: h.Project, Tabs: []TabSnap{{Sidebar: true}}, Open: true}}}).Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Start(ctx, "", h.Project); err != nil {
		t.Fatal(err)
	}
	started := false
	for _, c := range calls() {
		started = started || strings.Contains(c, "new-session") && strings.Contains(c, "__exec")
		if strings.Contains(c, "__empty") {
			t.Errorf("the No agents pane: %s", c)
		}
	}
	if !started {
		t.Error("the default agent did not start")
	}
}

// TestCaptureEditorTab (D143): the project's Editor tab is recorded with
// its editor's files and its sidebar, though it has no agent.
func TestCaptureEditorTab(t *testing.T) {
	w, f, h := testWS(t)
	dir := h.Project
	tabs := editpane.Tabs{Files: []editpane.TabFile{{Path: dir + "/a.go"}}}
	row := func(win, active, role, agent, files, tab string) string {
		return strings.Join([]string{dir, win, "", "L", active, role, agent, "", "0", "", "", files, tab}, "\t")
	}
	f.replies = map[string]string{"list-panes": strings.Join([]string{
		row("0", "1", "", "claude", "", ""),
		row("1", "0", "sidebar", "", "", "1"),
		row("1", "0", "editor", "", tabs.String(), "1"),
	}, "\n") + "\n"}
	got, err := w.Capture(context.Background())
	if err != nil || len(got) != 1 || len(got[0].Tabs) != 2 {
		t.Fatalf("capture %+v %v", got, err)
	}
	t0, t1 := got[0].Tabs[0], got[0].Tabs[1]
	if t0.EditorTab || !t1.EditorTab || !t1.Sidebar || len(t1.Panes) != 0 || t1.Editor == nil || t1.Editor.String() != tabs.String() {
		t.Errorf("tabs %+v, %+v", t0, t1)
	}
	// Two editors side by side (D144): both recorded, in their order.
	second := editpane.Tabs{Files: []editpane.TabFile{{Path: dir + "/b.go"}}}
	f.replies = map[string]string{"list-panes": strings.Join([]string{
		row("0", "1", "", "claude", "", ""),
		row("0", "1", "editor", "", tabs.String(), ""),
		row("0", "1", "editor", "", second.String(), ""),
	}, "\n") + "\n"}
	got, _ = w.Capture(context.Background())
	if tab := got[0].Tabs[0]; tab.Editor == nil || tab.Editor.String() != tabs.String() || len(tab.Editors) != 1 || tab.Editors[0].String() != second.String() {
		t.Errorf("two editors: %+v", tab)
	}
}

// TestRestoreEditorTab (D143): a restored project's Editor tab comes back
// after its session is made, though it was the first tab: the editor with
// the files still there in the same call as its window, the window marked,
// its sidebar; it is the tab shown when it was.
func TestRestoreEditorTab(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, f, h := testWS(t)
	ctx := context.Background()
	a := filepath.Join(h.Project, "a.go")
	testutil.WriteFile(t, a, []byte("package a\n"))
	f.errs["has-session"] = "can't find session: x"
	f.replies["new-session"] = "%7\n"
	f.replies["new-window"] = "%9\n"
	f.replies["split-window"] = "%10\n"
	snap := &ProjectSnap{Dir: h.Project, Tabs: []TabSnap{
		{Sidebar: true, EditorTab: true, Active: true, Editor: &editpane.Tabs{Files: []editpane.TabFile{{Path: a}, {Path: filepath.Join(h.Project, "gone.go")}}}},
		{Sidebar: true, Panes: []PaneSnap{{Agent: "claude"}}},
	}}
	if _, err := w.Restore(ctx, nil, snap); err != nil {
		t.Fatal(err)
	}
	session, editor, bar, shown := -1, -1, "", ""
	for i, c := range f.calls {
		line := strings.Join(c, " ")
		switch {
		case strings.Contains(line, "new-session"):
			session = i
		case strings.Contains(line, "new-window") && strings.Contains(line, "__editor"):
			editor = i
			for _, want := range []string{"--restore", "set-option -p " + editpane.OptFiles, "a.go", "set-option -w " + editpane.OptEditorTab + " 1"} {
				if !strings.Contains(line, want) {
					t.Errorf("the Editor tab's call lacks %q:\n%s", want, line)
				}
			}
			if strings.Contains(line, "gone.go") {
				t.Errorf("a file gone came back:\n%s", line)
			}
		case strings.Contains(line, "-t %9") && strings.HasSuffix(line, "__sidebar"):
			bar = line
		case strings.Contains(line, "select-window -t %9"):
			shown = line
		}
	}
	if session < 0 || editor < session || bar == "" || shown == "" {
		t.Errorf("session at %d, editor at %d, sidebar %q, shown %q", session, editor, bar, shown)
	}
}

// TestArrange (D144): a restored tab's panes are put back in the order they
// were in, so its layout's cells go to the same panes: swaps where needed,
// nothing when a pane is missing or the count differs.
func TestArrange(t *testing.T) {
	w, f, _ := testWS(t)
	ctx := context.Background()
	f.replies["list-panes"] = "%8\n%7\n%9\n"
	ids := map[string]string{"sidebar": "%8", "pane:0": "%7", "editor:0": "%9"}
	if !w.arrange(ctx, "%7", []string{"sidebar", "editor:0", "pane:0"}, ids) {
		t.Fatal("not arranged")
	}
	var swaps []string
	for _, c := range f.calls {
		if line := strings.Join(c, " "); strings.Contains(line, "swap-pane") {
			swaps = append(swaps, line[strings.Index(line, "swap-pane"):])
		}
	}
	if len(swaps) != 1 || swaps[0] != "swap-pane -d -s %9 -t %7" {
		t.Errorf("swaps %q", swaps)
	}
	if w.arrange(ctx, "%7", []string{"sidebar", "pane:0"}, ids) || w.arrange(ctx, "%7", []string{"sidebar", "pane:0", "editor:1"}, ids) {
		t.Error("arranged with a pane more, or one missing")
	}
}

// TestCaptureRestoreTerminals (D150): a live shell is recorded with its
// folder and name, a pane running a command is not; Restore makes the
// shell again in that folder (the project's when it is gone), with its
// name, beside the agent; a project of terminals only comes back with them.
func TestCaptureRestoreTerminals(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, f, h := testWS(t)
	ctx := context.Background()
	dir := h.Project
	sub := filepath.Join(dir, "web")
	testutil.WriteFile(t, filepath.Join(sub, "x"), nil)
	row := func(role, agent, name, path, start, rank string) string {
		return strings.Join([]string{dir, "0", "", "L0", "1", role, agent, name, "0", "", "", "", "", path, start, rank}, "\t")
	}
	f.replies["list-panes"] = strings.Join([]string{
		row("", "claude", "", dir, "/opt/imux/bin/imux __exec x", "2"),
		row("", "", "server", sub, "", "1"),
		row("", "", "", dir, "/opt/imux/bin/imux __view a.go", ""),
	}, "\n") + "\n"
	f.calls = nil
	got, err := w.Capture(ctx)
	if err != nil || len(got) != 1 || len(got[0].Tabs[0].Panes) != 3 {
		t.Fatalf("capture %+v %v", got, err)
	}
	ps := got[0].Tabs[0].Panes
	if ps[0].Shell || !ps[1].Shell || ps[1].Dir != sub || ps[1].Name != "server" || ps[2].Shell {
		t.Fatalf("panes %+v", ps)
	}
	if ps[0].Rank != 2 || ps[1].Rank != 1 || ps[2].Rank != 0 {
		t.Errorf("ranks %d %d %d (D205)", ps[0].Rank, ps[1].Rank, ps[2].Rank)
	}
	// The engine is asked for the fields read (a terminal's folder and its
	// start command were read but never asked for: every terminal came back
	// in the project's folder).
	format := ""
	for _, c := range f.calls {
		if slices.Contains(c, "list-panes") {
			format = c[len(c)-1]
		}
	}
	if fs := strings.Split(format, "\t"); len(fs) != 16 || fs[13] != "#{pane_current_path}" || fs[14] != "#{pane_start_command}" || fs[15] != "#{@imux_rank}" {
		t.Errorf("format %q", format)
	}

	f.errs["has-session"] = "can't find session: x"
	f.replies["new-session"] = "%7\n"
	f.replies["split-window"] = "%8\n"
	f.replies["list-panes"] = ""
	f.calls = nil
	snap := &ProjectSnap{Dir: dir, Tabs: []TabSnap{{Panes: []PaneSnap{
		{Agent: "claude"}, {Shell: true, Dir: sub, Name: "server", Rank: 1}, {Shell: true, Dir: filepath.Join(dir, "gone")},
	}}}}
	if _, err := w.Restore(ctx, nil, snap); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, c := range f.calls {
		lines = append(lines, strings.Join(c, " "))
	}
	all := strings.Join(lines, "\n")
	for _, want := range []string{
		"split-window -h -t %7 -c " + sub + " -P -F #{pane_id}\n",
		"split-window -h -t %7 -c " + dir + " -P -F #{pane_id}\n",
		"set-option -p -t %8 @imux_name server",
		"set-option -p -q -t %8 @imux_rank 1",
	} {
		if !strings.Contains(all+"\n", want) {
			t.Errorf("no %q in:\n%s", want, all)
		}
	}

	// Terminals only: the session is a shell, not the "No agents" pane.
	f.calls = nil
	if _, err := w.Restore(ctx, nil, &ProjectSnap{Dir: dir, Tabs: []TabSnap{{Panes: []PaneSnap{{Shell: true, Dir: dir}}}}}); err != nil {
		t.Fatal(err)
	}
	lines = nil
	for _, c := range f.calls {
		lines = append(lines, strings.Join(c, " "))
	}
	all = strings.Join(lines, "\n")
	if !strings.Contains(all+"\n", "new-session -d -s "+SessionName(dir)+" -c "+dir+" -P -F #{pane_id}\n") || strings.Contains(all, "__empty") {
		t.Errorf("terminals only:\n%s", all)
	}
}
