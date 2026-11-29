package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpconf"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpserver"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

func init() {
	register(&command{
		Name:    "mcp",
		Args:    "serve | ls [--json] | self on|off | copy | rm | add …",
		Summary: "cmd.mcp",
		Run:     runMCP,
	})
}

func runMCP(e *Env, args []string) error {
	if len(args) == 0 {
		return &UsageError{Msg: i18n.T("cli.usage", mcpUsage)}
	}
	switch args[0] {
	case "serve":
		return runMCPServe(e)
	}
	return runMCPManage(e, args)
}

// runMCPServe is i-mux's MCP server on stdin and stdout (D122): a CLI
// starts it in its agent's pane.
func runMCPServe(e *Env) error {
	b, err := newBus(e)
	if err != nil {
		return err
	}
	s := &mcpserver.Server{
		Backend: busBackend{b}, Caller: os.Getenv("TMUX_PANE"), CallerApp: os.Getenv("IMUX_AGENT"),
		Version: version.Version,
	}
	return s.Serve(context.Background(), e.Stdin, e.Stdout)
}

// busBackend is the MCP server's tools on the agent bus.
type busBackend struct{ b *bus.Bus }

func (k busBackend) Agents(ctx context.Context) ([]bus.Info, error) { return k.b.Panes(ctx) }

func (k busBackend) Ask(ctx context.Context, req bus.AskReq) (mcpserver.Request, error) {
	r, err := k.b.Ask(ctx, req)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (k busBackend) Now() time.Time { return k.b.W.Now() }

const mcpUsage = "mcp serve | ls [--json] | self on|off [--cli a,b] | copy <name> [--to a,b|all] | rm <name> --from a,b|all | add <name> [--to a,b|all] [--env K=V] [--header 'K: V'] (--url URL | -- <command> [args])"

// mcpStore is every CLI's MCP servers, with i-mux's config: the installed
// CLIs' binaries and the agents' homes (D20).
func mcpStore(e *Env) (*mcpconf.Store, error) {
	cfg, err := loadConfig(e)
	if err != nil {
		return nil, err
	}
	st, _ := state.Read()
	bins := map[string]string{}
	for _, c := range mcpconf.CLIs {
		if r := agent.Resolve(cfg, session.AgentID(c), st); r.Installed {
			bins[c] = r.Path
		}
	}
	cwd, _ := os.Getwd()
	return &mcpconf.Store{
		Home: paths.UserHome(), CWD: cwd, Bins: bins,
		ClaudeDir: cfg.Agent("claude").Home, CodexHome: cfg.Agent("codex").Home, CopilotHome: cfg.Agent("copilot").Home,
		Run: func(ctx context.Context, bin string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, bin, args...).CombinedOutput()
		},
	}, nil
}

// selfSpec is i-mux's own MCP server as a CLI starts it (D122).
func selfSpec() (mcpconf.Spec, error) {
	self, err := os.Executable()
	if err != nil {
		return mcpconf.Spec{}, err
	}
	return mcpconf.Spec{Name: mcpconf.SelfName, Command: self, Args: []string{"mcp", "serve"}}, nil
}

// pickCLIs is a --to / --from / --cli value: "all" (or "") is every
// installed CLI.
func pickCLIs(s *mcpconf.Store, v string) ([]string, error) {
	if v == "" || v == "all" {
		return s.Installed(), nil
	}
	var out []string
	for _, c := range strings.Split(v, ",") {
		c = strings.TrimSpace(c)
		if c == "agy" {
			c = mcpconf.Antigravity
		}
		if s.Bins[c] == "" {
			return nil, fmt.Errorf("%s", i18n.T("mcp.not_installed", c))
		}
		out = append(out, c)
	}
	return out, nil
}

