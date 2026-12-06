package phone

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

// resetGate gives the next test an open gate.
func resetGate(t *testing.T) {
	t.Cleanup(func() {
		rwGate.mu.Lock()
		rwGate.running, rwGate.closed = 0, false
		rwGate.mu.Unlock()
	})
}

// TestRemoteWorkGate (D175): the server closes the gate for its restart
// only when no remote command runs, or when forced; closed, a command is
// refused with a word on why, and listing still works.
func TestRemoteWorkGate(t *testing.T) {
	resetGate(t)
	if !rwEnter() {
		t.Fatal("an open gate refused a command")
	}
	if CloseRemoteWork(false) {
		t.Fatal("closed while a command runs")
	}
	rwLeave()
	if !CloseRemoteWork(false) {
		t.Fatal("not closed with nothing running")
	}
	if rwEnter() {
		t.Fatal("a closed gate let a command in")
	}

	dir := t.TempDir()
	p, _ := newPhone(t, &folderEngine{dir: dir})
	if c := p.cmd(map[string]any{"op": "rw-exec", "project": "api", "command": "echo hi"}); c != http.StatusServiceUnavailable {
		t.Fatalf("a command while restarting: %d", c)
	}
	if code, _ := p.reply(map[string]any{"op": "rw-list", "project": "api", "path": ""}); code != 200 {
		t.Fatalf("list while restarting: %d", code)
	}
}

// TestRemoteWorkGateForced: forced, the gate closes with a command running.
func TestRemoteWorkGateForced(t *testing.T) {
	resetGate(t)
	rwEnter()
	if !CloseRemoteWork(true) {
		t.Fatal("forced close refused")
	}
	rwLeave()
}

// TestFollowsBinary (D175): a server that follows the binary at the very
// path Ensure runs from is left to restart itself; another binary, or one
// that does not say so, is not.
func TestFollowsBinary(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "imux")
	writeFile(t, bin, "x")
	real, _ := filepath.EvalSymlinks(bin)
	if !(&Info{Follows: true, Exe: real}).followsBinary(bin) {
		t.Error("the same binary")
	}
	if (&Info{Follows: false, Exe: real}).followsBinary(bin) || (&Info{Follows: true}).followsBinary(bin) {
		t.Error("a server that does not say it follows")
	}
	if (&Info{Follows: true, Exe: real}).followsBinary(filepath.Join(dir, "other")) || (&Info{Follows: true, Exe: real}).followsBinary("") {
		t.Error("another binary")
	}
	link := filepath.Join(dir, "link")
	if os.Symlink(bin, link) == nil && !(&Info{Follows: true, Exe: real}).followsBinary(link) {
		t.Error("the binary through a symlink")
	}
}

// TestEnsureLeavesFollowingServer (D175): Ensure from the binary a stale
// server follows neither stops it nor starts another.
func TestEnsureLeavesFollowingServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a stand-in server process: sleep")
	}
	old := version.Version
	version.Version = "v9.9.9"
	t.Cleanup(func() { version.Version = old })
	stand := exec.Command("sleep", "30")
	if err := stand.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stand.Process.Kill(); _ = stand.Wait() })
	dir := t.TempDir()
	bin := filepath.Join(dir, "imux")
	writeFile(t, bin, "x")
	real, _ := filepath.EvalSymlinks(bin)
	st := &Store{Dir: t.TempDir()}
	if err := st.write("server.json", Info{PID: stand.Process.Pid, Port: 7655, Version: "v9.9.8", Follows: true, Exe: real}); err != nil {
		t.Fatal(err)
	}
	i, err := st.Ensure(bin)
	if err != nil || i == nil || i.PID != stand.Process.Pid {
		t.Fatalf("Ensure: %+v %v", i, err)
	}
	time.Sleep(100 * time.Millisecond)
	if !sysx.Alive(stand.Process.Pid) {
		t.Fatal("the following server was stopped")
	}
}
