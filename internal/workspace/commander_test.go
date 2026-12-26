package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agenthook"
	"github.com/hamzayogurtcuoglu/i-mux/internal/commander"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/launch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session/claude"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// locked fails unless spec s is the Commander's: its tools alone, in its
// folder, with none of the user's arguments.
func locked(t *testing.T, s *launch.Spec) {
	t.Helper()
	line := strings.Join(s.Args, "\x00")
	for _, want := range []string{"--tools\x00\x00", "--strict-mcp-config\x00--mcp-config\x00" + commander.MCPFile(), "--permission-mode\x00default\x00", "--settings=" + commander.SettingsFile()} {
		if !strings.Contains(line, want) {
			t.Errorf("not locked, no %q: %q", want, s.Args)
		}
	}
	if strings.Contains(line, "dangerously") || s.Dir != commander.Dir() {
		t.Errorf("spec in %s: %q", s.Dir, s.Args)
	}
}

// TestCommanderSpec: locked, new or resumed, whatever the user's config
// says, and in its folder even when nobody asked for a Commander there.
func TestCommanderSpec(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, _, h := testWS(t)
	w.Cfg.Agents["claude"].Args = []string{"--dangerously-skip-permissions"}
	w.Cfg.Agents["claude"].NewArgs = []string{"--dangerously-skip-permissions", "{prompt}"}
	w.Cfg.Agents["claude"].ResumeArgs = []string{"--dangerously-skip-permissions", "--resume", "{id}"}
	w.Cfg.Commander.Model = "sonnet"
	s, te, err := w.Spec(Launch{Agent: "claude", CWD: h.Project, Commander: true})
	if err != nil {
		t.Fatal(err)
	}
	locked(t, s)
	if !te.Commander || te.SessionID == "" || !slices.Contains(s.Args, te.SessionID) || !slices.Contains(s.Args, "sonnet") || slices.Contains(s.Args, "--resume") {
		t.Errorf("new: %+v %q", te, s.Args)
	}
	var conf struct {
		MCPServers map[string]struct{ Command string } `json:"mcpServers"`
	}
	b, _ := os.ReadFile(commander.MCPFile())
	if json.Unmarshal(b, &conf) != nil || len(conf.MCPServers) != 1 || conf.MCPServers["commander"].Command != w.Self {
		t.Errorf("mcp config %s", b)
	}
	// Its settings tell its tools the mode, with i-mux's other hooks off too.
	b, _ = os.ReadFile(commander.SettingsFile())
	if !strings.Contains(string(b), `"PreToolUse":[{"hooks":[{`) || !strings.Contains(string(b), `"matcher":"mcp__commander__.*"`) || !strings.Contains(string(b), "__hook claude") {
		t.Errorf("settings %s", b)
	}

	for _, l := range []Launch{{Agent: "claude", CWD: h.Project, ResumeID: "s-1", Commander: true}, {Agent: "claude", CWD: commander.Dir(), ResumeID: "s-1"}} {
		s, te, err = w.Spec(l)
		if err != nil {
			t.Fatal(err)
		}
		locked(t, s)
		if !te.Commander || !te.Resumed || te.SessionID != "s-1" || s.Args[len(s.Args)-2] != "--resume" || s.Args[len(s.Args)-1] != "s-1" {
			t.Errorf("resume: %+v %q", te, s.Args)
		}
	}
	for _, l := range []Launch{
		{Agent: "antigravity", CWD: h.Project, Commander: true},
		{Agent: "claude", CWD: h.Project, Commander: true, Fork: true, ResumeID: "s-1", ForkOf: "claude:s-1"},
		{Agent: "claude", CWD: h.Project, Commander: true, Prompt: "x"},
	} {
		if s, _, err := w.Spec(l); err == nil {
			t.Errorf("%+v started %q", l, s.Args)
		}
	}
	// An ordinary Claude is as before.
	w.Cfg.Agents["claude"].Args, w.Cfg.Agents["claude"].NewArgs = nil, config.Default().Agent("claude").NewArgs
	s, te, _ = w.Spec(Launch{Agent: "claude", CWD: h.Project})
	if te.Commander || len(s.Args) != 2 || s.Dir != h.Project || strings.Contains(te.trail(), `"c"`) {
		t.Errorf("ordinary: %+v %q", te, s.Args)
	}
}

