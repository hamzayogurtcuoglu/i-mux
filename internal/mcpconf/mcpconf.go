// Package mcpconf is every CLI's MCP servers in one place (D123): it reads
// each CLI's own files, where each keeps them, and writes only through
// each CLI's own `mcp` command, so each keeps its own format. OpenCode has
// no remove command; that one entry is taken out of its JSON here.
package mcpconf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// The CLIs, by i-mux's agent ids.
const (
	Claude      = "claude"
	Codex       = "codex"
	Copilot     = "copilot"
	Antigravity = "antigravity"
	OpenCode    = "opencode"
)

// CLIs is their order on the screen.
var CLIs = []string{Claude, Codex, Copilot, Antigravity, OpenCode}

// Scopes of a server.
const (
	ScopeUser    = "user"
	ScopeProject = "project" // the project's files: shown, not written
)

// Spec is one MCP server: a command (stdio) or a URL (http).
type Spec struct {
	Name     string            `json:"name"`
	Command  string            `json:"command,omitempty"`
	Args     []string          `json:"args,omitempty"`
	Env      map[string]string `json:"-"` // never printed
	URL      string            `json:"url,omitempty"`
	Headers  map[string]string `json:"-"`
	Scope    string            `json:"scope"`
	Disabled bool              `json:"disabled,omitempty"`
}

// Remote reports a URL server.
func (s Spec) Remote() bool { return s.URL != "" }

// SelfName is i-mux's own MCP server's name in every CLI (D122).
const SelfName = "imux"

// Store reads and writes the CLIs' MCP servers.
type Store struct {
	Home string // the user's home
	CWD  string // the project folder: its servers are read too
	Env  func(string) string
	// Homes override where a CLI keeps its files (config.toml's agent
	// homes, D20): Claude's config dir, Codex's and Copilot's homes.
	ClaudeDir, CodexHome, CopilotHome string
	// Bins are the CLIs' binaries; a CLI without one is not installed.
	Bins map[string]string
	// Run runs a CLI's command (tests replace it).
	Run func(ctx context.Context, bin string, args ...string) ([]byte, error)
	// Now stamps OpenCode's backup.
	Now func() time.Time
}

func (s *Store) env(k string) string {
	if s.Env != nil {
		return s.Env(k)
	}
	return os.Getenv(k)
}

// Installed is the installed CLIs, in order.
func (s *Store) Installed() []string {
	var out []string
	for _, c := range CLIs {
		if s.Bins[c] != "" {
			out = append(out, c)
		}
	}
	return out
}

// Files: where each CLI keeps its user-level servers.

func (s *Store) claudeFile() string {
	if s.ClaudeDir != "" {
		return filepath.Join(s.ClaudeDir, ".claude.json")
	}
	if d := s.env("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, ".claude.json")
	}
	return filepath.Join(s.Home, ".claude.json")
}

func (s *Store) codexFile() string {
	d := s.CodexHome
	if d == "" {
		d = s.env("CODEX_HOME")
	}
	if d == "" {
		d = filepath.Join(s.Home, ".codex")
	}
	return filepath.Join(d, "config.toml")
}

func (s *Store) copilotFile() string {
	d := s.CopilotHome
	if d == "" {
		d = s.env("COPILOT_HOME")
	}
	if d == "" {
		d = filepath.Join(s.Home, ".copilot")
	}
	return filepath.Join(d, "mcp-config.json")
}

func (s *Store) antigravityFile() string {
	return filepath.Join(s.Home, ".gemini", "config", "mcp_config.json")
}

func (s *Store) openCodeFile() string {
	d := s.env("XDG_CONFIG_HOME")
	if d == "" {
		d = filepath.Join(s.Home, ".config")
	}
	return filepath.Join(d, "opencode", "opencode.json")
}

// List is every installed CLI's servers: cli → servers, by name.
func (s *Store) List() map[string][]Spec {
	out := map[string][]Spec{}
	for _, c := range s.Installed() {
		var specs []Spec
		switch c {
		case Claude:
			specs = s.readClaude()
		case Codex:
			specs = s.readCodex()
		case Copilot:
			specs = readJSONServers(s.copilotFile(), "mcpServers", ScopeUser)
			if s.CWD != "" {
				specs = append(specs, readJSONServers(filepath.Join(s.CWD, ".mcp.json"), "mcpServers", ScopeProject)...)
			}
		case Antigravity:
			specs = readJSONServers(s.antigravityFile(), "mcpServers", ScopeUser)
		case OpenCode:
			specs = readOpenCode(s.openCodeFile(), ScopeUser)
			if s.CWD != "" {
				specs = append(specs, readOpenCode(filepath.Join(s.CWD, "opencode.json"), ScopeProject)...)
			}
		}
		sort.Slice(specs, func(i, j int) bool {
			if specs[i].Scope != specs[j].Scope {
				return specs[i].Scope == ScopeUser
			}
			return specs[i].Name < specs[j].Name
		})
		out[c] = specs
	}
	return out
}

