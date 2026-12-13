package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// MaxLog is how much of a plugin's log is kept: its last 256 KB (D190).
const MaxLog = 256 << 10

// Where is what a command or an event runs for (D190's environment).
type Where struct {
	Bin     string // the running imux (IMUX_BIN)
	Pane    string // IMUX_PANE
	Project string // the project's folder (IMUX_PROJECT), where it runs
	Session string // IMUX_SESSION
	Term    bool   // it has a terminal of its own: a popup, a pane, a tab (EnvTerm)
}

// EnvTerm is "1" for a command with a terminal of its own (Where.Term):
// imux choose shows its Quick Pick there, as a popup does not open over
// another (D190).
const EnvTerm = "IMUX_PLUGIN_TERM"

// Entry is an enabled plugin's command.
type Entry struct {
	Plugin  Plugin
	Command Command
}

// Commands lists the commands of the plugins that run here, plugins by
// id, each one's commands in its manifest's order.
func (s *Store) Commands() ([]Entry, error) {
	ps, err := s.List()
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, p := range ps {
		if !p.Runs() {
			continue
		}
		for _, c := range p.Manifest.Commands {
			out = append(out, Entry{Plugin: p, Command: c})
		}
	}
	return out, nil
}

// Command finds command cmd of installed plugin id, with why it cannot run.
func (s *Store) Command(id, cmd string) (Plugin, Command, error) {
	p, ok, err := s.Get(id)
	if err != nil {
		return Plugin{}, Command{}, err
	}
	switch {
	case !ok:
		return Plugin{}, Command{}, fmt.Errorf("no plugin %q is installed", id)
	case p.Disabled:
		return p, Command{}, fmt.Errorf("plugin %s is disabled (imux plugin enable %s)", id, id)
	case p.Problem != nil:
		return p, Command{}, fmt.Errorf("plugin %s does not run here: %s", id, p.Problem)
	}
	for _, c := range p.Manifest.Commands {
		if c.ID == cmd {
			return p, c, nil
		}
	}
	return p, Command{}, fmt.Errorf("plugin %s has no command %q", id, cmd)
}

// Argv is argv for p on this system: ${IMUX_PLUGIN_DIR} and
// ${IMUX_PLUGIN_DATA} replaced by its folders, nothing else.
func (s *Store) Argv(p Plugin, a Argv) []string {
	r := strings.NewReplacer("${IMUX_PLUGIN_DIR}", p.Dir, "${IMUX_PLUGIN_DATA}", s.DataDir(p.ID))
	argv := a.For(s.System)
	out := make([]string, len(argv))
	for i, w := range argv {
		out[i] = r.Replace(w)
	}
	return out
}

// Environ is the variables p runs with (D190), as KEY=value. IMUX_AGENT
// is cleared: a plugin is not an agent, and what it sends with imux send
// is the user's (the engine's environment can carry the first agent's).
func (s *Store) Environ(p Plugin, at Where) []string {
	term := ""
	if at.Term {
		term = "1"
	}
	return []string{
		"IMUX_BIN=" + at.Bin,
		"IMUX_PANE=" + at.Pane,
		"IMUX_PROJECT=" + at.Project,
		"IMUX_SESSION=" + at.Session,
		"IMUX_PLUGIN_ID=" + p.ID,
		"IMUX_PLUGIN_DIR=" + p.Dir,
		"IMUX_PLUGIN_DATA=" + s.DataDir(p.ID),
		EnvTerm + "=" + term,
		"IMUX_AGENT=",
	}
}

// LogFile is plugin id's log: its background runs' and events' output.
func (s *Store) LogFile(id string) string { return filepath.Join(s.DataDir(id), "log") }

// Merge is env with vars set, each replacing its name's value.
func Merge(env, vars []string) []string {
	names := map[string]bool{}
	for _, kv := range vars {
		k, _, _ := strings.Cut(kv, "=")
		names[envKey(k)] = true
	}
	out := make([]string, 0, len(env)+len(vars))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !names[envKey(k)] {
			out = append(out, kv)
		}
	}
	return append(out, vars...)
}

// Outcome is how a run ended.
type Outcome struct {
	Exit     int // its exit status; -1 when a signal ended it
	TimedOut bool
	Err      error // it did not start
}

// Run runs argv in dir with env, stdin from in, its output into the
// plugin's log (log): cut to its last MaxLog, a line before and after each
// run. It is stopped, with what it started, after timeout (0: never) or
// when ctx ends.
func Run(ctx context.Context, argv, env []string, dir string, in io.Reader, log, label string, timeout time.Duration) Outcome {
	if len(argv) == 0 {
		return Outcome{Err: errors.New("nothing to run on this system")}
	}
	lw := &Log{Path: log, Max: MaxLog}
	start := time.Now()
	fmt.Fprintf(lw, "--- %s %s: %s\n", start.Format("2006-01-02 15:04:05"), label, strings.Join(argv, " "))
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	argv = sysx.Command(argv[0], argv[1:]...) // an npm shim's program (§7.9)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdin = dir, env, in
	cmd.Stdout, cmd.Stderr = lw, lw
	sysx.KillGroupOnCancel(cmd)
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	o := Outcome{}
	var ee *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		o.TimedOut, o.Exit = true, -1
	case err == nil:
	case errors.As(err, &ee):
		if o.Exit = ee.ExitCode(); o.Exit == 0 {
			o.Exit = -1
		}
	default:
		o.Err = err
	}
	end := fmt.Sprintf("exit %d", o.Exit)
	switch {
	case o.TimedOut:
		end = fmt.Sprintf("stopped after %s", timeout)
	case o.Err != nil:
		end = o.Err.Error()
	}
	fmt.Fprintf(lw, "--- %s (%s)\n", end, time.Since(start).Round(time.Millisecond))
	return o
}

// Log appends to a plugin's log file and keeps its last Max bytes: each
// write opens the file to append and closes it, so two runs at once
// interleave lines rather than overwrite them.
type Log struct {
	Path string
	Max  int64
	mu   sync.Mutex
}

func (l *Log) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := paths.EnsureDir(filepath.Dir(l.Path)); err != nil {
		return 0, err
	}
	f, err := os.OpenFile(l.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, paths.FileMode)
	if err != nil {
		return 0, err
	}
	n, err := f.Write(b)
	fi, serr := f.Stat()
	f.Close()
	if err != nil {
		return n, err
	}
	// Cut it once it is twice its size: the last Max bytes, from a line's start.
	if serr == nil && fi.Size() > 2*l.Max {
		_ = l.cut()
	}
	return n, nil
}

func (l *Log) cut() error {
	data, err := os.ReadFile(l.Path)
	if err != nil || int64(len(data)) <= l.Max {
		return err
	}
	data = data[int64(len(data))-l.Max:]
	if i := strings.IndexByte(string(data), '\n'); i >= 0 && i < len(data)-1 {
		data = data[i+1:]
	}
	return paths.WriteFile(l.Path, data)
}

// envKey is a variable's name as Merge compares it: without case, as
// Windows does; the names Merge sets (IMUX_…) are upper case everywhere.
func envKey(k string) string { return strings.ToUpper(k) }
