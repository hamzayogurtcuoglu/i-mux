package editpane

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
)

// fakeRunner answers the window query with win and panes, and records the
// other commands.
type fakeRunner struct {
	win, panes string
	opt        string // what show-options gives
	calls      []string
}

func (r *fakeRunner) Run(_ context.Context, _ string, args []string) ([]byte, []byte, error) {
	line := strings.Join(args, " ")
	if strings.Contains(line, "show-options") {
		return []byte(r.opt + "\n"), nil, nil
	}
	if strings.Contains(line, "list-panes -t") && strings.Contains(line, OptPID) {
		return []byte(engine.Delim + "win\n" + r.win + "\n" + engine.Delim + "panes\n" + r.panes), nil, nil
	}
	r.calls = append(r.calls, line)
	return nil, nil, nil
}

func client(r *fakeRunner) *engine.Client {
	return &engine.Client{Bin: "imux-core", Runner: r}
}

// TestOpenHandsOver (D138): with an editor pane in the tab, the file goes
// to it (the one used last when there are two): its option, the focus,
// and no new pane.
func TestOpenHandsOver(t *testing.T) {
	r := &fakeRunner{
		win:   "@1\t%7\t%2",
		panes: "%1\tsidebar\t\t0\t43\n%5\teditor\t0\t0\t60\n%7\teditor\t999999999\t0\t60\n%2\t\t\t0\t80\n",
	}
	req := Request{Path: "/home/test/p/a b.go", Line: 3, Preview: true}
	if err := Open(context.Background(), client(r), "/opt/imux", Target{Pane: "%2", Root: "/home/test/p"}, req); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(r.calls, "\n")
	if strings.Contains(got, "split-window") || !strings.Contains(got, "select-pane -t %7") {
		t.Fatalf("calls:\n%s", got)
	}
	i := strings.Index(got, OptOpen+" ")
	if i < 0 {
		t.Fatalf("no request: %s", got)
	}
	v := strings.TrimSpace(strings.SplitN(got[i+len(OptOpen)+1:], " ; ", 2)[0])
	seq, back, ok := parse(v)
	if !ok || seq <= 0 || back != req {
		t.Errorf("request %q: %v %+v", v, ok, back)
	}
}

// TestOpenMakesThePane (D138): without an editor pane, one is made before
// the agent's (left of it, above it when it is narrow, right of the
// sidebar when it is alone), the editor and its options in one call.
func TestOpenMakesThePane(t *testing.T) {
	for _, c := range []struct {
		name, panes, from, want string
	}{
		{"wide agent", "%1\tsidebar\t\t0\t43\n%2\t\t\t0\t150\n", "%2", "split-window -h -b -l 55% -t %2"},
		{"from the sidebar", "%1\tsidebar\t\t0\t43\n%2\t\t\t0\t150\n", "%1", "split-window -h -b -l 55% -t %2"},
		{"narrow agent", "%1\tsidebar\t\t0\t43\n%2\t\t\t0\t70\n", "%2", "split-window -v -b -l 55% -t %2"},
		{"only the sidebar", "%1\tsidebar\t\t0\t43\n%3\t\t\t1\t80\n", "%1", "split-window -h -l 55% -t %1"},
	} {
		r := &fakeRunner{win: "@1\t\t%2", panes: c.panes}
		req := Request{Path: "/home/test/p/x.go", Line: 4, Col: 2, Preview: true}
		if err := Open(context.Background(), client(r), "/opt/imux", Target{Pane: c.from, Root: "/home/test/p"}, req); err != nil {
			t.Fatal(err)
		}
		got := strings.Join(r.calls, "\n")
		for _, want := range []string{
			c.want, "-c /home/test/p", "__editor --root /home/test/p --line 4 --col 2 --preview -- /home/test/p/x.go",
			"set-option -p " + OptRole + " " + RoleEditor, "set-option -p @imux_cwd /home/test/p", "set-option -p remain-on-exit off",
			"set-option -p @imux_label p", // where its file is, not its name (D185)
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q lacks %q", c.name, got, want)
			}
		}
		if len(r.calls) != 1 {
			t.Errorf("%s: %d engine calls, want the split and its options in one", c.name, len(r.calls))
		}
	}
}

