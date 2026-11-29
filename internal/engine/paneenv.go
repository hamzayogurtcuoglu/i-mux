package engine

import "os"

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
