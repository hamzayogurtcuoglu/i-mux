package mcpconf

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The files as each CLI wrote them (D123: checked by running each installed
// CLI's `mcp add` in an empty home).
const (
	claudeJSON = `{"numStartups":3,"mcpServers":{"github":{"type":"stdio","command":"gh-mcp","args":["--ro"],"env":{"GITHUB_TOKEN":"secret"}},"docs":{"type":"http","url":"https://example.com/mcp","headers":{"Authorization":"Bearer x"}}},
"projects":{"/work/api":{"mcpServers":{"pg":{"type":"stdio","command":"pg-mcp","args":[],"env":{}}}}}}`
	codexTOML    = "model = \"o3\"\n\n[mcp_servers.github]\ncommand = \"gh-mcp\"\nargs = [\"--ro\"]\n\n[mcp_servers.github.env]\nGITHUB_TOKEN = \"secret\"\n"
	copilotJSON  = `{"mcpServers":{"playwright":{"tools":["*"],"type":"local","command":"npx","args":["-y","@playwright/mcp"],"env":{}}}}`
	agyJSON      = `{"mcpServers":{"github":{"args":["--ro"],"command":"gh-mcp","disabled":false,"env":{"GITHUB_TOKEN":"secret"}},"api":{"disabled":true,"headers":{"A":"b"},"serverUrl":"https://example.com/x"}}}`
	openCodeJSON = `{"$schema":"https://opencode.ai/config.json","mcp":{"servers":{"imux":{"type":"local","command":["/opt/imux","mcp","serve"],"environment":{}},"remote1":{"type":"remote","url":"https://example.com/mcp","headers":{"Authorization":"x"}}}}}`
	mcpJSON      = `{"mcpServers":{"lint":{"command":"lint-mcp"}}}`
)

type call struct {
	bin  string
	args []string
}

func newStore(t *testing.T) (*Store, *[]call) {
	t.Helper()
	home := t.TempDir()
	cwd := "/work/api"
	write := func(rel, body string) {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".claude.json", claudeJSON)
	write(".codex/config.toml", codexTOML)
	write(".copilot/mcp-config.json", copilotJSON)
	write(".gemini/config/mcp_config.json", agyJSON)
	write(".config/opencode/opencode.json", openCodeJSON)
	var calls []call
	s := &Store{
		Home: home, CWD: cwd, Env: func(string) string { return "" },
		Bins: map[string]string{Claude: "/bin/claude", Codex: "/bin/codex", Copilot: "/bin/copilot", Antigravity: "/bin/agy", OpenCode: "/bin/opencode"},
		Run: func(_ context.Context, bin string, args ...string) ([]byte, error) {
			calls = append(calls, call{bin, args})
			return nil, nil
		},
		Now: func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) },
	}
	return s, &calls
}

func names(specs []Spec) string {
	var n []string
	for _, s := range specs {
		n = append(n, s.Scope+":"+s.Name)
	}
	return strings.Join(n, " ")
}

