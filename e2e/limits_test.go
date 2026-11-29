//go:build e2e

package e2e

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/watch"
)

const fastLimits = "[limits]\npoll_interval = \"200ms\"\nidle_interval = \"500ms\"\n"

func limitLine(agent, delay, line string) string {
	return "sleep " + delay + "; echo \"" + line + "\"\n"
}

// watcherMenus counts the watcher's "hit its limit" menus: display-menu
// titled so (version 3.5+), or i-mux's popup menu shown by the watcher (D54).
func (h *H) watcherMenus() int {
	_, pid := watch.Status()
	n := 0
	for _, r := range h.menuShows() {
		a := strings.Join(r.Args, " ")
		if strings.Contains(a, "hit its limit") || r.Pid == pid && strings.Contains(a, "__menu-popup") {
			n++
		}
	}
	return n
}

// TestLimitAuto (T3.8): on_limit = auto switches to the first installed,
// non-limited agent; the handoff names the limit and its reset time.
func TestLimitAuto(t *testing.T) {
	h := newH(t, "on_limit = \"auto\"\n"+fastLimits+"grace = \"1s\"\n")
	h.control("claude", limitLine("claude", "2", limitText()))
	pane := h.startSession("claude")
	h.attach(120, 40)
	h.run("claude", 1)
	// Antigravity follows Claude in the default order.
	argv := h.run("antigravity", 1)
	if len(argv) != 2 || !strings.Contains(argv[1], "because Claude Code hit its usage limit (resets ") {
		t.Fatalf("auto switch handoff: %.400q", argv)
	}
	h.waitFor("pane runs antigravity", 5*time.Second, func() bool { return h.paneOpt(pane, "#{@imux_agent}") == "antigravity" })
	st, _ := state.Read()
	l := st.Limits["claude"]
	if l == nil || l.Source != "screen" || l.Pane != pane || l.ResetAt.IsZero() || !strings.Contains(l.Text, "5-hour limit reached") {
		t.Fatalf("state record %+v", l)
	}
	h.waitFor("status bar shows the limit", 5*time.Second, func() bool {
		return strings.Contains(h.mustEngine("show-options", "-gv", "@imux_status"), "Claude ⛔")
	})
}

// TestLimitAsk (T3.8, Q24): on_limit = ask shows the prompt on the attached
// client; a repeated line does not prompt again; picking Antigravity switches.
func TestLimitAsk(t *testing.T) {
	h := newH(t, fastLimits+"grace = \"1s\"\n")
	line := limitText()
	h.control("claude", limitLine("claude", "2", line)+"sleep 1; echo working; "+"echo '"+line+"'\n")
	pane := h.startSession("claude")
	c, client := h.attach(120, 40)
	h.run("claude", 1)
	c.waitScreen(h, "Claude hit its limit (resets ", 8*time.Second)
	c.waitScreen(h, "Antigravity (with context)", 2*time.Second)
	var found bool
	for _, r := range h.menuShows() {
		a := strings.Join(r.Args, " ")
		// display-menu, with -M -O where the engine has them (3.5); before, i-mux's
		// popup menu (D54), whose title is on the screen above.
		if strings.Contains(a, "-c "+client+" -t "+pane+" -T Claude hit its limit") ||
			strings.Contains(a, "display-popup -c "+client+" -t "+pane+" -E") {
			found = true
		}
	}
	if !found {
		t.Fatal("recorder lacks the watcher's display-menu on the attached client")
	}
	// The line is drawn again while the prompt is open: no second prompt.
	time.Sleep(2 * time.Second)
	if n := h.watcherMenus(); n != 1 {
		t.Fatalf("%d prompts, want 1", n)
	}
	c.Write("a")
	argv := h.run("antigravity", 1)
	if !strings.Contains(argv[len(argv)-1], "hit its usage limit") {
		t.Fatalf("handoff reason: %.300q", argv)
	}
}

