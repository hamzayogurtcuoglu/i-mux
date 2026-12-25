package engine

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
)

var update = flag.Bool("update", false, "rewrite golden files")

func golden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/engine -update)", err)
	}
	if string(want) != got {
		t.Fatalf("%s differs from golden file; run with -update to accept.\n--- got ---\n%s", name, got)
	}
}

func confInput(ver string) *ConfInput {
	v, _ := ParseVersion("tmux " + ver)
	return &ConfInput{
		Self:      "/opt/imux/bin/imux",
		Cfg:       config.Default(),
		Version:   v,
		Terminal:  TermType,
		AgentBar:  "#[align=left] imux #[range=user|imux:menu]☰#[norange default]",
		LocalConf: "/home/test/.imux/engine.local.conf",
	}
}

func TestGenerateConfGolden(t *testing.T) {
	golden(t, "engine.conf.golden", GenerateConf(confInput("3.8")))
}

func TestGenerateConfOptions(t *testing.T) {
	in := confInput("3.8")
	in.Cfg.Workspace.MenuKeyRoot = ""
	in.Cfg.Workspace.Mouse = false
	in.AgentBar = ""
	got := GenerateConf(in)
	for _, bad := range []string{"bind -n 'C-\\'", "MouseDown1Status", "SecondClick1Status", "TripleClick1Status", "MouseDown3Border", "MouseDown1Pane", "SecondClick1Pane", "DoubleClick1Pane", "TripleClick1Pane", "status 2", "status-format[1]"} {
		if strings.Contains(got, bad) {
			t.Errorf("unexpected %q in:\n%s", bad, got)
		}
	}
	for _, want := range []string{"set -g  mouse off", "set -g  status on", "bind    a ", "bind    S "} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	// Ctrl+Z never suspends an agent (D207): Claude Code's undo, a word for another agent, the
	// key itself in any other pane.
	if want := "bind -n C-z if -F '#{==:#{@imux_agent},claude}' { send-keys C-_ } { if -F '#{@imux_agent}' { display-message "; !strings.Contains(got, want) || !strings.Contains(got, "{ send-keys C-z } }") {
		t.Errorf("no Ctrl+Z binding for agents")
	}
	// The user's local config is sourced last.
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, "source-file -q ") || !strings.Contains(last, "engine.local.conf") {
		t.Fatalf("last line %q", last)
	}
	resize := "imux-resize h,imux-resize j,imux-resize k,imux-resize l,imux-resize Left,imux-resize Down,imux-resize Up,imux-resize Right," +
		"imux-resize H,imux-resize J,imux-resize K,imux-resize L,imux-resize S-Left,imux-resize S-Down,imux-resize S-Up,imux-resize S-Right," +
		"imux-resize Escape,imux-resize Enter,imux-resize q,"
	if ks := BoundKeys(in); strings.Join(ks, ",") != "root C-p,prefix a,prefix S,"+resize+"prefix b,prefix Space,prefix v,prefix -,prefix r,prefix ?,prefix H,prefix J,prefix K,prefix L,prefix c,prefix ,,root C-z,root C-v,root M-v" {
		t.Fatalf("BoundKeys %q", ks)
	}
	// A reload reads them back, "prefix ," (a comma key) too.
	back := ParseBoundKeys(strings.Join(BoundKeys(in), ","))
	if len(back) != len(BoundKeys(in)) || back[len(back)-4] != [2]string{"prefix", ","} || back[3] != [2]string{"imux-resize", "h"} {
		t.Fatalf("ParseBoundKeys %q", back)
	}
	// D67: prefix H J K L swap, prefix r the resize mode, prefix ? the help;
	// the keys without the prefix only when asked for.
	for _, want := range []string{
		"bind    H run-shell '/opt/imux/bin/imux __pane swap left --pane #{pane_id}",
		"bind    L run-shell '/opt/imux/bin/imux __pane swap right",
		"bind    r { switch-client -T imux-resize ; display-message -d 0 ",
		"bind -T imux-resize h { resize-pane -L 2 ; switch-client -T imux-resize ; ",
		"bind -T imux-resize S-Up { resize-pane -U 10 ; ",
		"bind -T imux-resize Escape { switch-client -T root ",
		"bind    '?' run-shell -b '/opt/imux/bin/imux __menu --keys --pane",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("pane keys: missing %q", want)
		}
	}
	if strings.Contains(got, "bind -n C-Left") {
		t.Error("keys without the prefix while direct_pane_keys is off")
	}
	in.Cfg.Workspace.DirectPaneKeys, in.Cfg.Workspace.SwapPaneKeys, in.Cfg.Workspace.ResizeKey, in.Cfg.Workspace.HelpKey = true, false, "", ""
	direct := GenerateConf(in)
	for _, want := range []string{
		"bind -n C-Left select-pane -L", "bind -n C-Down select-pane -D",
		"bind -n C-M-Left run-shell -b '/opt/imux/bin/imux __menu --split h --before --pane",
		"bind -n C-M-Down run-shell -b '/opt/imux/bin/imux __menu --split v --pane",
		"bind -n C-M-Up run-shell -b '/opt/imux/bin/imux __menu --split v --before --pane",
	} {
		if !strings.Contains(direct, want) {
			t.Errorf("direct keys: missing %q", want)
		}
	}
	for _, gone := range []string{"__pane swap", "imux-resize", "__menu --keys"} {
		if strings.Contains(direct, gone) {
			t.Errorf("turned off but bound: %q", gone)
		}
	}
	if ks := strings.Join(BoundKeys(in), ","); !strings.Contains(ks, "root C-Left,root C-M-Left") || strings.Contains(ks, "imux-resize") || strings.Contains(ks, "prefix H") {
		t.Errorf("BoundKeys with direct keys: %s", ks)
	}
	in.Cfg.Workspace.DirectPaneKeys, in.Cfg.Workspace.SwapPaneKeys, in.Cfg.Workspace.ResizeKey, in.Cfg.Workspace.HelpKey = false, true, "r", "?"
	// Images off: Ctrl+V and Alt+V are the panes' again.
	in.Cfg.Paste.Images = false
	if got := GenerateConf(in); strings.Contains(got, "__paste-image") || strings.Contains(strings.Join(BoundKeys(in), ","), "C-v") {
		t.Error("paste bindings with images off")
	}
	for _, want := range []string{"bind    b ", "sidebar toggle", "bind    v ", "__menu --split h", "bind    - ", "__menu --split v", "set-hook -g pane-focus-in", "__sidebar-refresh"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	// The tab bar: at the top, with window ranges and the + range; c and ,
	// open a tab and name it.
	for _, want := range []string{"status-position top", "range=window|#{window_index}", "range=user|imux:tab", "@imux_tab_auto", "__menu --tab", "set-option -w @imux_tab"} {
		if !strings.Contains(got, want) {
			t.Errorf("tab bar: missing %q", want)
		}
	}
	in.Cfg.Workspace.Tabs = false
	if got := GenerateConf(in); strings.Contains(got, "imux:tab") || !strings.Contains(got, "status-position bottom") || strings.Contains(BoundKeys(in)[len(BoundKeys(in))-1], ",") {
		t.Error("tabs off")
	}
	// Without the sidebar no hook signals it.
	in.Cfg.Workspace.Sidebar = false
	if got := GenerateConf(in); strings.Contains(got, "__sidebar-refresh") {
		t.Error("sidebar hooks without a sidebar")
	}
}

