package workspace

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestConversationNames: an agent named in the sidebar names its
// conversation, which History lists by that name; a name given in History
// renames the open agent running it; continuing a named conversation names
// its pane.
func TestConversationNames(t *testing.T) {
	i18n.SetLocale("en")
	w, ft, h := testWS(t)
	f := sources.New(config.Default())
	ctx := context.Background()
	now := testutil.FrozenTime
	named, other := "44444444-0000-4000-8000-000000000001", "44444444-0000-4000-8000-000000000002"
	writeClaudeSession(t, h, named, "fix the login redirect", now.Add(-time.Hour))
	writeClaudeSession(t, h, other, "write the docs", now.Add(-2*time.Hour))
	key := "claude:" + named
	row := func(id, role, name string, tr Trail) string {
		return strings.Join([]string{id, "claude", "", h.Project, h.Project, "Claude", "0", "proj-1", "@1", "node", "", "", tr.String(), role, name}, "\t")
	}
	trail := Trail{{Agent: "claude", Start: now.Add(-3 * time.Hour).UnixMilli(), SessionID: named}}
	ft.replies["list-panes"] = row("%1", "", "backend fix", trail) + "\n" + row("%2", "sidebar", "", nil) + "\n" +
		row("%3", "", "", Trail{{Agent: "claude", Start: now.Add(-3 * time.Hour).UnixMilli(), SessionID: other}}) + "\n"

	w.RememberNames(ctx, f, nil)
	st, _ := state.Read()
	if st.Names[key] != "backend fix" || len(st.Names) != 1 {
		t.Fatalf("names %v", st.Names)
	}

	// History: the name first, then the preview.
	m := w.PickerMenu(ctx, f, &Pane{ID: "%1", CWD: h.Project}, "c1", 0)
	var rows []string
	for _, it := range m.Items {
		rows = append(rows, it.Name)
	}
	list := strings.Join(rows, "\n")
	if !strings.Contains(list, "backend fix · fix the login redirect") || !strings.Contains(list, "write the docs") || strings.Contains(list, "backend fix · write") {
		t.Fatalf("History:\n%s", list)
	}

	// A name given in History goes to the open agent running it.
	ft.calls = nil
	if err := w.NameConversation(ctx, f, key, "api work"); err != nil {
		t.Fatal(err)
	}
	if w.NameOf(key) != "api work" || !called(ft, "set-option -p -t %1 @imux_name api work") || called(ft, "-t %3 @imux_name") {
		t.Fatalf("rename: %q, calls %q", w.NameOf(key), ft.calls)
	}
	ft.calls = nil
	if err := w.NameConversation(ctx, f, key, ""); err != nil {
		t.Fatal(err)
	}
	if w.NameOf(key) != "" || !called(ft, "set-option -p -u -t %1 @imux_name") {
		t.Fatalf("unname: %q, calls %q", w.NameOf(key), ft.calls)
	}

	// Continuing a named conversation names its pane.
	_ = w.NameConversation(ctx, f, key, "backend fix")
	ft.calls = nil
	w.nameFromConversation(ctx, "%9", key)
	w.nameFromConversation(ctx, "%8", "claude:"+other)
	if !called(ft, "set-option -p -t %9 @imux_name backend fix") || called(ft, "%8") {
		t.Fatalf("continue: calls %q", ft.calls)
	}
}

// called reports whether an engine call holds want (its arguments joined).
func called(ft *fakeEngine, want string) bool {
	for _, c := range ft.calls {
		if strings.Contains(strings.Join(c, " "), want) {
			return true
		}
	}
	return false
}

// TestUniqueNames (D149): a name another pane of the project has becomes
// the next free one; the pane's own name and other projects' do not count.
func TestUniqueNames(t *testing.T) {
	w, ft, h := testWS(t)
	ctx := context.Background()
	row := func(id, session, role, name string) string {
		return strings.Join([]string{id, "claude", "", h.Project, h.Project, "Claude", "0", session, "@1", "node", "", "", "", role, name}, "\t")
	}
	ft.replies["list-panes"] = strings.Join([]string{
		row("%1", "proj-1", "", "backend"),
		row("%2", "proj-1", "", ""),
		row("%3", "proj-1", "", "Backend 2"),
		row("%4", "proj-1", "sidebar", "tests"),
		row("%5", "other-2", "", "api"),
	}, "\n") + "\n"
	cases := []struct{ pane, name, want string }{
		{"%2", " backend ", "backend 3"}, // %1 and %3 have backend and backend 2
		{"%1", "backend", "backend"},     // its own name
		{"%2", "api", "api"},             // another project's
		{"%2", "tests", "tests"},         // a sidebar's option is not a name
		{"%9", "backend", "backend"},     // not listed: nothing to compare with
	}
	for _, c := range cases {
		ft.calls = nil
		got, err := w.SetName(ctx, c.pane, c.name)
		if err != nil || got != c.want || !called(ft, "set-option -p -t "+c.pane+" @imux_name "+c.want) {
			t.Errorf("SetName(%s, %q) = %q, %v; calls %q", c.pane, c.name, got, err, ft.calls)
		}
	}
	if got, _ := w.SetName(ctx, "%2", "  "); got != "" || !called(ft, "set-option -p -u -t %2 @imux_name") {
		t.Errorf("empty name: %q, calls %q", got, ft.calls)
	}
	if FreeName("x", map[string]bool{"x": true, "x 2": true, "x 3": true}) != "x 4" {
		t.Error("FreeName")
	}
}

// TestNamesOfSameFolderRuns (D149): two named agents of one CLI in one
// folder, whose conversations' files the trail has not recorded yet, each
// name their own conversation. Before D149 both names went to the newest
// conversation, which the other pane then took back as its name.
func TestNamesOfSameFolderRuns(t *testing.T) {
	w, ft, h := testWS(t)
	f := sources.New(config.Default())
	ctx := context.Background()
	t0 := testutil.FrozenTime.Add(-2 * time.Hour)
	t1 := t0.Add(10 * time.Minute)
	a, b := "aaaaaaaa-0000-4000-8000-0000000000a1", "bbbbbbbb-0000-4000-8000-0000000000b2"
	writeAgy(t, h, a, t0.Add(5*time.Second), t1.Add(21*time.Minute))
	writeAgy(t, h, b, t1.Add(5*time.Second), t1.Add(20*time.Minute))
	row := func(id, name string, start time.Time) string {
		tr := Trail{{Agent: "antigravity", Start: start.UnixMilli()}}
		return strings.Join([]string{id, "antigravity", "", h.Project, h.Project, "Antigravity", "0", "proj-1", "@1", "agy", "", "", tr.String(), "", name}, "\t")
	}
	ft.replies["list-panes"] = row("%1", "frontend", t0) + "\n" + row("%2", "backend", t1) + "\n"
	w.RememberNames(ctx, f, nil)
	if w.NameOf("antigravity:"+a) != "frontend" || w.NameOf("antigravity:"+b) != "backend" {
		t.Fatalf("names %v", w.State().Names)
	}
}
