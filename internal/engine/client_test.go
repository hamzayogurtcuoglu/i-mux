package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/oldnames"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// FakeRunner records invocations and returns scripted output.
type fakeRunner struct {
	calls  [][]string
	out    string
	stderr string
	err    error
}

func (f *fakeRunner) Run(_ context.Context, _ string, args []string) ([]byte, []byte, error) {
	f.calls = append(f.calls, args)
	return []byte(f.out), []byte(f.stderr), f.err
}

// limitRunner records how long each run was given.
type limitRunner struct{ limits []time.Duration }

func (l *limitRunner) Run(ctx context.Context, _ string, _ []string) ([]byte, []byte, error) {
	dl, _ := ctx.Deadline()
	l.limits = append(l.limits, time.Until(dl))
	return nil, nil, nil
}

// TestStartingCommandWaits (D182): a command list that can start the server
// may take StartTimeout, as the server it starts loads its config first;
// every other one 5 s. Only a command's name counts.
func TestStartingCommandWaits(t *testing.T) {
	r := &limitRunner{}
	c := &Client{Bin: "imux-core", Socket: "s", Runner: r}
	lists := [][]Cmd{
		{{"new-session", "-d", "-s", "p"}},
		{{"set-option", "-g", "@x", "1"}, {"new-session", "-d"}},
		{{"start-server"}},
		{{"list-sessions"}},
		{{"display-message", "-p", "new-session"}},
	}
	want := []time.Duration{StartTimeout, StartTimeout, StartTimeout, 5 * time.Second, 5 * time.Second}
	for _, cmds := range lists {
		if _, err := c.Run(context.Background(), cmds...); err != nil {
			t.Fatal(err)
		}
	}
	for i, got := range r.limits {
		if got > want[i] || got < want[i]-time.Second {
			t.Errorf("%v: %v, want %v", lists[i], got, want[i])
		}
	}
}

