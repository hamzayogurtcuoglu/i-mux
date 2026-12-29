//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/watch"
)

// engineBin is the engine the suite runs on, i-mux-core (D87): IMUX_ENGINE_BIN
// when set (make e2e sets it), else the imux-core next to the imux under
// test, the same order imux itself uses.
func engineBin(t *testing.T) string {
	t.Helper()
	if b := os.Getenv("IMUX_ENGINE_BIN"); b != "" {
		if st, err := os.Stat(b); err != nil || st.IsDir() || !executable(st) {
			t.Fatalf("IMUX_ENGINE_BIN %s is not an executable file", b)
		}
		testutil.SweepEngines(b) // what cut runs left (D177)
		return b
	}
	if bin := os.Getenv("IMUX_E2E_BIN"); bin != "" {
		p := filepath.Join(filepath.Dir(bin), "imux-core"+exeSuffix)
		if st, err := os.Stat(p); err == nil && executable(st) {
			testutil.SweepEngines(p) // what cut runs left (D177)
			return p
		}
	}
	t.Skip("no engine: set IMUX_ENGINE_BIN, or run via make e2e")
	return ""
}

// H is one isolated e2e environment: its own engine socket, IMUX_HOME, fake
// agent homes, fake agent log directory and engine command recorder.
type H struct {
	t      *testing.T
	Bin    string // imux under test
	Homes  *testutil.Homes
	Socket string
	Log    string // IMUX_FAKE_LOG
	Fakes  string // e2e/fakeagents
	Rec    string // IMUX_ENGINE_RECORD
	Engine string // the engine binary
}

