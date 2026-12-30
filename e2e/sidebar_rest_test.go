//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestHiddenSpinnerRests (T220.1, D246): with an agent at work in two
// projects only the shown project's sidebar turns its spinner; after a
// switch, and after a detach and an attach, the shown one turns again.
func TestHiddenSpinnerRests(t *testing.T) {
	h := newH(t, sidebarConfig)
	h.control("claude", "i=0; while [ $i -lt 600 ]; do printf '\\r✢ Working… (%ds · esc to interrupt)' $i; sleep 0.2; i=$((i+1)); done\n")
	pane, bar := h.startWithSidebar()
	h.run("claude", 1)
	other := filepath.Join(h.Homes.Home, "blog")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(h.Bin, "claude", "-d")
	cmd.Dir = other
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("imux claude in %s: %v\n%s", other, err, out)
	}
	h.run("claude", 2)
	session := func(p string) string {
		return strings.TrimSpace(h.mustEngine("display-message", "-p", "-t", p, "#{session_name}"))
	}
	first, second, bar2 := session(pane), "", ""
	h.waitFor("the second project's sidebar", 10*time.Second, func() bool {
		for _, l := range strings.Split(h.mustEngine("list-panes", "-a", "-F", "#{session_name} #{pane_id} #{@imux_role}"), "\n") {
			if f := strings.Fields(l); len(f) == 3 && f[0] != first && f[2] == "sidebar" {
				second, bar2 = f[0], f[1]
			}
		}
		return bar2 != ""
	})
	// frames is how many different pictures of a sidebar are seen in d.
	frames := func(p string, d time.Duration) int {
		seen := map[string]bool{}
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(40 * time.Millisecond) {
			seen[h.screen(p)] = true
		}
		return len(seen)
	}
	turns := func(what, p string) {
		t.Helper()
		h.waitFor(what+" turns", 5*time.Second, func() bool { return frames(p, 500*time.Millisecond) >= 3 })
	}
	rests := func(what, p string) {
		t.Helper()
		// It may learn by its 3-second look that it is not shown any more, and
		// what it shows may change once meanwhile (the time, a state).
		h.waitFor(what+" rests", 10*time.Second, func() bool { return frames(p, time.Second) <= 2 })
	}

	c, client := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	h.mustEngine("switch-client", "-c", client, "-t", "="+first)
	h.waitFor("both at work", 15*time.Second, func() bool {
		return strings.Contains(h.screen(bar), "2 working") || strings.Count(h.screen(bar), "<1m") >= 2
	})
	turns("the shown sidebar", bar)
	rests("the hidden sidebar", bar2)

	h.mustEngine("switch-client", "-c", client, "-t", "="+second)
	at := time.Now()
	turns("the sidebar switched to", bar2)
	t.Logf("turning %v after the switch", time.Since(at).Round(time.Millisecond))
	rests("the one left", bar)

	h.mustEngine("detach-client", "-t", client)
	h.waitFor("detached", 5*time.Second, func() bool { return strings.TrimSpace(h.mustEngine("list-clients")) == "" })
	rests("with no client, it", bar2)
	h.startClient(140, 40, h.Homes.Project, h.Engine, "-u", "-L", h.Socket, "attach-session", "-t", "="+second)
	at = time.Now()
	turns("attached again, it", bar2)
	t.Logf("turning %v after the attach", time.Since(at).Round(time.Millisecond))
}
