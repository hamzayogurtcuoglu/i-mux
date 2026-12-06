package auto

import (
	"strings"
	"testing"
)

// TestDetachedCommandEnv: started from an agent's pane, the command does
// not carry the pane or the agent's session; the rest stays (D175).
func TestDetachedCommandEnv(t *testing.T) {
	t.Setenv("TMUX_PANE", "%34")
	t.Setenv("IMUX_PANE", "%34")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_MESSAGING_TOKEN", "secret")
	t.Setenv("IMUX_D175_KEEP", "yes")
	cmd := launchCmd("/x/imux", []string{"__auto", "exec", "x"})
	if cmd.Env == nil {
		t.Fatal("the command inherits the whole environment")
	}
	env := strings.Join(cmd.Env, "\n")
	for _, k := range []string{"TMUX_PANE=", "IMUX_PANE=", "CLAUDECODE=", "CLAUDE_CODE_MESSAGING_TOKEN="} {
		if strings.Contains("\n"+env, "\n"+k) {
			t.Errorf("the command has %s", k)
		}
	}
	if !strings.Contains(env, "IMUX_D175_KEEP=yes") {
		t.Error("the command lost the rest of the environment")
	}
}
