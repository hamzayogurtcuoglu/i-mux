//go:build e2e && !windows

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestClaudeAccounts (D217): `imux account add` makes a login's folder
// linking Main's conversations and opens a Claude with it beside the pane;
// `imux account use main` restarts that Claude without it, resuming the
// same conversation, and `use personal` takes it back there.
func TestClaudeAccounts(t *testing.T) {
	h := newH(t, "")
	pane := h.startSession("claude")
	h.run("claude", 1)
	out := h.mustImux("account", "add", "personal", "--pane", pane)
	dir := filepath.Join(h.Homes.Imux, "accounts", "claude", "personal")
	if strings.TrimSpace(out) != dir {
		t.Fatalf("add printed %q", out)
	}
	if got, err := os.Readlink(filepath.Join(dir, "projects")); err != nil || got != filepath.Join(h.Homes.Claude, "projects") {
		t.Fatalf("projects links to %q (%v)", got, err)
	}
	h.run("claude", 2)
	if env := h.runEnv("claude", 2); env["CLAUDE_CONFIG_DIR"] != dir {
		t.Fatalf("the new account's Claude runs with %q", env["CLAUDE_CONFIG_DIR"])
	}
	if out := h.mustImux("account", "ls"); !strings.Contains(out, "main\tMain\n") || !strings.Contains(out, "personal\tPersonal\n") {
		t.Fatalf("ls %q", out)
	}
	var second string
	h.waitFor("the new pane", 5*time.Second, func() bool {
		for _, l := range strings.Split(strings.TrimSpace(h.mustEngine("list-panes", "-a", "-F", "#{pane_id}\t#{@imux_env}")), "\n") {
			if id, env, _ := strings.Cut(l, "\t"); env == "personal" {
				second = id
			}
		}
		return second != ""
	})
	id := h.sessionPath("claude", 2)
	time.Sleep(1100 * time.Millisecond) // whole-second timestamps in the fakes
	h.mustImux("account", "use", "main", "--pane", second, "--yes")
	argv := h.run("claude", 3)
	if env := h.runEnv("claude", 3); env["CLAUDE_CONFIG_DIR"] == dir {
		t.Fatalf("Main's Claude still runs with the account's folder")
	}
	if len(argv) < 2 || argv[0] != "--resume" || !strings.Contains(id, argv[1]) {
		t.Fatalf("restart argv %q (session %s)", argv, id)
	}
	if got := h.paneOpt(second, "#{@imux_env}"); got != "" {
		t.Fatalf("@imux_env %q after use main", got)
	}
	time.Sleep(1100 * time.Millisecond)
	h.mustImux("account", "use", "personal", "--pane", second, "--yes")
	h.run("claude", 4)
	if env := h.runEnv("claude", 4); env["CLAUDE_CONFIG_DIR"] != dir {
		t.Fatalf("back to the account: %q", env["CLAUDE_CONFIG_DIR"])
	}
}
