//go:build !windows

package testutil

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// socketFile leaves a socket file at path with nothing serving it, last
// changed at mod.
func socketFile(t *testing.T, path string, mod time.Time) {
	t.Helper()
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	_ = l.Close()
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

// TestSweepSockets (D177): an old test socket nothing serves goes; a new
// one, a socket that is not a test's (the owner's) and a file that is not
// a socket stay.
func TestSweepSockets(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "sw") // short: a socket path has a limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	old := time.Now().Add(-2 * time.Hour)
	socketFile(t, filepath.Join(dir, "imux-test-old"), old)
	socketFile(t, filepath.Join(dir, "imux-sidebar-test-old"), old)
	socketFile(t, filepath.Join(dir, "imux-test-new"), time.Now())
	socketFile(t, filepath.Join(dir, "imux"), old)
	WriteFile(t, filepath.Join(dir, "imux-test-file"), []byte("x"))
	_ = os.Chtimes(filepath.Join(dir, "imux-test-file"), old, old)

	sweepSockets("true", dir, time.Now().Add(-time.Hour))
	for name, want := range map[string]bool{
		"imux-test-old": false, "imux-sidebar-test-old": false,
		"imux-test-new": true, "imux": true, "imux-test-file": true,
	} {
		if _, err := os.Lstat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s: there %v, want %v", name, err == nil, want)
		}
	}
}

// TestSweepStopsLeftServer (D177): a test server a cut run left (its socket
// old) is stopped and its socket file removed.
func TestSweepStopsLeftServer(t *testing.T) {
	bin := Engine(t)
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "imux-test-sweep-" + hex.EncodeToString(b)
	if out, err := exec.Command(bin, "-L", name, "-f", os.DevNull, "new-session", "-d", "sleep 600").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Cleanup(func() { StopEngine(bin, name) })
	dir := engineSocketDir()
	path := filepath.Join(dir, name)
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	sweepSockets(bin, dir, time.Now().Add(-time.Hour))
	if err := exec.Command(bin, "-L", name, "has-session").Run(); err == nil {
		t.Fatal("the left server still runs")
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("its socket file stayed: %v", err)
	}
}

// TestStopEngineRemovesSocket (D177): a test's server, stopped, leaves no
// socket file; a server that still answers keeps its file.
func TestStopEngineRemovesSocket(t *testing.T) {
	bin := Engine(t)
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "imux-test-stop-" + hex.EncodeToString(b)
	if out, err := exec.Command(bin, "-L", name, "-f", os.DevNull, "new-session", "-d", "sleep 600").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	path := filepath.Join(engineSocketDir(), name)
	removeSocket(engineSocketDir(), name) // served: it stays
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("a served socket was removed: %v", err)
	}
	StopEngine(bin, name)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("socket file stayed: %v", err)
	}
	StopEngine(bin, "imux") // not a test's: never touched
}

// TestStopEngineWithTheTestsEnvironment: a test's engine finds its socket by
// the test's environment (TMUX_TMPDIR here; LOCALAPPDATA, which Isolate
// sets, on Windows), so StopEngine stops it with that environment, not the
// one the test binary started with.
func TestStopEngineWithTheTestsEnvironment(t *testing.T) {
	bin := Engine(t)
	tmp, err := os.MkdirTemp("/tmp", "se") // short: a socket path has a limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	t.Setenv("TMUX_TMPDIR", tmp)
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "imux-test-env-" + hex.EncodeToString(b)
	if out, err := exec.Command(bin, "-L", name, "-f", os.DevNull, "new-session", "-d", "sleep 600").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	StopEngine(bin, name)
	if err := exec.Command(bin, "-L", name, "has-session").Run(); err == nil {
		_ = exec.Command(bin, "-L", name, "kill-server").Run()
		t.Fatal("the test's server still runs")
	}
}