// runMCPManage is every CLI's MCP servers from a terminal (D123).
func runMCPManage(e *Env, args []string) error {
	fs := newFlags(e, "mcp")
	asJSON := fs.Bool("json", false, "ls: print JSON")
	to := fs.String("to", "", "the CLIs to add or copy to (a,b or all)")
	from := fs.String("from", "", "rm: the CLIs to remove from (a,b or all)")
	only := fs.String("cli", "", "self: the CLIs (a,b or all)")
	url := fs.String("url", "", "add: a URL server")
	var envs, headers multiFlag
	fs.Var(&envs, "env", "add: an environment variable KEY=VALUE")
	fs.Var(&headers, "header", "add: an HTTP header 'Key: Value'")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	usage := &UsageError{Msg: i18n.T("cli.usage", mcpUsage)}
	if len(pos) == 0 {
		return usage
	}
	s, err := mcpStore(e)
	if err != nil {
		return err
	}
	ctx := context.Background()
	report := func(cli string, err error) {
		if err != nil {
			fmt.Fprintf(e.Stdout, "  ✗ %s: %v\n", cli, err)
			return
		}
		fmt.Fprintf(e.Stdout, "  ✓ %s\n", cli)
	}
	switch pos[0] {
	case "ls":
		return mcpList(e, s, *asJSON)
	case "self":
		if len(pos) != 2 || pos[1] != "on" && pos[1] != "off" {
			return usage
		}
		clis, err := pickCLIs(s, *only)
		if err != nil {
			return err
		}
		sp, err := selfSpec()
		if err != nil {
			return err
		}
		list := s.List()
		for _, c := range clis {
			has := slices.ContainsFunc(list[c], func(x mcpconf.Spec) bool { return x.Name == mcpconf.SelfName && x.Scope == mcpconf.ScopeUser })
			switch {
			case pos[1] == "on" && !has:
				report(c, s.Add(ctx, c, sp))
			case pos[1] == "off" && has:
				report(c, s.Remove(ctx, c, mcpconf.SelfName))
			default:
				report(c, nil)
			}
		}
		return nil
	case "copy":
		if len(pos) != 2 {
			return usage
		}
		row, ok := findRow(s, pos[1])
		if !ok {
			return fmt.Errorf("%s", i18n.T("mcp.no_server", pos[1]))
		}
		src, ok := row.Source()
		if !ok {
			return fmt.Errorf("%s", i18n.T("mcp.project_only", pos[1]))
		}
		clis, err := pickCLIs(s, *to)
		if err != nil {
			return err
		}
		for _, c := range clis {
			if _, has := row.In[c]; has {
				continue
			}
			report(c, s.Add(ctx, c, src))
		}
		return nil
	case "rm":
		if len(pos) != 2 || *from == "" {
			return usage
		}
		clis, err := pickCLIs(s, *from)
		if err != nil {
			return err
		}
		row, _ := findRow(s, pos[1])
		for _, c := range clis {
			if sp, has := row.In[c]; has && sp.Scope == mcpconf.ScopeUser {
				report(c, s.Remove(ctx, c, pos[1]))
			}
		}
		return nil
	case "add":
		if len(pos) < 2 || (*url == "") == (len(pos) < 3) {
			return usage
		}
		sp := mcpconf.Spec{Name: pos[1], URL: *url, Env: kv(envs, "="), Headers: kv(headers, ":")}
		if *url == "" {
			sp.Command, sp.Args = pos[2], pos[3:]
		}
		clis, err := pickCLIs(s, *to)
		if err != nil {
			return err
		}
		for _, c := range clis {
			report(c, s.Add(ctx, c, sp))
		}
		return nil
	}
	return usage
}

// findRow is the user-level row named name, else the project's.
func findRow(s *mcpconf.Store, name string) (mcpconf.Row, bool) {
	var found mcpconf.Row
	ok := false
	for _, r := range mcpconf.Table(s.List()) {
		if r.Name == name && (!ok || r.Scope == mcpconf.ScopeUser) {
			found, ok = r, true
		}
	}
	return found, ok
}

// kv splits "K<sep>V" entries.
func kv(list []string, sep string) map[string]string {
	if len(list) == 0 {
		return nil
	}
	m := map[string]string{}
	for _, x := range list {
		k, v, _ := strings.Cut(x, sep)
		m[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return m
}

// mcpList prints the servers as a table: a column per installed CLI.
func mcpList(e *Env, s *mcpconf.Store, asJSON bool) error {
	rows := mcpconf.Table(s.List())
	if asJSON {
		type entry struct {
			Name  string                  `json:"name"`
			Scope string                  `json:"scope"`
			In    map[string]mcpconf.Spec `json:"in"`
		}
		out := []entry{}
		for _, r := range rows {
			out = append(out, entry{r.Name, r.Scope, r.In})
		}
		enc := json.NewEncoder(e.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	clis := s.Installed()
	if len(rows) == 0 {
		fmt.Fprintln(e.Stdout, i18n.T("mcp.none"))
		return nil
	}
	tw := tabwriter.NewWriter(e.Stdout, 0, 0, 2, ' ', 0)
	head := "MCP"
	for _, c := range clis {
		head += "\t" + session.ShortName(session.AgentID(c))
	}
	fmt.Fprintln(tw, head)
	for _, r := range rows {
		line := r.Name
		if r.Scope == mcpconf.ScopeProject {
			line += " (" + i18n.T("mcp.project") + ")"
		}
		for _, c := range clis {
			mark := "–"
			if sp, ok := r.In[c]; ok {
				mark = "✓"
				if sp.Disabled {
					mark = i18n.T("mcp.off")
				}
			}
			line += "\t" + mark
		}
		fmt.Fprintln(tw, line)
	}
	return tw.Flush()
}

// multiFlag is a flag given more than once.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }
