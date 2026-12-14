package cli

import (
	"bufio"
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
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpconf"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpserver"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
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
		Backend: busBackend{b}, Caller: engine.PaneOfEnv(), CallerApp: os.Getenv("IMUX_AGENT"),
		Version: version.Version,
		Plugins: mcpPlugins{store: pluginStore, self: workspace.Self},
	}
	// An agent working on a linked computer's project: the remote tools
	// (D170), only for a folder under ~/.imux/remote.
	if dir, err := os.Getwd(); err == nil {
		if rb, err := newRemoteTools(dir); err == nil && rb != nil {
			s.Remote = rb
		}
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
	scope := fs.String("scope", "user", "menu: the row's scope")
	client := fs.String("client", "", "the engine client for the result's message (the MCP view)")
	paged := fs.Bool("pager", false, "info: show it in a pager (the MCP view's popup)")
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
	var done []string
	report := func(cli string, err error) {
		name := session.ShortName(session.AgentID(cli))
		line := "✓ " + name
		if err != nil {
			line = "✗ " + name + ": " + err.Error()
		}
		done = append(done, line)
		fmt.Fprintln(e.Stdout, "  "+line)
	}
	// From the MCP view: the result as a message, and the sidebars redrawn.
	defer func() {
		if *client == "" || len(done) == 0 {
			return
		}
		if w, _, err := newWorkspace(e, false); err == nil {
			w.RefreshSidebars(ctx)
			w.Message(ctx, *client, "", "MCP: "+strings.Join(done, " · "))
		}
	}()
	switch pos[0] {
	case "menu":
		if len(pos) != 2 {
			return usage
		}
		return mcpMenu(e, s, pos[1], *scope, *client)
	case "dialog":
		return mcpDialog(e, s)
	case "info":
		if len(pos) != 2 {
			return usage
		}
		return mcpInfo(e, s, pos[1], *scope, *paged)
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

// mcpMenu is a row's menu in the MCP view (D123): i-mux's own on or off per
// CLI; another server copied to the CLIs without it or removed from one; a
// project's server only said where it is.
func mcpMenu(e *Env, s *mcpconf.Store, name, scope, client string) error {
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	row, _ := findRow(s, name)
	if scope == mcpconf.ScopeProject {
		for _, r := range mcpconf.Table(s.List()) {
			if r.Name == name && r.Scope == scope {
				row = r
			}
		}
	}
	cmd := func(args ...string) string {
		if client != "" {
			args = append(args, "--client", client)
		}
		for i := range args { // UICommand joins its words for sh
			args[i] = engine.ShQuote(args[i])
		}
		return w.UICommand(args...)
	}
	short := func(c string) string { return session.ShortName(session.AgentID(c)) }
	title := "🔌 " + name
	info := workspace.MenuItem{
		Name: "ℹ " + i18n.T("mcp.info"), Key: "i",
		Cmd: w.PopupCmd("84%", "80%", "mcp", "info", name, "--scope", scope, "--pager"),
	}
	items := []workspace.MenuItem{info, workspace.Separator()}
	switch {
	case scope == mcpconf.ScopeProject:
		title += " · " + i18n.T("mcp.project")
		items = append(items, workspace.MenuItem{Name: i18n.T("mcp.project_note"), Disabled: true})
	case name == mcpconf.SelfName:
		title = "🔌 " + i18n.T("mcp.self_row")
		items = append(items, workspace.MenuItem{Name: i18n.T("mcp.self_note"), Disabled: true}, workspace.Separator())
		var missing, present int
		for _, c := range s.Installed() {
			if _, ok := row.In[c]; ok {
				present++
				items = append(items, workspace.MenuItem{Name: i18n.T("mcp.self_off", short(c)), Cmd: cmd("mcp", "self", "off", "--cli", c)})
			} else {
				missing++
				items = append(items, workspace.MenuItem{Name: i18n.T("mcp.self_on", short(c)), Cmd: cmd("mcp", "self", "on", "--cli", c)})
			}
		}
		if missing > 0 {
			items = append(items, workspace.Separator(), workspace.MenuItem{Name: i18n.T("mcp.self_all"), Key: "a", Cmd: cmd("mcp", "self", "on")})
		}
	default:
		var missing []string
		for _, c := range s.Installed() {
			if _, ok := row.In[c]; !ok {
				missing = append(missing, c)
			}
		}
		if _, ok := row.Source(); ok && len(missing) > 0 {
			if len(missing) > 1 {
				items = append(items, workspace.MenuItem{Name: i18n.T("mcp.copy_all"), Key: "a", Cmd: cmd("mcp", "copy", name)})
			}
			for _, c := range missing {
				items = append(items, workspace.MenuItem{Name: i18n.T("mcp.copy_to", short(c)), Cmd: cmd("mcp", "copy", name, "--to", c)})
			}
			items = append(items, workspace.Separator())
		}
		for _, c := range s.Installed() {
			if sp, ok := row.In[c]; ok && sp.Scope == mcpconf.ScopeUser {
				items = append(items, workspace.MenuItem{Name: i18n.T("mcp.remove_from", short(c)), Cmd: cmd("mcp", "rm", name, "--from", c)})
			}
		}
	}
	return w.Show(ctx, &workspace.Menu{Title: title, Items: items}, client, "")
}

// mcpDialog adds an MCP server, asked line by line in a popup (the MCP
// view's +).
func mcpDialog(e *Env, s *mcpconf.Store) error {
	in := bufio.NewReader(e.Stdin)
	ask := func(q string) string {
		fmt.Fprint(e.Stdout, q)
		l, _ := in.ReadString('\n')
		return strings.TrimSpace(l)
	}
	fmt.Fprintln(e.Stdout, i18n.T("mcp.dialog_title")+"\n")
	name := ask(i18n.T("mcp.dialog_name"))
	if name == "" {
		return nil
	}
	what := ask(i18n.T("mcp.dialog_what"))
	if what == "" {
		return nil
	}
	sp := mcpconf.Spec{Name: name}
	if strings.HasPrefix(what, "https://") || strings.HasPrefix(what, "http://") {
		sp.URL = what
	} else {
		f := strings.Fields(what)
		sp.Command, sp.Args = f[0], f[1:]
	}
	fmt.Fprintln(e.Stdout, i18n.T("mcp.dialog_vars"))
	var vars []string
	for {
		l := ask("  ")
		if l == "" {
			break
		}
		vars = append(vars, l)
	}
	if sp.Remote() {
		sp.Headers = kv(vars, ":")
		if len(sp.Headers) == 0 {
			sp.Headers = kv(vars, "=")
		}
	} else {
		sp.Env = kv(vars, "=")
	}
	clis, err := pickCLIs(s, ask(i18n.T("mcp.dialog_clis", strings.Join(s.Installed(), ","))))
	if err != nil {
		fmt.Fprintln(e.Stdout, err)
	} else {
		ctx := context.Background()
		for _, c := range clis {
			line := "✓ " + c
			if err := s.Add(ctx, c, sp); err != nil {
				line = "✗ " + c + ": " + err.Error()
			}
			fmt.Fprintln(e.Stdout, "  "+line)
		}
		if w, _, err := newWorkspace(e, false); err == nil {
			w.RefreshSidebars(ctx)
		}
	}
	ask("\n" + i18n.T("phone.press_enter"))
	return nil
}

// mcpInfo shows a server (D123's Info): what it is, where it is on, and the
// tools it offers, asked of it as a CLI asks.
func mcpInfo(e *Env, s *mcpconf.Store, name, scope string, paged bool) error {
	var row mcpconf.Row
	found := false
	for _, r := range mcpconf.Table(s.List()) {
		if r.Name == name && r.Scope == scope {
			row, found = r, true
		}
	}
	var sp mcpconf.Spec
	for _, c := range mcpconf.CLIs {
		if x, ok := row.In[c]; ok {
			sp = x
			break
		}
	}
	self := name == mcpconf.SelfName && scope == mcpconf.ScopeUser
	if self && sp.Command == "" {
		var err error
		if sp, err = selfSpec(); err != nil {
			return err
		}
	}
	if !found && !self {
		return fmt.Errorf("%s", i18n.T("mcp.no_server", name))
	}
	var lines []string
	add := func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	title := name
	if self {
		title = i18n.T("mcp.self_row")
	}
	add("🔌 %s", title)
	if self {
		for _, l := range wrapText(i18n.T("mcp.self_about"), 76) {
			add("   %s", l)
		}
	}
	add("")
	if sp.Remote() {
		add("   URL:      %s", sp.URL)
		if len(sp.Headers) > 0 {
			add("   %s %s", i18n.T("mcp.info_headers"), strings.Join(keys(sp.Headers), ", "))
		}
	} else {
		add("   %s %s", i18n.T("mcp.info_command"), strings.TrimSpace(sp.Command+" "+strings.Join(sp.Args, " ")))
		if len(sp.Env) > 0 {
			add("   %s %s", i18n.T("mcp.info_env"), strings.Join(keys(sp.Env), ", "))
		}
	}
	var in []string
	for _, c := range s.Installed() {
		mark := "–"
		if x, ok := row.In[c]; ok {
			mark = "✓"
			if x.Disabled {
				mark = i18n.T("mcp.off")
			}
		}
		in = append(in, session.ShortName(session.AgentID(c))+" "+mark)
	}
	add("   %s %s", i18n.T("mcp.info_in"), strings.Join(in, " · "))
	if scope == mcpconf.ScopeProject {
		add("   %s", i18n.T("mcp.project_note"))
	}
	add("")
	fmt.Fprintln(e.Stderr, i18n.T("mcp.info_asking"))
	tools, err := mcpconf.Probe(context.Background(), sp)
	if err != nil {
		add("%s %v", i18n.T("mcp.info_no_tools"), err)
	} else {
		add("%s", i18n.T("mcp.info_tools", len(tools)))
		for _, t := range tools {
			d := strings.TrimSpace(strings.SplitN(t.Description, "\n", 2)[0])
			if r := []rune(d); len(r) > 110 {
				d = string(r[:110]) + "…"
			}
			add("   • %s", t.Name)
			if d != "" {
				add("       %s", d)
			}
		}
	}
	if paged {
		return page(e, nil, lines, 0)
	}
	for _, l := range lines {
		fmt.Fprintln(e.Stdout, l)
	}
	return nil
}

// keys is m's keys, sorted (never its values).
func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// wrapText breaks s at spaces into lines of at most w runes.
func wrapText(s string, w int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && len([]rune(line))+1+len([]rune(word)) > w {
			out = append(out, line)
			line = word
			continue
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}
