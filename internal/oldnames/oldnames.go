// Package oldnames holds the names i-mux used before it ran on its own
// engine alone (D87, D128): they are read so that old setups keep working,
// and are spelled nowhere else.
package oldnames

import "os"

// Multiplexer is the multiplexer i-mux ran on before i-mux-core: the old
// name of the [workspace] section, of an engine.backend, of the engine's
// files in ~/.imux and of an earlier i-mux's server.
const Multiplexer = "tmux"

// EnvPrefix starts the engine's environment variables (D128); oldEnvPrefix
// started them before.
const (
	EnvPrefix    = "IMUX_ENGINE_"
	oldEnvPrefix = "IMUX_" + "TMUX_"
)

// Env is the engine's environment variable name (BIN, SOCKET, RECORD):
// IMUX_ENGINE_<name>, else its old name.
func Env(name string) string {
	if v := os.Getenv(EnvPrefix + name); v != "" {
		return v
	}
	return os.Getenv(oldEnvPrefix + name)
}

// ConfFile and LocalConfFile are the old names of the engine's config files
// in ~/.imux: the generated one and the user's own.
const (
	ConfFile      = Multiplexer + ".conf"
	LocalConfFile = Multiplexer + ".local.conf"
)
