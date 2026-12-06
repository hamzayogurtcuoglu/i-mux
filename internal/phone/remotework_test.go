package phone

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	imuxpaths "github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestRemoteWork (D170): a project's folder listed, a file read from a
// line, a file written (a new one in new folders, in parts; an existing one
// replaced, its mode kept), a command run in the project's folder with its
// output and exit code; nothing outside the project or in .git.
func TestRemoteWork(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "one\ntwo\nthree\n")
	writeFile(t, filepath.Join(outside, "secret"), "nope")
	linked := os.Symlink(outside, filepath.Join(dir, "out")) == nil
	p, _ := newPhone(t, &folderEngine{dir: dir})

	code, m := p.reply(map[string]any{"op": "rw-list", "project": "api", "path": ""})
	if code != 200 || !strings.Contains(strings.Join(names(m), " "), "a.txt") {
		t.Fatalf("list %d %v", code, m)
	}
	code, m = p.reply(map[string]any{"op": "rw-read", "project": "api", "path": "a.txt", "from": 2})
	if code != 200 || m["text"] != "two\nthree\n" || m["lines"].(float64) != 3 {
		t.Fatalf("read %d %v", code, m)
	}
	// A new file in new folders, in two parts.
	if c := p.cmd(map[string]any{"op": "rw-write", "project": "api", "path": "new/deep/b.go", "save": "w1", "part": 0, "parts": 2, "text": "package "}); c != http.StatusNoContent {
		t.Fatalf("part 0: %d", c)
	}
	code, m = p.reply(map[string]any{"op": "rw-write", "project": "api", "path": "new/deep/b.go", "save": "w1", "part": 1, "parts": 2, "text": "b\n"})
	if code != 200 || m["bytes"].(float64) != 10 {
		t.Fatalf("write %d %v", code, m)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "new", "deep", "b.go")); string(b) != "package b\n" {
		t.Fatalf("written %q", b)
	}
	// An existing file replaced, its mode kept.
	_ = os.Chmod(filepath.Join(dir, "a.txt"), 0o600)
	if code, _ := p.reply(map[string]any{"op": "rw-write", "project": "api", "path": "a.txt", "save": "w2", "part": 0, "parts": 1, "text": "x\n"}); code != 200 {
		t.Fatalf("replace %d", code)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "a.txt")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	// ".." stops at the project's folder: these land inside it.
	for i, path := range []string{"../escape.txt", "/../../up.txt"} {
		if code, _ := p.reply(map[string]any{"op": "rw-write", "project": "api", "path": path, "save": "u" + string(rune('a'+i)), "part": 0, "parts": 1, "text": "x"}); code != 200 {
			t.Errorf("write %s: %d", path, code)
		}
	}
	for _, f := range []string{filepath.Join(filepath.Dir(dir), "escape.txt"), filepath.Join(filepath.Dir(filepath.Dir(dir)), "up.txt")} {
		if _, err := os.Stat(f); err == nil {
			t.Fatalf("%s was made outside the project", f)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err != nil {
		t.Errorf("../escape.txt not in the project: %v", err)
	}
	// Through a link out of the project, and .git: refused.
	bad := []string{".git/config"}
	if linked {
		bad = append(bad, "out/secret", "out/new.txt")
	}
	for i, path := range bad {
		if code, _ := p.reply(map[string]any{"op": "rw-write", "project": "api", "path": path, "save": "b" + string(rune('a'+i)), "part": 0, "parts": 1, "text": "x"}); code == 200 {
			t.Errorf("wrote %s", path)
		}
		if code, _ := p.reply(map[string]any{"op": "rw-read", "project": "api", "path": path}); code == 200 {
			t.Errorf("read %s", path)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "new.txt")); err == nil {
		t.Fatal("a file was made outside the project")
	}
	// A command in the project's folder.
	cmd := "echo hi && echo err 1>&2 && exit 3"
	if runtime.GOOS == "windows" {
		cmd = "echo hi& echo err 1>&2& exit /b 3"
	}
	code, m = p.reply(map[string]any{"op": "rw-exec", "project": "api", "command": cmd})
	if code != 200 || m["code"].(float64) != 3 || !strings.Contains(m["output"].(string), "hi") || !strings.Contains(m["output"].(string), "err") {
		t.Fatalf("exec %d %v", code, m)
	}
	if runtime.GOOS != "windows" {
		code, m = p.reply(map[string]any{"op": "rw-exec", "project": "api", "command": "pwd"})
		real, _ := filepath.EvalSymlinks(dir)
		if got, _ := filepath.EvalSymlinks(strings.TrimSpace(m["output"].(string))); code != 200 || got != real {
			t.Errorf("pwd %q, want %q", m["output"], real)
		}
		start := time.Now()
		code, m = p.reply(map[string]any{"op": "rw-exec", "project": "api", "command": "sleep 30", "timeout": 1})
		if code != 200 || m["timed_out"] != true || time.Since(start) > 10*time.Second {
			t.Errorf("timeout %d %v", code, m)
		}
	}
}

// TestRemoteWorkLimits (D170): a read-only pairing lists and reads only; a
// guest may do none of it; long output keeps its head and its end.
func TestRemoteWorkLimits(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "one\n")
	p, st := newPhone(t, &folderEngine{dir: dir})
	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if code, _ := p.reply(map[string]any{"op": "rw-read", "project": "api", "path": "a.txt"}); code != 200 {
		t.Errorf("read-only read %d", code)
	}
	if c := p.cmd(map[string]any{"op": "rw-write", "project": "api", "path": "a.txt", "save": "w", "part": 0, "parts": 1, "text": "x"}); c != http.StatusForbidden {
		t.Errorf("read-only write %d", c)
	}
	if c := p.cmd(map[string]any{"op": "rw-exec", "project": "api", "command": "echo"}); c != http.StatusForbidden {
		t.Errorf("read-only exec %d", c)
	}
	s := &Server{Store: &Store{Dir: t.TempDir()}, Engine: &folderEngine{dir: dir}, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	g := pairGuest(t, s)
	for _, op := range []string{"rw-list", "rw-read", "rw-write", "rw-exec"} {
		if c := g.cmd(map[string]any{"op": op, "project": "api", "path": "a.txt", "command": "echo"}); c != http.StatusForbidden {
			t.Errorf("guest %s: %d", op, c)
		}
	}
	var b capped
	_, _ = b.Write([]byte(strings.Repeat("h", RWOut)))
	_, _ = b.Write([]byte(strings.Repeat("t", RWOut) + "END"))
	text, cut := b.text()
	if !cut || !strings.HasPrefix(text, "hhh") || !strings.HasSuffix(text, "END") || len(text) > RWOut+64 {
		t.Errorf("capped: %v %d", cut, len(text))
	}
}

func names(m map[string]any) []string {
	var out []string
	es, _ := m["entries"].([]any)
	for _, e := range es {
		if x, ok := e.(map[string]any); ok {
			out = append(out, x["name"].(string))
		}
	}
	return out
}

// TestIsMirror (D172): a folder under ~/.imux/remote is a here agent's
// mirror of another computer's project; nothing else is.
func TestIsMirror(t *testing.T) {
	testutil.Isolate(t)
	in := filepath.Join(imuxpaths.Remote(), "box", "api@box")
	for dir, want := range map[string]bool{
		in:                       true,
		imuxpaths.Remote():       false,
		imuxpaths.Remote() + "x": false,
		t.TempDir():              false,
		"":                       false,
	} {
		if got := IsMirror(dir); got != want {
			t.Errorf("IsMirror(%q) = %v", dir, got)
		}
	}
}