// TestLimitGrace (T3.8): a limit line printed within the grace period after
// the agent started (a resumed session re-rendering it) does nothing.
func TestLimitGrace(t *testing.T) {
	h := newH(t, "on_limit = \"auto\"\n"+fastLimits+"grace = \"10s\"\n")
	h.control("claude", limitLine("claude", "0.5", limitText()))
	h.startSession("claude")
	h.attach(120, 40)
	h.run("claude", 1)
	h.noRun("antigravity", 1, 3*time.Second)
	if st, _ := state.Read(); st.Limits["claude"] != nil {
		t.Fatal("limit recorded within grace")
	}
}

// TestLimitStatusExpires (T3.8): the status bar and the pane flag show a
// limit, and clear once it expires (default_expiry when no reset time).
func TestLimitStatusExpires(t *testing.T) {
	h := newH(t, "on_limit = \"off\"\n"+fastLimits+"grace = \"0s\"\ndefault_expiry = \"3s\"\n")
	h.control("codex", limitLine("codex", "1", "You've hit your usage limit. Upgrade to Pro."))
	pane := h.startSession("codex")
	c, _ := h.attach(120, 40)
	h.run("codex", 1)
	h.waitFor("limit in the status bar", 6*time.Second, func() bool {
		return strings.Contains(h.mustEngine("show-options", "-gv", "@imux_status"), "Codex ⛔")
	})
	if f := h.paneOpt(pane, "#{@imux_flag}"); !strings.HasPrefix(f, "⛔ ") {
		t.Fatalf("pane flag %q", f)
	}
	c.waitScreen(h, "Codex hit its limit", 3*time.Second) // on_limit = off: a message only
	if h.watcherMenus() != 0 || h.runs("claude") != 0 {
		t.Fatal("off mode prompted or switched")
	}
	h.waitFor("limit cleared after expiry", 8*time.Second, func() bool {
		return !strings.Contains(h.mustEngine("show-options", "-gv", "@imux_status"), "⛔") && h.paneOpt(pane, "#{@imux_flag}") == ""
	})
	if st, _ := state.Read(); st.Limits["codex"] != nil {
		t.Fatal("expired limit kept in state.json")
	}
}

// TestLimitsOpenCodeGo (T85.3, D80): with an OpenCode Go plan, `imux limits`
// shows OpenCode's 5-hour, weekly and monthly use, read from `opencode api
// experimental.usage.limits`; without one, the row says what it said before.
func TestLimitsOpenCodeGo(t *testing.T) {
	h := newH(t, "")
	out := h.mustImux("limits")
	if !strings.Contains(out, "OpenCode uses your model provider's limits") {
		t.Fatalf("without Go:\n%s", out)
	}
	resets := time.Now().Add(2 * time.Hour).UnixMilli()
	testutil.WriteFile(t, filepath.Join(h.Log, "opencode.go-usage"), []byte(fmt.Sprintf(
		`{"location":{"directory":"/x"},"data":{"workspace":{"id":"w","name":"n","usageURL":"u"},"go":{`+
			`"rolling":{"percent":39,"limited":false,"resetsAt":%d},`+
			`"weekly":{"percent":15,"limited":false,"resetsAt":%d},`+
			`"monthly":{"percent":100,"limited":true,"resetsAt":%d}},"budgets":[]}}`, resets, resets+86400000, resets+10*86400000)))
	out = stripANSI(h.mustImux("limits"))
	for _, want := range []string{"5-hour", "39%", "weekly", "15%", "monthly", "100%", "limit reached"} {
		if !strings.Contains(out, want) {
			t.Errorf("limits lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "OpenCode uses your model provider's limits") {
		t.Errorf("with Go the provider note should not show:\n%s", out)
	}
	js := h.mustImux("limits", "--json")
	if !strings.Contains(js, `"opencode_go"`) || !strings.Contains(js, `"used_percent": 39`) {
		t.Errorf("json:\n%s", js)
	}
}

// limitText is a limit message whose reset is two hours from now: a fixed
// "resets 3pm" was a past reset (over, D124's fix) from 3pm to 3am.
func limitText() string {
	return "5-hour limit reached ∙ resets " + time.Now().Add(2*time.Hour).Format("3pm")
}