// TestWaiting (D190): a client for a command that waits on the user gives
// each run its own limit, with the same engine, socket, config and runner;
// the client it came from keeps its own.
func TestWaiting(t *testing.T) {
	r := &limitRunner{}
	c := &Client{Bin: "imux-core", Socket: "s", Config: "/conf", Record: "/rec", Runner: r}
	w := c.Waiting(time.Hour)
	if w.Bin != c.Bin || w.Socket != c.Socket || w.Config != c.Config || w.Record != c.Record || w.Runner != c.Runner {
		t.Fatalf("waiting client: %+v", w)
	}
	for _, cl := range []*Client{w, c} {
		if _, err := cl.Run(context.Background(), Cmd{"display-popup", "-E", "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.limits[0]; got < time.Hour-time.Minute || got > time.Hour {
		t.Errorf("waiting: %v", got)
	}
	if got := r.limits[1]; got > 5*time.Second {
		t.Errorf("the client it came from: %v", got)
	}
}

func TestArgvBatchingAndEscaping(t *testing.T) {
	c := &Client{Socket: "s", Config: "/conf"}
	got := c.Argv(Cmd{"set", "-p", "@x", "a;"}, Cmd{"display", "-p", "mid;dle"})
	want := []string{"-L", "s", "-f", "/conf", "-u", "set", "-p", "@x", `a\;`, ";", "display", "-p", "mid;dle"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	c.Config = ""
	if got := c.Argv(Cmd{"ls"}); !reflect.DeepEqual(got, []string{"-L", "s", "-u", "ls"}) {
		t.Fatalf("no config: %q", got)
	}
}

func TestRunClassifiesErrors(t *testing.T) {
	cases := []struct {
		stderr string
		want   error
	}{
		{"no server running on /tmp/imux-core-501/imux\n", ErrNoServer},
		{"error connecting to /tmp/imux-core-1000/imux (No such file or directory)\n", ErrNoServer},
		{"can't find session: proj-1a2b\n", ErrNoSession},
		{"can't find pane: %99\n", ErrNoPane},
		{"can't find client: /dev/pts/9\n", ErrNoClient},
		{"unknown command: frobnicate\n", nil},
	}
	for _, cs := range cases {
		f := &fakeRunner{stderr: cs.stderr, err: errors.New("exit status 1")}
		c := &Client{Bin: "imux-core", Socket: "s", Runner: f}
		_, err := c.Do(Cmd{"x"})
		var te *Error
		if !errors.As(err, &te) {
			t.Fatalf("%q: want *Error, got %v", cs.stderr, err)
		}
		if cs.want != nil && !errors.Is(err, cs.want) {
			t.Errorf("%q: got %v, want %v", cs.stderr, err, cs.want)
		}
		if cs.want == nil && te.Kind != nil {
			t.Errorf("%q: unexpected kind %v", cs.stderr, te.Kind)
		}
		if !strings.Contains(err.Error(), strings.TrimSpace(cs.stderr)) {
			t.Errorf("message %q lacks stderr", err.Error())
		}
	}
}

func TestMissingBinary(t *testing.T) {
	c := &Client{Bin: "/nonexistent/imux-core-xyz", Socket: "s"}
	if _, err := c.Do(Cmd{"ls"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	if _, err := c.BinVersion(context.Background()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("version: got %v", err)
	}
}

func TestRecorder(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "rec.jsonl")
	f := &fakeRunner{}
	c := &Client{Bin: "imux-core", Socket: "s", Runner: f, Record: rec}
	_, _ = c.Do(Cmd{"list-panes", "-a"})
	_, _ = c.Do(Cmd{"display", "-p", "x"}, Cmd{"set", "-g", "@y", "1"})
	got, err := ReadRecord(rec)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 records, got %d", len(got))
	}
	if !reflect.DeepEqual(got[1].Args, []string{"-L", "s", "-u", "display", "-p", "x", ";", "set", "-g", "@y", "1"}) {
		t.Fatalf("args %q", got[1].Args)
	}
	if got[0].Pid != os.Getpid() || got[0].T == 0 {
		t.Fatalf("record metadata: %+v", got[0])
	}
	fi, _ := os.Stat(rec)
	if testutil.ModesApply && fi.Mode().Perm() != 0o600 {
		t.Fatalf("recorder mode %v", fi.Mode().Perm())
	}
}

func TestSections(t *testing.T) {
	out := "pre\n" + Delim + "%1\nline a\nline b\n" + Delim + "%2\n" + Delim + "%3\nlast"
	got := Sections(out)
	want := map[string]string{"": "pre\n", "%1": "line a\nline b\n", "%2": "", "%3": "last"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if got := Sections(""); len(got) != 0 {
		t.Fatalf("empty: %q", got)
	}
}

func TestRows(t *testing.T) {
	got := Rows("%1\tclaude\t123\n\n%2\t\n%3\ta\tb\tc\td\n", 3)
	want := [][]string{{"%1", "claude", "123"}, {"%2", "", ""}, {"%3", "a", "b\tc\td"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in       string
		maj, min int
		suffix   string
		engine   string
		ok       bool
	}{
		{"tmux 3.2a\n", 3, 2, "a", "", true},
		{"tmux 3.8", 3, 8, "", "", true},
		{"tmux 3.4", 3, 4, "", "", true},
		{"tmux next-3.6", 3, 6, "-next", "", true},
		{"tmux master", 99, 0, "", "", true},
		{"tmux openbsd-7.6", 99, 0, "", "", true},
		{"tmux 2.9a", 2, 9, "a", "", true},
		{"tmux 3.8 (imux-core 1.2.3)", 3, 8, "", "imux-core 1.2.3", true},
		{"tmux 3.8 (imux-core 0.0.0-dev)", 3, 8, "", "imux-core 0.0.0-dev", true},
		{"tmux next-3.5 (imux-core 1.0)", 3, 5, "-next", "imux-core 1.0", true},
		{"tmux 3.8 (", 3, 8, "", "", true},
		{"tmux", 0, 0, "", "", false},
		{"garbage", 0, 0, "", "", false},
		{"tmux 3.x", 0, 0, "", "", false},
	}
	for _, c := range cases {
		v, ok := ParseVersion(c.in)
		if ok != c.ok || ok && (v.Major != c.maj || v.Minor != c.min || v.Suffix != c.suffix || v.Engine != c.engine) {
			t.Errorf("ParseVersion(%q) = %+v, %v", c.in, v, ok)
		}
	}
	v, _ := ParseVersion("tmux 3.2a")
	if !v.AtLeast(3, 2) || v.AtLeast(3, 3) || !v.AtLeast(2, 9) || v.AtLeast(4, 0) {
		t.Fatalf("AtLeast wrong for %v", v)
	}
	v, _ = ParseVersion("tmux 3.8 (imux-core 1.2.3)")
	if !v.AtLeast(3, 4) || v.AtLeast(3, 9) {
		t.Fatalf("AtLeast wrong for %v", v)
	}
	if ev := v.EngineVersion(); ev != "1.2.3" {
		t.Fatalf("EngineVersion = %q for %+v", ev, v)
	}
	if v.String() != "3.8 (imux-core 1.2.3)" {
		t.Fatalf("String = %q", v.String())
	}
	if v, _ := ParseVersion("tmux 3.8"); v.Engine != "" || v.EngineVersion() != "" {
		t.Fatalf("plain engine has an engine: %+v", v)
	}
}

// TestEngineBin (D87): the engine is i-mux-core, whatever else is installed or
// not: the imux-core next to the running binary, else the one on the PATH.
func TestEngineBin(t *testing.T) {
	testutil.SkipOnWindows(t, "sh scripts as the fake engines")
	dir := t.TempDir()
	for _, name := range []string{oldnames.Multiplexer, "imux-core"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir) // the old multiplexer there too: it is never taken
	if b := EngineBin(); b != filepath.Join(dir, "imux-core") {
		t.Fatalf("on the PATH, the old multiplexer beside it: %q", b)
	}
	// The imux-core next to the running binary wins over the PATH.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(filepath.Dir(self), "imux-core")
	if err := os.WriteFile(sibling, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(sibling)
	if b := EngineBin(); b != sibling {
		t.Fatalf("sibling: %q", b)
	}
}

// TestNewResolvesEngine (D87): IMUX_ENGINE_BIN wins; else the engine is
// i-mux-core, a config's old backend from earlier versions included.
func TestNewResolvesEngine(t *testing.T) {
	testutil.SkipOnWindows(t, "sh scripts as the fake engines")
	t.Setenv("IMUX_HOME", t.TempDir()) // never the real ~/.imux
	t.Setenv("IMUX_ENGINE_BIN", "/somewhere/engine")
	if c := New(""); c.Bin != "/somewhere/engine" {
		t.Fatalf("IMUX_ENGINE_BIN: %q", c.Bin)
	}
	t.Setenv("IMUX_ENGINE_BIN", "")
	dir := t.TempDir()
	for _, name := range []string{oldnames.Multiplexer, "imux-core"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("IMUX_HOME"), "config.toml"), []byte("[engine]\nbackend = \""+oldnames.Multiplexer+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if c := New(""); c.Bin != filepath.Join(dir, "imux-core") {
		t.Fatalf("the old backend, the old multiplexer installed: %q", c.Bin)
	}
}

func TestInside(t *testing.T) {
	c := &Client{Socket: "imux"}
	if !c.Inside("/tmp/imux-core-501/imux,1234,0") {
		t.Fatal("should be inside")
	}
	// A comma in the socket's path (a Windows profile's name).
	if !c.Inside("/Users/Doe, Jane/AppData/Local/Temp/imux-core/imux,1234,0") {
		t.Fatal("should be inside (a comma in the path)")
	}
	if c.Inside("/tmp/imux-core-501/default,1234,0") || c.Inside("") {
		t.Fatal("should not be inside")
	}
}

func TestQuote(t *testing.T) {
	cases := map[string]string{
		"%3":            "%3",
		"/usr/bin/imux": "/usr/bin/imux",
		"a b":           "'a b'",
		"it's":          `'it'\''s'`,
		"":              "''",
		"#{pane_id}":    "'#{pane_id}'",
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %q, want %q", in, got, want)
		}
	}
	if got := ShJoin("/a b/imux", "__menu", "it's"); got != `'/a b/imux' __menu 'it'"'"'s'` {
		t.Fatalf("ShJoin: %s", got)
	}
	if EscapeFormat("a#b") != "a##b" {
		t.Fatal("EscapeFormat")
	}
	if EscapeMessage("50% #1") != "50%% ##1" {
		t.Fatal("EscapeMessage")
	}
	if d := DelimCmd("%3"); d[2] != Delim+"%%3" {
		t.Fatalf("DelimCmd: %q", d)
	}
}

func FuzzSectionsRows(f *testing.F) {
	f.Add("pre\n\t\timux:%1\na\tb\n\t\timux:%2\n", 3)
	f.Add("", 1)
	f.Fuzz(func(t *testing.T, s string, n int) {
		if n < 1 || n > 16 {
			n = 1 + (n&15+16)%16
		}
		for _, r := range Rows(s, n) {
			if len(r) != n {
				t.Fatalf("row has %d fields, want %d", len(r), n)
			}
		}
		total := 0
		for _, v := range Sections(s) {
			total += len(v)
		}
		if total > len(s) {
			t.Fatalf("sections larger than input")
		}
		_, _ = ParseVersion(s)
	})
}

// --- integration with the engine (i-mux-core) -----------------------------

func realClient(t *testing.T) *Client {
	t.Helper()
	testutil.SkipOnWindows(t, "its panes run sh and sleep; the engine's Windows tests are i-mux-core's and the e2e suite's")
	c := &Client{Bin: testutil.Engine(t), Socket: "imux-test-" + randHex(t), Config: os.DevNull, Runner: ExecRunner{}}
	t.Cleanup(func() { testutil.StopEngine(c.Bin, c.Socket) })
	return c
}

func randHex(t *testing.T) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func TestIntegrationEngine(t *testing.T) {
	c := realClient(t)
	ctx := context.Background()
	v, err := c.BinVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("engine %v", v)
	if c.Running(ctx) {
		t.Fatal("server should not be running yet")
	}
	if _, err := c.Do(Cmd{"list-panes", "-a"}); !errors.Is(err, ErrNoServer) {
		t.Fatalf("want ErrNoServer, got %v", err)
	}
	out, err := c.Do(Cmd{"new-session", "-d", "-s", "it", "-x", "80", "-y", "24", "-P", "-F", "#{pane_id}", "sleep", "30"})
	if err != nil {
		t.Fatal(err)
	}
	pane := strings.TrimSpace(out)
	if !strings.HasPrefix(pane, "%") {
		t.Fatalf("pane id %q", pane)
	}
	// One exec: set options with awkward values, then read them back with delimiters.
	val := `[{"a":"claude"}] it's ; "q" end;`
	out, err = c.Do(
		Cmd{"set-option", "-p", "-t", pane, "@imux_trail", val},
		DelimCmd(pane),
		Cmd{"display-message", "-p", "-t", pane, "#{pane_id}\t#{@imux_trail}"},
		DelimCmd("panes"),
		Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{session_name}"},
	)
	if err != nil {
		t.Fatal(err)
	}
	sec := Sections(out)
	rows := Rows(sec[pane], 2)
	if len(rows) != 1 || rows[0][0] != pane || rows[0][1] != val {
		t.Fatalf("option round trip: %q (output %q)", sec[pane], out)
	}
	if r := Rows(sec["panes"], 2); len(r) != 1 || r[0][1] != "it" {
		t.Fatalf("panes: %q", sec["panes"])
	}
	if _, err := c.Do(Cmd{"set-option", "-p", "-t", "%999", "@x", "1"}); !errors.Is(err, ErrNoPane) {
		t.Fatalf("want ErrNoPane, got %v", err)
	}
	if _, err := c.Do(Cmd{"has-session", "-t", "=nosuch"}); !errors.Is(err, ErrNoSession) {
		t.Fatalf("want ErrNoSession, got %v", err)
	}
	// Quote produces strings the engine's own parser reads back verbatim.
	conf := filepath.Join(t.TempDir(), "q.conf")
	tricky := `it's "x" $HOME ~ \n`
	if err := os.WriteFile(conf, []byte("set -g @q "+Quote(tricky)+"\nset -g @d "+QuoteDouble(tricky)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Do(Cmd{"source-file", conf}); err != nil {
		t.Fatal(err)
	}
	for _, opt := range []string{"@q", "@d"} {
		out, err = c.Do(Cmd{"show-options", "-gv", opt})
		// From version 3.4 the engine reports an unexpanded $ as \$ (3.2 as $). Either way
		// $HOME must not have been expanded to a path.
		got := strings.ReplaceAll(strings.TrimSuffix(out, "\n"), `\$`, `$`)
		if err != nil || got != tricky {
			t.Fatalf("%s round trip: %q %v", opt, out, err)
		}
	}
	if !c.Running(ctx) {
		t.Fatal("server should be running")
	}
}

// envSpawner records what Spawn and SpawnEnv get.
type envSpawner struct {
	args, env []string
}

func (s *envSpawner) Spawn(_ string, args []string) error { s.args = args; return nil }

func (s *envSpawner) SpawnEnv(_ string, args, env []string) error {
	s.args, s.env = args, env
	return nil
}

// TestShowMenu: menus take the mouse and ignore the button's release
// (-M -O), and are spawned as they are (D87: the engine's menus).
// TestBoxText (T226.1): a menu's texts carry no variation selector, which the
// engine counts as no cell and draws as one.
func TestBoxText(t *testing.T) {
	for in, want := range map[string]string{
		"🎙️ Commander: which agent?": "🎙 Commander: which agent?",
		"❤️ #1.md":                   "❤ ##1.md",
		"1️⃣ first":                  "1⃣ first",
		"👩‍💻 🇹🇷 👍🏽 plain":            "👩‍💻 🇹🇷 👍🏽 plain",
	} {
		if got := BoxText(in); got != want {
			t.Errorf("BoxText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShowMenu(t *testing.T) {
	ctx := context.Background()
	sp := &envSpawner{}
	cl := &Client{Bin: "imux-core", Socket: "s", Spawner: sp}
	menu := append(cl.Menu(ctx), "-T", "Title", "--", "One", "o", "run-shell true")
	if !reflect.DeepEqual(menu[:3], Cmd{"display-menu", "-M", "-O"}) {
		t.Fatalf("menu %q", menu)
	}
	if err := cl.ShowMenu(ctx, menu); err != nil || sp.args == nil {
		t.Fatalf("spawned %q, %v", sp.args, err)
	}
	// SpawnEnv hands the environment to a Spawner that takes it.
	sp = &envSpawner{}
	cl = &Client{Bin: "imux-core", Socket: "s", Spawner: sp}
	if err := cl.SpawnEnv([]string{EnvPane + "=%3"}, Cmd{"source-file", "-q", "/x"}); err != nil || !reflect.DeepEqual(sp.env, []string{EnvPane + "=%3"}) {
		t.Fatalf("env %q, %v", sp.env, err)
	}
}
