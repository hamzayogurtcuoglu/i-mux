//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// TestPhoneActions (D116, T109.9): what the phone asks done to an agent
// runs the desktop's own commands from outside the workspace, as the phone's
// server does: rename it, open a new agent beside it, continue it in another
// CLI, close one.
func TestPhoneActions(t *testing.T) {
	h := newH(t, sidebarConfig)
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	ctx := context.Background()
	eng := &phone.CoreEngine{
		T:    engine.New(paths.EngineConf()),
		Self: h.Bin,
		CLIs: []phone.CLI{{ID: "claude", Name: "Claude"}, {ID: "codex", Name: "Codex"}},
	}

	agents := func() []phone.Agent {
		ps, err := eng.Projects(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []phone.Agent
		for _, p := range ps {
			out = append(out, p.Agents...)
		}
		return out
	}
	h.waitFor("the agent listed", 10*time.Second, func() bool { return len(agents()) == 1 })

	// The project's folder (D119; "=name" alone named no pane: D126) and
	// the agent's conversation from its session file (D126).
	ps, err := eng.Projects(ctx)
	if err != nil || len(ps) != 1 {
		t.Fatalf("projects: %v %v", ps, err)
	}
	pdir, err := eng.ProjectDir(ctx, ps[0].Session)
	if want := h.paneOpt(agent, "#{session_path}"); err != nil || pdir != want || pdir == "" {
		t.Fatalf("project dir: %q %v, want %q", pdir, err, want)
	}
	var conv struct {
		Agent   string `json:"agent"`
		Entries []struct{ Role, Text string }
	}
	h.waitFor("the conversation", 10*time.Second, func() bool {
		raw, err := eng.Conversation(ctx, agent)
		return err == nil && json.Unmarshal(raw, &conv) == nil && len(conv.Entries) >= 2
	})
	if last := conv.Entries[len(conv.Entries)-1]; conv.Agent != "claude" || last.Role != "assistant" || !strings.Contains(last.Text, "fake claude reply") {
		t.Fatalf("conversation: %+v", conv)
	}

	if err := eng.Act(ctx, phone.Action{Op: "rename", Pane: agent, Name: "api işi"}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("the name", 5*time.Second, func() bool { return h.paneOpt(agent, "#{@imux_name}") == "api işi" })

	// A new agent from the phone has a tab of its own, behind the desktop's
	// (D116): beside the agent it halved that agent's screen on the phone.
	sess := h.paneOpt(agent, "#{session_name}")
	shown := func() string {
		return strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", "="+sess+":", "#{window_id}"))
	}
	tab, rows, before := h.paneOpt(agent, "#{window_id}"), h.paneOpt(agent, "#{pane_height}"), shown()
	if err := eng.Act(ctx, phone.Action{Op: "new", Pane: agent, CLI: "codex"}); err != nil {
		t.Fatal(err)
	}
	h.run("codex", 1)
	var added string
	h.waitFor("the new agent listed", 10*time.Second, func() bool {
		for _, a := range agents() {
			if a.Pane != agent && a.CLI == "codex" {
				added = a.Pane
				return true
			}
		}
		return false
	})
	if w := h.paneOpt(added, "#{window_id}"); w == tab {
		t.Errorf("the new agent is in the agent's tab %s", w)
	}
	if r := h.paneOpt(agent, "#{pane_height}"); r != rows {
		t.Errorf("the agent's pane went from %s to %s rows", rows, r)
	}
	if now := shown(); now != before {
		t.Errorf("the desktop's tab moved from %s to %s", before, now)
	}

	if err := eng.Act(ctx, phone.Action{Op: "switch", Pane: agent, CLI: "codex"}); err != nil {
		t.Fatal(err)
	}
	h.run("codex", 2)
	h.waitFor("the agent continued in Codex", 10*time.Second, func() bool {
		return h.paneOpt(agent, "#{@imux_agent}") == "codex"
	})

	if err := eng.Act(ctx, phone.Action{Op: "close", Pane: added}); err != nil {
		t.Fatal(err)
	}
	panes := func() []string { return strings.Fields(h.mustEngine("list-panes", "-a", "-F", "#{pane_id}")) }
	h.waitFor("the closed agent gone", 10*time.Second, func() bool { return !slices.Contains(panes(), added) })
	if !slices.Contains(panes(), agent) {
		t.Fatal("closing one agent took another")
	}

	// A project with no agent (D118): listed with a pane, and a new agent
	// starts from it.
	dir := t.TempDir()
	h.mustEngine("new-session", "-d", "-s", "notes", "-c", dir)
	var notes phone.Project
	h.waitFor("the project with no agent", 10*time.Second, func() bool {
		ps, _ := eng.Projects(ctx)
		for _, p := range ps {
			if p.Session == "notes" {
				notes = p
				return p.Pane != "" && len(p.Agents) == 0
			}
		}
		return false
	})
	if err := eng.Act(ctx, phone.Action{Op: "new", Pane: notes.Pane, CLI: "claude"}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("an agent in it", 10*time.Second, func() bool {
		ps, _ := eng.Projects(ctx)
		for _, p := range ps {
			if p.Session == "notes" {
				return len(p.Agents) == 1 && p.Agents[0].CLI == "claude"
			}
		}
		return false
	})

	// A terminal (D119): opened from the phone, listed with its command.
	shells := func() (n int, cmd string) {
		ps, _ := eng.Projects(ctx)
		for _, p := range ps {
			for _, s := range p.Shells {
				n, cmd = n+1, s.Cmd
			}
		}
		return n, cmd
	}
	nShells, _ := shells()
	shownBefore := shown()
	if err := eng.Act(ctx, phone.Action{Op: "new", Pane: agent, CLI: "shell"}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("the terminal listed", 10*time.Second, func() bool {
		n, cmd := shells()
		return n == nShells+1 && cmd != ""
	})
	if now := shown(); now != shownBefore {
		t.Errorf("a terminal from the phone moved the desktop's tab from %s to %s", shownBefore, now)
	}
}
