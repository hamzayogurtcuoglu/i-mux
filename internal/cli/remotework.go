package cli

// This computer's agent on a linked computer's project (D170): its folder
// under ~/.imux/remote, the marker i-mux's MCP server finds there, and the
// remote tools' calls over the pairing.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpconf"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

// remoteMarker is the file that says which linked computer's project a
// folder under RemoteDir works on (D170).
const remoteMarker = ".imux-remote"

// RemoteDir is where the folders of agents working on linked computers'
// projects are: only there is a marker taken.
func RemoteDir() string { return paths.Remote() }

// remoteWork is the marker's content.
type remoteWork struct {
	Peer    string `json:"peer"`
	Session string `json:"session"`
	Project string `json:"project"` // its name there, for the instructions
}

// remoteWorkAt is the work the folder dir is for: nil when dir is not under
// RemoteDir (a repository's file never counts) or has no marker.
func remoteWorkAt(dir string) (*remoteWork, error) {
	base, err := filepath.EvalSymlinks(RemoteDir())
	if err != nil {
		return nil, nil
	}
	d, err := filepath.EvalSymlinks(dir)
	if err != nil || !strings.HasPrefix(d, base+string(filepath.Separator)) {
		return nil, nil
	}
	b, err := os.ReadFile(filepath.Join(d, remoteMarker))
	if err != nil {
		return nil, nil
	}
	var rw remoteWork
	if err := json.Unmarshal(b, &rw); err != nil || rw.Peer == "" || rw.Session == "" {
		return nil, errors.New("a broken " + remoteMarker)
	}
	return &rw, nil
}

// remoteTools is the remote tools on a linked computer (mcpserver.Remote).
type remoteTools struct {
	work remoteWork
	cl   *peer.Client
}

// newRemoteTools is the remote tools for the folder dir, or nil.
func newRemoteTools(dir string) (*remoteTools, error) {
	rw, err := remoteWorkAt(dir)
	if rw == nil || err != nil {
		return nil, err
	}
	p, err := peer.Get(rw.Peer)
	if err != nil {
		return nil, err
	}
	cl, err := p.Client()
	if err != nil {
		return nil, err
	}
	return &remoteTools{work: *rw, cl: cl}, nil
}

func (r *remoteTools) Where() string {
	name := r.work.Project
	if name == "" {
		name = r.work.Session
	}
	return "\"" + name + "\" on the computer \"" + r.work.Peer + "\""
}

func (r *remoteTools) List(ctx context.Context, path string) (string, error) {
	if path == "." {
		path = ""
	}
	es, cut, err := r.cl.RWList(ctx, r.work.Session, path)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, e := range es {
		if e.Dir {
			b.WriteString(e.Name + "/\n")
		} else {
			fmt.Fprintf(&b, "%s  (%d bytes)\n", e.Name, e.Size)
		}
	}
	if len(es) == 0 {
		b.WriteString("(empty)\n")
	}
	if cut {
		b.WriteString("(more entries not listed)\n")
	}
	return b.String(), nil
}

func (r *remoteTools) Read(ctx context.Context, path string, from int) (string, error) {
	from = max(from, 1)
	text, lines, cut, err := r.cl.RWRead(ctx, r.work.Session, path, from)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d lines", path, lines)
	n := from
	body := strings.TrimSuffix(text, "\n")
	if body != "" {
		b.WriteString("\n")
		for _, l := range strings.Split(body, "\n") {
			b.WriteString(strconv.Itoa(n) + "\t" + l + "\n")
			n++
		}
	}
	if cut {
		fmt.Fprintf(&b, "(cut: read again from line %d)\n", n)
	}
	return b.String(), nil
}

func (r *remoteTools) Write(ctx context.Context, path, text string) (string, error) {
	n, err := r.cl.RWWrite(ctx, r.work.Session, path, text)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("wrote %s (%d bytes)", path, n), nil
}

func (r *remoteTools) Run(ctx context.Context, command string, timeout int) (string, bool, error) {
	code, out, cut, timedOut, err := r.cl.RWExec(ctx, r.work.Session, command, timeout)
	if err != nil {
		return "", true, err
	}
	head := "exit code " + strconv.Itoa(code)
	if timedOut {
		head = "timed out (stopped)"
	}
	if cut {
		head += "; output cut in the middle"
	}
	return head + "\n" + out, code != 0 || timedOut, nil
}