// newH sets up the environment. extraConfig is appended to config.toml.
func newH(t *testing.T, extraConfig string) *H {
	t.Helper()
	skipOnSystem(t)
	bin := imuxBin(t)
	tm := engineBin(t)
	homes := testutil.Isolate(t)
	var r [5]byte
	_, _ = rand.Read(r[:])
	h := &H{
		t: t, Bin: bin, Homes: homes, Engine: tm,
		Socket: "imux-test-" + hex.EncodeToString(r[:]),
		Log:    filepath.Join(homes.Root, "fakelog"),
		Fakes:  stagedFakes,
		Rec:    filepath.Join(homes.Root, "engine-record.jsonl"),
	}
	if err := os.MkdirAll(h.Log, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IMUX_ENGINE_SOCKET", h.Socket)
	t.Setenv("IMUX_ENGINE_RECORD", h.Rec)
	t.Setenv("IMUX_FAKE_LOG", h.Log)
	// Never the real Trash or clipboard (explorer menus).
	t.Setenv("IMUX_TRASH_DIR", filepath.Join(h.Log, "trash"))
	t.Setenv("IMUX_COPY_COMMAND", "cat > '"+filepath.Join(h.Log, "copied")+"'")
	// Under WSL never the real Windows Terminal's or VS Code's fonts (the
	// sidebar's icons in auto mode).
	t.Setenv("IMUX_WINDOWS_HOME", filepath.Join(h.Log, "windows-home"))
	t.Setenv(engine.EnvSocket, "")
	t.Setenv(engine.EnvPane, "")
	t.Setenv("SHELL", posixShell())
	t.Setenv("IMUX_E2E_SH", posixShell()) // the Go fake agents' control scripts (Windows)
	t.Setenv("TERM", "xterm-256color")
	// PATH holds the engine and the base system only: never a real agent CLI.
	t.Setenv("PATH", basePath(tm))
	var cfg strings.Builder
	// Top-level keys of extraConfig must come before any table.
	top, tables := extraConfig, ""
	if strings.HasPrefix(extraConfig, "[") {
		top, tables = "", extraConfig
	} else if i := strings.Index(extraConfig, "\n["); i >= 0 {
		top, tables = extraConfig[:i+1], extraConfig[i+1:]
	}
	if !strings.Contains(tables, "[notify]") {
		tables += "\n[notify]\nenabled = false\n"
	}
	if !strings.Contains(tables, "[paste]") {
		tables += "\n[paste]\nimages = false\n" // never the real clipboard
	}
	if !strings.Contains(top, "update_check") {
		top = "update_check = false\n" + top // never the network in tests
	}
	cfg.WriteString(top + "\n")
	for _, a := range []string{"claude", "antigravity", "copilot", "codex", "opencode"} {
		if strings.Contains(tables, "[agents."+a+"]") {
			continue // the test configures this agent itself
		}
		fmt.Fprintf(&cfg, "[agents.%s]\nbin = %q\n\n", a, filepath.Join(h.Fakes, "fake-"+a+exeSuffix))
	}
	if !strings.Contains(tables, "[workspace]") {
		// The tests written before the sidebar (v0.4) expect its absence
		// and the agent bar, and no tab bar; sidebar tests configure [workspace]
		// themselves.
		cfg.WriteString("[workspace]\nsidebar = false\nagent_bar = true\ntabs = false\n\n")
	}
	// The tests written before short handoff messages (v0.6) read the
	// handoff in argv; the ones for v0.6 set handoff.deliver themselves.
	if !strings.Contains(tables, "deliver") {
		if strings.Contains(tables, "[handoff]\n") {
			tables = strings.Replace(tables, "[handoff]\n", "[handoff]\ndeliver = \"inline\"\n", 1)
		} else {
			cfg.WriteString("[handoff]\ndeliver = \"inline\"\n\n")
		}
	}
	// The tests written before imux's Claude status line (v0.13) check
	// Claude's argv exactly; the ones for it set claude_statusline.
	if strings.Contains(tables, "[limits]\n") && !strings.Contains(tables, "claude_statusline") {
		tables = strings.Replace(tables, "[limits]\n", "[limits]\nclaude_statusline = false\n", 1)
	}
	if !strings.Contains(tables, "[limits]") {
		// A fast watcher keeps tests short; it still has to see a screen
		// twice before it acts.
		cfg.WriteString("[limits]\npoll_interval = \"200ms\"\nidle_interval = \"500ms\"\ngrace = \"0s\"\nclaude_statusline = false\n\n")
	}
	// The tests written before agent hooks (v0.59) check the agents' argv
	// exactly; the ones for hooks set [hooks] themselves.
	if !strings.Contains(tables, "[hooks]") {
		cfg.WriteString("[hooks]\nenabled = false\n\n")
	}
	cfg.WriteString(tables)
	testutil.WriteFile(t, filepath.Join(homes.Imux, "config.toml"), []byte(cfg.String()))
	t.Cleanup(func() {
		failed := t.Failed()
		if failed {
			h.dumpPanes() // while the server still runs
		}
		_ = exec.Command(h.Bin, "__watch", "stop").Run()
		testutil.StopEngine(h.Engine, h.Socket) // its socket file too (D177)
		h.waitQuiet()
		h.checkBins()
		if failed {
			h.dumpLogs()
		}
		h.release()
	})
	return h
}

// release removes the test's folders once nothing holds them (T159.9).
// kill-server answers before the engine and its panes' programs have ended
// (on Windows the end of a pane's job does not wait either), and Windows
// cannot remove a folder a running program works in, or a file one holds
// open: t.TempDir's own removal failed so, a pane's shell still in the
// project's folder (TestPaneDiedFallbackSpec) or the watcher holding its
// log. It tries again until they go; elsewhere the first try removes them.
// What still holds them after that is a leak, and fails the test by name.
func (h *H) release() {
	deadline := time.Now().Add(scaled(15 * time.Second))
	for {
		err := os.RemoveAll(h.Homes.Root)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			h.t.Errorf("the test's folders still held after its end: %v (imux running: %v, the engine running: %v)",
				err, binRunning(h.Bin), binRunning(h.Engine))
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// checkBins fails the test if imux ever resolved an agent outside e2e/fakeagents.
func (h *H) checkBins() {
	st, err := state.Read()
	if err != nil {
		return
	}
	for id, b := range st.Bins {
		if b != nil && b.Path != "" && !strings.HasPrefix(b.Path, h.Fakes+string(filepath.Separator)) {
			h.t.Errorf("agent %s resolved outside the fake agents: %s", id, b.Path)
		}
	}
}

func (h *H) dumpLogs() {
	ents, _ := os.ReadDir(h.Log)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".argv") {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(h.Log, e.Name()))
		h.t.Logf("--- %s ---\n%.2000s", e.Name(), b)
	}
	if b, err := os.ReadFile(filepath.Join(h.Homes.Imux, "watch.log")); err == nil {
		h.t.Logf("--- watch.log ---\n%.4000s", b)
	}
}

// dumpPanes logs the state of every pane and the last the engine calls.
func (h *H) dumpPanes() {
	panes, _ := h.engine("list-panes", "-a", "-F",
		"#{pane_id} pid=#{pane_pid} dead=#{pane_dead} status=#{pane_dead_status} signal=#{pane_dead_signal} remain=#{remain-on-exit} cmd=#{pane_current_command} agent=#{@imux_agent}")
	h.t.Logf("--- panes ---\n%s", panes)
	// The processes of this test (engine server, pane processes, their
	// children), to tell a zombie or stopped agent from a running one.
	pids := map[string]bool{}
	for _, f := range strings.Fields(panes) {
		if p, ok := strings.CutPrefix(f, "pid="); ok {
			pids[p] = true
		}
	}
	if ps, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,stat=,etime=,args=").Output(); err == nil {
		var b strings.Builder
		for _, l := range strings.Split(string(ps), "\n") {
			f := strings.Fields(l)
			if len(f) > 4 && (pids[f[0]] || pids[f[1]] || strings.Contains(l, h.Socket) || strings.Contains(l, h.Homes.Root)) {
				b.WriteString(l + "\n")
			}
		}
		h.t.Logf("--- processes ---\n%s", b.String())
	}
	if out, err := exec.Command("grep", "-E", "^Sig(Blk|Ign|Cgt)", "/proc/self/status").Output(); err == nil {
		h.t.Logf("--- test process signal masks ---\n%s", out)
	}
	if srv, _ := h.engine("display-message", "-p", "#{pid}"); strings.TrimSpace(srv) != "" {
		if out, err := exec.Command("grep", "-E", "^(State|Sig(Blk|Ign|Cgt))", "/proc/"+strings.TrimSpace(srv)+"/status").Output(); err == nil {
			h.t.Logf("--- engine server %s ---\n%s", strings.TrimSpace(srv), out)
		}
	}
	// The last the engine calls made through imux by hooks and UI commands, with
	// the pid that made them (not the watcher: it polls every tick).
	_, watcher := watch.Status()
	var recs []engine.Recorded
	for _, r := range h.records() {
		if r.Pid != watcher {
			recs = append(recs, r)
		}
	}
	if len(recs) > 25 {
		recs = recs[len(recs)-25:]
	}
	var b strings.Builder
	for _, r := range recs {
		fmt.Fprintf(&b, "%d %.300q\n", r.Pid, r.Args)
	}
	h.t.Logf("--- last engine calls (watcher pid %d excluded) ---\n%s", watcher, b.String())
}