// TestRequests: a request is taken once; a stale one in a pane the editor
// starts in, and a malformed one, are not.
func TestRequests(t *testing.T) {
	data, _ := json.Marshal(Request{Path: "/home/test/p/a.go", Line: 2})
	for _, c := range []struct {
		v  string
		ok bool
	}{
		{"17 " + string(data), true},
		{"x " + string(data), false},
		{"17 {}", false},
		{`17 {"op":"close-all"}`, true}, // an operation needs no file (D142)
		{"", false},
	} {
		if _, _, ok := parse(c.v); ok != c.ok {
			t.Errorf("parse(%q) = %v", c.v, ok)
		}
	}
	r := &fakeRunner{}
	h := &Host{eng: client(r), pane: "%7", ctx: context.Background()}
	now := time.Now().UnixNano()
	r.opt = strconv.FormatInt(now, 10) + " " + string(data)
	if got := h.Requests(); len(got) != 1 || got[0].Line != 2 {
		t.Fatalf("first request: %+v", got)
	}
	if got := h.Requests(); len(got) != 0 {
		t.Errorf("taken twice: %+v", got)
	}
	// Left in the pane by an editor before this one.
	stale := &Host{eng: client(r), pane: "%7", ctx: context.Background()}
	r.opt = strconv.FormatInt(time.Now().Add(-time.Hour).UnixNano(), 10) + " " + string(data)
	if got := stale.Requests(); len(got) != 0 {
		t.Errorf("a stale request taken: %+v", got)
	}
}