// rawServer is the fields the JSON files share.
type rawServer struct {
	Type      string            `json:"type"`
	Command   json.RawMessage   `json:"command"` // a string, or OpenCode's array
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
	Environ   map[string]string `json:"environment"` // OpenCode
	URL       string            `json:"url"`
	ServerURL string            `json:"serverUrl"` // Antigravity
	Headers   map[string]string `json:"headers"`
	Disabled  bool              `json:"disabled"`
	Enabled   *bool             `json:"enabled"` // OpenCode
}

func (r rawServer) spec(name, scope string) Spec {
	sp := Spec{Name: name, Scope: scope, Args: r.Args, Env: r.Env, URL: r.URL, Headers: r.Headers, Disabled: r.Disabled}
	if sp.URL == "" {
		sp.URL = r.ServerURL
	}
	if sp.Env == nil {
		sp.Env = r.Environ
	}
	if r.Enabled != nil && !*r.Enabled {
		sp.Disabled = true
	}
	var one string
	var many []string
	switch {
	case json.Unmarshal(r.Command, &one) == nil:
		sp.Command = one
	case json.Unmarshal(r.Command, &many) == nil && len(many) > 0:
		sp.Command, sp.Args = many[0], append(many[1:], r.Args...)
	}
	return sp
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func specsOf(m map[string]rawServer, scope string) []Spec {
	var out []Spec
	for name, r := range m {
		out = append(out, r.spec(name, scope))
	}
	return out
}

// readJSONServers is a file's servers under key.
func readJSONServers(path, key, scope string) []Spec {
	var doc map[string]json.RawMessage
	if readJSON(path, &doc) != nil {
		return nil
	}
	var m map[string]rawServer
	if json.Unmarshal(doc[key], &m) != nil {
		return nil
	}
	return specsOf(m, scope)
}

func (s *Store) readClaude() []Spec {
	var doc struct {
		MCPServers map[string]rawServer `json:"mcpServers"`
		Projects   map[string]struct {
			MCPServers map[string]rawServer `json:"mcpServers"`
		} `json:"projects"`
	}
	var out []Spec
	if readJSON(s.claudeFile(), &doc) == nil {
		out = specsOf(doc.MCPServers, ScopeUser)
		if s.CWD != "" {
			out = append(out, specsOf(doc.Projects[s.CWD].MCPServers, ScopeProject)...)
		}
	}
	if s.CWD != "" {
		out = append(out, readJSONServers(filepath.Join(s.CWD, ".mcp.json"), "mcpServers", ScopeProject)...)
	}
	return out
}

func (s *Store) readCodex() []Spec {
	var doc struct {
		MCPServers map[string]struct {
			Command string            `toml:"command"`
			Args    []string          `toml:"args"`
			Env     map[string]string `toml:"env"`
			URL     string            `toml:"url"`
			Enabled *bool             `toml:"enabled"`
		} `toml:"mcp_servers"`
	}
	if _, err := toml.DecodeFile(s.codexFile(), &doc); err != nil {
		return nil
	}
	var out []Spec
	for name, r := range doc.MCPServers {
		out = append(out, Spec{
			Name: name, Command: r.Command, Args: r.Args, Env: r.Env, URL: r.URL, Scope: ScopeUser,
			Disabled: r.Enabled != nil && !*r.Enabled,
		})
	}
	return out
}

// readOpenCode is opencode.json's servers: `mcp.servers` (OpenCode 2), or
// the entries of `mcp` itself (OpenCode 1).
func readOpenCode(path, scope string) []Spec {
	var doc struct {
		MCP map[string]json.RawMessage `json:"mcp"`
	}
	if readJSON(path, &doc) != nil {
		return nil
	}
	if raw, ok := doc.MCP["servers"]; ok {
		var m map[string]rawServer
		if json.Unmarshal(raw, &m) == nil {
			return specsOf(m, scope)
		}
	}
	m := map[string]rawServer{}
	for name, raw := range doc.MCP {
		var r rawServer
		if json.Unmarshal(raw, &r) == nil && (len(r.Command) > 0 || r.URL != "") {
			m[name] = r
		}
	}
	return specsOf(m, scope)
}

// Errors of the writes.
var (
	ErrNotInstalled = errors.New("not installed")
	ErrNoURL        = errors.New("this version adds no URL servers")
	ErrNotPlain     = errors.New("opencode.json is not plain JSON; edit it in OpenCode")
)

// Add adds spec to cli's user-level servers with cli's own command.
func (s *Store) Add(ctx context.Context, cli string, sp Spec) error {
	bin := s.Bins[cli]
	if bin == "" {
		return ErrNotInstalled
	}
	env := pairs(sp.Env, "=")
	var args []string
	switch cli {
	case Claude:
		j := map[string]any{"type": "stdio", "command": sp.Command, "args": nonNil(sp.Args), "env": nonNilMap(sp.Env)}
		if sp.Remote() {
			j = map[string]any{"type": "http", "url": sp.URL, "headers": nonNilMap(sp.Headers)}
		}
		b, _ := json.Marshal(j)
		args = []string{"mcp", "add-json", "-s", "user", sp.Name, string(b)}
	case Codex:
		if sp.Remote() {
			return ErrNoURL
		}
		args = []string{"mcp", "add"}
		for _, e := range env {
			args = append(args, "--env", e)
		}
		args = append(append(args, sp.Name, "--", sp.Command), sp.Args...)
	case Copilot:
		args = []string{"mcp", "add"}
		if sp.Remote() {
			args = append(args, "--transport", "http")
			for _, h := range pairs(sp.Headers, ": ") {
				args = append(args, "--header", h)
			}
			args = append(args, sp.Name, sp.URL)
		} else {
			for _, e := range env {
				args = append(args, "--env", e)
			}
			args = append(append(args, sp.Name, "--", sp.Command), sp.Args...)
		}
	case Antigravity:
		args = []string{"mcp", "add"}
		if sp.Remote() {
			for _, h := range pairs(sp.Headers, ": ") {
				args = append(args, "--header", h)
			}
			args = append(args, sp.Name, sp.URL)
		} else {
			for _, e := range env {
				args = append(args, "--env", e)
			}
			args = append(append(args, sp.Name, "--", sp.Command), sp.Args...)
		}
	case OpenCode:
		args = []string{"mcp", "add", "--global"}
		if sp.Remote() {
			args = append(args, "--url", sp.URL)
			for _, h := range pairs(sp.Headers, "=") {
				args = append(args, "--header", h)
			}
			args = append(args, sp.Name)
		} else {
			for _, e := range env {
				args = append(args, "--env", e)
			}
			args = append(append(args, sp.Name, "--", sp.Command), sp.Args...)
		}
	default:
		return ErrNotInstalled
	}
	return s.run(ctx, bin, args...)
}

// Remove takes name out of cli's user-level servers: its own command, or
// for OpenCode its JSON, after a backup.
func (s *Store) Remove(ctx context.Context, cli, name string) error {
	bin := s.Bins[cli]
	if bin == "" {
		return ErrNotInstalled
	}
	switch cli {
	case Claude:
		return s.run(ctx, bin, "mcp", "remove", "-s", "user", name)
	case Codex, Copilot, Antigravity:
		return s.run(ctx, bin, "mcp", "remove", name)
	case OpenCode:
		return s.removeOpenCode(name)
	}
	return ErrNotInstalled
}

func (s *Store) run(ctx context.Context, bin string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := s.Run(ctx, bin, args...)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 400 {
			msg = msg[len(msg)-400:]
		}
		if msg == "" {
			return err
		}
		return fmt.Errorf("%s: %s", filepath.Base(bin), msg)
	}
	return nil
}

