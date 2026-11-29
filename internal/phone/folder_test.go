package phone

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// folderEngine is an extraEngine with a project folder and a terminal
// (D119).
type folderEngine struct {
	extraEngine
	dir string
}

func (e *folderEngine) Projects(ctx context.Context) ([]Project, error) {
	ps, _ := e.extraEngine.Projects(ctx)
	ps[0].Shells = []Shell{{Pane: "%5", Cmd: "zsh"}}
	return ps, nil
}

func (e *folderEngine) ProjectDir(_ context.Context, session string) (string, error) {
	return e.dir, nil
}

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFiles (D119): a folder's entries (folders first, .git hidden) and a
// file (text, binary, image); nothing outside the project.
func TestFiles(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(dir, "b.txt"), "hello\n")
	writeFile(t, filepath.Join(dir, "src", "main.go"), "package main\n")
	writeFile(t, filepath.Join(dir, ".git", "config"), "[core]\n")
	writeFile(t, filepath.Join(dir, "bin.dat"), "a\x00b")
	writeFile(t, filepath.Join(dir, "logo.png"), "\x89PNG\r\n\x1a\nxx")
	writeFile(t, filepath.Join(outside, "secret"), "nope")
	linked := os.Symlink(outside, filepath.Join(dir, "out")) == nil
	p, _ := newPhone(t, &folderEngine{dir: dir})

	code, m := p.reply(map[string]any{"op": "files", "project": "api", "path": ""})
	if code != 200 {
		t.Fatalf("files: %d", code)
	}
	var names []string
	for _, e := range m["entries"].([]any) {
		names = append(names, e.(map[string]any)["name"].(string))
	}
	got := strings.Join(names, " ")
	if !strings.HasPrefix(got, "src ") || strings.Contains(got, ".git") || !strings.Contains(got, "b.txt") {
		t.Fatalf("entries: %s", got)
	}
	if code, m := p.reply(map[string]any{"op": "file", "project": "api", "path": "src/main.go"}); code != 200 || m["text"] != "package main\n" {
		t.Fatalf("text: %d %v", code, m)
	}
	if _, m := p.reply(map[string]any{"op": "file", "project": "api", "path": "bin.dat"}); m["binary"] != true {
		t.Fatalf("binary: %v", m)
	}
	if _, m := p.reply(map[string]any{"op": "file", "project": "api", "path": "logo.png"}); !strings.HasPrefix(m["image"].(string), "data:image/png;base64,") {
		t.Fatalf("image: %v", m)
	}
	refused := []string{"../" + filepath.Base(outside) + "/secret", "/../../etc/passwd", ".git/config", "src/../../x"}
	if linked {
		refused = append(refused, "out/secret", "out")
	}
	for _, path := range refused {
		for _, op := range []string{"file", "files"} {
			if code, m := p.reply(map[string]any{"op": op, "project": "api", "path": path}); code != http.StatusNotFound {
				t.Errorf("%s %q: %d %v", op, path, code, m)
			}
		}
	}
	if code, _ := p.reply(map[string]any{"op": "files", "project": "nope", "path": ""}); code != http.StatusNotFound {
		t.Fatalf("another project: %d", code)
	}
}

// gitRepo is a repository with a commit and a bare origin it tracks.
func gitRepo(t *testing.T) (dir, origin string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, ".gitconfig-none"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	dir, origin = filepath.Join(root, "work"), filepath.Join(root, "origin.git")
	git := func(in string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", in}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(root, "init", "-q", "--bare", "-b", "main", origin)
	git(dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "a.txt"), "one\n")
	git(dir, "add", "-A")
	git(dir, "commit", "-q", "-m", "first")
	git(dir, "remote", "add", "origin", origin)
	git(dir, "push", "-q", "-u", "origin", "main")
	git(dir, "branch", "other")
	return dir, origin
}

