package phone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agentname"
	"github.com/hamzayogurtcuoglu/i-mux/internal/approve"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitops"
	imuxpaths "github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// RoleSidebar is the @imux_role of a sidebar pane, which the phone never
// lists (sidebar.RoleSidebar).
const RoleSidebar = "sidebar"

// RoleEmpty is the @imux_role of a project's "No agents" pane
// (sidebar.RoleEmpty).
const RoleEmpty = "empty"

// RoleEditor is the @imux_role of an editor pane (editpane.RoleEditor,
// D138): not a terminal the phone shows.
const RoleEditor = "editor"

// CoreEngine is the workspace on i-mux's engine (D87).
type CoreEngine struct {
	T    *engine.Client
	Self string // the imux binary the actions run (D116)
	CLIs []CLI  // the installed agent CLIs, for Continue in and a new agent
	// ApproveOn reports whether Auto-approve is on (D118); nil: off.
	ApproveOn func() bool
	// Words are the approve words Allow takes, as Auto-approve does (D113,
	// D137); nil or empty: the defaults.
	Words func() []string

	mu       sync.Mutex
	branches map[string]branch // project folder → its branch, read at most every 30 s
}

type branch struct {
	name string
	at   time.Time
}

// Projects lists the sessions with their live agent panes, as the remote
// machines' report does (D73).
func (e *CoreEngine) Projects(ctx context.Context) ([]Project, error) {
	out, err := e.T.Run(ctx, engine.Cmd{
		"list-panes", "-a", "-F",
		"#{session_name}\t#{session_path}\t#{pane_id}\t#{@imux_agent}\t#{@imux_name}\t#{@imux_state}\t#{@imux_state_at}\t#{@imux_role}\t#{pane_dead}\t#{pane_current_command}\t#{@imux_peer}#{@imux_remote}\t#{@imux_env}\t#{pane_title}\t#{@imux_commander}",
	})
	if err != nil {
		return nil, err
	}
	byName := map[string]*Project{}
	var order []string
	paths := map[string]string{}
	host, _ := os.Hostname()
	for _, f := range engine.Rows(out, 14) {
		p := byName[f[0]]
		if p == nil {
			p = &Project{Name: filepath.Base(f[1]), Session: f[0], Agents: []Agent{}}
			byName[f[0]] = p
			order = append(order, f[0])
			paths[f[0]] = f[1]
		}
		// A new agent starts from this pane (D118): the project's "No agents"
		// pane, which it takes the place of, else its first.
		view := f[10] != "" // a view of another computer (D167)
		if f[7] == RoleEmpty || p.Pane == "" && f[7] != RoleSidebar && f[7] != RoleEditor && f[8] != "1" && !view {
			p.Pane = f[2]
		}
		if f[7] == RoleSidebar || f[7] == RoleEmpty || f[7] == RoleEditor || f[8] == "1" || view {
			continue // the UI, "No agents", the editor, a pane that ended, a view of another computer
		}
		if f[3] == "" { // a terminal (D119)
			p.Shells = append(p.Shells, Shell{Pane: f[2], Name: f[4], Cmd: f[9], Env: f[11]})
			continue
		}
		since, _ := strconv.ParseInt(f[6], 10, 64)
		// The user's name, else the agent's own title, as the sidebar
		// names it (D210).
		id := session.AgentID(f[3])
		name := agentname.Name(f[4], agentname.Cut(agentname.CleanTitle(f[12], host, id), agentname.MaxTitle), id)
		p.Agents = append(p.Agents, Agent{Pane: f[2], CLI: f[3], Name: name, State: f[5], Since: since, Env: f[11], Commander: strings.TrimSpace(f[13]) == "1"})
	}
	out2 := make([]Project, 0, len(order))
	for _, s := range order {
		p := byName[s]
		p.Branch = e.branch(ctx, paths[s])
		p.Mirror = IsMirror(paths[s])
		out2 = append(out2, *p)
	}
	return out2, nil
}

func (e *CoreEngine) branch(ctx context.Context, dir string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.branches == nil {
		e.branches = map[string]branch{}
	}
	if b, ok := e.branches[dir]; ok && time.Since(b.at) < 30*time.Second {
		return b.name
	}
	name := gitops.CurrentBranch(ctx, dir)
	e.branches[dir] = branch{name: name, at: time.Now()}
	return name
}

