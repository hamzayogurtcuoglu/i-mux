package commander

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/launch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

func files(t *testing.T, id string, r Run) map[string]string {
	t.Helper()
	fs, err := Files(session.AgentID(id), r)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for n, b := range fs {
		out[filepath.ToSlash(n)] = string(b)
		if strings.HasSuffix(n, ".json") && !json.Valid(b) {
			t.Errorf("%s: %s is no JSON: %s", id, n, b)
		}
	}
	return out
}

func has(t *testing.T, what, in string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(in, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, in)
		}
	}
}

// TestCodexLock: its own tools and the user's servers off, its sandbox
// read-only, the Commander's server allowed and given the pane's variables.
func TestCodexLock(t *testing.T) {
	r := Run{Self: `C:\Program Files\imux.exe`, Servers: []string{"github", "commander", "bad name", `x".y`}, Features: []string{"shell_tool", "apps"}}
	args := CodexArgs(r)
	line := strings.Join(args, "\n")
	has(t, "codex", line,
		`mcp_servers.commander.command="C:\\Program Files\\imux.exe"`, `mcp_servers.commander.args=["__commander-mcp"]`, "mcp_servers.commander.env="+launch.EnvMark,
		"mcp_servers.commander.tool_timeout_sec=720", `mcp_servers.commander.default_tools_approval_mode="approve"`, "mcp_servers.github.enabled=false", "mcp_servers.codex_tui.enabled=false",
		"features.shell_tool=false", "features.apps=false", `web_search="disabled"`, "-s\nread-only\n-a\nnever")
	if strings.Contains(line, "commander.enabled") || strings.Contains(line, "bad name") || strings.Contains(line, `x"`) || strings.Contains(line, "resume") || strings.Contains(line, "plugins") {
		t.Errorf("codex: %s", line)
	}
	r.Resume = "s-1"
	if a := CodexArgs(r); !slices.Equal(a[len(a)-2:], []string{"resume", "s-1"}) {
		t.Errorf("resume: %q", a)
	}
	if fs := files(t, "codex", r); len(fs) != 1 || !strings.HasPrefix(fs["AGENTS.md"], "You are i-mux's Commander") {
		t.Errorf("files %v", fs)
	}
}

// TestCodexFeatures: only what this Codex has is turned off, and a Codex
// whose shell cannot be is told apart.
func TestCodexFeatures(t *testing.T) {
	have, ok := CodexFeatures("apps   stable  true\nshell_tool   stable   true\n\nnew_thing  under development  false\nmulti_agent stable true\n")
	if !ok || !slices.Equal(have, []string{"apps", "shell_tool", "multi_agent"}) {
		t.Errorf("%v %v", have, ok)
	}
	for _, list := range []string{"", "apps stable true\n", "error: unrecognized subcommand 'features'\n"} {
		if have, ok := CodexFeatures(list); ok {
			t.Errorf("%q: %v", list, have)
		}
	}
}

func TestCopilotLock(t *testing.T) {
	r := Run{Self: "/x/imux"}
	args := CopilotArgs(r)
	tools := ""
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--available-tools="); ok {
			tools = v
		}
	}
	names := strings.Split(tools, ",")
	if len(names) != len(toolList) || names[0] != "commander-list_agents" || slices.ContainsFunc(names, func(n string) bool { return !strings.HasPrefix(n, "commander-") }) {
		t.Errorf("tools %q", tools)
	}
	has(t, "copilot", strings.Join(args, "\n"), "--disable-builtin-mcps", "--allow-tool=commander\n", "@"+filepath.Join(Dir(), "copilot-mcp.json"))
	fs := files(t, "copilot", r)
	has(t, "its servers", fs["copilot-mcp.json"], `"command": "/x/imux"`, `"__commander-mcp"`, `"timeout": 720000`)
	has(t, "its instructions", fs["AGENTS.md"], "You are i-mux's Commander")
	r.Resume = "s-1"
	if a := CopilotArgs(r); !slices.Equal(a[len(a)-2:], []string{"--resume", "s-1"}) {
		t.Errorf("resume: %q", a)
	}
}

func TestAntigravityLock(t *testing.T) {
	r := Run{Self: "/x/imux", Servers: []string{"github", "commander", "github"}}
	fs := files(t, "antigravity", r)
	var s struct {
		ToolPermission string
		Permissions    struct{ Allow, Deny []string }
	}
	if err := json.Unmarshal([]byte(fs["antigravity-settings.json"]), &s); err != nil {
		t.Fatal(err)
	}
	if s.ToolPermission != "request-review" || !slices.Equal(s.Permissions.Allow, []string{"mcp(commander/*)"}) ||
		!slices.Equal(s.Permissions.Deny, []string{"command(*)", "read_file(*)", "write_file(*)", "read_url(*)", "execute_url(*)", "mcp(github/*)"}) {
		t.Errorf("settings %+v", s)
	}
	has(t, "its agent", fs[".agents/agents/commander.md"], "name: commander\n", "excludeDefaultComponents: true\n", "tools: []\n---\nYou are i-mux's Commander")
	has(t, "its servers", fs[".agents/mcp_config.json"], `"timeoutSeconds": 720`, `"list_agents": {`, `"scroll": {`)
	if n := strings.Count(fs[".agents/mcp_config.json"], `"eager": true`); n != len(toolList) {
		t.Errorf("%d tools offered as they are, want %d", n, len(toolList))
	}
	if _, ok := fs["AGENTS.md"]; ok {
		t.Error("its instructions are there twice")
	}
	r.Resume = "s-1"
	has(t, "args", strings.Join(AntigravityArgs(r), "\n"), "--no-server\n--settings\n"+filepath.Join(Dir(), "antigravity-settings.json")+"\n--agent\ncommander\n--conversation\ns-1")
}