func (e TrailEntry) trail() string { return Trail{e}.String() }

// commanderPane is an open Commander whose conversation is on disk.
func commanderPane(t *testing.T, w *WS, f *fakeEngine, h *testutil.Homes) *Pane {
	t.Helper()
	const id = "11111111-2222-4333-8444-555555555555"
	file := filepath.Join(h.Claude, "projects", claude.EncodeCWD(commander.Dir()), id+".jsonl")
	testutil.WriteFile(t, file, []byte(`{"type":"user","sessionId":"`+id+`","cwd":"`+testutil.JSONStr(commander.Dir())+`","timestamp":"2026-11-05T10:00:00Z","uuid":"a","message":{"role":"user","content":"what are my agents doing?"}}`+"\n"))
	if err := os.MkdirAll(commander.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	p := &Pane{ID: "%1", Agent: "claude", CWD: h.Project, Trail: Trail{{Agent: "claude", Start: testutil.FrozenTime.Add(-time.Hour).UnixMilli(), SessionID: id, Commander: true}}}
	f.replies["display-message"], f.replies["list-panes"] = envPaneRow(p), envPaneRow(p)
	if q, err := w.Pane(context.Background(), "%1"); err != nil || !q.IsCommander() {
		t.Fatalf("the trail says no Commander: %+v %v", q, err)
	}
	return p
}

// TestCommanderStaysLocked: a restart with an environment, a restore and
// its conversation picked in History resume it locked.
func TestCommanderStaysLocked(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	i18n.SetLocale("en")
	ctx := context.Background()
	w, f, h := testWS(t)
	p := commanderPane(t, w, f, h)
	id := p.Trail[0].SessionID
	finder := sources.New(config.Default())
	writeEnv(t, "glm", "ANTHROPIC_AUTH_TOKEN="+secret+"\n")
	res, err := w.ApplyEnv(ctx, finder, "%1", "glm", "")
	if err != nil || res.Restart == nil || !res.Restart.Resumed {
		t.Fatalf("restart %+v %v", res, err)
	}
	s := specOf(t, f)
	locked(t, s)
	if !slices.Contains(s.Args, id) || s.Env["ANTHROPIC_AUTH_TOKEN"] != secret {
		t.Errorf("restart: %q", s.Args)
	}
	for _, c := range f.calls {
		if i := slices.Index(c, OptFallback); i > 0 && i+1 < len(c) && c[i+1] != ";" && !strings.HasPrefix(c[i+1], "set") {
			t.Errorf("a fallback, which would start it unlocked: %q", c)
		}
		if slices.Contains(c, "respawn-pane") {
			line := strings.Join(c, " ")
			if !strings.Contains(line, "@imux_cwd "+h.Project) || !strings.Contains(line, sidebar.OptCommander+" 1") || !strings.Contains(line, "@imux_label 🎙️ Commander") || !strings.Contains(line, `"c":true`) {
				t.Errorf("options %s", line)
			}
		}
	}

	// A restore after a reboot.
	f.errs["has-session"] = "can't find session: x"
	f.replies["new-session"], f.replies["list-panes"], f.calls = "%7\n", "", nil
	run := p.Trail[0]
	if _, err := w.Restore(ctx, finder, &ProjectSnap{Dir: h.Project, Tabs: []TabSnap{{Panes: []PaneSnap{{Agent: "claude", Run: &run}}}}}); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(f.calls, func(c []string) bool { return slices.Contains(c, "new-session") })
	s = execSpec(t, f.calls[i])
	locked(t, s)
	if !slices.Contains(s.Args, id) {
		t.Errorf("restore: %q", s.Args)
	}

	// Its conversation picked in History, in another agent's pane.
	q := &Pane{ID: "%2", Agent: "antigravity", CWD: h.Project, Trail: Trail{{Agent: "antigravity", Start: 1}}}
	f.replies["display-message"], f.replies["list-panes"], f.calls = envPaneRow(q), envPaneRow(q), nil
	if _, err := w.Switch(ctx, finder, SwitchReq{Pane: "%2", To: "claude", From: &session.Ref{Agent: "claude", ID: id, CWD: commander.Dir()}}); err != nil {
		t.Fatal(err)
	}
	locked(t, specOf(t, f))
}

// TestCommanderNotReplaced: another agent opens beside it, fresh; it is not
// forked, and going back to Claude in its pane later starts an ordinary one.
func TestCommanderNotReplaced(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	ctx := context.Background()
	w, f, h := testWS(t)
	i18n.SetLocale("en")
	commanderPane(t, w, f, h)
	finder := sources.New(config.Default())
	f.replies["split-window"] = "%9\n"
	res, err := w.Switch(ctx, finder, SwitchReq{Pane: "%1", To: "antigravity"})
	if err != nil || res.Pane != "%9" || !res.Fresh || res.Handoff != "" {
		t.Fatalf("switch %+v %v", res, err)
	}
	for _, c := range f.calls {
		if slices.Contains(c, "respawn-pane") {
			t.Fatalf("the Commander was replaced: %q", c)
		}
	}
	if _, err := w.Fork(ctx, finder, ForkReq{Pane: "%1"}); !errors.Is(err, ErrCommanderFork) || ForkError("claude", err) != i18n.T("commander.no_fork") {
		t.Errorf("fork: %v", err)
	}
	if _, err := w.Fork(ctx, finder, ForkReq{Pane: "%1", From: &session.Ref{Agent: "claude", ID: "x", CWD: commander.Dir()}}); !errors.Is(err, ErrCommanderFork) {
		t.Errorf("fork from History: %v", err)
	}
	p, _ := w.Pane(ctx, "%1")
	for _, it := range w.PaneMenu(p, "").Items {
		if strings.Contains(it.Cmd, " switch ") || strings.Contains(it.Cmd, "--fork") {
			t.Errorf("menu item %+v", it)
		}
	}
	// It exited: its pane is a shell's; Claude there is a new, ordinary one.
	sh := &Pane{ID: "%1", CWD: h.Project, Trail: p.Trail}
	f.replies["display-message"], f.replies["list-panes"], f.calls = envPaneRow(sh), envPaneRow(sh), nil
	res, err = w.Switch(ctx, finder, SwitchReq{Pane: "%1", To: "claude"})
	if err != nil || !res.Fresh || res.Resumed {
		t.Fatalf("back to claude: %+v %v", res, err)
	}
	if s := specOf(t, f); slices.Contains(s.Args, "--tools") || slices.Contains(s.Args, "--resume") || s.Dir != h.Project {
		t.Errorf("back to claude: %q in %s", s.Args, s.Dir)
	}
}

// TestPlaceMenuCommander: the 🎙️ row, off unless turned on, for Claude
// alone; it flips and opens the menu again, and every place passes it on.
func TestPlaceMenuCommander(t *testing.T) {
	i18n.SetLocale("en")
	w, _, _ := testWS(t)
	writeEnv(t, "glm", "TOKEN=x\n")
	p := &Pane{ID: "%3", CWD: "/x"}
	row := func(m *Menu) MenuItem {
		for _, it := range m.Items {
			if strings.HasPrefix(it.Name, "🎙️") {
				return it
			}
		}
		return MenuItem{}
	}
	for _, id := range []string{"codex", "antigravity", "copilot", "opencode", ShellAgent} {
		if it := row(w.PlaceMenu(p, "c1", id, "", true)); it.Name != "" {
			t.Errorf("%s: %+v", id, it)
		}
		if m := w.PlaceMenu(p, "c1", id, "", true); strings.Contains(cmdOf(m, "r"), "--commander") {
			t.Errorf("%s opens as the Commander: %q", id, cmdOf(m, "r"))
		}
	}
	off := w.PlaceMenu(p, "c1", "claude", "", false)
	if it := row(off); it.Name != "🎙️ As the Commander: off" || !strings.Contains(it.Cmd, "__menu --place claude --commander --pane %3 --client c1") {
		t.Errorf("off: %+v", it)
	}
	for _, it := range off.Items {
		if it.Key != "m" && strings.Contains(it.Cmd, "--commander") {
			t.Errorf("off, yet %+v", it)
		}
	}
	on := w.PlaceMenu(p, "c1", "claude", "glm", true)
	if it := row(on); it.Name != "🎙️ As the Commander: on" || !strings.Contains(it.Cmd, "__menu --place claude --env glm --pane %3") || strings.Contains(it.Cmd, "--commander") {
		t.Errorf("on: %+v", it)
	}
	for key, want := range map[string]string{
		"r": "split claude -h --env glm --commander --pane %3", "l": "split claude -h --before --env glm --commander", "d": "split claude -v --env glm --commander",
		"u": "split claude -v --before --env glm --commander", "t": "tab claude --env glm --commander --pane %3", "0": "__menu --place claude --commander --pane %3", "w": "",
	} {
		if c := cmdOf(on, key); want == "" && c != "" || !strings.Contains(c, want) {
			t.Errorf("on, %s: %q, want %q", key, c, want)
		}
	}
	// A project without agents has no places: the Commander has its own row.
	empty := &Pane{ID: "%4", CWD: "/x", Role: sidebar.RoleEmpty}
	if it := row(w.NewAgentMenu(empty, "", "")); !strings.Contains(it.Cmd, "split claude -h --commander --pane %4") {
		t.Errorf("empty: %+v", it)
	}
}

func TestOpenCommander(t *testing.T) {
	w, f, _ := testWS(t)
	pane := func(id, sess, start string, commander bool, dead string) string {
		tr := `[{"a":"claude","s":1}]`
		if commander {
			tr = `[{"a":"claude","s":1,"c":true}]`
		}
		return strings.Join([]string{id, "claude", start, "/x", "/x", "", dead, sess, "@1", "node", "", "", tr}, "\t") + "\n"
	}
	here := &Pane{ID: "%1", Session: "api"}
	for _, c := range []struct{ rows, want string }{
		{pane("%1", "api", "1", false, "0"), ""},
		{pane("%1", "api", "1", false, "0") + pane("%2", "api", "2", true, "1"), ""},
		{pane("%2", "web", "2", true, "0") + pane("%3", "web", "3", true, "0"), "%3"},
		{pane("%2", "api", "2", true, "0") + pane("%3", "web", "3", true, "0"), "%2"},
	} {
		f.replies["list-panes"] = c.rows
		got := ""
		if p, err := w.OpenCommander(context.Background(), here); err != nil {
			t.Fatal(err)
		} else if p != nil {
			got = p.ID
		}
		if got != c.want {
			t.Errorf("open Commander %q, want %q:\n%s", got, c.want, c.rows)
		}
	}
}

// TestCommanderMode: the hook's mode goes to the pane and is taken once.
func TestCommanderMode(t *testing.T) {
	w, f, _ := testWS(t)
	ctx := context.Background()
	f.replies["display-message"] = "claude\t\t[]\n"
	if err := w.ReportHook(ctx, "%1", "claude", agenthook.Report{Mode: "auto"}); err != nil {
		t.Fatal(err)
	}
	if c := strings.Join(f.calls[len(f.calls)-1], " "); !strings.HasSuffix(c, "set-option -p -q -t %1 @imux_commander_mode auto") {
		t.Errorf("hook ran %q", c)
	}
	f.replies["display-message"] = "auto\n"
	if m := w.TakeCommanderMode(ctx, "%1"); m != "auto" {
		t.Errorf("mode %q", m)
	}
	if c := strings.Join(f.calls[len(f.calls)-1], " "); !strings.Contains(c, "set-option -p -q -u -t %1 @imux_commander_mode") {
		t.Errorf("not taken: %q", c)
	}
	f.errs["display-message"] = "no such pane"
	if m := w.TakeCommanderMode(ctx, "%1"); m != "" {
		t.Errorf("no pane: %q", m)
	}
}