// Screen is pane's visible screen with its colors, and its size; with
// lines, that much of its scrollback above it (D110).
func (e *CoreEngine) Screen(ctx context.Context, pane string, lines int) (Screen, error) {
	capture := engine.Cmd{"capture-pane", "-p", "-e", "-t", pane}
	if lines > 0 {
		capture = append(capture, "-S", "-"+strconv.Itoa(lines))
	}
	out, err := e.T.Run(ctx,
		engine.DelimCmd("size"), engine.Cmd{"display-message", "-p", "-t", pane, "#{pane_width}\t#{pane_height}\t#{cursor_x}\t#{cursor_y}\t#{cursor_flag}\t#{history_size}\t#{alternate_on}"},
		engine.DelimCmd("screen"), capture)
	if err != nil {
		return Screen{}, err
	}
	sec := engine.Sections(out)
	var sc Screen
	if f := strings.Split(strings.TrimSpace(sec["size"]), "\t"); len(f) >= 2 {
		sc.Width, _ = strconv.Atoi(f[0])
		sc.Height, _ = strconv.Atoi(f[1])
		if len(f) >= 6 {
			sc.CursorX, _ = strconv.Atoi(f[2])
			sc.CursorY, _ = strconv.Atoi(f[3])
			sc.Cursor = f[4] == "1"
			// Its line in Text: below the lines of scrollback taken.
			hist, _ := strconv.Atoi(f[5])
			sc.CursorY += min(max(lines, 0), hist)
		}
		sc.Alt = len(f) >= 7 && f[6] == "1"
	}
	sc.Text = strings.TrimRight(sec["screen"], "\n")
	return sc, nil
}

// Send types text literally, then the keys, into pane.
func (e *CoreEngine) Send(ctx context.Context, pane, text string, keys []string) error {
	if len(text) > PasteOver {
		return e.paste(ctx, pane, text, keys)
	}
	var cmds []engine.Cmd
	if text != "" {
		cmds = append(cmds, engine.Cmd{"send-keys", "-t", pane, "-l", "--", text})
	}
	if len(keys) > 0 {
		cmds = append(cmds, append(engine.Cmd{"send-keys", "-t", pane}, keys...))
	}
	if len(cmds) == 0 {
		return nil
	}
	_, err := e.T.Run(ctx, cmds...)
	return err
}

// PasteOver is the length past which a message is pasted, not typed (D222).
const PasteOver = 1000

// pasteDelay is how long an agent gets to take a paste before its keys.
var pasteDelay = 150 * time.Millisecond

// paste puts a long message into pane as a desktop paste does (D222): a
// private file, load-buffer, paste-buffer -p -d, then the keys.
func (e *CoreEngine) paste(ctx context.Context, pane, text string, keys []string) error {
	name := fmt.Sprintf("imux-phone-%d-%d", os.Getpid(), time.Now().UnixNano())
	dir := imuxpaths.Launch()
	if err := imuxpaths.EnsureDir(dir); err != nil {
		return err
	}
	file := filepath.Join(dir, name+".txt")
	if err := imuxpaths.WriteFile(file, []byte(text)); err != nil {
		return err
	}
	defer os.Remove(file)
	if _, err := e.T.Run(ctx,
		engine.Cmd{"load-buffer", "-b", name, file},
		engine.Cmd{"paste-buffer", "-p", "-d", "-b", name, "-t", pane}); err != nil {
		_, _ = e.T.Run(ctx, engine.Cmd{"delete-buffer", "-b", name})
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(pasteDelay):
	}
	_, err := e.T.Run(ctx, append(engine.Cmd{"send-keys", "-t", pane}, keys...))
	return err
}

// Installed is the installed agent CLIs.
func (e *CoreEngine) Installed() []CLI { return e.CLIs }