// removeOpenCode takes name out of opencode.json (mcp.servers, or mcp),
// keeping a copy beside it; only plain JSON, which it writes back indented.
func (s *Store) removeOpenCode(name string) error {
	path := s.openCodeFile()
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil {
		return ErrNotPlain
	}
	mcp, _ := doc["mcp"].(map[string]any)
	if servers, ok := mcp["servers"].(map[string]any); ok {
		delete(servers, name)
	} else if mcp != nil {
		delete(mcp, name)
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	if err := os.WriteFile(path+".imux-"+now().Format("20060102-150405")+".bak", b, 0o600); err != nil {
		return err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	fi, _ := os.Stat(path)
	mode := os.FileMode(0o600)
	if fi != nil {
		mode = fi.Mode().Perm()
	}
	return os.WriteFile(path, append(out, '\n'), mode)
}

// pairs is m as "k<sep>v", sorted.
func pairs(m map[string]string, sep string) []string {
	var out []string
	for k, v := range m {
		out = append(out, k+sep+v)
	}
	sort.Strings(out)
	return out
}

func nonNil(a []string) []string {
	if a == nil {
		return []string{}
	}
	return a
}

func nonNilMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// Row is a server across the CLIs, for the view and `imux mcp ls`.
type Row struct {
	Name  string
	Scope string
	In    map[string]Spec // cli → its entry
}

// Table is the servers as rows: i-mux's own first, then user-level by
// name, then the project's.
func Table(list map[string][]Spec) []Row {
	idx := map[string]*Row{}
	var keys []string
	for cli, specs := range list {
		for _, sp := range specs {
			k := sp.Scope + "\x00" + sp.Name
			r := idx[k]
			if r == nil {
				r = &Row{Name: sp.Name, Scope: sp.Scope, In: map[string]Spec{}}
				idx[k] = r
				keys = append(keys, k)
			}
			r.In[cli] = sp
		}
	}
	rows := make([]Row, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, *idx[k])
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if (a.Name == SelfName && a.Scope == ScopeUser) != (b.Name == SelfName && b.Scope == ScopeUser) {
			return a.Name == SelfName && a.Scope == ScopeUser
		}
		if a.Scope != b.Scope {
			return a.Scope == ScopeUser
		}
		return a.Name < b.Name
	})
	return rows
}

// Source is an entry of row to copy from: a user-level one, Claude's
// first (its entries keep every field).
func (r Row) Source() (Spec, bool) {
	for _, c := range CLIs {
		if sp, ok := r.In[c]; ok && sp.Scope == ScopeUser {
			return sp, true
		}
	}
	return Spec{}, false
}