// TestReopen (T131.3): a restored tab's editor pane is made where Open
// makes one, the editor reading its tabs from the pane's OptFiles, set in
// the same call; the focus goes back to the agent. A window with an
// editor gets none.
func TestReopen(t *testing.T) {
	tabs := Tabs{Active: 1, Files: []TabFile{{Path: "/home/test/p/a.go", Line: 3, Col: 2}, {Path: "/home/test/p/b.go"}}}
	r := &fakeRunner{win: "@1\t\t%2", panes: "%1\tsidebar\t\t0\t43\n%2\t\t\t0\t150\n"}
	if _, err := Reopen(context.Background(), client(r), "/opt/imux", Target{Pane: "%2", Root: "/home/test/p"}, tabs); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(r.calls, "\n")
	for _, want := range []string{
		"split-window -h -b -l 55% -t %2", "__editor --root /home/test/p --restore",
		"set-option -p " + OptFiles + " " + tabs.String(), "set-option -p " + OptRole + " " + RoleEditor, "select-pane -t %2",
		"set-option -p @imux_label p", // where the file shown is (D185)
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	if len(r.calls) != 1 {
		t.Errorf("%d engine calls, want one", len(r.calls))
	}
	r = &fakeRunner{win: "@1\t%7\t%2", panes: "%7\teditor\t0\t0\t60\n%2\t\t\t0\t80\n"}
	if _, err := Reopen(context.Background(), client(r), "/opt/imux", Target{Pane: "%2", Root: "/home/test/p"}, tabs); err != nil || len(r.calls) != 0 {
		t.Errorf("a second editor: %v %v", r.calls, err)
	}
	// Two editors side by side (D144): the next right of the first, its
	// files in the same call, the focus back where it was.
	r = &fakeRunner{}
	if _, err := ReopenBeside(context.Background(), client(r), "/opt/imux", Target{Pane: "%2", Root: "/home/test/p"}, "%7", tabs); err != nil {
		t.Fatal(err)
	}
	got = strings.Join(r.calls, "\n")
	for _, want := range []string{"split-window -h -l 50% -t %7 -P -F #{pane_id}", "__editor --root /home/test/p --restore", "set-option -p " + OptFiles + " " + tabs.String(), "last-pane"} {
		if !strings.Contains(got, want) || len(r.calls) != 1 {
			t.Errorf("beside: %q lacks %q", got, want)
		}
	}
}

// TestPublishLeavesTheLabel (D185): as the editor records its tabs, its
// pane's label is left alone (no longer the file's name, D153); SetLabel
// sets it, where the file is, in one engine call.
func TestPublishLeavesTheLabel(t *testing.T) {
	r := &fakeRunner{}
	h := &Host{eng: client(r), pane: "%7", ctx: context.Background()}
	h.Publish(Tabs{Active: 1, Files: []TabFile{{Path: "/home/test/p/a.go"}, {Path: "/home/test/p/issue#2.md"}}})
	if got := strings.Join(r.calls, "\n"); strings.Contains(got, "@imux_label") || len(r.calls) != 1 {
		t.Errorf("publish: calls %q", got)
	}
	r.calls = nil
	h.SetLabel("p › a##b")
	if got := strings.Join(r.calls, "\n"); !strings.Contains(got, "set-option -p -t %7 @imux_label p › a##b") || len(r.calls) != 1 {
		t.Errorf("set label: calls %q", got)
	}
}

// TestTabsThere (T131.3): the tabs brought back are those whose files are
// still there; the one shown stays its file; OptFiles reads back.
func TestTabsThere(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tabs := Tabs{Active: 2, Files: []TabFile{{Path: filepath.Join(dir, "gone.go")}, {Path: a, Line: 4}, {Path: b}, {Path: dir}}}
	got := tabs.There()
	if len(got.Files) != 2 || got.Files[0].Path != a || got.Files[0].Line != 4 || got.Active != 1 {
		t.Errorf("there: %+v", got)
	}
	back, ok := ParseTabs(got.String())
	if !ok || back.String() != got.String() {
		t.Errorf("read back %+v %v", back, ok)
	}
	if _, ok := ParseTabs(""); ok {
		t.Error("nothing read as tabs")
	}
	if rs := got.Requests(); len(rs) != 2 || rs[0].Path != a || rs[0].Line != 4 {
		t.Errorf("requests %+v", rs)
	}
}

// TestSend (D142): a request goes to the pane, whose editor is woken; with
// focus, the pane's window and the pane are selected too, in one call.
func TestSend(t *testing.T) {
	r := &fakeRunner{}
	req := Request{Op: OpClose, Path: "/home/test/p/a.go"}
	if err := Send(context.Background(), client(r), "%7", req, true); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("%d engine calls, want one: %q", len(r.calls), r.calls)
	}
	got := r.calls[0]
	for _, want := range []string{"set-option -p -t %7 " + OptOpen + " ", `"op":"close"`, "display-message -p -t %7", "select-window -t %7", "select-pane -t %7"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	r.calls = nil
	if err := Send(context.Background(), client(r), "%7", Request{Op: OpSaveAll}, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(r.calls, "\n"), "select-") {
		t.Errorf("an operation without focus selected the pane: %q", r.calls)
	}
}

// tabRunner is the engine for the Editor tab's mode (D143): the opener's
// window and the project's editor used last ("me"), the session's panes,
// the opener's view; a new window and a split print their panes. It
// records every call.
type tabRunner struct {
	me, panes string
	calls     []string
}

func (r *tabRunner) Run(_ context.Context, _ string, args []string) ([]byte, []byte, error) {
	line := strings.Join(args, " ")
	r.calls = append(r.calls, line)
	switch {
	case strings.Contains(line, "list-panes -s"), strings.Contains(line, "#{session_id}"):
		return []byte(engine.Delim + "me\n" + r.me + "\n" + engine.Delim + "panes\n" + r.panes), nil, nil
	case strings.Contains(line, "#{@imux_view}"):
		return []byte("explorer\t\n"), nil, nil
	case strings.Contains(line, "new-window"):
		return []byte("%9\n"), nil, nil
	case strings.Contains(line, "split-window"):
		return []byte("%10\n"), nil, nil
	}
	return nil, nil, nil
}

func tabClient(r *tabRunner) *engine.Client {
	return &engine.Client{Bin: "imux-core", Runner: r}
}

// TestOpenInTab (D143): with editor_open = "tab", a file goes to the
// project's editor used last, in another tab, which is shown (the client
// marked first, D53); with no editor the Editor tab is made after the
// opener's tab, its options in the same call as the window, then its
// sidebar; Open to the Side splits the project's editor.
func TestOpenInTab(t *testing.T) {
	ctx := context.Background()
	tg := Target{Pane: "%2", Root: "/home/test/p", Client: "/dev/pts/3", Tab: true, Sidebar: 43}
	req := Request{Path: "/home/test/p/a.go", Preview: true}
	panes := "%1\tsidebar\t\t0\t@1\t\n%5\teditor\t0\t0\t@1\t\n%7\teditor\t999999999\t0\t@3\t1\n%2\t\t\t0\t@1\t\n"
	for _, c := range []struct{ name, me, want string }{
		{"the one used last", "@1\t%5", "set-option -p -t %5 " + OptOpen},
		{"the Editor tab's", "@1\t%gone", "set-option -p -t %7 " + OptOpen},
	} {
		r := &tabRunner{me: c.me, panes: panes}
		if err := Open(ctx, tabClient(r), "/opt/imux", tg, req); err != nil {
			t.Fatal(err)
		}
		got := strings.Join(r.calls, "\n")
		if !strings.Contains(got, c.want) || strings.Contains(got, "new-window") {
			t.Errorf("%s: %q", c.name, got)
		}
		marked := strings.Contains(got, "@imux_moved")
		if other := c.name != "the one used last"; marked != other {
			t.Errorf("%s: marked %v: %q", c.name, marked, got)
		}
	}
	r := &tabRunner{me: "@1\t%7", panes: panes}
	if err := Open(ctx, tabClient(r), "/opt/imux", tg, req); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.calls, "\n"); !strings.Contains(got, "select-window -t %7 ; select-pane -t %7") {
		t.Errorf("the tab not shown: %q", got)
	}

	r = &tabRunner{me: "@1\t", panes: "%1\tsidebar\t\t0\t@1\t\n%2\t\t\t0\t@1\t\n"}
	if err := Open(ctx, tabClient(r), "/opt/imux", tg, req); err != nil {
		t.Fatal(err)
	}
	var made, bar string
	for _, c := range r.calls {
		if strings.Contains(c, "new-window") {
			made = c
		}
		if strings.Contains(c, "__sidebar") {
			bar = c
		}
	}
	for _, want := range []string{
		"@imux_moved /dev/pts/3", "new-window -a -t @1 -P -F #{pane_id} -c /home/test/p", "__editor --root /home/test/p --preview -- /home/test/p/a.go",
		"set-option -p " + OptRole + " " + RoleEditor, "set-option -w " + OptEditorTab + " 1", "set-option -w @imux_tab_auto a.go", "set-option -p @imux_label p", "set-option -w @imux_view explorer",
	} {
		if !strings.Contains(made, want) {
			t.Errorf("the Editor tab's call lacks %q:\n%s", want, made)
		}
	}
	if !strings.Contains(bar, "split-window -h -b -f -d -l 43 -t %9") {
		t.Errorf("its sidebar: %q", bar)
	}

	r = &tabRunner{me: "@1\t%7", panes: panes}
	if err := OpenSide(ctx, tabClient(r), "/opt/imux", tg, req); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.calls, "\n"); !strings.Contains(got, "split-window -h -l 50% -t %7") || !strings.Contains(got, "select-window") {
		t.Errorf("Open to the Side: %q", got)
	}
}

