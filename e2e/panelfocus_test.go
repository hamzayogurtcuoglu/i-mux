//go:build e2e

package e2e

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestPanelClickKeepsFocus (T163.2, D186): a left, right or middle press on
// the sidebar does not select it: the agent pane stays active (its frame
// stays), and the click acts in the panel. A click in Search's box gives the
// panel the keyboard. Other panes keep the engine's own middle and right
// presses.
func TestPanelClickKeepsFocus(t *testing.T) {
	h := newH(t, sidebarConfig)
	testutil.WriteFile(t, filepath.Join(h.Homes.Imux, "env", "glm.env"), []byte("E2E_PANEL=1\n"))
	agentPane, bar := h.startWithSidebar()
	h.run("claude", 1)
	c, _ := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.mustEngine("select-pane", "-t", agentPane)
	active := func() string {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-t", agentPane, "-F", "#{pane_id} #{pane_active}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == "1" {
				return f[0]
			}
		}
		return ""
	}
	if a := active(); a != agentPane {
		t.Fatalf("the agent pane is not active: %q", a)
	}
	kept := func(what string) {
		t.Helper()
		time.Sleep(400 * time.Millisecond) // past a click's actions
		if a := active(); a != agentPane {
			t.Fatalf("after %s the active pane is %s, not the agent's %s", what, a, agentPane)
		}
	}

	// The rail: Env opens, the agent keeps the keyboard; Env names it.
	h.openView(c, bar, "🔑", "env")
	kept("a click on the rail")
	h.waitFor("Env names the agent", 5*time.Second, func() bool { return strings.Contains(h.screen(bar), "Applies to:") })

	// An environment: its question opens, the agent keeps the keyboard.
	x, y := h.rowOf(bar, "🔑 glm")
	mark := c.Mark()
	c.Click(0, x, y)
	c.waitScreenAfter(h, mark, "glm", 5*time.Second)
	kept("a click on an environment")
	c.Write("\x1b")

	// A middle press on the panel, and a right press on its agent's row.
	time.Sleep(500 * time.Millisecond)
	c.Click(1, x, y+3)
	kept("a middle press on the panel")
	h.openView(c, bar, "🤖", "agents")
	x, y = h.rowOf(bar, "✻  Claude")
	mark = c.Mark()
	c.Click(2, x, y)
	c.waitScreenAfter(h, mark, "Rename…", 5*time.Second)
	kept("a right press on an agent's row")
	c.Write("\x1b")

	// A click in Search's box: the panel takes the keyboard to be typed in.
	time.Sleep(500 * time.Millisecond)
	h.openView(c, bar, "🔍", "search")
	h.mustEngine("select-pane", "-t", agentPane)
	time.Sleep(300 * time.Millisecond)
	x, y = h.rowOf(bar, "SEARCH")
	c.Click(0, x+2, y+1)
	h.waitFor("the panel active", 5*time.Second, func() bool { return active() == bar })

	// Other panes keep the engine's own middle and right presses.
	plain := "imux-test-plain-" + strings.TrimPrefix(h.Socket, "imux-test-")
	run := func(args ...string) string {
		out, err := exec.Command(h.Engine, append([]string{"-L", plain}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("engine %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("-f", "/dev/null", "new-session", "-d", "sh")
	t.Cleanup(func() { testutil.StopEngine(h.Engine, plain) })
	for _, key := range []string{"MouseDown2Pane", "MouseDown3Pane"} {
		def := strings.TrimSpace(run("list-keys", "-T", "root", key))
		def = strings.ReplaceAll(strings.TrimPrefix(def, "bind-key  -T root "+key+" "), ` \; `, " ; ")
		ours := strings.TrimSpace(h.mustEngine("list-keys", "-T", "root", key))
		if def == "" || !strings.Contains(ours, `"#{==:#{@imux_role},sidebar}" { send-keys -M } { `+def+" }") {
			t.Errorf("%s:\n ours  %s\n engine %s", key, ours, def)
		}
	}
}
