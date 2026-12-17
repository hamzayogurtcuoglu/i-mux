//go:build e2e

package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// TestPhoneAgentNames (D210, T184.1): the phone names an agent as the
// sidebar does: the agent's own title while the user never named it (with
// ⑂ in place of a fork's default name), the user's name whatever the agent
// does.
func TestPhoneAgentNames(t *testing.T) {
	h := newH(t, sidebarConfig)
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	ctx := context.Background()
	eng := &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin}
	name := func() string {
		ps, err := eng.Projects(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps {
			for _, a := range p.Agents {
				if a.Pane == agent {
					return a.Name
				}
			}
		}
		return "?"
	}
	want := func(what, n string) {
		t.Helper()
		var got string
		ok := false
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if got = name(); got == n {
				ok = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !ok {
			t.Fatalf("%s: the phone named the agent %q, want %q", what, got, n)
		}
	}
	h.mustEngine("set-option", "-p", "-t", agent, "-u", "@imux_name")
	h.mustEngine("select-pane", "-t", agent, "-T", "✳ Fix the login bug")
	want("its own title", "Fix the login bug")
	h.mustEngine("set-option", "-p", "-t", agent, "@imux_name", "Claude ⑂ 2")
	want("a fork's default name", "Fix the login bug ⑂")
	h.mustEngine("set-option", "-p", "-t", agent, "@imux_name", "Login work")
	want("the user's name", "Login work")
}
