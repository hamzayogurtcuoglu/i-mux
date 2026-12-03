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
	if err := Reopen(context.Background(), client(r), "/opt/imux", Target{Pane: "%2", Root: "/home/test/p"}, tabs); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(r.calls, "\n")
	for _, want := range []string{
		"split-window -h -b -l 55% -t %2", "__editor --root /home/test/p --restore",
		"set-option -p " + OptFiles + " " + tabs.String(), "set-option -p " + OptRole + " " + RoleEditor, "select-pane -t %2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	if len(r.calls) != 1 {
		t.Errorf("%d engine calls, want one", len(r.calls))
	}
	r = &fakeRunner{win: "@1\t%7\t%2", panes: "%7\teditor\t0\t0\t60\n%2\t\t\t0\t80\n"}
	if err := Reopen(context.Background(), client(r), "/opt/imux", Target{Pane: "%2", Root: "/home/test/p"}, tabs); err != nil || len(r.calls) != 0 {
		t.Errorf("a second editor: %v %v", r.calls, err)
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
