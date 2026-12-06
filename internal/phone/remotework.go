package phone

// Work on a project from another computer's agent (D170): its folder
// listed, its text files read and written, commands run in it. A linked
// i-mux's MCP tools ask these; every path stays inside the project.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// Limits of the remote work (D170).
const (
	// RWPart is the most text one rw-write part carries: a relay takes
	// 64 KiB a request, the part sealed and in JSON.
	RWPart = 32 << 10
	// RWParts is the most parts of one write (RWPart × RWParts = 2 MiB).
	RWParts = 64
	// RWOut is the most output rw-exec gives: its head and its end.
	RWOut = 64 << 10
	// RWTimeout is rw-exec's timeout by default; RWMaxTimeout the most.
	RWTimeout    = 120 * time.Second
	RWMaxTimeout = 600 * time.Second
	// rwWriteFor is how long the parts of a write may take.
	rwWriteFor = 2 * time.Minute
)

// rwGate counts the remote commands running (D175): a server that saw a
// new binary restarts once none runs, and from then on starts none.
var rwGate struct {
	mu      sync.Mutex
	running int
	closed  bool
}

// rwEnter lets a remote command start: false once the server restarts.
func rwEnter() bool {
	rwGate.mu.Lock()
	defer rwGate.mu.Unlock()
	if rwGate.closed {
		return false
	}
	rwGate.running++
	return true
}

func rwLeave() {
	rwGate.mu.Lock()
	rwGate.running--
	rwGate.mu.Unlock()
}

// CloseRemoteWork starts no remote command any more, when none runs or when
// force is true, and reports whether it did: the server restarts for a new
// binary then (D175).
func CloseRemoteWork(force bool) bool {
	rwGate.mu.Lock()
	defer rwGate.mu.Unlock()
	if rwGate.running > 0 && !force {
		return false
	}
	rwGate.closed = true
	return true
}

// rwWrite is a write whose parts are arriving.
type rwWrite struct {
	project, path string
	parts         []string
	have          []bool
	got, size     int
	at            time.Time
}

// rwWrites are the writes arriving, by device and write id.
type rwWrites struct {
	mu sync.Mutex
	m  map[string]*rwWrite
}

