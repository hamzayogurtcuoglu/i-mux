package sidebar

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpconf"
)

// TestMCPView (D123): MCP is the rail's view before Plugins, with the plug; a column
// per installed CLI; i-mux's own row first as "i-mux agents"; ✓, ○ and –
// under each CLI; a project's row marked; every row a click to its menu
// and as wide as the sidebar.
func TestMCPView(t *testing.T) {
	i18n.SetLocale("en")
	top, _ := railItems(IconsEmoji)
	if it := top[len(top)-2]; it.view != ViewMCP || it.icon != "🔌" {
		t.Fatalf("MCP's rail item %+v", it)
	}
	if nerd, _ := railItems(IconsNerd); nerd[len(nerd)-2].icon != "" {
		t.Fatal("the Nerd Font icon is not codicon plug")
	}
	m := Model{View: ViewMCP, Icons: IconsEmoji, MCPCLIs: []string{mcpconf.Claude, mcpconf.Codex, mcpconf.OpenCode}, MCP: []MCPRow{
		{Name: mcpconf.SelfName, Scope: mcpconf.ScopeUser, In: map[string]string{}},
		{Name: "github", Scope: mcpconf.ScopeUser, In: map[string]string{mcpconf.Claude: "on", mcpconf.OpenCode: "off"}},
		{Name: "pg", Scope: mcpconf.ScopeProject, In: map[string]string{mcpconf.Claude: "on"}},
	}}
	const w = 41
	sc := Render(m, w, 0, NoItem)
	var text []string
	rows := map[string]Action{}
	for _, l := range sc.Lines {
		p := Plain(l.Text)
		text = append(text, p)
		if a := l.ActionAt(railW + 3); a.Kind == ActMCPMenu {
			rows[a.Path+"/"+a.Section] = a
			if DisplayWidth(p) != w {
				t.Errorf("row %q is %d wide", p, DisplayWidth(p))
			}
		}
	}
	all := strings.Join(text, "\n")
	for _, want := range []string{"MCP", "Cl Cx Oc", "i-mux agents", "github", "pg ·project"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	for _, l := range text {
		marks := strings.Contains(l, "✓") && strings.Contains(l, "–") && strings.Contains(l, "○")
		if strings.Contains(l, "github") && !marks {
			t.Errorf("github's marks: %q", l)
		}
	}
	if len(rows) != 3 || rows["imux/user"].Kind != ActMCPMenu || rows["pg/project"].Section != mcpconf.ScopeProject {
		t.Fatalf("row actions: %v", rows)
	}
	// No CLI installed: said, no table.
	m.MCPCLIs, m.MCP = nil, nil
	if all := Plain(strings.Join(func() []string {
		var s []string
		for _, l := range Render(m, w, 0, NoItem).Lines {
			s = append(s, l.Text)
		}
		return s
	}(), "\n")); !strings.Contains(all, "No agent CLI") {
		t.Fatalf("no CLIs:\n%s", all)
	}
}
