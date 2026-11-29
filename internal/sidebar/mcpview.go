package sidebar

import (
	"os"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpconf"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// MCPRow is one MCP server across the CLIs in the MCP view (D123): never a
// command's environment or a header.
type MCPRow struct {
	Name  string
	Scope string            // mcpconf.ScopeUser or ScopeProject
	In    map[string]string // cli → "on" or "off"
}

// mcpMarks are the CLIs' two letters, as the phone shows them.
var mcpMarks = map[string]string{
	mcpconf.Claude: "Cl", mcpconf.Codex: "Cx", mcpconf.Copilot: "Cp", mcpconf.Antigravity: "Ag", mcpconf.OpenCode: "Oc",
}

// gatherMCP reads every installed CLI's MCP servers: the rows, i-mux's own
// first (shown even where no CLI has it, to turn it on), and the CLIs.
func gatherMCP(cfg *config.Config, bins map[session.AgentID]agent.Resolved, cwd string) ([]MCPRow, []string) {
	b := map[string]string{}
	for _, c := range mcpconf.CLIs {
		if r := bins[session.AgentID(c)]; r.Installed {
			b[c] = r.Path
		}
	}
	st := &mcpconf.Store{Home: paths.UserHome(), CWD: cwd, Env: os.Getenv, Bins: b}
	if cfg != nil {
		st.ClaudeDir, st.CodexHome, st.CopilotHome = cfg.Agent("claude").Home, cfg.Agent("codex").Home, cfg.Agent("copilot").Home
	}
	var rows []MCPRow
	self := false
	for _, r := range mcpconf.Table(st.List()) {
		row := MCPRow{Name: r.Name, Scope: r.Scope, In: map[string]string{}}
		for c, sp := range r.In {
			row.In[c] = "on"
			if sp.Disabled {
				row.In[c] = "off"
			}
		}
		self = self || r.Name == mcpconf.SelfName && r.Scope == mcpconf.ScopeUser
		rows = append(rows, row)
	}
	if !self {
		rows = append([]MCPRow{{Name: mcpconf.SelfName, Scope: mcpconf.ScopeUser, In: map[string]string{}}}, rows...)
	}
	return rows, st.Installed()
}

// renderMCP is the MCP view (D123): MCP and + (add a server), a header of
// the CLIs' two letters, a row per server with ✓, ○ (off) or – under each
// CLI; i-mux's own first, named "i-mux agents"; the project's dimmed. A
// click opens a row's menu.
func renderMCP(m Model, w, h int) ([]Line, ListView) {
	ic := m.icons()
	add := button(ic.Add, muted, Action{Kind: ActMCPAdd})
	add.Tip = i18n.T("mcp.add_tip")
	head, style := " "+i18n.T("sidebar.mcp"), title
	if m.Tip != "" {
		head, style = " "+m.Tip, tipStyle
	}
	out := []Line{buttons(w, Cell{Text: style + fit(head, w-add.W) + reset}, add)}
	var rows []Line
	if len(m.MCPCLIs) == 0 {
		rows = append(rows, Line{Text: strings.Repeat(" ", w)})
		for _, l := range wrapWords(i18n.T("mcp.no_clis"), w-3) {
			rows = append(rows, Line{Text: muted + fit("  "+l, w) + reset})
		}
		n := 0
		if h > 0 {
			n = h - len(out)
		}
		return withList(out, rows, m.Scroll, n, w)
	}
	cols := 3 * len(m.MCPCLIs) // " Cl" each
	nameW := max(w-cols-2, 4)
	var hdr strings.Builder
	hdr.WriteString(strings.Repeat(" ", nameW+1))
	for _, c := range m.MCPCLIs {
		hdr.WriteString(" " + mcpMarks[c])
	}
	out = append(out, Line{Text: muted + fit(hdr.String(), w) + reset})
	for _, r := range m.MCP {
		rows = append(rows, mcpRow(r, m.MCPCLIs, nameW, w))
	}
	rows = append(rows, Line{Text: strings.Repeat(" ", w)})
	for _, l := range wrapWords(i18n.T("mcp.hint"), w-3) {
		rows = append(rows, Line{Text: muted + fit("  "+l, w) + reset})
	}
	n := 0
	if h > 0 {
		n = h - len(out)
	}
	return withList(out, rows, m.Scroll, n, w)
}

// mcpRow is a server's row: its name, then a mark under each CLI.
func mcpRow(r MCPRow, clis []string, nameW, w int) Line {
	name := r.Name
	color := ""
	switch {
	case r.Name == mcpconf.SelfName && r.Scope == mcpconf.ScopeUser:
		name, color = i18n.T("mcp.self_row"), bold
	case r.Scope == mcpconf.ScopeProject:
		name, color = name+" ·"+i18n.T("mcp.project"), muted
	}
	var b strings.Builder
	b.WriteString(" " + color + fit(name, nameW) + reset)
	for _, c := range clis {
		switch r.In[c] {
		case "on":
			b.WriteString("  " + green + "✓" + reset)
		case "off":
			b.WriteString("  " + yellow + "○" + reset)
		default:
			b.WriteString("  " + muted + "–" + reset)
		}
	}
	used := 1 + nameW + 3*len(clis)
	if used < w {
		b.WriteString(strings.Repeat(" ", w-used))
	}
	return Line{Text: b.String(), Action: Action{Kind: ActMCPMenu, Path: r.Name, Section: r.Scope}}
}
