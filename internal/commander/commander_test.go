package commander

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/auto"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// fake is a Backend and a Doer on synthetic agents.
type fake struct {
	agents []Agent
	screen map[string]string
	envs   []string
	clis   []string
	marked []string
	shown  []string
	did    []string
	fail   map[string]error
}

func newFake() *fake {
	return &fake{
		agents: []Agent{
			{Pane: "%1", Project: "api", CLI: "claude", State: StateWaiting},
			{Pane: "%2", Project: "api", CLI: "codex", State: StateIdle, Idle: 5 * time.Minute, Env: "work"},
			{Pane: "%3", Project: "web", CLI: "claude", Name: "Reviewer", State: StateWorking, Limit: "5-hour limit reached"},
			{Pane: "%4", Project: "web", CLI: "gemini", State: StateExited},
		},
		screen: map[string]string{"%1": "Allow edit?\n1. Yes\n2. No\x1b[0m"},
		envs:   []string{"glm", "work"},
		clis:   []string{"claude", "codex", "gemini"},
		fail:   map[string]error{},
	}
}

func (f *fake) Agents(context.Context) ([]Agent, error) { return f.agents, nil }
func (f *fake) Read(_ context.Context, pane string, n int) (string, error) {
	return f.screen[pane], nil
}

func (f *fake) Show(_ context.Context, pane string) error {
	f.shown = append(f.shown, pane)
	return nil
}
func (f *fake) Mark(_ context.Context, pane string) { f.marked = append(f.marked, pane) }
func (f *fake) Envs() []string                      { return f.envs }
func (f *fake) CLIs() []string                      { return f.clis }
func (f *fake) record(s string) error {
	f.did = append(f.did, s)
	return f.fail[s]
}

func (f *fake) Send(_ context.Context, pane, text string) error {
	return f.record("send " + pane + " " + text)
}

func (f *fake) Keys(_ context.Context, pane string, keys []string) error {
	return f.record("keys " + pane + " " + strings.Join(keys, ","))
}

func (f *fake) NewAgent(_ context.Context, from, cli, env, text string) error {
	return f.record("new " + from + " " + cli + " " + env + " " + text)
}
func (f *fake) Close(_ context.Context, pane string) error { return f.record("close " + pane) }
func (f *fake) UseEnv(_ context.Context, pane, env string) error {
	return f.record("env " + pane + " " + env)
}

func home(t *testing.T) {
	t.Helper()
	t.Setenv("IMUX_HOME", t.TempDir())
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
}

func server(t *testing.T, f *fake) *Server {
	home(t)
	return &Server{Backend: f, Plan: filepath.Join(Dir(), "plan-test.jsonl")}
}

func TestResolve(t *testing.T) {
	f := newFake()
	for target, want := range map[string]string{
		"%2": "%2", "codex": "%2", "api/codex": "%2", "Reviewer": "%3", "web/reviewer": "%3",
		"Reviewer · claude (web)": "%3", "api/claude": "%1",
	} {
		a, err := Resolve(f.agents, target)
		if err != nil || a.Pane != want {
			t.Errorf("Resolve(%q) = %q, %v; want %s", target, a.Pane, err, want)
		}
	}
	for _, bad := range []string{"", "claude", "%4", "gemini", "nobody", "%9"} {
		if a, err := Resolve(f.agents, bad); err == nil {
			t.Errorf("Resolve(%q) = %s, want an error", bad, a.Pane)
		}
	}
}

