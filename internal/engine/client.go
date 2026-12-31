// Package the engine runs engine commands on imux's private socket (`the engine -L imux`).
//
// Several commands are batched into one exec with `;` separators, and their
// output is split with delimiter lines (Sections). Failures are classified
// into typed errors (no server, no session, no pane, no client).
//
// Setting IMUX_ENGINE_RECORD=<file> appends every invocation to that file as one
// JSON line; tests use it to assert which engine commands imux ran.
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/oldnames"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// DefaultSocket is the socket name used with `the engine -L`.
const DefaultSocket = "imux"

// Typed errors. Use errors.Is.
var (
	ErrNoServer  = errors.New("engine: no server running")
	ErrNoSession = errors.New("engine: session not found")
	ErrNoPane    = errors.New("engine: pane not found")
	ErrNoClient  = errors.New("engine: client not found")
	ErrNotFound  = errors.New("imux-core: binary not found")
)

// Error is a failed the engine invocation.
type Error struct {
	Args   []string
	Stderr string
	Kind   error // one of the typed errors, or nil
	Err    error // the exec error
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" && e.Err != nil {
		msg = e.Err.Error()
	}
	if e.Kind != nil && msg == "" {
		return e.Kind.Error()
	}
	return "engine: " + msg
}

// Unwrap returns the typed error, so errors.Is works.
func (e *Error) Unwrap() error { return e.Kind }

// classify maps the engine's stderr to a typed error.
func classify(stderr string) error {
	s := strings.ToLower(stderr)
	switch {
	case strings.Contains(s, "no server running"),
		strings.Contains(s, "error connecting to"),
		strings.Contains(s, "server exited"),
		strings.Contains(s, "lost server"):
		return ErrNoServer
	case strings.Contains(s, "can't find session"), strings.Contains(s, "session not found"),
		strings.Contains(s, "no such session"):
		return ErrNoSession
	case strings.Contains(s, "can't find pane"), strings.Contains(s, "no such pane"),
		strings.Contains(s, "can't find window"), strings.Contains(s, "no such window"):
		return ErrNoPane
	case strings.Contains(s, "can't find client"), strings.Contains(s, "no current client"):
		return ErrNoClient
	}
	return nil
}

// Runner executes the engine binary with args. Tests use a fake.
type Runner interface {
	Run(ctx context.Context, bin string, args []string) (stdout, stderr []byte, err error)
}

// ExecRunner runs the engine as a child process.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, bin string, args []string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	cmd.Stdin = nil
	err := cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

// EngineCommand runs an engine command line inside this process: i-mux-core's
// engine.Command (its E18), which cmd/imux sets (D92). nil, as in test
// binaries, leaves every command to the engine's binary.
var EngineCommand func(ctx context.Context, args []string, stdout, stderr io.Writer) (code int, handled bool)

// EngineRunner runs a command line in this process through EngineCommand
// when it can (D92), else as a child process: the engine must be an
// existing imux-core file, the line must ask no -V (the binary's own
// version), and IMUX_ENGINE_INPROC must not be "0"; a line the engine
// leaves to its binary (one that starts a server) runs the binary.
type EngineRunner struct{}

// ExitCodeError is a non-zero exit code of a command run in this process,
// as *exec.ExitError is the binary's.
type ExitCodeError struct{ Code int }

func (e *ExitCodeError) Error() string { return "exit status " + strconv.Itoa(e.Code) }

// Run implements Runner.
func (EngineRunner) Run(ctx context.Context, bin string, args []string) ([]byte, []byte, error) {
	if inProcess(bin, args) {
		var out, errb bytes.Buffer
		if code, handled := EngineCommand(ctx, args, &out, &errb); handled {
			if code != 0 {
				return out.Bytes(), errb.Bytes(), &ExitCodeError{Code: code}
			}
			return out.Bytes(), errb.Bytes(), nil
		}
	}
	return ExecRunner{}.Run(ctx, bin, args)
}

