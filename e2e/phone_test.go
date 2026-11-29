//go:build e2e

package e2e

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/tmux"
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
	eng := &phone.TmuxEngine{
		T:    tmux.New(paths.TmuxConf()),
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

	if err := eng.Act(ctx, phone.Action{Op: "rename", Pane: agent, Name: "api işi"}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("the name", 5*time.Second, func() bool { return h.paneOpt(agent, "#{@imux_name}") == "api işi" })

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
	panes := func() []string { return strings.Fields(h.mustTmux("list-panes", "-a", "-F", "#{pane_id}")) }
	h.waitFor("the closed agent gone", 10*time.Second, func() bool { return !slices.Contains(panes(), added) })
	if !slices.Contains(panes(), agent) {
		t.Fatal("closing one agent took another")
	}

	// A project with no agent (D118): listed with a pane, and a new agent
	// starts from it.
	dir := t.TempDir()
	h.mustTmux("new-session", "-d", "-s", "notes", "-c", dir)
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
	before, _ := shells()
	if err := eng.Act(ctx, phone.Action{Op: "new", Pane: agent, CLI: "shell"}); err != nil {
		t.Fatal(err)
	}
	h.waitFor("the terminal listed", 10*time.Second, func() bool {
		n, cmd := shells()
		return n == before+1 && cmd != ""
	})
}
