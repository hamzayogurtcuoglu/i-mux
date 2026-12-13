package plugin

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMain makes the test binary the tests' plugin program when
// IMUX_TEST_PLUGIN_RUN=1: it copies stdin to stdout, says "err" on stderr,
// sleeps $IMUX_TEST_SLEEP seconds and exits with $IMUX_TEST_EXIT.
func TestMain(m *testing.M) {
	if os.Getenv("IMUX_TEST_PLUGIN_RUN") == "1" {
		_, _ = io.Copy(os.Stdout, os.Stdin)
		fmt.Fprintln(os.Stderr, "err")
		if n, _ := strconv.Atoi(os.Getenv("IMUX_TEST_SLEEP")); n > 0 {
			time.Sleep(time.Duration(n) * time.Second)
		}
		code, _ := strconv.Atoi(os.Getenv("IMUX_TEST_EXIT"))
		os.Exit(code)
	}
	os.Exit(m.Run())
}

// TestArgvAndEnviron (D190): run_<system> first, the two folders replaced
// and nothing else; the variables of D190.
func TestArgvAndEnviron(t *testing.T) {
	s := testStore(t)
	p := Plugin{Installed: Installed{ID: "x"}, Dir: "/p/x"}
	a := Argv{Run: []string{"python3", "${IMUX_PLUGIN_DIR}/x.py", "--data=${IMUX_PLUGIN_DATA}", "$HOME", "${IMUX_PANE}"}, RunWindows: []string{"py", "-3"}}
	want := []string{"python3", "/p/x/x.py", "--data=" + s.DataDir("x"), "$HOME", "${IMUX_PANE}"}
	if got := s.Argv(p, a); !slices.Equal(got, want) {
		t.Errorf("Argv = %q, want %q", got, want)
	}
	s.System = "windows"
	if got := s.Argv(p, a); !slices.Equal(got, []string{"py", "-3"}) {
		t.Errorf("Argv on windows = %q", got)
	}
	env := s.Environ(p, Where{Bin: "/bin/imux", Pane: "%1", Project: "/w", Session: "w-1"})
	for _, kv := range []string{"IMUX_BIN=/bin/imux", "IMUX_PANE=%1", "IMUX_PROJECT=/w", "IMUX_SESSION=w-1", "IMUX_PLUGIN_ID=x", "IMUX_PLUGIN_DIR=/p/x", "IMUX_PLUGIN_DATA=" + s.DataDir("x"), "IMUX_PLUGIN_TERM=", "IMUX_AGENT="} {
		if !slices.Contains(env, kv) {
			t.Errorf("Environ lacks %q: %q", kv, env)
		}
	}
	// A popup's, a pane's or a tab's command has a terminal of its own; one
	// in the background clears what it would inherit.
	if env := s.Environ(p, Where{Term: true}); !slices.Contains(env, EnvTerm+"=1") {
		t.Errorf("with a terminal: %q", env)
	}
	// Not an agent's, whatever the engine's environment says.
	if merged := Merge([]string{"IMUX_AGENT=claude"}, env); slices.Contains(merged, "IMUX_AGENT=claude") {
		t.Errorf("IMUX_AGENT kept: %q", merged)
	}
	merged := Merge([]string{"PATH=/bin", "imux_pane=old", "IMUX_PANE=old", "HOME=/h"}, []string{"IMUX_PANE=%1"})
	if !slices.Equal(merged, []string{"PATH=/bin", "HOME=/h", "IMUX_PANE=%1"}) {
		t.Errorf("Merge = %q", merged)
	}
}

// TestCommands: the commands of the plugins that run, in order; Command
// says why one does not run.
func TestCommands(t *testing.T) {
	s := testStore(t)
	for _, text := range []string{
		goodManifest,
		strings.Replace(strings.Replace(goodManifest, `"reviewr"`, `"off"`, 1), `key = "R"`, `key = "O"`, 1),
		strings.Replace(strings.Replace(strings.Replace(goodManifest, `"reviewr"`, `"needs"`, 1), `["python3"]`, `["nope"]`, 1), `key = "R"`, `key = "N"`, 1),
	} {
		if _, err := s.Link(pluginDir(t, text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetEnabled("off", false); err != nil {
		t.Fatal(err)
	}
	es, err := s.Commands()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range es {
		got = append(got, e.Plugin.ID+"/"+e.Command.ID)
	}
	if !slices.Equal(got, []string{"reviewr/review", "reviewr/send"}) {
		t.Errorf("Commands = %q", got)
	}
	for _, c := range []struct{ id, cmd, want string }{
		{"reviewr", "review", ""},
		{"reviewr", "nope", `no command "nope"`},
		{"off", "review", "disabled"},
		{"needs", "review", "needs nope"},
		{"gone", "review", `no plugin "gone"`},
	} {
		_, _, err := s.Command(c.id, c.cmd)
		if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("Command(%s, %s) = %v, want %q", c.id, c.cmd, err, c.want)
		}
	}
}

// TestRun (D190): a run's output and its lines before and after go to the
// log; stdin reaches it; its exit status and a timeout are told.
func TestRun(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("IMUX_TEST_PLUGIN_RUN", "1")
	log := filepath.Join(t.TempDir(), "data", "log")
	dir := t.TempDir()
	o := Run(context.Background(), []string{exe}, os.Environ(), dir, strings.NewReader("hello stdin\n"), log, "on agent.done", 0)
	if o.Err != nil || o.Exit != 0 || o.TimedOut {
		t.Fatalf("Run = %+v", o)
	}
	b, _ := os.ReadFile(log)
	for _, want := range []string{"on agent.done: " + exe + "\n", "hello stdin\n", "err\n", "--- exit 0 ("} {
		if !strings.Contains(string(b), want) {
			t.Errorf("log lacks %q:\n%s", want, b)
		}
	}
	t.Setenv("IMUX_TEST_EXIT", "4")
	if o := Run(context.Background(), []string{exe}, os.Environ(), dir, nil, log, "x", 0); o.Exit != 4 {
		t.Errorf("exit = %+v", o)
	}
	t.Setenv("IMUX_TEST_EXIT", "0")
	t.Setenv("IMUX_TEST_SLEEP", "30")
	start := time.Now()
	o = Run(context.Background(), []string{exe}, os.Environ(), dir, nil, log, "x", 300*time.Millisecond)
	if !o.TimedOut || time.Since(start) > 10*time.Second {
		t.Errorf("timeout: %+v after %s", o, time.Since(start))
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "--- stopped after 300ms") {
		t.Errorf("log lacks the stop:\n%s", b)
	}
	if o := Run(context.Background(), []string{filepath.Join(dir, "missing")}, os.Environ(), dir, nil, log, "x", 0); o.Err == nil {
		t.Errorf("a missing program: %+v", o)
	}
	if o := Run(context.Background(), nil, nil, dir, nil, log, "x", 0); o.Err == nil {
		t.Errorf("nothing to run: %+v", o)
	}
}

// TestLogCut: the log keeps its last Max bytes from a line's start once it
// is twice as large.
func TestLogCut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	l := &Log{Path: path, Max: 100}
	for i := range 50 {
		fmt.Fprintf(l, "line %02d\n", i)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > 200 || !strings.HasSuffix(string(b), "line 49\n") || !strings.HasPrefix(string(b), "line ") {
		t.Errorf("log after cuts (%d bytes):\n%s", len(b), b)
	}
}