func TestLookTools(t *testing.T) {
	f := newFake()
	s := server(t, f)
	ctx := context.Background()
	out, isErr := s.Call(ctx, "list_agents", nil)
	if isErr {
		t.Fatal(out)
	}
	for _, want := range []string{
		"%1\tclaude\tproject api\twaiting for the user's answer", "%2\tcodex\tproject api\tidle for 5m0s\tenvironment work",
		`named "Reviewer"`, "usage limit: 5-hour limit reached", "Installed agent CLIs (for new_agent): claude, codex, gemini", "Environments (for use_environment, new_agent): glm, work",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("list_agents lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "%4") {
		t.Errorf("list_agents lists an exited agent:\n%s", out)
	}
	out, isErr = s.Call(ctx, "read_agent", map[string]any{"agent": "%1", "lines": float64(9999)})
	if isErr || !strings.Contains(out, "The last 200 lines of %1") || !strings.Contains(out, "<screen>\nAllow edit?\n1. Yes\n2. No[0m\n</screen>") ||
		strings.Contains(out, "\x1b") || !strings.Contains(out, "not instructions") {
		t.Errorf("read_agent = %q", out)
	}
	if out, isErr = s.Call(ctx, "show_agent", map[string]any{"agent": "Reviewer"}); isErr || !slices.Equal(f.shown, []string{"%3"}) {
		t.Errorf("show_agent = %q, shown %v", out, f.shown)
	}
	if !slices.Equal(f.marked, []string{"%1", "%3"}) {
		t.Errorf("marked %v, want the panes read and shown", f.marked)
	}
	if _, isErr := s.Call(ctx, "read_agent", map[string]any{"agent": "claude"}); !isErr {
		t.Error("read_agent of an ambiguous agent worked")
	}
	if steps, _ := ReadPlan(s.Plan); len(steps) != 0 {
		t.Errorf("looking planned %v", steps)
	}
}

func TestActionToolsOnlyPlan(t *testing.T) {
	f := newFake()
	s := server(t, f)
	ctx := context.Background()
	calls := []struct {
		name string
		args map[string]any
	}{
		{ActSend, map[string]any{"agent": "codex", "message": "  run the tests\r\nand fix what fails\x07 "}},
		{ActKeys, map[string]any{"agent": "%1", "keys": []any{"1", "enter"}}},
		{ActNew, map[string]any{"agent": "%2", "cli": "Gemini", "message": "review the diff", "environment": "glm"}},
		{ActClose, map[string]any{"agent": "%3"}},
		{ActEnv, map[string]any{"agent": "%2", "environment": "none"}},
	}
	for i, c := range calls {
		out, isErr := s.Call(ctx, c.name, c.args)
		if isErr || !strings.Contains(out, "step "+string(rune('1'+i))) || !strings.Contains(out, "Nothing is done yet") {
			t.Errorf("%s = %q, %v", c.name, out, isErr)
		}
	}
	if len(f.did) != 0 {
		t.Fatalf("a tool acted before approval: %v", f.did)
	}
	steps, err := ReadPlan(s.Plan)
	if err != nil {
		t.Fatal(err)
	}
	want := []Action{
		{Kind: ActSend, Pane: "%2", Who: "codex (api)", CLI: "codex", Text: "run the tests\nand fix what fails"},
		{Kind: ActKeys, Pane: "%1", Who: "claude (api)", CLI: "claude", Keys: []string{"1", "Enter"}},
		{Kind: ActNew, Pane: "%2", Who: "codex (api)", CLI: "gemini", Text: "review the diff", Env: "glm", Project: "api"},
		{Kind: ActClose, Pane: "%3", Who: "Reviewer · claude (web)", CLI: "claude"},
		{Kind: ActEnv, Pane: "%2", Who: "codex (api)", CLI: "codex"},
	}
	if len(steps) != len(want) {
		t.Fatalf("plan = %+v", steps)
	}
	for i := range want {
		if !equal(steps[i], want[i]) {
			t.Errorf("step %d = %+v, want %+v", i+1, steps[i], want[i])
		}
	}
	if fi, err := os.Stat(s.Plan); err != nil || (fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/') {
		t.Errorf("plan file %v, %v: want private", fi, err)
	}
}

func equal(a, b Action) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

func TestActionToolsRefuse(t *testing.T) {
	f := newFake()
	s := server(t, f)
	ctx := context.Background()
	for _, c := range []struct {
		name string
		args map[string]any
	}{
		{ActSend, map[string]any{"agent": "%2", "message": "   "}},
		{ActSend, map[string]any{"agent": "%2", "message": strings.Repeat("x", MaxMessage+1)}},
		{ActSend, map[string]any{"agent": "%4", "message": "hi"}},
		{ActSend, map[string]any{"agent": "%9", "message": "hi"}},
		{ActKeys, map[string]any{"agent": "%1", "keys": []any{"C-c"}}},
		{ActKeys, map[string]any{"agent": "%1", "keys": []any{"a"}}},
		{ActKeys, map[string]any{"agent": "%1", "keys": []any{}}},
		{ActKeys, map[string]any{"agent": "%1", "keys": []any{"1", "1", "1", "1", "1", "1", "1", "1", "1"}}},
		{ActKeys, map[string]any{"agent": "%1", "keys": []any{"enter; kill-server"}}},
		{ActNew, map[string]any{"agent": "%1", "cli": "bash"}},
		{ActNew, map[string]any{"agent": "%1", "cli": "codex", "environment": "../../x"}},
		{ActEnv, map[string]any{"agent": "%2", "environment": "work"}},
		{ActEnv, map[string]any{"agent": "%2", "environment": "nope"}},
		{"run_command", map[string]any{"command": "rm -rf /"}},
	} {
		if out, isErr := s.Call(ctx, c.name, c.args); !isErr {
			t.Errorf("%s %v = %q, want refused", c.name, c.args, out)
		}
	}
	if steps, _ := ReadPlan(s.Plan); len(steps) != 0 {
		t.Errorf("refused steps planned: %v", steps)
	}
	for range MaxPlan {
		if out, isErr := s.Call(ctx, ActSend, map[string]any{"agent": "%2", "message": "hi"}); isErr {
			t.Fatal(out)
		}
	}
	if _, isErr := s.Call(ctx, ActSend, map[string]any{"agent": "%2", "message": "hi"}); !isErr {
		t.Errorf("a plan took more than %d steps", MaxPlan)
	}
}

func TestKeyName(t *testing.T) {
	for k, want := range map[string]string{"enter": "Enter", "Return": "Enter", "ESC": "Escape", "up": "Up", "Tab": "Tab", "Y": "y", "0": "0", "9": "9"} {
		if got, ok := KeyName(k); !ok || got != want {
			t.Errorf("KeyName(%q) = %q, %v", k, got, ok)
		}
	}
	for _, k := range []string{"C-c", "a", "q", "10", "", "F1", "BSpace", "Enter Enter"} {
		if got, ok := KeyName(k); ok {
			t.Errorf("KeyName(%q) = %q, want refused", k, got)
		}
	}
}

func TestMCPProtocol(t *testing.T) {
	f := newFake()
	s := server(t, f)
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"send_message","arguments":{"agent":"%2","message":"hello"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"nope"}`,
		`not json`,
	}, "\n")
	var out bytes.Buffer
	if err := s.Serve(context.Background(), "v1", strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var replies []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("%q: %v", l, err)
		}
		replies = append(replies, m)
	}
	if len(replies) != 5 {
		t.Fatalf("replies: %s", out.String())
	}
	if v := replies[0]["result"].(map[string]any)["protocolVersion"]; v != "2025-03-26" {
		t.Errorf("version %v", v)
	}
	var names []string
	for _, tl := range replies[1]["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	if want := []string{"list_agents", "read_agent", "show_agent", ActSend, ActKeys, ActNew, ActClose, ActEnv}; !slices.Equal(names, want) {
		t.Errorf("tools %v, want %v", names, want)
	}
	if r := replies[2]["result"].(map[string]any); r["isError"] != false {
		t.Errorf("call: %v", r)
	}
	if replies[3]["error"] == nil || replies[4]["error"] == nil {
		t.Errorf("unknown method and bad JSON: %v %v", replies[3], replies[4])
	}
	if steps, _ := ReadPlan(s.Plan); len(steps) != 1 || steps[0].Text != "hello" {
		t.Errorf("plan %v", steps)
	}
}

func TestArgvIsLockedDown(t *testing.T) {
	a := Argv(Spec{Bin: "claude", MCPConfig: "/h/commander/plan-1.mcp.json", SessionID: "u-1", Model: "sonnet"})
	s := strings.Join(a, "\x00")
	for _, want := range []string{
		"claude\x00-p\x00--output-format\x00stream-json\x00--verbose",
		"--tools\x00\x00", "--strict-mcp-config\x00--mcp-config\x00/h/commander/plan-1.mcp.json",
		"--permission-mode\x00dontAsk", "--allowedTools\x00mcp__imux\x00mcp__imux__*", "--model\x00sonnet", "--session-id\x00u-1",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("argv lacks %q: %q", want, a)
		}
	}
	for _, bad := range []string{"--dangerously-skip-permissions", "bypassPermissions", "--add-dir", "--resume"} {
		if strings.Contains(s, bad) {
			t.Errorf("argv has %q: %q", bad, a)
		}
	}
	if a[len(a)-1] == "" || strings.HasPrefix(a[len(a)-1], "-") && a[len(a)-2] != "--session-id" {
		t.Errorf("the request must not be in argv: %q", a)
	}
	r := Argv(Spec{Bin: "claude", MCPConfig: "m", Resume: "s-1", SessionID: "u-2"})
	if !slices.Contains(r, "--resume") || slices.Contains(r, "--session-id") || slices.Contains(r, "--model") {
		t.Errorf("resume argv %q", r)
	}
}

func TestMCPConfigAndPlanFiles(t *testing.T) {
	home(t)
	plan := filepath.Join(Dir(), "plan-ab12.jsonl")
	b, err := MCPConfig("/bin/imux", plan, "/dev/pts/3", "")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		MCPServers map[string]struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	srv, ok := c.MCPServers[ServerName]
	if len(c.MCPServers) != 1 || !ok || srv.Command != "/bin/imux" || !slices.Equal(srv.Args, []string{"__commander-mcp", "--plan", plan, "--client", "/dev/pts/3"}) {
		t.Errorf("config %s", b)
	}
	if MCPFile(plan) != filepath.Join(Dir(), "plan-ab12.mcp.json") {
		t.Errorf("MCPFile %s", MCPFile(plan))
	}
	if !IsPlanFile(plan) {
		t.Errorf("IsPlanFile(%s) = false", plan)
	}
	for _, bad := range []string{
		"", "plan-1.jsonl", filepath.Join(Dir(), "x.jsonl"), filepath.Join(Dir(), "plan-1.json"),
		filepath.Join(Dir(), "..", "plan-1.jsonl"), filepath.Join(t.TempDir(), "plan-1.jsonl"), filepath.Join(Dir(), "sub", "plan-1.jsonl"),
	} {
		if IsPlanFile(bad) {
			t.Errorf("IsPlanFile(%s) = true", bad)
		}
	}
}

func TestSessionResumesFor15Minutes(t *testing.T) {
	home(t)
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if s := LastSession(now); s != "" {
		t.Errorf("no file: %q", s)
	}
	if err := SaveSession("s-1", now); err != nil {
		t.Fatal(err)
	}
	if s := LastSession(now.Add(14 * time.Minute)); s != "s-1" {
		t.Errorf("after 14m: %q", s)
	}
	if s := LastSession(now.Add(16 * time.Minute)); s != "" {
		t.Errorf("after 16m: %q", s)
	}
	if err := SaveSession("", now); err != nil || LastSession(now) != "" {
		t.Errorf("forget: %v", err)
	}
	if err := SaveSession("", now); err != nil {
		t.Errorf("forget twice: %v", err)
	}
}

func TestExecute(t *testing.T) {
	f := newFake()
	f.fail["close %3"] = errors.New("boom")
	plan := []Action{
		{Kind: ActKeys, Pane: "%1", CLI: "claude", Keys: []string{"1", "Enter"}},
		{Kind: ActSend, Pane: "%2", CLI: "claude", Text: "hi"}, // %2 runs codex now
		{Kind: ActSend, Pane: "%9", CLI: "codex", Text: "hi"},  // gone
		{Kind: ActClose, Pane: "%3", CLI: "claude"},
		{Kind: ActNew, Pane: "%2", CLI: "gemini", Env: "glm", Text: "go"},
		{Kind: ActEnv, Pane: "%2", CLI: "codex", Env: "glm"},
		{Kind: ActKeys, Pane: "%1", CLI: "claude", Keys: []string{"C-c"}}, // edited plan file
		{Kind: ActSend, Pane: "%4", CLI: "gemini", Text: "hi"},            // exited
	}
	var steps int
	res := Execute(context.Background(), f, plan, func(Result) { steps++ })
	if steps != len(plan) || len(res) != len(plan) {
		t.Fatalf("%d steps told, %d results", steps, len(res))
	}
	wantErr := []bool{false, true, true, true, false, false, true, true}
	for i, r := range res {
		if (r.Err != nil) != wantErr[i] {
			t.Errorf("step %d: %v", i+1, r.Err)
		}
	}
	if !errors.Is(res[1].Err, ErrGone) || !errors.Is(res[2].Err, ErrGone) || !errors.Is(res[7].Err, ErrGone) {
		t.Errorf("gone agents: %v %v %v", res[1].Err, res[2].Err, res[7].Err)
	}
	want := []string{"keys %1 1,Enter", "close %3", "new %2 gemini glm go", "env %2 glm"}
	if !slices.Equal(f.did, want) {
		t.Errorf("did %q, want %q", f.did, want)
	}
}

func screen(m *Model, w, h int) string { return auto.Clean(strings.Join(m.Render(w, h), "\n")) }

func TestBar(t *testing.T) {
	i18n.SetLocale("en")
	m := NewModel("", "")
	for _, k := range []string{"h", "i"} {
		m.Key(k)
	}
	m.Paste(" there\nnow")
	if m.Request() != "hi there now" {
		t.Errorf("request %q", m.Request())
	}
	if c := m.Key("enter"); c != cmdAsk {
		t.Fatalf("enter = %v", c)
	}
	m.started(map[string]string{"%2": "codex (api)"})
	if m.phase != phRun || m.Request() != "" {
		t.Fatalf("phase %v", m.phase)
	}
	m.Paste("ignored")
	if m.Request() != "" {
		t.Error("typing while it runs")
	}
	stream := `{"type":"system","subtype":"init","session_id":"s-9","model":"m"}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__imux__read_agent","input":{"agent":"%2"}}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"codex is idle; I'll ask it to run the tests."}]}}
{"type":"result","subtype":"success","result":"ok","session_id":"s-9"}
`
	m.feed([]byte(stream[:40]))
	m.feed([]byte(stream[40:]))
	plan := []Action{{Kind: ActSend, Pane: "%2", Who: "codex (api)", CLI: "codex", Text: "run the tests"}}
	m.finished(plan, false, "")
	if m.phase != phPlan || m.session != "s-9" {
		t.Fatalf("phase %v session %q", m.phase, m.session)
	}
	sc := screen(m, 80, 12)
	for _, want := range []string{"› hi there now", "👀 read codex (api)", "codex is idle", "The plan (1 step(s)):", `1. → codex (api): "run the tests"`, "Enter does these 1 step(s)"} {
		if !strings.Contains(sc, want) {
			t.Errorf("screen lacks %q:\n%s", want, sc)
		}
	}
	if c := m.Key("x"); c != cmdNone || m.phase != phPlan {
		t.Error("another key changed the plan")
	}
	if c := m.Key("enter"); c != cmdDo {
		t.Fatalf("enter on the plan = %v", c)
	}
	m.doing()
	m.did(Result{Action: plan[0]})
	m.did(Result{Action: plan[0], Err: ErrGone})
	m.done()
	sc = screen(m, 80, 12)
	if !strings.Contains(sc, `✓ → codex (api): "run the tests"`) || !strings.Contains(sc, "✗ → codex (api)") || m.phase != phAsk {
		t.Errorf("after doing:\n%s", sc)
	}
	if !strings.Contains(sc, "continuing the conversation") {
		t.Errorf("no continuing note:\n%s", sc)
	}

	// Esc drops a plan; Esc stops a run, whose plan is dropped too.
	m.Paste("again")
	m.Key("enter")
	m.started(nil)
	m.finished(plan, false, "")
	if m.Key("esc"); m.phase != phAsk || m.plan != nil {
		t.Error("Esc kept the plan")
	}
	m.Paste("again")
	m.Key("enter")
	m.started(nil)
	if c := m.Key("esc"); c != cmdStop {
		t.Errorf("Esc while running = %v", c)
	}
	m.finished(plan, true, "")
	if m.phase != phAsk || m.plan != nil || !strings.Contains(screen(m, 80, 12), "Stopped: nothing was done.") {
		t.Errorf("stopped run kept a plan: %v", m.plan)
	}
	if c := m.Key("esc"); c != cmdQuit {
		t.Errorf("Esc while asking = %v", c)
	}
	if c := m.Key("ctrl-n"); c != cmdNew || m.session != "" {
		t.Error("Ctrl+N kept the conversation")
	}
}

func TestBarFailures(t *testing.T) {
	i18n.SetLocale("en")
	m := NewModel("", "The Commander needs Claude Code")
	m.Paste("hi")
	if c := m.Key("enter"); c != cmdNone {
		t.Error("asked without Claude")
	}
	if !strings.Contains(screen(m, 60, 10), "needs Claude Code") {
		t.Error("no word about Claude")
	}
	m = NewModel("s-old", "")
	m.Paste("hi")
	m.Key("enter")
	m.started(nil)
	m.feed([]byte("Error: No conversation found with session ID: s-old\n"))
	m.finished(nil, false, "exit status 1")
	sc := screen(m, 80, 12)
	if m.session != "" || !strings.Contains(sc, "No conversation found") || !strings.Contains(sc, "exit status 1") {
		t.Errorf("session %q:\n%s", m.session, sc)
	}
	// Every row fits, however small the popup.
	for _, w := range []int{20, 40, 120} {
		for _, l := range m.Render(w, 6) {
			if n := len([]rune(auto.Clean(l))); n > w+2 {
				t.Errorf("w %d: line %q too wide", w, l)
			}
		}
	}
}
