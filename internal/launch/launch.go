// Package launch starts agent CLIs from launch specs.
//
// A spec is written to ~/.imux/launch/<rand>.json (0600) and consumed by
// `imux __exec <spec>`, which deletes it, sets PATH/IMUX_PANE/IMUX_AGENT,
// changes directory and replaces itself with the agent via execve. argv is
// never passed through a shell, and the prompt never touches an engine command
// line (no quoting, no size limit there).
package launch

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// Defaults.
const (
	DefaultMaxArgBytes = 102400
	// MaxTotalArgBytes bounds argv + environment (macOS ARG_MAX is 1 MiB).
	MaxTotalArgBytes = 900 << 10
)

// Spec describes one agent launch.
type Spec struct {
	Agent       session.AgentID   `json:"agent"`
	Bin         string            `json:"bin"`  // absolute path
	Args        []string          `json:"args"` // fully expanded (includes the prompt in argv mode)
	Dir         string            `json:"dir"`
	Env         map[string]string `json:"env,omitempty"` // at least PATH
	Pane        string            `json:"pane,omitempty"`
	MaxArgBytes int               `json:"max_arg_bytes,omitempty"`
	Fallback    *Spec             `json:"fallback,omitempty"` // used by the pane-died hook when a resume fails fast
}

// ErrTooLarge is returned when an argument or the whole argv is too big.
var ErrTooLarge = errors.New("launch: argument list too large")

// Validate checks the spec before exec.
func (s *Spec) Validate() error {
	if s.Bin == "" || !filepath.IsAbs(s.Bin) {
		return fmt.Errorf("launch: binary path %q is not absolute", s.Bin)
	}
	max := s.MaxArgBytes
	if max <= 0 {
		max = DefaultMaxArgBytes
	}
	total := len(s.Bin) + 1
	for _, a := range s.Args {
		if len(a) > max {
			return fmt.Errorf("%w: one argument is %d bytes (limit %d)", ErrTooLarge, len(a), max)
		}
		if strings.IndexByte(a, 0) >= 0 {
			return fmt.Errorf("launch: argument contains a NUL byte")
		}
		total += len(a) + 1
	}
	if total > MaxTotalArgBytes {
		return fmt.Errorf("%w: %d bytes in total", ErrTooLarge, total)
	}
	return nil
}

// Argv returns the full argument vector (argv[0] is the binary path).
func (s *Spec) Argv() []string { return append([]string{s.Bin}, s.Args...) }

// Environ returns base with the spec's overrides plus IMUX_PANE and
// IMUX_AGENT. Later duplicates are removed so overrides win.
func (s *Spec) Environ(base []string) []string {
	over := map[string]string{}
	for k, v := range s.Env {
		over[k] = v
	}
	if s.Pane != "" {
		over["IMUX_PANE"] = s.Pane
	}
	if s.Agent != "" {
		over["IMUX_AGENT"] = string(s.Agent)
	}
	out := make([]string, 0, len(base)+len(over))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if _, ok := over[k]; ok {
			continue
		}
		out = append(out, kv)
	}
	keys := make([]string, 0, len(over))
	for k := range over {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, k+"="+over[k])
	}
	return out
}

// EnvMark in an argument stands for the variables i-mux needs in a program
// the agent starts, as a TOML table: Codex gives its MCP servers only a few
// of its own (D225). FillEnv puts them in when the run starts, as only then
// its pane is known.
const EnvMark = "{imux_env}"

// markVars are EnvMark's variables, besides those that start with IMUX_:
// the pane's, the desktop's and where the CLIs keep their files. The home
// folder, the PATH and the like Codex passes on itself.
var markVars = map[string]bool{
	engine.EnvSocket: true, engine.EnvPane: true,
	"DISPLAY": true, "WAYLAND_DISPLAY": true, "XAUTHORITY": true, "DBUS_SESSION_BUS_ADDRESS": true, "WSL_DISTRO_NAME": true, "WSL_INTEROP": true,
	"XDG_RUNTIME_DIR": true, "XDG_SESSION_TYPE": true, "XDG_SESSION_ID": true, "XDG_CURRENT_DESKTOP": true, "XDG_DATA_DIRS": true, "XDG_CONFIG_HOME": true, "XDG_DATA_HOME": true, "XDG_STATE_HOME": true,
	"CLAUDE_CONFIG_DIR": true, "CODEX_HOME": true, "COPILOT_HOME": true,
}

// FillEnv replaces EnvMark in the arguments, for a run started from base.
func (s *Spec) FillEnv(base []string) {
	table := ""
	for i, a := range s.Args {
		if !strings.Contains(a, EnvMark) {
			continue
		}
		if table == "" {
			var kv []string
			for _, e := range s.Environ(base) {
				if k, v, _ := strings.Cut(e, "="); markVars[k] || strings.HasPrefix(k, "IMUX_") {
					b, _ := json.Marshal(v)
					kv = append(kv, k+"="+string(b))
				}
			}
			table = "{" + strings.Join(kv, ",") + "}"
		}
		s.Args[i] = strings.ReplaceAll(a, EnvMark, table)
	}
}

// Write stores the spec in ~/.imux/launch with mode 0600 and returns its path.
func Write(s *Spec) (string, error) {
	if err := paths.EnsureDir(paths.Launch()); err != nil {
		return "", err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	var r [8]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	p := filepath.Join(paths.Launch(), hex.EncodeToString(r[:])+".json")
	if err := paths.WriteFile(p, b); err != nil {
		return "", err
	}
	return p, nil
}

// Read loads a spec. With remove, the file is deleted after reading.
func Read(path string, remove bool) (*Spec, error) {
	b, err := os.ReadFile(path)
	if remove {
		os.Remove(path)
	}
	if err != nil {
		return nil, err
	}
	var s Spec
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("launch spec %s: %w", filepath.Base(path), err)
	}
	return &s, nil
}

// Sweep deletes leftover specs older than age.
func Sweep(age time.Duration) {
	ents, err := os.ReadDir(paths.Launch())
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-age)
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && fi.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(paths.Launch(), e.Name()))
		}
	}
}

// execFunc is sysx.Exec; tests replace it.
var execFunc = sysx.Exec

// Exec validates the spec, changes directory and replaces the current
// process with the agent. It returns only on error.
func Exec(s *Spec) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.Dir != "" {
		if err := os.Chdir(s.Dir); err != nil {
			return fmt.Errorf("launch: %w", err)
		}
	}
	env := s.Environ(os.Environ())
	if s.Dir != "" {
		env = setEnv(env, "PWD", s.Dir)
	}
	// An npm shim runs as what it runs, so cmd.exe never parses the prompt (§7.9).
	argv := sysx.Command(s.Bin, s.Args...)
	return execFunc(argv[0], argv, env)
}

func setEnv(env []string, k, v string) []string {
	out := env[:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, k+"=") {
			out = append(out, kv)
		}
	}
	return append(out, k+"="+v)
}