// Act runs an action on an agent's pane with the desktop's own commands
// (D116), so it behaves as it does there on every system.
func (e *CoreEngine) Act(ctx context.Context, a Action) error {
	switch a.Op {
	case "close":
		_, err := e.T.Run(ctx, engine.Cmd{"kill-pane", "-t", a.Pane})
		return err
	case "switch":
		return e.imux(ctx, "switch", "--pane", a.Pane, a.CLI)
	case "new":
		// A tab of its own, behind the desktop's: beside an agent it would
		// halve that agent's screen on the phone (D116).
		args := []string{"tab", "--behind", "--pane", a.Pane}
		if a.Commander {
			args = append(args, "--commander") // D229
		}
		return e.imux(ctx, append(args, a.CLI)...)
	case "rename":
		return e.imux(ctx, "rename", "--pane", a.Pane, a.Name)
	case "env":
		// The desktop's own apply (D84, D194): an agent restarts with it and
		// resumes, a shell at its prompt sources it. --yes: the phone asked.
		if a.Name == "" {
			return e.imux(ctx, "env", "clear", "--pane", a.Pane, "--yes")
		}
		return e.imux(ctx, "env", "apply", a.Name, "--pane", a.Pane, "--yes")
	}
	return fmt.Errorf("phone: no action %q", a.Op)
}

// Envs is the environments' names, from their files' names: none is
// opened, so no value is read for the phone (D194).
func (e *CoreEngine) Envs(context.Context) ([]string, error) { return envfile.Names(), nil }

