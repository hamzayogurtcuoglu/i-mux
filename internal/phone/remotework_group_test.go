//go:build !windows

package phone

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestRWExecTimeoutEndsChildren (D175): a command that times out ends with
// what its shell started, not the shell alone.
func TestRWExecTimeoutEndsChildren(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	code, _, _, timedOut := rwExec(context.Background(), dir, "sleep 60 & echo $! > child.pid; wait", time.Second)
	if !timedOut || code != -1 {
		t.Fatalf("code %d, timed out %v", code, timedOut)
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		t.Fatalf("pid %q", b)
	}
	deadline := time.Now().Add(3 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("the shell's child %d still runs after the timeout", pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestRWExecEndsOnItsOwn: a command that ends on its own is not
// cut, and gives its output and code.
func TestRWExecEndsOnItsOwn(t *testing.T) {
	code, out, _, timedOut := rwExec(context.Background(), t.TempDir(), "echo hi; exit 3", 10*time.Second)
	if timedOut || code != 3 || out != "hi\n" {
		t.Fatalf("code %d, out %q, timed out %v", code, out, timedOut)
	}
}