func TestOpenCodeLock(t *testing.T) {
	r := Run{Self: "/x/imux", SessionID: "ses_imux1"}
	if a := OpenCodeArgs(r); !slices.Equal(a, []string{"--standalone", "--session", "ses_imux1"}) {
		t.Errorf("args %q", a)
	}
	r.Resume = "s-1"
	if a := OpenCodeArgs(r); a[2] != "s-1" {
		t.Errorf("resume %q", a)
	}
	type rule struct{ Action, Resource, Effect string }
	var c struct {
		Default     string `json:"default_agent"`
		Permissions []rule
		Policies    []rule
		Agents      map[string]struct{ Permissions []rule }
		MCP         struct {
			Servers map[string]struct {
				Command  []string
				Codemode *bool
				Timeout  struct{ Execution int }
			}
		}
	}
	if err := json.Unmarshal([]byte(files(t, "opencode", r)["opencode.json"]), &c); err != nil {
		t.Fatal(err)
	}
	only := []rule{{"*", "*", "deny"}, {"commander_*", "*", "allow"}}
	if c.Default != "commander" || !slices.Equal(c.Permissions, only) || !slices.Equal(c.Agents["commander"].Permissions, only) {
		t.Errorf("permissions %+v", c)
	}
	if len(c.Policies) != 5 || c.Policies[0] != (rule{"tool.use", "*", "deny"}) || c.Policies[1] != (rule{"tool.use", "commander_*", "allow"}) {
		t.Errorf("policies %+v", c.Policies)
	}
	if s := c.MCP.Servers["commander"]; !slices.Equal(s.Command, []string{"/x/imux", "__commander-mcp"}) || s.Codemode == nil || *s.Codemode || s.Timeout.Execution != 720000 {
		t.Errorf("server %+v", s)
	}
}

// TestAskMode (D225): for a CLI that does not ask, i-mux asks once before
// each acting tool; Auto, chosen there, ends it, and what is always asked
// still is, without that choice.
func TestAskMode(t *testing.T) {
	i18n.SetLocale("en")
	ctx := context.Background()
	send := map[string]any{"agent": "%2 codex (api)", "message": "run the tests"}
	closing := map[string]any{"agent": "%3 Reviewer · claude (web)"}
	for _, c := range []struct {
		name string
		args map[string]any
		ask  string
		auto bool // offered
	}{
		{ActSend, send, `→ codex (api): "run the tests"`, true},
		{ActKeys, map[string]any{"agent": "%1 claude (api)", "keys": []any{"1"}}, "press 1 in claude (api)", true},
		{ActNew, map[string]any{"agent": "%2 codex (api)", "cli": "gemini", "environment": "glm", "message": "review"}, `open a new gemini in api · 🔑 glm: "review"`, true},
		{ActEnv, map[string]any{"agent": "%2 codex (api)", "environment": "none"}, "restart codex (api) with environment -", true},
		{ActClose, closing, "close Reviewer", false},
	} {
		for _, ok := range []bool{false, true} {
			f := newFake()
			f.each = true
			if ok {
				f.answer = yes
			}
			a := server(f).Call(ctx, c.name, c.args)
			if len(f.asked) != 1 || !strings.Contains(strings.Join(f.asked[0].Text, " "), c.ask) || (len(f.asked[0].Choices) == 2) != c.auto {
				t.Errorf("%s asked %+v, want %q", c.name, f.asked, c.ask)
			}
			if a.Err == ok || (len(f.did) == 1) != ok || !f.each {
				t.Errorf("%s, yes %v: %q, did %q, still asks %v", c.name, ok, a.Text, f.did, f.each)
			}
		}
	}
	f := newFake()
	f.each, f.answer = true, func(_ context.Context, q Question) (int, error) { return len(q.Choices) - 1, nil }
	s := server(f)
	for range 2 {
		if a := s.Call(ctx, ActSend, send); a.Err {
			t.Error(a.Text)
		}
	}
	if len(f.asked) != 1 || len(f.did) != 2 || f.each {
		t.Errorf("Auto: asked %d times, did %q", len(f.asked), f.did)
	}
	if a := s.Call(ctx, ActClose, closing); a.Err || len(f.asked) != 2 {
		t.Errorf("closing in Auto: %q, asked %d", a.Text, len(f.asked))
	}
	// Looking is never asked.
	f = newFake()
	f.each = true
	if a := server(f).Call(ctx, "list_agents", nil); a.Err || len(f.asked) != 0 {
		t.Errorf("looking: %q %v", a.Text, f.asked)
	}
}