func TestWriteConfOnlyOnChange(t *testing.T) {
	p := filepath.Join(t.TempDir(), "engine.conf")
	changed, err := WriteConf(p, "a\n", nil)
	if err != nil || !changed {
		t.Fatalf("first write: %v %v", changed, err)
	}
	fi1, _ := os.Stat(p)
	changed, err = WriteConf(p, "a\n", nil)
	if err != nil || changed {
		t.Fatalf("same content: %v %v", changed, err)
	}
	fi2, _ := os.Stat(p)
	if !fi1.ModTime().Equal(fi2.ModTime()) {
		t.Fatal("unchanged content rewrote the file")
	}
	changed, err = WriteConf(p, "b\n", nil)
	if err != nil || !changed {
		t.Fatalf("new content: %v %v", changed, err)
	}
	if fi, _ := os.Stat(p); testutil.ModesApply && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}

// TestConfLoadsInEngine sources the generated config on the engine (i-mux-core)
// and checks that it accepts every line.
func TestConfLoadsInEngine(t *testing.T) {
	c := realClient(t)
	ctx := context.Background()
	v, err := c.BinVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := confInput(v.Raw)
	in.Version = v
	in.Cfg.Theme.Name = "nord" // every theme line, the terminal's background too (D77)
	in.PluginKeys = []PluginKey{{Key: "R", Plugin: "p", Command: "a"}, {Key: "M-r", Plugin: "p", Command: "b"}, {Key: "F5", Plugin: "p", Command: "c"}}
	in.LocalConf = filepath.Join(dir, "engine.local.conf")
	if err := os.WriteFile(in.LocalConf, []byte("set -g @imux_local_loaded yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "engine.conf")
	if _, err := WriteConf(conf, GenerateConf(in), nil); err != nil {
		t.Fatal(err)
	}
	// start-server with the generated file must not complain. The session
	// starts in the same command: a server with none exits (exit-empty), and
	// a command that reached it as it went failed with "server exited
	// unexpectedly".
	cmd := exec.Command(c.Bin, "-L", c.Socket, "-f", conf, "start-server", ";", "new-session", "-d", "-s", "conf", "sleep", "30")
	if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
		t.Fatalf("start-server: %v %s", err, out)
	}
	c.Config = conf
	// Sourcing it again (as Reload does) reports errors on stderr.
	if err := c.Reload(ctx, conf); err != nil {
		t.Fatalf("reload: %v", err)
	}
	out, err := c.Do(Cmd{"show-options", "-gv", "@imux_local_loaded"}, Cmd{"show-options", "-gv", "status"},
		Cmd{"show-options", "-gv", "@imux_keys"})
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(out)
	if len(f) < 3 || f[0] != "yes" || f[1] != "2" {
		t.Fatalf("options after load: %q", out)
	}
	// terminal-features and the Sync override are appended only once across
	// reloads.
	if err := c.Reload(ctx, conf); err != nil {
		t.Fatal(err)
	}
	tf, _ := c.Do(Cmd{"show-options", "-s", "terminal-features"})
	if n := strings.Count(tf, "extkeys"); n != 1 {
		t.Fatalf("extkeys feature appears %d times:\n%s", n, tf)
	}
	to, _ := c.Do(Cmd{"show-options", "-s", "terminal-overrides"})
	if n := strings.Count(to, "Sync="); n != 1 || !strings.Contains(to, "?2026") {
		t.Fatalf("the Sync override appears %d times:\n%s", n, to)
	}
	if n := strings.Count(to, "Enfcs="); n != 1 || !strings.Contains(to, "[90]") || !strings.Contains(to, "rgb::27/2c/36") {
		t.Fatalf("the terminal's background appears %d times:\n%s", n, to)
	}
	if pk, _ := c.Do(Cmd{"list-keys", "-T", "prefix"}); strings.Count(pk, "plugin run p ") != 3 {
		t.Fatalf("the plugins' keys (D190) not bound:\n%s", pk)
	}
	keys, _ := c.Do(Cmd{"list-keys", "-T", "root"})
	if !strings.Contains(keys, "__menu") {
		t.Fatalf("root menu key not bound:\n%s", keys)
	}
	for key, want := range map[string]string{"DoubleClick1Pane": "@imux_role", "MouseDown1Pane": OptMoved, "SecondClick1Pane": "@imux_press"} {
		bound := ""
		for _, l := range strings.Split(keys, "\n") {
			if strings.Contains(l, " "+key+" ") {
				bound = l
			}
		}
		if !strings.Contains(bound, want) {
			t.Fatalf("i-mux's %s is not bound: %q", key, bound)
		}
	}
	// A changed config unbinds keys it no longer uses.
	in.Cfg.Workspace.MenuKeyRoot = "M-m"
	if _, err := WriteConf(conf, GenerateConf(in), nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Reload(ctx, conf); err != nil {
		t.Fatal(err)
	}
	keys, _ = c.Do(Cmd{"list-keys", "-T", "root"})
	if strings.Contains(keys, `C-\`) && strings.Contains(keys, "__menu --pane") && !strings.Contains(keys, "M-m") {
		t.Fatalf("old key still bound:\n%s", keys)
	}
	if !strings.Contains(keys, "M-m") {
		t.Fatalf("new key not bound:\n%s", keys)
	}
}

// TestQuickStatusPresses (D181): a second or third press within 300 ms on a
// tab (a window range) does what the first press does there, with the tab
// bar and without it, unless it is within a column of the press before;
// anywhere else on the status line it does nothing. Every press on a range
// records its client and column. A reload unbinds them with the other
// status bindings.
func TestQuickStatusPresses(t *testing.T) {
	for _, tabs := range []bool{true, false} {
		in := confInput("3.8")
		in.Cfg.Workspace.Tabs = tabs
		got := GenerateConf(in)
		line := func(key string) string {
			t.Helper()
			for _, l := range strings.Split(got, "\n") {
				if strings.HasPrefix(l, "bind -n "+key+" ") {
					return l
				}
			}
			t.Fatalf("tabs %v: no %s binding", tabs, key)
			return ""
		}
		press := "set -gF " + OptStatusPress + " '" + statusPressed + "'"
		at := "set -gF " + optStatusAt + " '" + statusPressedAt + "'"
		down := line("MouseDown1Status")
		if !strings.HasPrefix(down, "bind -n MouseDown1Status { "+press+" ; "+at+" ; ") {
			t.Fatalf("tabs %v: the first press records no column: %s", tabs, down)
		}
		// The first press's switch: what it does on a range not imux's.
		sw := "switch-client -t ="
		if tabs {
			_, after, ok := strings.Cut(down, Quote("#{m:imux:*,#{mouse_status_range}}")+" {} { ")
			if !ok || !strings.HasSuffix(after, " } }") {
				t.Fatalf("MouseDown1Status: %s", down)
			}
			sw = strings.TrimSuffix(after, " } }")
		} else if !strings.HasSuffix(down, QuoteDouble(sw)+" }") {
			t.Fatalf("MouseDown1Status: %s", down)
		}
		act := "#{&&:#{==:#{mouse_status_range},window},#{!:" + statusNear() + "}}"
		keys := strings.Join(BoundKeys(in), ",") + ","
		for _, k := range []string{"SecondClick1Status", "TripleClick1Status"} {
			want := "bind -n " + k + " { if -F " + Quote(act) + " { " + press + " ; " + at + " ; " + sw + " } { " + at + " } }"
			if l := line(k); l != want {
				t.Errorf("tabs %v:\n got %s\nwant %s", tabs, l, want)
			}
			if !strings.Contains(keys, "root "+k+",") {
				t.Errorf("tabs %v: bound keys without %s: %s", tabs, k, keys)
			}
		}
	}
}

// TestStatusNear (D181): in the engine, a press within a column of the
// client's last press on the status line is near; two columns away, or
// another client's, is not (the mouse's column and the client given here as
// text).
func TestStatusNear(t *testing.T) {
	c := realClient(t)
	if _, err := c.Do(Cmd{"new-session", "-d", "-s", "near", "-x", "80", "-y", "24", "sleep", "30"}, Cmd{"set-option", "-g", optStatusAt, "c1 10"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ client, x, want string }{
		{"c1", "8", "0"}, {"c1", "9", "1"}, {"c1", "10", "1"}, {"c1", "11", "1"}, {"c1", "12", "0"}, {"c2", "10", "0"},
	} {
		f := strings.NewReplacer("#{mouse_x}", tc.x, "#{client_name}", tc.client).Replace(statusNear())
		out, err := c.Do(Cmd{"display-message", "-p", "-t", "near", f})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(out); got != tc.want {
			t.Errorf("%s at %s after c1 at 10: %q, want %s", tc.client, tc.x, got, tc.want)
		}
	}
}

// TestPluginKeys (D190): a plugin's key is bound after the prefix unless
// i-mux, the engine or an earlier plugin has it; BoundKeys lists the bound
// ones, so a reload unbinds them once the plugin goes.
func TestPluginKeys(t *testing.T) {
	in := confInput("3.8")
	in.PluginKeys = []PluginKey{
		{Key: "R", Plugin: "reviewr", Command: "review"},
		{Key: "d", Plugin: "x", Command: "detach"},  // the engine's
		{Key: "b", Plugin: "x", Command: "sidebar"}, // i-mux's sidebar key
		{Key: "R", Plugin: "other", Command: "r"},   // reviewr's
		{Key: "M-r", Plugin: "other", Command: "r2"},
		{Key: `"`, Plugin: "other", Command: "q"}, // the engine's
		{Key: "#", Plugin: "other", Command: "h"}, // the engine's
		{Key: "F5", Plugin: "other", Command: "f"},
	}
	want := map[string]string{
		"reviewr/review": "", "x/detach": KeyEngine, "x/sidebar": KeyIMux, "other/r": "reviewr",
		"other/r2": "", "other/q": KeyEngine, "other/h": KeyEngine, "other/f": "",
	}
	for _, k := range in.PluginKeys {
		if got := KeyTakenBy(in, k); got != want[k.Plugin+"/"+k.Command] {
			t.Errorf("KeyTakenBy(%+v) = %q, want %q", k, got, want[k.Plugin+"/"+k.Command])
		}
	}
	conf := GenerateConf(in)
	for _, line := range []string{
		"bind    R run-shell -b '/opt/imux/bin/imux plugin run reviewr review --pane #{pane_id} --client #{client_name} --ui",
		"bind    M-r run-shell -b '/opt/imux/bin/imux plugin run other r2 --pane #{pane_id} --client #{client_name} --ui",
		"bind    F5 run-shell -b '/opt/imux/bin/imux plugin run other f --pane #{pane_id} --client #{client_name} --ui",
	} {
		if !strings.Contains(conf, line) {
			t.Errorf("missing %q", line)
		}
	}
	for _, bad := range []string{"plugin run x ", "plugin run other r ", "plugin run other q", "plugin run other h"} {
		if strings.Contains(conf, bad) {
			t.Errorf("a taken key bound: %q", bad)
		}
	}
	keys := BoundKeys(in)
	for _, k := range []string{"prefix R", "prefix M-r", "prefix F5"} {
		if !slices.Contains(keys, k) {
			t.Errorf("BoundKeys lacks %q", k)
		}
	}
	if n := strings.Count(strings.Join(keys, ","), "prefix R"); n != 1 {
		t.Errorf("prefix R listed %d times", n)
	}
	golden(t, "engine.plugins.conf.golden", conf)
}