// inProcess reports whether EngineRunner may run args in this process.
func inProcess(bin string, args []string) bool {
	if EngineCommand == nil || os.Getenv("IMUX_ENGINE_INPROC") == "0" || !RunsAsEngine(bin) {
		return false
	}
	for _, a := range args {
		if a == "-V" {
			return false
		}
	}
	path := bin
	if !strings.ContainsAny(bin, `/\`) {
		p, err := exec.LookPath(bin)
		if err != nil {
			return false
		}
		path = p
	}
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// Cmd is one engine command with its arguments, e.g. {"set", "-p", "@x", "1"}.
type Cmd []string

// Client talks to one engine server.
type Client struct {
	Bin     string // the engine binary (imux-core)
	Socket  string // -L name
	Config  string // -f file used when the server starts; "" = the engine's default
	Runner  Runner
	Spawner Spawner       // for Spawn; nil = the Runner if it can, else exec
	Record  string        // IMUX_ENGINE_RECORD file; "" = off
	Timeout time.Duration // per exec; 0 = 5 s

	recMu sync.Mutex
}

// Socket returns the socket name: $IMUX_ENGINE_SOCKET or "imux".
func Socket() string {
	if s := oldnames.Env("SOCKET"); s != "" {
		return s
	}
	return DefaultSocket
}

// New returns a client for imux's socket with config file conf. The engine
// is i-mux-core (D87): IMUX_ENGINE_BIN when set, else EngineBin().
func New(conf string) *Client {
	bin := oldnames.Env("BIN")
	if bin == "" {
		bin = EngineBin()
	}
	return &Client{
		Bin:    bin,
		Socket: Socket(),
		Config: conf,
		Runner: EngineRunner{},
		Record: oldnames.Env("RECORD"),
	}
}

// EngineBin is the engine i-mux runs on, i-mux-core (D87), whatever else is
// installed or not: the imux-core next to the running imux binary, else the
// one on the PATH, else, for an imux that carries the engine (D88: go
// install alone), ~/.imux/engine/imux-core made from imux itself; none of
// them, the name, so the exec error names it too, while doctor explains.
func EngineBin() string {
	self, selfErr := os.Executable()
	if selfErr == nil {
		p := filepath.Join(filepath.Dir(self), EngineName+sysx.ExeSuffix)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && sysx.Executable(st) {
			return p
		}
	}
	if p, err := exec.LookPath(EngineName); err == nil {
		return p
	}
	if CarriesEngine && selfErr == nil {
		if p, err := carriedEngine(self, carriedDir()); err == nil {
			return p
		}
	}
	return EngineName
}

// BaseArgs returns the arguments that select the socket and config.
func (c *Client) BaseArgs() []string {
	a := []string{"-L", c.Socket}
	if c.Config != "" {
		a = append(a, "-f", c.Config)
	}
	return a
}

// Argv returns the full argument vector (without the binary) for cmds,
// joined with ";" separators. It adds -u: without a UTF-8 locale (LANG unset,
// as under launchd, cron or CI) the engine ≥ 3.5 prints tabs, control characters
// and non-ASCII text in command output as "_", which breaks the tab-separated
// rows imux parses and the agents' screens the watcher reads.
func (c *Client) Argv(cmds ...Cmd) []string {
	args := append(c.BaseArgs(), "-u")
	for i, cmd := range cmds {
		if i > 0 {
			args = append(args, ";")
		}
		for _, a := range cmd {
			args = append(args, EscapeArg(a))
		}
	}
	return args
}

// EscapeArg protects an argument from being read as a command separator:
// The engine strips a trailing ";" from an argument and ends the command there, so
// it is sent as `\;`, which the engine turns back into a literal ";".
func EscapeArg(a string) string {
	if strings.HasSuffix(a, ";") {
		return a[:len(a)-1] + `\;`
	}
	return a
}

// Waiting is c with d per exec instead of its Timeout: for commands that
// wait on the user, as a display-popup that returns when its popup closes.
func (c *Client) Waiting(d time.Duration) *Client {
	return &Client{Bin: c.Bin, Socket: c.Socket, Config: c.Config, Runner: c.Runner, Spawner: c.Spawner, Record: c.Record, Timeout: d}
}

// Run executes cmds in one the engine invocation and returns stdout.
func (c *Client) Run(ctx context.Context, cmds ...Cmd) (string, error) {
	noteSaid(cmds)
	args := c.Argv(cmds...)
	c.record(args)
	to := c.Timeout
	if to <= 0 {
		to = 5 * time.Second
		if startsServer(cmds) {
			to = StartTimeout
		}
	}
	ctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	r := c.Runner
	if r == nil {
		r = EngineRunner{}
	}
	out, errb, err := r.Run(ctx, c.Bin, args)
	if err != nil {
		if notFound(err) {
			return "", &Error{Args: args, Kind: ErrNotFound, Err: err}
		}
		return string(out), &Error{Args: args, Stderr: string(errb), Kind: classify(string(errb)), Err: err}
	}
	return string(out), nil
}

// notFound reports whether err means the engine binary could not be started.
func notFound(err error) bool {
	var ee *exec.Error
	return errors.As(err, &ee) || errors.Is(err, fs.ErrNotExist)
}

// StartTimeout is how long a command list that can start the server may
// take (D182): the server it starts listens at once and runs the command
// once its config has loaded (i-mux-core C12.18), which on a busy machine
// or with a slow line in engine.local.conf takes seconds.
var StartTimeout = 30 * time.Second

// startCmds are the engine's commands that start its server when none runs
// (their StartServer flag, as tmux's CMD_STARTSERVER).
var startCmds = map[string]bool{
	"new-session": true, "new": true, "start-server": true, "start": true,
	"attach-session": true, "attach": true, "list-keys": true, "lsk": true,
	"list-commands": true, "lscm": true,
}

// startsServer reports whether cmds can start the server.
func startsServer(cmds []Cmd) bool {
	for _, c := range cmds {
		if len(c) > 0 && startCmds[c[0]] {
			return true
		}
	}
	return false
}

// Spawner starts the engine without waiting for it. Tests replace it.
type Spawner interface {
	Spawn(bin string, args []string) error
}

// EnvSpawner is a Spawner that can add environment variables (SpawnEnv).
type EnvSpawner interface {
	SpawnEnv(bin string, args, env []string) error
}

type execSpawner struct{}

func (s execSpawner) Spawn(bin string, args []string) error { return s.SpawnEnv(bin, args, nil) }

func (execSpawner) SpawnEnv(bin string, args, env []string) error {
	cmd := exec.Command(bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil // /dev/null: hold no caller pipes
	// A client started from inside a pane (the engine socket variable set) does not show
	// display-menu on another client; it is not part of the workspace.
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, EnvSocket+"=") && !strings.HasPrefix(kv, EnvPane+"=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Spawn runs cmds in an engine client that is not waited for. display-menu
// blocks its client until the menu closes, so menus are opened this way and
// imux exits at once.
func (c *Client) Spawn(cmds ...Cmd) error { return c.SpawnEnv(nil, cmds...) }

// SpawnEnv is Spawn with env ("K=V") added to the engine client's environment
// (the pane id: the pane its commands start from). A Spawner that cannot add
// it gets the commands alone.
func (c *Client) SpawnEnv(env []string, cmds ...Cmd) error {
	noteSaid(cmds)
	args := c.Argv(cmds...)
	c.record(args)
	sp := c.Spawner
	if sp == nil {
		if r, ok := c.Runner.(Spawner); ok {
			sp = r
		} else {
			sp = execSpawner{}
		}
	}
	var err error
	if es, ok := sp.(EnvSpawner); ok && len(env) > 0 {
		err = es.SpawnEnv(c.Bin, args, env)
	} else {
		err = sp.Spawn(c.Bin, args)
	}
	if err != nil {
		if notFound(err) {
			return &Error{Args: args, Kind: ErrNotFound, Err: err}
		}
		return &Error{Args: args, Err: err}
	}
	return nil
}

// Do is Run with a background context.
func (c *Client) Do(cmds ...Cmd) (string, error) { return c.Run(context.Background(), cmds...) }

// record appends one invocation to the recorder file.
func (c *Client) record(args []string) {
	if c.Record == "" {
		return
	}
	line, err := json.Marshal(struct {
		T    int64    `json:"t"`
		Pid  int      `json:"pid"`
		Args []string `json:"args"`
	}{time.Now().UnixMilli(), os.Getpid(), args})
	if err != nil {
		return
	}
	c.recMu.Lock()
	defer c.recMu.Unlock()
	f, err := os.OpenFile(c.Record, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}

// Recorded is one invocation read back from a recorder file.
type Recorded struct {
	T    int64    `json:"t"`
	Pid  int      `json:"pid"`
	Args []string `json:"args"`
}

// ReadRecord parses a recorder file.
func ReadRecord(path string) ([]Recorded, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Recorded
	for _, line := range strings.Split(string(b), "\n") {
		if line == "" {
			continue
		}
		var r Recorded
		if err := json.Unmarshal([]byte(line), &r); err == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

// --- server and environment ------------------------------------------------

// Running reports whether the server answers.
func (c *Client) Running(ctx context.Context) bool {
	_, err := c.Run(ctx, Cmd{"list-sessions", "-F", "#{session_name}"})
	return err == nil
}

// Inside reports whether the process runs inside a pane of this client's
// server, using EnvSocket ("<socket path>,<pid>,<session index>").
func (c *Client) Inside(env string) bool {
	if env == "" {
		return false
	}
	// <socket path>,<pid>,<session>, read from the right: the path may hold a
	// comma (a Windows profile's name, §9.2a).
	sock := env
	for range 2 {
		if i := strings.LastIndexByte(sock, ','); i >= 0 {
			sock = sock[:i]
		}
	}
	return filepath.Base(sock) == c.Socket
}

// --- output parsing --------------------------------------------------------

// Delim starts a delimiter line printed between batched commands' output:
// `display -p "\t\timux:<key>"`. It starts with tabs because captured screen
// text never contains a tab (the engine stores a tab as cursor movement), and tabs
// pass through display-message unchanged; control characters such as \x1e
// would not: version 3.4 prints them as octal escapes ("\036").
const Delim = "\t\timux:"

// DelimCmd returns the command that prints the delimiter line for key.
// Keys are often pane ids ("%3"), so they are escaped for display-message.
func DelimCmd(key string) Cmd { return Cmd{"display-message", "-p", Delim + EscapeMessage(key)} }

// Sections splits batched output at delimiter lines. Output before the first
// delimiter is returned under the key "".
func Sections(out string) map[string]string {
	res := map[string]string{}
	key := ""
	var b strings.Builder
	flush := func() {
		if prev, ok := res[key]; ok {
			res[key] = prev + b.String()
		} else if b.Len() > 0 || key != "" {
			res[key] = b.String()
		}
		b.Reset()
	}
	for len(out) > 0 {
		line, rest, found := strings.Cut(out, "\n")
		out = rest
		if k, ok := strings.CutPrefix(line, Delim); ok {
			flush()
			key = k
			continue
		}
		b.WriteString(line)
		if found {
			b.WriteByte('\n')
		}
	}
	flush()
	return res
}

// Rows splits format output into lines of tab-separated fields. Each row has
// exactly n fields: missing ones are "", extra tabs stay in the last field.
// Empty lines are skipped.
func Rows(out string, n int) [][]string {
	var rows [][]string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		f := strings.SplitN(line, "\t", n)
		for len(f) < n {
			f = append(f, "")
		}
		rows = append(rows, f)
	}
	return rows
}

// --- version ---------------------------------------------------------------

// Version is the engine's parsed `-V` line.
type Version struct {
	Major, Minor int
	Suffix       string // "a" in 3.2a
	Engine       string // "imux-core 1.2.3" in "tmux 3.8 (imux-core 1.2.3)" (D83)
	Raw          string
}

// AtLeast reports whether v ≥ major.minor.
func (v Version) AtLeast(major, minor int) bool {
	return v.Major > major || v.Major == major && v.Minor >= minor
}

func (v Version) String() string {
	if v.Raw != "" {
		return v.Raw
	}
	return fmt.Sprintf("%d.%d%s", v.Major, v.Minor, v.Suffix)
}

// ParseVersion parses `tmux -V` output: "tmux 3.2a", "tmux next-3.5",
// "tmux 3.8", and i-mux-core's "tmux 3.8 (imux-core X.Y.Z)" (D83), whose
// bracket names i-mux-core while the version it is compatible with stays
// outside it.
// Development builds ("master", "openbsd-7.6" as the version) count as
// newer than any release. It reports false if nothing was recognized.
func ParseVersion(s string) (Version, bool) {
	s = strings.TrimSpace(s)
	raw := strings.TrimPrefix(s, "tmux ")
	v := Version{Raw: raw}
	t := raw
	if i := strings.IndexByte(t, '('); i >= 0 {
		if j := strings.LastIndexByte(t, ')'); j > i {
			v.Engine = strings.TrimSpace(t[i+1 : j])
		}
		t = strings.TrimSpace(t[:i])
	}
	if t == "" {
		return v, false
	}
	if t == "master" || strings.HasPrefix(t, "openbsd-") {
		v.Major, v.Minor = 99, 0
		return v, true
	}
	isNext := strings.HasPrefix(t, "next-")
	t = strings.TrimPrefix(t, "next-")
	maj, rest, ok := strings.Cut(t, ".")
	if !ok {
		return v, false
	}
	m, err := strconv.Atoi(maj)
	if err != nil {
		return v, false
	}
	i := 0
	for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	if i == 0 {
		return v, false
	}
	n, err := strconv.Atoi(rest[:i])
	if err != nil {
		return v, false
	}
	v.Major, v.Minor, v.Suffix = m, n, rest[i:]
	if isNext {
		v.Suffix = "-next"
	}
	return v, true
}

// EngineVersion returns the engine's own version — "1.2.3" for Engine
// "imux-core 1.2.3" — or "" when the version line named no engine.
func (v Version) EngineVersion() string {
	s, ok := strings.CutPrefix(v.Engine, "imux-core ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

// MinCoreVersion is the oldest i-mux-core engine whose behavior i-mux relies
// on (D83); doctor warns about an older one. 0.0.0 until the engine's first
// release is pinned. A var so tests can raise it.
var MinCoreVersion = "0.0.0"

// BinVersion runs the engine's `-V`.
func (c *Client) BinVersion(ctx context.Context) (Version, error) {
	to := c.Timeout
	if to <= 0 {
		to = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	r := c.Runner
	if r == nil {
		r = ExecRunner{}
	}
	out, errb, err := r.Run(ctx, c.Bin, []string{"-V"})
	if err != nil {
		if notFound(err) {
			return Version{}, ErrNotFound
		}
		return Version{}, &Error{Args: []string{"-V"}, Stderr: string(errb), Err: err}
	}
	v, ok := ParseVersion(string(out))
	if !ok {
		return v, fmt.Errorf("engine: unrecognized version %q", strings.TrimSpace(string(out)))
	}
	return v, nil
}

// --- quoting for engine command strings -----------------------------------------

// Quote returns s as one word of an engine command string (menu items, bindings
// and hooks are parsed by the engine's command parser). Inside single quotes
// nothing is expanded; a single quote itself is written as '\” (close,
// escaped quote, reopen).
func Quote(s string) string {
	if s != "" && isSafe(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// QuoteDouble returns s as a double-quoted word of an engine command string,
// for commands nested inside commands (if-shell, hooks). Backslash, double
// quote and $ (environment expansion) are escaped.
func QuoteDouble(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`)
	return `"` + r.Replace(s) + `"`
}

