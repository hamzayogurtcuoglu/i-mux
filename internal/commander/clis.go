package commander

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/launch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// The other CLIs as the Commander (D225): each is kept to the tools here by
// its own means. They are told to run them without a question of their own,
// as i-mux asks (ModeAsk).

// CLIs are the agent CLIs that can be locked to the Commander's tools.
var CLIs = []session.AgentID{session.Claude, session.Antigravity, session.Copilot, session.Codex, session.OpenCode}

// Run is one run of a CLI as the Commander.
type Run struct {
	Self      string
	Resume    string   // the conversation to continue, "" a new one
	SessionID string   // a new conversation's id, where the CLI takes one
	Servers   []string // the user's own MCP servers in this CLI, to turn off
	Features  []string // Codex's features to turn off (CodexFeatures)
}

// callWait is how long a CLI waits for a tool: longer than the user may
// take to answer (AskWait).
const callWait = AskWait + 2*time.Minute

func toolNames() []string {
	out := make([]string, 0, len(toolList))
	for _, t := range toolList {
		n, _ := t["name"].(string)
		out = append(out, n)
	}
	return out
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// CodexMin is the oldest Codex these arguments lock (measured: 0.38 keeps
// its shell and the user's servers, 0.80 a web search the user turned on;
// 0.100 and later none of them).
const CodexMin = "0.100.0"

// codexOff are Codex's own tools and what brings it more.
var codexOff = []string{
	"shell_tool", "unified_exec", "view_image", "multi_agent", "apps", "plugins", "goals", "browser_use", "computer_use",
	"in_app_browser", "image_generation", "tool_suggest", "skill_mcp_dependency_install", "code_mode",
}

// CodexFeatures are the ones of codexOff a Codex has, from what its
// `features list` prints: it does not start with one it does not know. ok is
// false when its shell is not among them, so that it cannot be left out.
func CodexFeatures(list string) (have []string, ok bool) {
	for line := range strings.Lines(list) {
		if f := strings.Fields(line); len(f) > 0 && slices.Contains(codexOff, f[0]) {
			have = append(have, f[0])
		}
	}
	return have, slices.Contains(have, "shell_tool")
}

const codexScreen = "codex_tui"

// codexServer is a server name Codex takes; it starts no other.
var codexServer = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// CodexArgs lock Codex. It gives a server only a few variables of its own
// environment: the pane's are filled in when the run starts (launch.EnvMark).
func CodexArgs(r Run) []string {
	var a []string
	set := func(k, v string) { a = append(a, "-c", k+"="+v) }
	server := "mcp_servers." + ServerName + "."
	set(server+"command", quote(r.Self))
	set(server+"args", `["__commander-mcp"]`)
	set(server+"env", launch.EnvMark)
	set(server+"tool_timeout_sec", strconv.Itoa(int(callWait/time.Second)))
	set(server+"default_tools_approval_mode", `"approve"`)
	// Its screen brings a server of its own, which starts and messages other
	// conversations: one of that name turned off keeps it out.
	set("mcp_servers."+codexScreen+".command", quote(r.Self))
	set("mcp_servers."+codexScreen+".enabled", "false")
	for _, s := range r.Servers {
		if s != ServerName && s != codexScreen && codexServer.MatchString(s) {
			set("mcp_servers."+s+".enabled", "false")
		}
	}
	for _, f := range r.Features {
		set("features."+f, "false")
	}
	set("web_search", `"disabled"`)
	a = append(a, "-s", "read-only", "-a", "never")
	if r.Resume != "" {
		a = append(a, "resume", r.Resume)
	}
	return a
}

// CopilotArgs lock Copilot to the tools it is given by name.
func CopilotArgs(r Run) []string {
	names := toolNames()
	for i, t := range names {
		names[i] = ServerName + "-" + t
	}
	a := []string{
		"--additional-mcp-config", "@" + filepath.Join(Dir(), copilotFile),
		"--disable-builtin-mcps", "--available-tools=" + strings.Join(names, ","), "--allow-tool=" + ServerName,
		"--no-ask-user", "--mode", "interactive",
	}
	if r.Resume != "" {
		a = append(a, "--resume", r.Resume)
	}
	return a
}

// AntigravityArgs lock Antigravity: an agent without tools of its own, and
// settings that deny them all the same.
func AntigravityArgs(r Run) []string {
	a := []string{"--no-server", "--settings", filepath.Join(Dir(), antigravityFile), "--agent", ServerName}
	if r.Resume != "" {
		a = append(a, "--conversation", r.Resume)
	}
	return a
}

// OpenCodeArgs run OpenCode with a server of its own: its shared one does
// not have this pane's environment. Its lock is in its file.
func OpenCodeArgs(r Run) []string {
	id := r.Resume
	if id == "" {
		id = r.SessionID
	}
	return []string{"--standalone", "--session", id}
}

const (
	copilotFile     = "copilot-mcp.json"
	antigravityFile = "antigravity-settings.json"
)

// Files are the files, by their path in Dir, a CLI other than Claude Code
// reads when it runs as the Commander.
func Files(id session.AgentID, r Run) (map[string][]byte, error) {
	server := func(more map[string]any) map[string]any {
		m := map[string]any{"command": r.Self, "args": []string{"__commander-mcp"}}
		for k, v := range more {
			m[k] = v
		}
		return m
	}
	servers := func(s map[string]any) any {
		return map[string]any{"mcpServers": map[string]any{ServerName: s}}
	}
	docs := map[string]any{}
	out := map[string][]byte{instructionsFile: []byte(Prompt + "\n")}
	switch id {
	case session.Codex: // its arguments say it all
	case session.Copilot:
		docs[copilotFile] = servers(server(map[string]any{"type": "local", "tools": []string{"*"}, "timeout": callWait.Milliseconds()}))
	case session.Antigravity:
		out = map[string][]byte{
			filepath.Join(".agents", "agents", ServerName+".md"): []byte("---\nname: " + ServerName + "\ndescription: i-mux's Commander\n" +
				"excludeDefaultComponents: true\nmainAgent: true\nsubagent: false\ntools: []\n---\n" + Prompt + "\n"),
		}
		tools := map[string]any{} // offered as they are, not behind a call it would have to look up in files
		for _, t := range toolNames() {
			tools[t] = map[string]any{"eager": true}
		}
		docs[filepath.Join(".agents", "mcp_config.json")] = servers(server(map[string]any{"timeoutSeconds": int(callWait / time.Second), "tools": tools}))
		deny := []string{"command(*)", "read_file(*)", "write_file(*)", "read_url(*)", "execute_url(*)"}
		own := slices.Clone(r.Servers)
		slices.Sort(own)
		for _, s := range slices.Compact(own) {
			if s != ServerName {
				deny = append(deny, "mcp("+s+"/*)")
			}
		}
		docs[antigravityFile] = map[string]any{
			"toolPermission": "request-review",
			"permissions":    map[string]any{"allow": []string{"mcp(" + ServerName + "/*)"}, "deny": deny},
		}
	case session.OpenCode:
		rule := func(action, resource, effect string) map[string]string {
			return map[string]string{"action": action, "resource": resource, "effect": effect}
		}
		only := []any{rule("*", "*", "deny"), rule(ServerName+"_*", "*", "allow")} // the last that matches wins
		docs["opencode.json"] = map[string]any{
			"$schema":       "https://opencode.ai/config.json",
			"default_agent": ServerName,
			"agents":        map[string]any{ServerName: map[string]any{"description": "i-mux's Commander", "mode": "primary", "permissions": only}},
			"permissions":   only,
			"policies": []any{
				rule("tool.use", "*", "deny"), rule("tool.use", ServerName+"_*", "allow"),
				rule("mcp.use", "*", "deny"), rule("mcp.use", ServerName, "allow"), rule("skill.use", "*", "deny"),
			},
			"mcp": map[string]any{"servers": map[string]any{ServerName: map[string]any{
				"type": "local", "command": []string{r.Self, "__commander-mcp"}, "codemode": false,
				"timeout": map[string]any{"execution": callWait.Milliseconds()},
			}}},
		}
	default:
		return nil, nil
	}
	for name, d := range docs {
		b, err := json.MarshalIndent(d, "", "  ")
		if err != nil {
			return nil, err
		}
		out[name] = b
	}
	return out, nil
}

// instructionsFile is what Codex, Copilot and OpenCode read in the folder
// they run in: here i-mux's own (Dir), never a project's.
const instructionsFile = "AGENTS.md"
