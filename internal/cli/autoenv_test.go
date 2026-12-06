package cli

import (
	"strings"
	"testing"
)

// TestAutoEnv: a scheduled run started from an agent's pane does not carry
// the pane or the agent's session (D175); its PATH and NO_COLOR are its own.
func TestAutoEnv(t *testing.T) {
	t.Setenv("TMUX", "/tmp/s,1,0")
	t.Setenv("TMUX_PANE", "%34")
	t.Setenv("IMUX_AGENT", "claude")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("NO_COLOR", "")
	t.Setenv("IMUX_D175_KEEP", "yes")
	env := "\n" + strings.Join(autoEnv("/agent/bin"), "\n") + "\n"
	for _, k := range []string{"TMUX=", "TMUX_PANE=", "IMUX_AGENT=", "CLAUDECODE="} {
		if strings.Contains(env, "\n"+k) {
			t.Errorf("a run has %s", k)
		}
	}
	for _, kv := range []string{"IMUX_D175_KEEP=yes", "PATH=/agent/bin", "NO_COLOR=1"} {
		if !strings.Contains(env, "\n"+kv+"\n") {
			t.Errorf("a run lacks %s", kv)
		}
	}
	if strings.Count(env, "\nPATH=") != 1 || strings.Count(env, "\nNO_COLOR=") != 1 {
		t.Errorf("PATH or NO_COLOR twice: %s", env)
	}
}