// TestList (D123): every CLI's servers from its own file, user-level first,
// the project's after; commands, URLs, Antigravity's serverUrl and
// OpenCode's command array read as one shape.
func TestList(t *testing.T) {
	s, _ := newStore(t)
	l := s.List()
	want := map[string]string{
		Claude:      "user:docs user:github project:pg",
		Codex:       "user:github",
		Copilot:     "user:playwright",
		Antigravity: "user:api user:github",
		OpenCode:    "user:imux user:remote1",
	}
	for cli, w := range want {
		if got := names(l[cli]); got != w {
			t.Errorf("%s: %q, want %q", cli, got, w)
		}
	}
	gh := l[Codex][0]
	if gh.Command != "gh-mcp" || !reflect.DeepEqual(gh.Args, []string{"--ro"}) || gh.Env["GITHUB_TOKEN"] != "secret" {
		t.Fatalf("codex github: %+v", gh)
	}
	if api := l[Antigravity][0]; api.URL != "https://example.com/x" || !api.Disabled {
		t.Fatalf("antigravity api: %+v", api)
	}
	if im := l[OpenCode][0]; im.Command != "/opt/imux" || !reflect.DeepEqual(im.Args, []string{"mcp", "serve"}) {
		t.Fatalf("opencode imux: %+v", im)
	}
	// The project's .mcp.json, for Claude and Copilot.
	if err := os.MkdirAll(filepath.Join(s.Home, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.CWD = filepath.Join(s.Home, "proj")
	if err := os.WriteFile(filepath.Join(s.CWD, ".mcp.json"), []byte(mcpJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	l = s.List()
	if !strings.Contains(names(l[Claude]), "project:lint") || !strings.Contains(names(l[Copilot]), "project:lint") {
		t.Fatalf("the project's .mcp.json: %v / %v", names(l[Claude]), names(l[Copilot]))
	}
	// Not installed: not listed.
	delete(s.Bins, Copilot)
	if _, ok := s.List()[Copilot]; ok {
		t.Fatal("a CLI that is not installed listed")
	}
}

// TestTable: one row per server across the CLIs, i-mux's own first; a
// row's source is a user-level entry.
func TestTable(t *testing.T) {
	s, _ := newStore(t)
	rows := Table(s.List())
	var got []string
	for _, r := range rows {
		var in []string
		for _, c := range CLIs {
			if _, ok := r.In[c]; ok {
				in = append(in, c)
			}
		}
		got = append(got, r.Name+"="+strings.Join(in, ","))
	}
	want := "imux=opencode api=antigravity docs=claude github=claude,codex,antigravity playwright=copilot remote1=opencode pg=claude"
	if strings.Join(got, " ") != want {
		t.Fatalf("table:\n%s\nwant\n%s", strings.Join(got, " "), want)
	}
	src, ok := rows[3].Source()
	if !ok || src.Command != "gh-mcp" || src.Env["GITHUB_TOKEN"] != "secret" {
		t.Fatalf("github's source: %+v", src)
	}
	if _, ok := rows[len(rows)-1].Source(); ok {
		t.Fatal("a project-only server has a user-level source")
	}
}

// TestAdd: each CLI's own command with its own flags, the environment and
// headers passed on; Codex refuses a URL.
func TestAdd(t *testing.T) {
	s, calls := newStore(t)
	ctx := context.Background()
	stdio := Spec{Name: "github", Command: "gh-mcp", Args: []string{"--ro"}, Env: map[string]string{"GITHUB_TOKEN": "secret"}}
	remote := Spec{Name: "docs", URL: "https://example.com/mcp", Headers: map[string]string{"Authorization": "Bearer x"}}
	for _, c := range CLIs {
		if err := s.Add(ctx, c, stdio); err != nil {
			t.Fatalf("%s: %v", c, err)
		}
	}
	for _, c := range CLIs {
		err := s.Add(ctx, c, remote)
		if c == Codex {
			if !errors.Is(err, ErrNoURL) {
				t.Fatalf("codex URL: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s remote: %v", c, err)
		}
	}
	want := []string{
		`/bin/claude mcp add-json -s user github {"args":["--ro"],"command":"gh-mcp","env":{"GITHUB_TOKEN":"secret"},"type":"stdio"}`,
		"/bin/codex mcp add --env GITHUB_TOKEN=secret github -- gh-mcp --ro",
		"/bin/copilot mcp add --env GITHUB_TOKEN=secret github -- gh-mcp --ro",
		"/bin/agy mcp add --env GITHUB_TOKEN=secret github -- gh-mcp --ro",
		"/bin/opencode mcp add --global --env GITHUB_TOKEN=secret github -- gh-mcp --ro",
		`/bin/claude mcp add-json -s user docs {"headers":{"Authorization":"Bearer x"},"type":"http","url":"https://example.com/mcp"}`,
		"/bin/copilot mcp add --transport http --header Authorization: Bearer x docs https://example.com/mcp",
		"/bin/agy mcp add --header Authorization: Bearer x docs https://example.com/mcp",
		"/bin/opencode mcp add --global --url https://example.com/mcp --header Authorization=Bearer x docs",
	}
	var got []string
	for _, c := range *calls {
		got = append(got, c.bin+" "+strings.Join(c.args, " "))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	delete(s.Bins, Codex)
	if err := s.Add(ctx, Codex, stdio); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("not installed: %v", err)
	}
}

// TestRemove: the CLIs' own remove; OpenCode's entry taken out of its JSON
// after a backup, the rest of the file kept; JSON with comments refused.
func TestRemove(t *testing.T) {
	s, calls := newStore(t)
	ctx := context.Background()
	for _, c := range CLIs {
		if err := s.Remove(ctx, c, "imux"); err != nil {
			t.Fatalf("%s: %v", c, err)
		}
	}
	var got []string
	for _, c := range *calls {
		got = append(got, c.bin+" "+strings.Join(c.args, " "))
	}
	if strings.Join(got, "\n") != "/bin/claude mcp remove -s user imux\n/bin/codex mcp remove imux\n/bin/copilot mcp remove imux\n/bin/agy mcp remove imux" {
		t.Fatalf("calls:\n%s", strings.Join(got, "\n"))
	}
	oc := filepath.Join(s.Home, ".config", "opencode", "opencode.json")
	var doc map[string]any
	b, _ := os.ReadFile(oc)
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	servers := doc["mcp"].(map[string]any)["servers"].(map[string]any)
	if _, ok := servers["imux"]; ok || servers["remote1"] == nil || doc["$schema"] == nil {
		t.Fatalf("opencode.json after: %s", b)
	}
	if bak, err := os.ReadFile(oc + ".imux-20261129-120000.bak"); err != nil || string(bak) != openCodeJSON {
		t.Fatalf("backup: %v %q", err, bak)
	}
	if err := os.WriteFile(oc, []byte("{ // a comment\n \"mcp\": {}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(ctx, OpenCode, "remote1"); !errors.Is(err, ErrNotPlain) {
		t.Fatalf("JSONC: %v", err)
	}
}

// TestHomes: the agents' home overrides and CLAUDE_CONFIG_DIR, CODEX_HOME,
// COPILOT_HOME and XDG_CONFIG_HOME are where the files are read.
func TestHomes(t *testing.T) {
	s, _ := newStore(t)
	env := map[string]string{
		"CLAUDE_CONFIG_DIR": "/c", "CODEX_HOME": "/x", "COPILOT_HOME": "/p", "XDG_CONFIG_HOME": "/cfg",
	}
	s.Env = func(k string) string { return env[k] }
	got := []string{s.claudeFile(), s.codexFile(), s.copilotFile(), s.openCodeFile()}
	want := []string{filepath.Join("/c", ".claude.json"), filepath.Join("/x", "config.toml"), filepath.Join("/p", "mcp-config.json"), filepath.Join("/cfg", "opencode", "opencode.json")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("files: %v", got)
	}
	s.ClaudeDir, s.CodexHome, s.CopilotHome = "/oc", "/ox", "/op"
	if s.claudeFile() != filepath.Join("/oc", ".claude.json") || s.codexFile() != filepath.Join("/ox", "config.toml") || s.copilotFile() != filepath.Join("/op", "mcp-config.json") {
		t.Fatal("the config's homes do not win")
	}
}
