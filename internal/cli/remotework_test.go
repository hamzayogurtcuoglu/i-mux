package cli

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// projectEngine is another computer with one project in dir.
type projectEngine struct {
	otherEngine
	dir string
}

func (e projectEngine) ProjectDir(context.Context, string) (string, error) { return e.dir, nil }

func writeMarker(t *testing.T, dir string, rw remoteWork) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(rw)
	if err := os.WriteFile(filepath.Join(dir, remoteMarker), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRemoteWorkFolder (D170): a marker counts only in a folder under
// ~/.imux/remote; there, the remote tools list, read, write and run in the
// linked computer's project, over the pairing.
func TestRemoteWorkFolder(t *testing.T) {
	h := testutil.Isolate(t)
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := &phone.Store{Dir: t.TempDir()}
	s := &phone.Server{Store: st, Engine: projectEngine{dir: project}, Computer: "box", Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { close(s.Done); srv.Close() })
	p, _ := st.NewPairing(time.Now())
	name, _, err := addPeer(context.Background(), srv.URL+"/#p="+p.Token+"."+p.Key)
	if err != nil {
		t.Fatal(err)
	}

	// A marker in a repository: nothing.
	repo := filepath.Join(h.Project, "repo")
	writeMarker(t, repo, remoteWork{Peer: name, Session: "api-1"})
	if rt, err := newRemoteTools(repo); rt != nil || err != nil {
		t.Fatalf("a repository's marker taken: %v %v", rt, err)
	}
	// Under ~/.imux/remote: the tools.
	here := filepath.Join(RemoteDir(), name, "api@"+name)
	writeMarker(t, here, remoteWork{Peer: name, Session: "api-1", Project: "api"})
	rt, err := newRemoteTools(here)
	if err != nil || rt == nil {
		t.Fatalf("tools %v %v", rt, err)
	}
	ctx := context.Background()
	if w := rt.Where(); !strings.Contains(w, `"api"`) || !strings.Contains(w, name) {
		t.Errorf("where %q", w)
	}
	if out, err := rt.List(ctx, "."); err != nil || !strings.Contains(out, "main.go") {
		t.Errorf("list %q %v", out, err)
	}
	if out, err := rt.Read(ctx, "main.go", 3); err != nil || !strings.Contains(out, "3 lines") || !strings.Contains(out, "3\tfunc main() {}") || strings.Contains(out, "package") {
		t.Errorf("read %q %v", out, err)
	}
	big := strings.Repeat("ü", phone.RWPart) // two parts and more, cut between runes
	if out, err := rt.Write(ctx, "gen/big.txt", big); err != nil || !strings.Contains(out, "wrote gen/big.txt") {
		t.Fatalf("write %q %v", out, err)
	}
	if b, _ := os.ReadFile(filepath.Join(project, "gen", "big.txt")); string(b) != big {
		t.Fatalf("written %d bytes, want %d", len(b), len(big))
	}
	cmd, want := "ls gen && exit 2", "big.txt"
	if runtime.GOOS == "windows" {
		cmd = "dir /b gen & exit /b 2"
	}
	out, failed, err := rt.Run(ctx, cmd, 0)
	if err != nil || !failed || !strings.Contains(out, "exit code 2") || !strings.Contains(out, want) {
		t.Errorf("run %q %v %v", out, failed, err)
	}
	// A refusal in the other computer's words (D171), not "not connected".
	if _, err := rt.List(ctx, "nope"); err == nil || !strings.Contains(err.Error(), "the other computer: no such folder") {
		t.Errorf("missing folder: %v", err)
	}
	// Removed there: the tools say so.
	pr, _ := peer.Get(name)
	if err := st.Forget(pr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.List(ctx, ""); err == nil {
		t.Error("a removed pairing listed")
	}
}

// TestRemoteFolder (D170): a here agent's folder is under ~/.imux/remote,
// named <project>@<peer>, with the marker the MCP server takes and the
// instruction files; another project of the same name gets its session's.
func TestRemoteFolder(t *testing.T) {
	testutil.Isolate(t)
	w := remoteWork{Peer: "i-mux · box", Session: "api-1", Project: "api"}
	dir, err := remoteFolder(w)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dir) != "api@i-mux___box" || !strings.HasPrefix(dir, RemoteDir()+string(filepath.Separator)) {
		t.Fatalf("dir %s", dir)
	}
	got, err := remoteWorkAt(dir)
	if err != nil || got == nil || *got != w {
		t.Fatalf("marker %+v %v", got, err)
	}
	for _, f := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil || !strings.Contains(string(b), `"api", which is on the computer "i-mux · box"`) || !strings.Contains(string(b), "remote_run") {
			t.Errorf("%s: %q %v", f, b, err)
		}
	}
	if again, err := remoteFolder(w); err != nil || again != dir {
		t.Errorf("again %s %v", again, err)
	}
	other, err := remoteFolder(remoteWork{Peer: w.Peer, Session: "api-2", Project: "api"})
	if err != nil || filepath.Base(other) != "api-2@i-mux___box" {
		t.Errorf("same name %s %v", other, err)
	}
	if n := folderName("../.."); n != "x" || folderName(`a/b\c`) != "a_b_c" {
		t.Errorf("folderName %q", n)
	}
}

// TestClearHereFolders (D176): removing a linked computer takes out of its
// here folders what i-mux wrote, and the folders left empty; a file someone
// else put there, an instruction file changed since, and another computer's
// folders stay.
func TestClearHereFolders(t *testing.T) {
	testutil.Isolate(t)
	clean, err := remoteFolder(remoteWork{Peer: "box", Session: "api-1", Project: "api"})
	if err != nil {
		t.Fatal(err)
	}
	kept, err := remoteFolder(remoteWork{Peer: "box", Session: "web-1", Project: "web"})
	if err != nil {
		t.Fatal(err)
	}
	theirs := filepath.Join(kept, "notes.txt")
	testutil.WriteFile(t, theirs, []byte("mine"))
	edited := filepath.Join(kept, "AGENTS.md")
	testutil.WriteFile(t, edited, []byte("my own words"))
	other, err := remoteFolder(remoteWork{Peer: "other", Session: "api-1", Project: "api"})
	if err != nil {
		t.Fatal(err)
	}

	clearHereFolders("box")
	if _, err := os.Stat(clean); !os.IsNotExist(err) {
		t.Errorf("an emptied folder stayed: %v", err)
	}
	for _, p := range []string{theirs, edited} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s went: %v", p, err)
		}
	}
	for _, f := range []string{remoteMarker, "CLAUDE.md", "GEMINI.md"} {
		if _, err := os.Stat(filepath.Join(kept, f)); !os.IsNotExist(err) {
			t.Errorf("%s stayed in the kept folder", f)
		}
	}
	if rw, _ := remoteWorkAt(other); rw == nil || rw.Peer != "other" {
		t.Error("another computer's folder was touched")
	}

	// Its files gone, the computer's folder goes too.
	_ = os.Remove(theirs)
	_ = os.Remove(edited)
	_ = os.Remove(kept)
	clearHereFolders("box")
	if _, err := os.Stat(filepath.Join(RemoteDir(), "box")); !os.IsNotExist(err) {
		t.Errorf("the computer's empty folder stayed: %v", err)
	}
	clearHereFolders("nobody") // nothing there: nothing happens
}