// remoteFolder makes (or finds) the folder of this computer's agents on a
// linked computer's project (D170): RemoteDir/<peer>/<project>@<peer>, with
// the marker and the instruction files; another session's project of the
// same name gets <session>@<peer>.
func remoteFolder(w remoteWork) (string, error) {
	peerDir := filepath.Join(RemoteDir(), folderName(w.Peer))
	name := w.Project
	if name == "" {
		name = w.Session
	}
	dir := filepath.Join(peerDir, folderName(name)+"@"+folderName(w.Peer))
	if b, err := os.ReadFile(filepath.Join(dir, remoteMarker)); err == nil {
		var old remoteWork
		if json.Unmarshal(b, &old) == nil && old.Session != w.Session {
			dir = filepath.Join(peerDir, folderName(w.Session)+"@"+folderName(w.Peer))
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	mark, _ := json.MarshalIndent(w, "", "  ")
	files := map[string]string{remoteMarker: string(mark) + "\n"}
	text := remoteInstructions(w)
	for _, f := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"} {
		files[f] = text
	}
	for f, s := range files {
		p := filepath.Join(dir, f)
		if b, err := os.ReadFile(p); err == nil && string(b) == s {
			continue
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// folderName is s as a folder's name: letters, digits, '-', '_' and '.'
// kept, any other character '_'.
func folderName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	n := strings.Trim(b.String(), "_.")
	if n == "" {
		n = "x"
	}
	return n
}

// remoteInstructions is what AGENTS.md, CLAUDE.md and GEMINI.md say in a
// remote folder: the project is on the other computer, reached only with
// the remote tools.
func remoteInstructions(w remoteWork) string {
	name := w.Project
	if name == "" {
		name = w.Session
	}
	return fmt.Sprintf(`# This project is on another computer

You work on the project "%[1]s", which is on the computer "%[2]s", linked to
this one with i-mux. This folder is empty on purpose: none of the project's
files are here.

Reach the project only with i-mux's tools (the "imux" MCP server):

- remote_list: a folder of the project ("" is its root)
- remote_read: a text file, from a line
- remote_write: a text file, created or replaced whole
- remote_run: a command run in the project's folder on "%[2]s" (tests, builds, git)

Paths are relative to the project's root. Do not use your own file, search or
shell tools for the project: they reach this empty folder on this computer,
not the project. Run git, tests and builds with remote_run.
`, name, w.Peer)
}

// agentThere starts CLI cli in project pr on the linked computer, by its
// own command (act new, D116): its CLI, its account (D170).
func agentThere(c *machineCmd, p peer.Peer, st peer.State, pr machine.Project, cli string) error {
	if !slices.ContainsFunc(st.Clis, func(x phone.CLI) bool { return x.ID == cli }) {
		return c.fail(errors.New(i18n.T("peer.cli_not_there", cli, p.Name)))
	}
	cl, err := p.Client()
	if err != nil {
		return c.fail(err)
	}
	ctx, cancel := context.WithTimeout(c.ctx, 20*time.Second)
	defer cancel()
	if err := cl.Cmd(ctx, map[string]any{"op": "act", "act": "new", "pane": pr.NewIn, "cli": cli}); err != nil {
		return c.fail(err)
	}
	return nil
}

// agentHere starts this computer's CLI cli in the remote folder of project
// pr (D170): i-mux's MCP server registered in it first when it is not, the
// folder a project of its own, shown.
func agentHere(c *machineCmd, p peer.Peer, pr machine.Project, cli string) error {
	id := session.AgentID(cli)
	if _, ok := agent.Get(id); !ok || !slices.Contains(mcpconf.CLIs, cli) {
		return c.fail(errors.New(i18n.T("peer.no_mcp_cli", cli)))
	}
	if !c.w.Installed(id) {
		return c.fail(&workspace.NotInstalledError{Agent: id})
	}
	if err := ensureSelfMCP(c.ctx, c.e, cli); err != nil {
		return c.fail(err)
	}
	dir, err := remoteFolder(remoteWork{Peer: p.Name, Session: pr.Session, Project: pr.Name})
	if err != nil {
		return c.fail(err)
	}
	if err := c.w.EnsureConf(c.ctx); err != nil {
		return c.fail(err)
	}
	res, err := c.w.Start(c.ctx, id, dir)
	if err != nil {
		return c.fail(err)
	}
	if !res.Created {
		// Its folder is open already: one agent more there.
		out, err := c.w.T.Run(c.ctx, engine.Cmd{"list-panes", "-s", "-t", "=" + res.Session, "-F", "#{pane_id}"})
		if err != nil {
			return c.fail(err)
		}
		from, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
		if _, err := c.w.NewWindow(c.ctx, from, id, dir, "", false); err != nil {
			return c.fail(err)
		}
	}
	name := pr.Name
	if name == "" {
		name = pr.Session
	}
	c.say(i18n.T("peer.agent_started_here", agent.MustGet(id).Short, name, p.Name, paths.Shorten(dir)))
	if c.client == "" && engine.PaneOfEnv() == "" {
		fmt.Fprintln(c.e.Stdout, res.Session) // not run from i-mux: `imux attach` shows it
		return nil
	}
	return showSession(c.ctx, c.w, res.Session, c.client)
}

// ensureSelfMCP registers i-mux's own MCP server (D122) in CLI cli, for
// its user, when it is not: the remote tools come through it.
func ensureSelfMCP(ctx context.Context, e *Env, cli string) error {
	s, err := mcpStore(e)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(s.List()[cli], func(x mcpconf.Spec) bool {
		return x.Name == mcpconf.SelfName && x.Scope == mcpconf.ScopeUser
	}) {
		return nil
	}
	sp, err := selfSpec()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return s.Add(ctx, cli, sp)
}

// endHereWork ends this computer's here agents on the linked computer name,
// removed (D176): their projects close (their conversations stay in
// History) and their folders lose what i-mux wrote there.
func endHereWork(c *machineCmd, name string) {
	mine := hereSessions(c, name) // while their markers say whose they are
	clearHereFolders(name)        // before closing: that may end this very command
	for _, s := range mine {
		_ = c.w.CloseProject(c.ctx, s)
	}
	clearHereFolders(name) // again: a folder in use could not go (Windows)
}

// hereSessions are the projects of the here agents on the linked computer
// name: their folders' markers name it. The project this command runs in,
// if one of them, comes last.
func hereSessions(c *machineCmd, name string) []string {
	out, err := c.w.T.Run(c.ctx, engine.Cmd{"list-sessions", "-F", "#{session_name}\t#{session_path}"})
	if err != nil {
		return nil
	}
	own := ""
	if pane := engine.PaneOfEnv(); pane != "" {
		if o, err := c.w.T.Run(c.ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{session_name}"}); err == nil {
			own = strings.TrimSpace(o)
		}
	}
	var mine []string
	last := ""
	for _, r := range engine.Rows(out, 2) {
		if rw, _ := remoteWorkAt(r[1]); rw != nil && rw.Peer == name {
			if r[0] == own {
				last = r[0]
				continue
			}
			mine = append(mine, r[0])
		}
	}
	if last != "" {
		mine = append(mine, last)
	}
	return mine
}

// clearHereFolders takes out of the here agents' folders of the linked
// computer name what i-mux wrote there (D176): the marker, and the
// instruction files while they are as i-mux wrote them; then each folder
// left empty, and the computer's folder when empty. Anything else (an
// agent's or the user's file) stays, with its folder.
func clearHereFolders(name string) {
	peerDir := filepath.Join(RemoteDir(), folderName(name))
	ents, err := os.ReadDir(peerDir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(peerDir, e.Name())
		rw, _ := remoteWorkAt(dir)
		if rw == nil || rw.Peer != name {
			continue
		}
		text := remoteInstructions(*rw)
		for _, f := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"} {
			p := filepath.Join(dir, f)
			if b, err := os.ReadFile(p); err == nil && string(b) == text {
				_ = os.Remove(p)
			}
		}
		_ = os.Remove(filepath.Join(dir, remoteMarker))
		_ = os.Remove(dir) // only when empty
	}
	_ = os.Remove(peerDir) // only when empty
}