// TestGitPhone (D119): the branch, the changes and the commits; commit,
// push, pull and checkout, with git's words when one fails; read-only
// phones see but do nothing.
func TestGitPhone(t *testing.T) {
	dir, origin := gitRepo(t)
	p, st := newPhone(t, &folderEngine{dir: dir})
	writeFile(t, filepath.Join(dir, "a.txt"), "two\n")

	code, m := p.reply(map[string]any{"op": "git", "project": "api"})
	if code != 200 || m["branch"] != "main" || m["upstream"] != "origin/main" || m["changes"] != float64(1) {
		t.Fatalf("git: %d %v", code, m)
	}
	if cs := m["commits"].([]any); len(cs) != 1 || cs[0].(map[string]any)["subject"] != "first" {
		t.Fatalf("commits: %v", m["commits"])
	}
	do := func(v map[string]any) map[string]any {
		t.Helper()
		v["op"], v["project"] = "git-do", "api"
		code, m := p.reply(v)
		if code != 200 {
			t.Fatalf("%v: %d", v, code)
		}
		return m
	}
	if m := do(map[string]any{"act": "commit", "message": " "}); m["ok"] != false {
		t.Fatalf("an empty message: %v", m)
	}
	if m := do(map[string]any{"act": "commit", "message": "from the phone"}); m["ok"] != true || m["out"] != "from the phone" {
		t.Fatalf("commit: %v", m)
	}
	_, m = p.reply(map[string]any{"op": "git", "project": "api"})
	if m["ahead"] != float64(1) || m["changes"] != float64(0) || !m["commits"].([]any)[0].(map[string]any)["out"].(bool) {
		t.Fatalf("after commit: %v", m)
	}
	if m := do(map[string]any{"act": "push"}); m["ok"] != true {
		t.Fatalf("push: %v", m)
	}
	if out, _ := exec.Command("git", "-C", origin, "log", "-1", "--format=%s").Output(); strings.TrimSpace(string(out)) != "from the phone" {
		t.Fatalf("origin has %q", out)
	}
	if m := do(map[string]any{"act": "pull"}); m["ok"] != true {
		t.Fatalf("pull: %v", m)
	}
	if m := do(map[string]any{"act": "checkout", "branch": "nope"}); m["ok"] != false {
		t.Fatalf("checkout of no branch: %v", m)
	}
	if m := do(map[string]any{"act": "checkout", "branch": "other"}); m["ok"] != true {
		t.Fatalf("checkout: %v", m)
	}
	if _, m := p.reply(map[string]any{"op": "branches", "project": "api"}); m["current"] != "other" {
		t.Fatalf("branches: %v", m)
	}

	// A failure says git's words.
	if err := os.RemoveAll(origin); err != nil {
		t.Fatal(err)
	}
	if m := do(map[string]any{"act": "pull"}); m["ok"] != false || m["error"] == "" {
		t.Fatalf("a pull from nowhere: %v", m)
	}

	_ = st.SetReadOnly(p.id, true)
	if code, _ := p.reply(map[string]any{"op": "git-do", "project": "api", "act": "push"}); code != http.StatusForbidden {
		t.Fatalf("a watching phone's push: %d", code)
	}
	if code, _ := p.reply(map[string]any{"op": "git", "project": "api"}); code != 200 {
		t.Fatalf("a watching phone's git view: %d", code)
	}
}

// TestShells (D119): a terminal is watched and typed into, renamed,
// closed and opened; never continued in a CLI or sent a photo.
func TestShells(t *testing.T) {
	eng := &folderEngine{dir: t.TempDir()}
	st := &Store{Dir: t.TempDir()}
	p := pairWith(t, &Server{Store: st, Engine: eng, Images: t.TempDir(), Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond})
	for _, c := range []map[string]any{
		{"op": "watch", "pane": "%5"},
		{"op": "send", "pane": "%5", "text": "ls", "keys": []string{"Enter"}},
		{"op": "act", "act": "rename", "pane": "%5", "name": "server"},
		{"op": "act", "act": "new", "pane": "%5", "cli": "shell"},
		{"op": "act", "act": "new", "pane": "%1", "cli": "shell"},
		{"op": "act", "act": "close", "pane": "%5"},
	} {
		if code := p.cmd(c); code != http.StatusNoContent {
			t.Errorf("%v: %d", c, code)
		}
	}
	if code := p.cmd(map[string]any{"op": "act", "act": "switch", "pane": "%5", "cli": "codex"}); code != http.StatusNotFound {
		t.Errorf("a terminal continued in a CLI: %d", code)
	}
	if code := p.upload("%5", []byte{0xff, 0xd8, 0xff, 0}); code != http.StatusNotFound {
		t.Errorf("a photo to a terminal: %d", code)
	}
	if len(eng.sent) != 1 || eng.sent[0] != "%5|ls|Enter" {
		t.Fatalf("sent: %v", eng.sent)
	}
}