// engine runs an engine command on the test socket.
func (h *H) engine(args ...string) (string, error) {
	return runEngine(engineTimeout, h.Homes.Project, h.Engine, append([]string{"-L", h.Socket}, args...)...)
}

// engineTimeout is how long an engine command may take (T158.11): far more
// than any takes, so one that has not answered by then never will.
var engineTimeout = scaled(30 * time.Second)

// runEngine runs an engine command in dir, which is where a pane it opens
// starts (T210.2: never in this repository), and ends it after limit (T158.11): a
// command that never answers fails its test, with its dump, instead of
// holding the whole run until go test's own limit, which names nothing.
func runEngine(limit time.Duration, dir, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second // a child left holding the output ends the wait too
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return string(out), fmt.Errorf("no answer in %v: %w", limit, err)
	}
	return string(out), err
}

func (h *H) mustEngine(args ...string) string {
	h.t.Helper()
	out, err := h.engine(args...)
	if err != nil {
		h.t.Fatalf("engine %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// waitFor polls cond every 50 ms until it holds or timeout passes.
func (h *H) waitFor(what string, timeout time.Duration, cond func() bool) {
	h.t.Helper()
	timeout = scaled(timeout)
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out after %v waiting for %s", timeout, what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// waitSeen is waitFor whose cond also says what it saw, which the failure
// names (T159.9): a wait that failed only on CI says why.
func (h *H) waitSeen(what string, timeout time.Duration, cond func() (bool, string)) {
	h.t.Helper()
	seen := ""
	timeout = scaled(timeout)
	deadline := time.Now().Add(timeout)
	for {
		ok, s := cond()
		if ok {
			return
		}
		seen = s
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out after %v waiting for %s; last seen: %s", timeout, what, seen)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// run waits for fake agent run n of agent and returns its argv.
func (h *H) run(agent string, n int) []string {
	h.t.Helper()
	env := filepath.Join(h.Log, fmt.Sprintf("%s-%d.env", agent, n))
	h.waitFor(fmt.Sprintf("fake %s run %d", agent, n), 10*time.Second, func() bool {
		_, err := os.Stat(env)
		return err == nil
	})
	b, err := os.ReadFile(filepath.Join(h.Log, fmt.Sprintf("%s-%d.argv", agent, n)))
	if err != nil {
		h.t.Fatal(err)
	}
	return splitNUL(b)
}

// sessionPath waits for fake agent run n to record the session file it
// wrote and returns that file's path (the fake writes its .env, which run
// waits for, after the session).
func (h *H) sessionPath(agent string, n int) string {
	h.t.Helper()
	p := filepath.Join(h.Log, fmt.Sprintf("%s-%d.session", agent, n))
	var b []byte
	h.waitFor(fmt.Sprintf("fake %s run %d session", agent, n), 5*time.Second, func() bool {
		var err error
		b, err = os.ReadFile(p)
		return err == nil && strings.HasSuffix(string(b), "\n")
	})
	return strings.TrimSpace(string(b))
}

// runEnv returns the recorded environment of run n.
func (h *H) runEnv(agent string, n int) map[string]string {
	h.t.Helper()
	b, err := os.ReadFile(filepath.Join(h.Log, fmt.Sprintf("%s-%d.env", agent, n)))
	if err != nil {
		h.t.Fatal(err)
	}
	m := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			m[k] = v
		}
	}
	return m
}

func splitNUL(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	parts := strings.Split(string(b), "\x00")
	if parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// imux runs the binary in the project directory.
func (h *H) imux(args ...string) (string, string, error) {
	h.t.Helper()
	return h.imuxEnv(nil, args...)
}

// imuxEnv runs the binary with extra environment variables.
func (h *H) imuxEnv(env []string, args ...string) (string, string, error) {
	h.t.Helper()
	cmd := exec.Command(h.Bin, args...)
	cmd.Dir = h.Homes.Project
	cmd.Env = append(os.Environ(), env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	return o.String(), e.String(), err
}

// mustImux runs imux and fails the test on error.
func (h *H) mustImux(args ...string) string {
	h.t.Helper()
	out, errOut, err := h.imux(args...)
	if err != nil {
		h.t.Fatalf("imux %s: %v\nstdout: %s\nstderr: %s", strings.Join(args, " "), err, out, errOut)
	}
	return out
}

// paneOpt reads one pane option (formats allowed).
func (h *H) paneOpt(pane, format string) string {
	h.t.Helper()
	return strings.TrimSuffix(h.mustEngine("display-message", "-p", "-t", pane, format), "\n")
}

// runs counts the runs of agent so far.
func (h *H) runs(agent string) int {
	m, _ := filepath.Glob(filepath.Join(h.Log, agent+"-*.env"))
	return len(m)
}

// inside returns the environment of a process running in pane (the engine socket variable and
// the pane id pointing at the test server).
func (h *H) inside(pane string) []string {
	h.t.Helper()
	sock := strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", pane, "#{socket_path}"))
	return []string{engine.EnvSocket + "=" + sock + ",1,0", engine.EnvPane + "=" + pane}
}

// newPane runs `imux <agent>` inside pane (opens a window) and returns the
// new pane's id.
func (h *H) newPane(from, agent string) string {
	h.t.Helper()
	before := h.mustEngine("list-panes", "-a", "-F", "#{pane_id}")
	if o, e, err := h.imuxEnv(h.inside(from), agent); err != nil {
		h.t.Fatalf("imux %s inside %s: %v\n%s%s", agent, from, err, o, e)
	}
	for _, p := range strings.Fields(h.mustEngine("list-panes", "-a", "-F", "#{pane_id}")) {
		if !strings.Contains(before+"\n", p+"\n") {
			return p
		}
	}
	h.t.Fatal("no new pane")
	return ""
}

// startSession runs `imux <agent> -d` and returns the first pane.
func (h *H) startSession(agent string) string {
	h.t.Helper()
	h.mustImux(agent, "-d")
	return strings.TrimSpace(h.mustEngine("list-panes", "-a", "-F", "#{pane_id}"))
}

// records returns the engine invocations recorded so far.
func (h *H) records() []engine.Recorded {
	r, _ := engine.ReadRecord(h.Rec)
	return r
}

// attach starts a pty client of cols×rows attached to the project's session
// and returns it with its engine client name.
func (h *H) attach(cols, rows int) (*Client, string) {
	h.t.Helper()
	c := h.startClient(cols, rows, h.Homes.Project, h.Engine, "-u", "-L", h.Socket, "attach-session")
	var name string
	h.waitFor("client attached", 5*time.Second, func() bool {
		out, _ := h.engine("list-clients", "-F", "#{client_name}")
		name = strings.TrimSpace(out)
		return name != ""
	})
	return c, name
}

// waitScreen waits until the client's output (escape sequences removed)
// contains s.
func (c *Client) waitScreen(h *H, s string, timeout time.Duration) {
	h.t.Helper()
	h.waitFor("screen to show "+strconv.Quote(s), timeout, func() bool { return strings.Contains(c.Text(), s) })
}

// waitScreenAfter is waitScreen for output written after offset (see Mark).
func (c *Client) waitScreenAfter(h *H, offset int, s string, timeout time.Duration) {
	h.t.Helper()
	h.waitFor("screen to show "+strconv.Quote(s), timeout, func() bool {
		out := c.Output()
		if offset > len(out) {
			offset = len(out)
		}
		return strings.Contains(stripANSI(out[offset:]), s)
	})
}

// Mark returns the current output length (for waitScreenAfter).
func (c *Client) Mark() int { return len(c.Output()) }

// Text is the client's output without escape sequences.
func (c *Client) Text() string { return stripANSI(c.Output()) }

var ansiRe = regexp.MustCompile("\x1b(\\[[0-9;?<>=]*[ -/]*[@-~]|\\][^\x07\x1b]*(\x07|\x1b\\\\)|[()][0-9A-Za-z]|[=>78DEHMNOc])")

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// noRun asserts that agent run n does not appear within d.
func (h *H) noRun(agent string, n int, d time.Duration) {
	h.t.Helper()
	time.Sleep(d)
	if _, err := os.Stat(filepath.Join(h.Log, fmt.Sprintf("%s-%d.env", agent, n))); err == nil {
		h.t.Fatalf("unexpected fake %s run %d", agent, n)
	}
}

// waitQuiet waits (up to 5 s) until no imux process started from the staged
// binary and no fake agent of this test is left: background commands run by
// menus and hooks may still be finishing when a test ends.
func (h *H) waitQuiet() {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !binRunning(h.Bin) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// capture returns the visible screen of pane.
func (h *H) capture(pane string) string {
	out, _ := h.engine("capture-pane", "-p", "-J", "-t", pane)
	return out
}

// control writes the fake agent's control script ($IMUX_FAKE_LOG/<agent>.sh).
func (h *H) control(agent, script string) {
	h.t.Helper()
	testutil.WriteFile(h.t, filepath.Join(h.Log, agent+".sh"), []byte(script))
}

func (h *H) readFile(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

// menuShows are the recorded the engine calls that showed a menu: display-menu
// (version 3.5+), or the display-popup of i-mux's popup menu before (D54),
// whose title and items are in its file, not in the arguments.
func (h *H) menuShows() []engine.Recorded {
	var out []engine.Recorded
	for _, r := range h.records() {
		a := " " + strings.Join(r.Args, " ") + " "
		if strings.Contains(a, " display-menu ") || strings.Contains(a, " display-popup ") && strings.Contains(a, " __menu-popup ") {
			out = append(out, r)
		}
	}
	return out
}

// uiRecords counts the engine invocations made by processes other than the
// watcher (whose ticks also go through the recorder).
func (h *H) uiRecords() int {
	_, pid := watch.Status()
	n := 0
	for _, r := range h.records() {
		if r.Pid != pid {
			n++
		}
	}
	return n
}

// tomlStr is s as a TOML basic string: Windows paths' backslashes escaped.
func tomlStr(s string) string { return strconv.Quote(s) }

// waitScale is IMUX_E2E_SCALE (D125): how much longer than here a wait may
// take, on a loaded machine (CI sets 3); 1 by default.
var waitScale = func() float64 {
	if f, err := strconv.ParseFloat(os.Getenv("IMUX_E2E_SCALE"), 64); err == nil && f >= 1 && f <= 20 {
		return f
	}
	return 1
}()

// scaled is a wait's timeout on this machine.
func scaled(d time.Duration) time.Duration { return time.Duration(float64(d) * waitScale) }