func (e *CoreEngine) imux(ctx context.Context, args ...string) error {
	if e.Self == "" {
		return fmt.Errorf("phone: no imux to run")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, e.Self, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ProjectDir is session's project folder (D119).
func (e *CoreEngine) ProjectDir(ctx context.Context, session string) (string, error) {
	return e.dir(ctx, session)
}

// dir is session's project folder.
func (e *CoreEngine) dir(ctx context.Context, session string) (string, error) {
	out, err := e.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", "=" + session + ":", "#{session_path}"})
	if err != nil {
		return "", err
	}
	d := strings.TrimSpace(out)
	if d == "" {
		return "", fmt.Errorf("phone: no project %s", session)
	}
	return d, nil
}

// Changes is the project's changed files, as Source Control lists them
// (D118).
func (e *CoreEngine) Changes(ctx context.Context, session string) ([]Change, error) {
	d, err := e.dir(ctx, session)
	if err != nil {
		return nil, err
	}
	st, err := gitops.Read(ctx, d)
	if err != nil {
		return nil, err
	}
	out := []Change{}
	add := func(cs []gitops.Change, staged bool) {
		for _, c := range cs {
			out = append(out, Change{Path: c.Path, Status: c.Status, Added: c.Added, Removed: c.Removed, Staged: staged, Untracked: c.Untracked})
		}
	}
	add(st.Conflicts, false)
	add(st.Staged, true)
	add(st.Changes, false)
	return out, nil
}

// Diff is one changed file's diff (D118).
func (e *CoreEngine) Diff(ctx context.Context, session, path string, untracked bool) (string, bool, error) {
	d, err := e.dir(ctx, session)
	if err != nil {
		return "", false, err
	}
	return gitops.FileDiff(ctx, d, path, untracked)
}

// Conversation is pane's agent's conversation, read from its session file
// by `imux __conversation` (D126).
func (e *CoreEngine) Conversation(ctx context.Context, pane string) (json.RawMessage, error) {
	return e.imuxJSON(ctx, "__conversation", "--pane", pane)
}

// imuxJSON runs imux with args and gives its JSON output.
func (e *CoreEngine) imuxJSON(ctx context.Context, args ...string) (json.RawMessage, error) {
	if e.Self == "" {
		return nil, fmt.Errorf("phone: no imux to run")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, e.Self, args...).Output()
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, fmt.Errorf("phone: imux %s gave no JSON", args[0])
	}
	return out, nil
}

// Limits is `imux limits --json` (D118).
func (e *CoreEngine) Limits(ctx context.Context) (json.RawMessage, error) {
	return e.imuxJSON(ctx, "limits", "--json")
}

// Approving reports whether Auto-approve is on.
func (e *CoreEngine) Approving() bool { return e.ApproveOn != nil && e.ApproveOn() }

// SetApprove turns Auto-approve on or off as Settings does (D112).
func (e *CoreEngine) SetApprove(ctx context.Context, on bool) error {
	v := "wait"
	if on {
		v = "approve"
	}
	return e.imux(ctx, "__settings", "set", "on_permission", v)
}

// prompt is the permission prompt that ends pane's screen and its hash, as
// Auto-approve reads it (D137); nil when there is none.
func (e *CoreEngine) prompt(ctx context.Context, pane string) (*approve.Prompt, string, error) {
	out, err := e.T.Run(ctx, engine.Cmd{"capture-pane", "-p", "-J", "-t", pane})
	if err != nil {
		return nil, "", err
	}
	q := approve.Find(out)
	if q == nil {
		return nil, "", nil
	}
	return q, strconv.FormatUint(q.Hash(), 16), nil
}

// PromptHash is the hash of the permission prompt on pane's screen (D137).
func (e *CoreEngine) PromptHash(ctx context.Context, pane string) (string, error) {
	_, h, err := e.prompt(ctx, pane)
	return h, err
}

// Answer allows or denies the prompt on pane's screen while it is the one
// of hash (D137): Allow presses the key Auto-approve would, Deny Escape.
func (e *CoreEngine) Answer(ctx context.Context, pane, cli string, yes bool, hash string) error {
	q, h, err := e.prompt(ctx, pane)
	if err != nil {
		return err
	}
	if q == nil || h != hash {
		return ErrPromptChanged
	}
	key := "Escape"
	if yes {
		var words []string
		if e.Words != nil {
			words = e.Words()
		}
		k, label, ok := approve.Answer(cli, q, config.NormalizeWords(words))
		if !ok || k == "" {
			return fmt.Errorf("phone: no choice allows it")
		}
		if q.OpenCode {
			// Enter takes the highlighted button: only when it is this one.
			out, err := e.T.Run(ctx, engine.Cmd{"capture-pane", "-p", "-e", "-t", pane})
			if err != nil || !approve.Highlighted(out, label) {
				return fmt.Errorf("phone: the choice is not highlighted")
			}
		}
		key = k
	}
	_, err = e.T.Run(ctx, engine.Cmd{"send-keys", "-t", pane, key})
	return err
}

// Attach attaches a stream client of the engine to session (D168): the
// project's whole window, pane selected first when it is one of the
// session's.
func (e *CoreEngine) Attach(ctx context.Context, session, pane, name string, cols, rows int, out io.Writer) (engine.Stream, error) {
	if pane != "" {
		got, err := e.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{session_name}"})
		if err != nil || strings.TrimSpace(got) != session {
			return nil, fmt.Errorf("phone: %s is not a pane of %s", pane, session)
		}
		_, _ = e.T.Run(ctx, engine.Cmd{"select-window", "-t", pane}, engine.Cmd{"select-pane", "-t", pane})
	}
	return e.T.AttachStream(ctx, session, name, cols, rows, out)
}

// Pad is the stream client's pad (D178): the width of its window's side
// panel and border, where i-mux's tab bar starts (engine.TabsPad), and
// whether its status line shows a prompt or a message (engine.StatusBusy).
// They are read from the client's own row of list-clients, whose formats are
// its session's and window's: display-message would take the session used
// last, maybe another project's.
func (e *CoreEngine) Pad(ctx context.Context, client string) (TermPad, error) {
	if !clientNameRe.MatchString(client) {
		return TermPad{}, errors.New("phone: bad client name")
	}
	out, err := e.T.Run(ctx, engine.Cmd{"list-clients", "-f", "#{==:#{client_name}," + client + "}", "-F", engine.TabsPad() + "\t" + engine.StatusBusy})
	if err != nil {
		return TermPad{}, err
	}
	r := engine.Rows(out, 2)
	if len(r) != 1 {
		return TermPad{}, errors.New("phone: no such client")
	}
	n, err := strconv.Atoi(strings.TrimSpace(r[0][0]))
	return TermPad{N: n, Busy: strings.TrimSpace(r[0][1]) == "1"}, err
}

// clientNameRe is a stream client's name, safe in a format (D168: "peer-"
// and the stream's name).
var clientNameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// IsMirror reports a folder under ~/.imux/remote: a here agent's, which
// works on another computer's project (D170, D172).
func IsMirror(dir string) bool {
	if dir == "" {
		return false
	}
	base := sysx.PathKey(filepath.Clean(imuxpaths.Remote()))
	return strings.HasPrefix(sysx.PathKey(filepath.Clean(dir)), base+string(filepath.Separator))
}