// ShQuote quotes s for sh (run-shell passes its command to /bin/sh -c).
func ShQuote(s string) string {
	if s != "" && isSafe(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// ShJoin quotes and joins argv for sh.
func ShJoin(argv ...string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = ShQuote(a)
	}
	return strings.Join(q, " ")
}

func isSafe(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_-./:%@=,+", r):
		default:
			return false
		}
	}
	return true
}

// EscapeFormat makes text safe inside an engine format (menu item names, status
// lines, display-message): "#" starts a format, so it is doubled.
func EscapeFormat(s string) string { return strings.ReplaceAll(s, "#", "##") }

// BoxText is EscapeFormat for a menu's title and rows and a popup's title,
// without emoji variation selectors (U+FE0F): the engine counts "🎙️" as one
// cell when it sizes the box and draws two, and the frame, one cell too far
// out, stayed on the screen once the box closed (D252).
func BoxText(s string) string { return EscapeFormat(strings.ReplaceAll(s, "\uFE0F", "")) }

// EscapeMessage makes text literal for display-message, which also runs it
// through strftime: "%" is doubled as well as "#". An unknown conversion
// such as the "%0" of a pane id is kept by version 3.4 but empties the whole
// message on version 3.8.
func EscapeMessage(s string) string {
	return strings.NewReplacer("#", "##", "%", "%%").Replace(s)
}

// Menu is a display-menu command, with -M -O, so a menu i-mux opens is
// clicked like the editor's (it stays open until a click; a click outside
// closes it).
func (c *Client) Menu(context.Context) Cmd {
	return Cmd{"display-menu", "-M", "-O"}
}

// ShowMenu shows a display-menu command built on Menu, without waiting for
// it.
func (c *Client) ShowMenu(_ context.Context, cmd Cmd) error {
	return c.Spawn(cmd)
}