// TestDragOutAndSplitAt (D144): a drag out records the file on the pane
// and asks the engine to follow it, with imux __drop for its end; a side
// splits that way with the editor.
func TestDragOutAndSplitAt(t *testing.T) {
	ctx := context.Background()
	r := &fakeRunner{}
	if !DragOut(ctx, client(r), "/opt/imux", "%5", "/home/test/p/a.go") {
		t.Fatal("the drag not followed")
	}
	got := strings.Join(r.calls, "\n")
	// Each word on its own: a sh line, or Windows' argv form (§9.2a).
	for _, want := range []string{
		"set-option -p -t %5 " + OptDrag + " /home/test/p/a.go", "drag-item -t %5 run-shell -b", "__drop", "--from=#{pane_id}", "--pane=#{drop_pane}", "--side=#{drop_side}",
		"--x=#{drop_x}", "--y=#{drop_y}", "--window=#{drop_window}",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	for side, want := range map[string]string{
		"left": "split-window -l 50% -t %7 -h -b", "right": "split-window -l 50% -t %7 -h",
		"top": "split-window -l 50% -t %7 -v -b", "bottom": "split-window -l 50% -t %7 -v",
	} {
		r := &fakeRunner{}
		if err := SplitAt(ctx, client(r), "/opt/imux", Target{Root: "/home/test/p"}, "%7", side, Request{Path: "/home/test/p/a.go"}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(r.calls, "\n"); !strings.Contains(got, want) || !strings.Contains(got, "__editor --root /home/test/p -- /home/test/p/a.go") {
			t.Errorf("%s: %q", side, got)
		}
	}
	if err := SplitAt(ctx, client(&fakeRunner{}), "/opt/imux", Target{}, "%7", "centre", Request{Path: "/x"}); err == nil {
		t.Error("a split on the centre")
	}
}

// TestNewTab (D152): a file dropped on the tab bar outside its tabs gets a
// tab of its own at the end of the bar: the editor, its options and the
// window's (an Editor tab named after the file) in one call, then a sidebar
// as wide as the one of the tab the drag began in, none when it has none.
func TestNewTab(t *testing.T) {
	ctx := context.Background()
	r := &tabRunner{me: "$3\t", panes: "sidebar\t43\neditor\t80\n"}
	if err := NewTab(ctx, tabClient(r), "/opt/imux", Target{Pane: "%5", Root: "/home/test/p"}, Request{Path: "/home/test/p/a.go", Moved: true}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(r.calls, "\n")
	for _, want := range []string{
		"new-window -a -t $3:{end} -P -F #{pane_id} -c /home/test/p", "__editor --root /home/test/p -- /home/test/p/a.go",
		"set-option -w " + OptEditorTab + " 1", "set-option -w @imux_tab_auto a.go", "split-window -h -b -f -d -l 43 -t %9",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	if strings.Contains(got, "set-option -w -t %9 "+optSidebarOff) {
		t.Errorf("a sidebar marked hidden: %q", got)
	}
	// From a tab whose sidebar the user hid: none, and marked so, or the
	// watcher would bring one.
	r = &tabRunner{me: "$3\t1", panes: "editor\t80\n"}
	if err := NewTab(ctx, tabClient(r), "/opt/imux", Target{Pane: "%5", Root: "/home/test/p"}, Request{Path: "/home/test/p/a.go"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.calls, "\n"); strings.Contains(got, "__sidebar") || !strings.Contains(got, "new-window") ||
		!strings.Contains(got, "set-option -w -t %9 "+optSidebarOff+" 1") {
		t.Errorf("from a tab with its sidebar hidden: %q", got)
	}
}

// TestOpenIn (D152): a file dropped on a tab goes to that tab's editor, or
// a new one beside its agent, and the tab comes up in the same call.
func TestOpenIn(t *testing.T) {
	ctx := context.Background()
	r := &fakeRunner{win: "@2\t\t%2", panes: "%1\tsidebar\t\t0\t43\n%2\t\t\t0\t150\n"}
	if err := OpenIn(ctx, client(r), "/opt/imux", Target{Pane: "%1", Root: "/home/test/p"}, Request{Path: "/home/test/p/a.go"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.calls, "\n"); len(r.calls) != 1 || !strings.Contains(got, "split-window -h -b -l 55% -t %2") || !strings.HasSuffix(got, "select-window") {
		t.Errorf("a new editor beside the tab's agent: %q", got)
	}
	r = &fakeRunner{win: "@2\t%7\t%2", panes: "%7\teditor\t0\t0\t60\n%2\t\t\t0\t80\n"}
	if err := OpenIn(ctx, client(r), "/opt/imux", Target{Pane: "%2", Root: "/home/test/p"}, Request{Path: "/home/test/p/a.go"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.calls, "\n"); strings.Contains(got, "split-window") || !strings.Contains(got, "select-window -t %7") {
		t.Errorf("the tab's editor: %q", got)
	}
}
