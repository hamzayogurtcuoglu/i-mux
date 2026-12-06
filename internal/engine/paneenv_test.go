package engine

import (
	"os"
	"slices"
	"testing"
)

// TestDetachedEnv: what ties a process to its pane goes; the rest, the
// user's agent settings included, stays (D175).
func TestDetachedEnv(t *testing.T) {
	in := []string{
		"HOME=/h", "PATH=/bin", "IMUX_HOME=/h/.imux", "COPILOT_MULTIPLEXER=none",
		"TMUX=/tmp/imux-core-1/imux,1,0", "TMUX_PANE=%34", "IMUX_PANE=%34", "IMUX_AGENT=claude",
		"CLAUDECODE=1", "AI_AGENT=claude-code_2_agent", "CLAUDE_PID=9", "CLAUDE_EFFORT=high", "CLAUDE_CODE_ENTRYPOINT=cli",
		"CLAUDE_CODE_SESSION_ID=s", "CLAUDE_CODE_MESSAGING_SOCKET=/tmp/x.sock",
		"CLAUDE_CODE_MESSAGING_TOKEN=secret", "CLAUDE_CODE_EXECPATH=/x",
		"CLAUDE_CODE_CHILD_SESSION=1", "CLAUDE_CODE_CHILD_NOTES_DIR=/n",
		"CLAUDE_CODE_SESSION_ATTENDED=1", "CLAUDE_CODE_STARTER_READS_FOLDER_SETTINGS=0",
		"CLAUDE_CODE_GIT_BASH_PATH=C:/git/bash.exe", "CLAUDE_CODE_USE_BEDROCK=1",
		"TMUXX=keep", "NOEQUALS",
	}
	want := []string{
		"HOME=/h", "PATH=/bin", "IMUX_HOME=/h/.imux", "COPILOT_MULTIPLEXER=none",
		"CLAUDE_CODE_GIT_BASH_PATH=C:/git/bash.exe", "CLAUDE_CODE_USE_BEDROCK=1",
		"TMUXX=keep", "NOEQUALS",
	}
	if got := DetachedEnv(in); !slices.Equal(got, want) {
		t.Fatalf("DetachedEnv:\n got %q\nwant %q", got, want)
	}
	if got := DetachedEnv(nil); len(got) != 0 {
		t.Fatalf("DetachedEnv(nil) = %q", got)
	}
}

// TestDetach: the process itself loses what ties it to a pane (D175).
func TestDetach(t *testing.T) {
	for k := range paneOnly { // given back as they were after the test
		if v, ok := os.LookupEnv(k); ok {
			t.Setenv(k, v)
		} else {
			t.Setenv(k, "")
			_ = os.Unsetenv(k)
		}
	}
	t.Setenv("TMUX_PANE", "%34")
	t.Setenv("IMUX_PANE", "%34")
	t.Setenv("CLAUDE_CODE_MESSAGING_TOKEN", "secret")
	t.Setenv("CLAUDE_CODE_USE_BEDROCK", "1")
	Detach()
	for _, k := range []string{"TMUX_PANE", "IMUX_PANE", "CLAUDE_CODE_MESSAGING_TOKEN"} {
		if v, ok := os.LookupEnv(k); ok {
			t.Errorf("%s=%s stayed", k, v)
		}
	}
	if os.Getenv("CLAUDE_CODE_USE_BEDROCK") != "1" {
		t.Error("the user's own setting went")
	}
}
