package engine

import (
	"os"
	"strings"
)

// PaneEnv is what i-mux adds to the environment its processes start with, so
// the engine's server, every pane in it and every agent i-mux starts have it
// (D114). The engine has no set-environment; it gives its panes the
// environment the server started with.
//
// COPILOT_MULTIPLEXER=none: GitHub Copilot CLI copies the text selected in it
// with plain OSC 52, which set-clipboard on passes on to the terminal. Inside
// a multiplexer it asks the multiplexer's own program on PATH, which cannot
// talk to i-mux-core, and falls back to a DCS passthrough, which i-mux-core drops.
var PaneEnv = [][2]string{{"COPILOT_MULTIPLEXER", "none"}}

// SetPaneEnv puts PaneEnv into this process's environment, keeping any value
// the user set.
func SetPaneEnv() {
	for _, kv := range PaneEnv {
		if _, ok := os.LookupEnv(kv[0]); !ok {
			_ = os.Setenv(kv[0], kv[1])
		}
	}
}

// The names the engine gives a pane's programs, as the multiplexer it is
// compatible with does: agents, shells and their tools read them, so they
// keep their names (D128). Nothing else in i-mux spells them.
const (
	// EnvSocket is the variable holding "<socket>,<pid>,<session>" in every
	// pane: set, the program runs inside the engine.
	EnvSocket = "TMUX"
	// EnvPane is the variable holding the pane's id (%N).
	EnvPane = "TMUX_PANE"
	// TermProgram is TERM_PROGRAM inside a pane.
	TermProgram = "tmux"
	// TermType is the terminal type the engine's panes have.
	TermType = "tmux-256color"
)

// PaneOfEnv is the pane this process runs in, from its environment; "" outside
// the engine.
func PaneOfEnv() string { return os.Getenv(EnvPane) }

// SocketOfEnv is EnvSocket's value: "" outside the engine.
func SocketOfEnv() string { return os.Getenv(EnvSocket) }

// paneOnly are the variables that tie a process to the pane it started in
// (D175): the engine's, i-mux's, and the session markers an agent CLI gives
// what it runs (Claude Code's, the ones seen). A user's own setting of an
// agent CLI (CLAUDE_CODE_GIT_BASH_PATH, CLAUDE_CODE_USE_BEDROCK …) is not one.
var paneOnly = map[string]bool{
	EnvSocket: true, EnvPane: true, "IMUX_PANE": true, "IMUX_AGENT": true, "IMUX_ENV": true,
	"CLAUDECODE": true, "CLAUDE_PID": true, "CLAUDE_EFFORT": true, "AI_AGENT": true,
	"CLAUDE_CODE_ENTRYPOINT": true, "CLAUDE_CODE_SESSION_ID": true,
	"CLAUDE_CODE_MESSAGING_SOCKET": true, "CLAUDE_CODE_MESSAGING_TOKEN": true,
	"CLAUDE_CODE_EXECPATH": true, "CLAUDE_CODE_CHILD_SESSION": true,
	"CLAUDE_CODE_CHILD_NOTES_DIR": true, "CLAUDE_CODE_SESSION_ATTENDED": true,
	"CLAUDE_CODE_STARTER_READS_FOLDER_SETTINGS": true,
}

// Detach takes what ties this process to a pane out of its own environment
// (D175): a process that runs on its own (the Remote server, the watcher,
// the web server) is clean whoever started it, and so are what it runs and
// the binary it restarts as after an update (that takes its environment).
func Detach() {
	for k := range paneOnly {
		_ = os.Unsetenv(k)
	}
}

// DetachedEnv is env without what ties it to a pane (D175): the
// environment of a process i-mux starts on its own, away from any pane (the
// Remote server, the watcher, the web server, a scheduled run). A process
// started from an agent's pane would otherwise act for that pane (an imux
// command it runs targets it) and carry that agent's session.
func DetachedEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); !paneOnly[k] {
			out = append(out, kv)
		}
	}
	return out
}