// remoteWork answers rw-list, rw-read, rw-write and rw-exec (D170). A guest
// never comes here (guestOps); a read-only device lists and reads only.
func (s *Server) remoteWork(w http.ResponseWriter, r *http.Request, k Key, d *Device, c Cmd) {
	ctx := r.Context()
	f, ok := s.Engine.(Folders)
	if !ok || !s.isProject(ctx, c.Project) {
		http.Error(w, "no such project", http.StatusNotFound)
		return
	}
	dir, err := f.ProjectDir(ctx, c.Project)
	if err != nil {
		http.Error(w, "no such project", http.StatusNotFound)
		return
	}
	if d.ReadOnly && (c.Op == "rw-write" || c.Op == "rw-exec") {
		http.Error(w, "this device only watches", http.StatusForbidden)
		return
	}
	switch c.Op {
	case "rw-list":
		es, cut, err := listDir(dir, c.Path)
		if err != nil {
			http.Error(w, "no such folder", http.StatusNotFound)
			return
		}
		s.reply(w, k, d.ID, map[string]any{"path": c.Path, "entries": es, "cut": cut})
	case "rw-read":
		text, lines, cut, err := rwRead(dir, c.Path, c.From)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		s.reply(w, k, d.ID, map[string]any{"path": c.Path, "text": text, "lines": lines, "cut": cut})
	case "rw-write":
		s.rwWritePart(w, k, d, c, dir)
	case "rw-exec":
		cmd := strings.TrimSpace(c.Command)
		if cmd == "" || len(cmd) > MaxText {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		timeout := RWTimeout
		if c.Timeout > 0 {
			timeout = min(time.Duration(c.Timeout)*time.Second, RWMaxTimeout)
		}
		if !rwEnter() {
			http.Error(w, "the Remote server is restarting for an update; try again in a few seconds", http.StatusServiceUnavailable)
			return
		}
		code, out, cut, timedOut := rwExec(ctx, dir, cmd, timeout)
		rwLeave()
		s.reply(w, k, d.ID, map[string]any{"code": code, "output": out, "cut": cut, "timed_out": timedOut})
	}
}

// rwRead is rel's text from line from (1-based; 0 is 1): at most MaxFileText
// bytes of it, how many lines the file has, and whether it was cut.
func rwRead(root, rel string, from int) (string, int, bool, error) {
	p, err := inside(root, rel)
	if err != nil {
		return "", 0, false, errors.New("no such file inside the project")
	}
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return "", 0, false, errors.New("no such file (a folder?)")
	}
	f, err := os.Open(p)
	if err != nil {
		return "", 0, false, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	var b strings.Builder
	n, cut := 0, false
	for sc.Scan() {
		n++
		if n < from || cut {
			continue
		}
		line := sc.Bytes()
		if bytes.IndexByte(line, 0) >= 0 || !utf8.Valid(line) {
			return "", 0, false, errors.New("not a text file")
		}
		if b.Len()+len(line)+1 > MaxFileText {
			cut = true
			continue
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := sc.Err(); err != nil {
		return "", 0, false, errors.New("not a text file (a line too long)")
	}
	return b.String(), n, cut, nil
}

// insideNew is rel in root for a file that may not exist yet: its folder,
// made inside root when missing, symlinks resolved; the file itself, when it
// exists, inside root too.
func insideNew(root, rel string) (string, error) {
	clean := path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	if clean == "/" || clean == "/.git" || strings.HasPrefix(clean, "/.git/") {
		return "", errOutside
	}
	if p, err := inside(root, clean); err == nil {
		return p, nil // it exists, inside
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	// The deepest folder that exists must be inside; the rest is made in it.
	parent := path.Dir(clean)
	missing := []string{}
	for {
		p, err := inside(root, parent)
		if err == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				p = filepath.Join(p, missing[i])
				if err := os.Mkdir(p, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
					return "", err
				}
			}
			fi, err := os.Lstat(p)
			if err != nil || !fi.IsDir() {
				return "", errOutside
			}
			out := filepath.Join(p, path.Base(clean))
			if out != r && !strings.HasPrefix(out, r+string(filepath.Separator)) {
				return "", errOutside
			}
			return out, nil
		}
		if !errors.Is(err, os.ErrNotExist) || parent == "/" {
			return "", err
		}
		missing = append(missing, path.Base(parent))
		parent = path.Dir(parent)
	}
}

// rwWritePart takes one part of a write; with its last, the text is
// written beside the file and renamed over it.
func (s *Server) rwWritePart(w http.ResponseWriter, k Key, d *Device, c Cmd, dir string) {
	if c.Save == "" || len(c.Save) > 32 || c.Path == "" || c.Parts < 1 || c.Parts > RWParts ||
		c.Part < 0 || c.Part >= c.Parts || len(c.Text) > RWPart {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	key := d.ID + "/" + c.Save
	now := s.now()
	s.rw.mu.Lock()
	if s.rw.m == nil {
		s.rw.m = map[string]*rwWrite{}
	}
	for id, x := range s.rw.m {
		if now.Sub(x.at) > rwWriteFor {
			delete(s.rw.m, id)
		}
	}
	p := s.rw.m[key]
	if p == nil {
		p = &rwWrite{project: c.Project, path: c.Path, parts: make([]string, c.Parts), have: make([]bool, c.Parts), at: now}
		s.rw.m[key] = p
	}
	if p.project != c.Project || p.path != c.Path || len(p.parts) != c.Parts {
		delete(s.rw.m, key)
		s.rw.mu.Unlock()
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !p.have[c.Part] {
		p.have[c.Part] = true
		p.got++
	}
	p.size += len(c.Text) - len(p.parts[c.Part])
	p.parts[c.Part] = c.Text
	if p.got < len(p.parts) {
		s.rw.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	delete(s.rw.m, key)
	s.rw.mu.Unlock()
	n, err := writeText(dir, p.path, strings.Join(p.parts, ""))
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.reply(w, k, d.ID, map[string]any{"path": p.path, "bytes": n})
}

// writeText writes text to rel inside root, created or replaced: beside it
// (an existing file's mode kept), then renamed over it. It gives the bytes
// written.
func writeText(root, rel, text string) (int, error) {
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return 0, errors.New("not text")
	}
	p, err := insideNew(root, rel)
	if err != nil {
		return 0, errors.New("not a path inside the project")
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(p); err == nil {
		if !fi.Mode().IsRegular() {
			return 0, errors.New("not a file")
		}
		mode = fi.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".imux*")
	if err != nil {
		return 0, err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(mode); err != nil {
		return 0, err
	}
	if _, err := f.WriteString(text); err != nil {
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, p); err != nil {
		return 0, err
	}
	ok = true
	return len(text), nil
}

// rwExec runs cmd in dir with this computer's shell, for at most timeout:
// its exit code (-1 when it did not end on its own), its output (stdout and
// stderr as they came; its head and its end when longer than RWOut), and
// whether it was cut or timed out.
func rwExec(ctx context.Context, dir, cmd string, timeout time.Duration) (int, string, bool, bool) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c := shellCommand(ctx, cmd)
	sysx.KillGroupOnCancel(c) // the timeout ends what the shell started too (D175)
	c.Dir = dir
	c.Stdin = nil
	var out capped
	c.Stdout, c.Stderr = &out, &out
	c.WaitDelay = 2 * time.Second
	err := c.Run()
	code := 0
	if c.ProcessState != nil {
		code = c.ProcessState.ExitCode()
	} else if err != nil {
		return -1, err.Error(), false, false
	}
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	if timedOut {
		code = -1
	}
	text, cut := out.text()
	return code, text, cut, timedOut
}

// capped keeps the head and the end of what is written to it.
type capped struct {
	mu         sync.Mutex
	head, tail []byte
	dropped    int
}

func (b *capped) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	if room := RWOut/2 - len(b.head); room > 0 {
		k := min(room, len(p))
		b.head = append(b.head, p[:k]...)
		p = p[k:]
	}
	b.tail = append(b.tail, p...)
	if over := len(b.tail) - RWOut/2; over > 0 {
		b.dropped += over
		b.tail = b.tail[over:]
	}
	return n, nil
}

func (b *capped) text() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := string(b.head)
	if b.dropped > 0 {
		s += "\n[… output cut …]\n"
	}
	s += string(b.tail)
	return strings.ToValidUTF8(s, "�"), b.dropped > 0
}
