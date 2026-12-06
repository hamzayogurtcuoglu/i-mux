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
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
)

// remoteMarker is the file that says which linked computer's project a
// folder under RemoteDir works on (D170).
const remoteMarker = ".imux-remote"

// RemoteDir is where the folders of agents working on linked computers'
// projects are: only there is a marker taken.
func RemoteDir() string { return filepath.Join(paths.Home(), "remote") }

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
