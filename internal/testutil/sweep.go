package testutil

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Tests clean up after themselves (D177): a test's engine server, stopped,
// loses its socket file too (the engine leaves it, as tmux does), and a
// test binary that starts engines first clears what runs that were cut
// (a timeout, ^C) left: their servers and socket files, and the engines
// built for them.

// testSockets are the socket names tests give their engines: nothing else
// uses them, so only these are ever stopped or removed.
var testSockets = []string{"imux-test-", "imux-sidebar-test-"}

func isTestSocket(name string) bool {
	for _, p := range testSockets {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// sweepAge is how old what a cut run left must be to be cleared: older than
// any test run, so another one's running servers are never touched.
const sweepAge = time.Hour

// StopEngine stops the engine server bin runs on socket (-L), a test's,
// and removes its socket file.
func StopEngine(bin, socket string) {
	if !isTestSocket(socket) {
		return
	}
	killServer(bin, socket)
	removeSocket(engineSocketDir(), socket)
}

func killServer(bin, socket string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// The test's environment, not startEnv: the engine finds its socket by it
	// (TMUX_TMPDIR; LOCALAPPDATA on Windows, which Isolate sets).
	_ = exec.CommandContext(ctx, bin, "-L", socket, "kill-server").Run()
}

var sweepOnce sync.Once

// SweepEngines clears, once per test binary, what test runs cut more than
// sweepAge ago left: their engine servers (stopped with bin) and socket
// files, and the engines built for them in the temp folder.
func SweepEngines(bin string) {
	sweepOnce.Do(func() {
		now := time.Now()
		sweepSockets(bin, engineSocketDir(), now.Add(-sweepAge))
		sweepBuilt(os.TempDir(), now.Add(-sweepAge))
	})
}

// sweepSockets stops the servers of the test sockets in dir last changed
// before cutoff and removes their files; other files stay.
func sweepSockets(bin, dir string, cutoff time.Time) {
	if dir == "" {
		return
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		name := e.Name()
		if !isTestSocket(name) {
			continue
		}
		fi, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || fi.Mode()&os.ModeSocket == 0 || !fi.ModTime().Before(cutoff) {
			continue
		}
		if socketAnswers(filepath.Join(dir, name)) { // most were stopped already
			killServer(bin, name)
		}
		removeSocket(dir, name)
	}
}

// sweepBuilt removes the folders Engine built an engine in (imux-engine-*)
// last changed before cutoff, when they hold nothing else.
func sweepBuilt(tmp string, cutoff time.Time) {
	ents, err := os.ReadDir(tmp)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "imux-engine-") {
			continue
		}
		dir := filepath.Join(tmp, e.Name())
		fi, err := os.Lstat(dir)
		if err != nil || !fi.ModTime().Before(cutoff) {
			continue
		}
		inside, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		ours := true
		for _, f := range inside {
			if f.Name() != Exe("imux-core") {
				ours = false
			}
		}
		if ours {
			_ = os.RemoveAll(dir)
		}
	}
}
