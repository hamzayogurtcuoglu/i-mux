//go:build e2e && !windows

package e2e

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestUserUmask (D215): an agent i-mux starts and a shell in one of its
// panes make files with the user's umask, as in the user's own terminal,
// not imux's private 077.
func TestUserUmask(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
	h := newH(t, "")
	pane := h.startSession("claude")
	h.run("claude", 1)
	// The fake creates its argv file with the shell's ">": 0666 less the umask.
	if fi, err := os.Stat(filepath.Join(h.Log, "claude-1.argv")); err != nil || fi.Mode().Perm() != 0o644 {
		t.Fatalf("the agent's file: %v %v, want 0644", fi.Mode().Perm(), err)
	}
	made := filepath.Join(h.Log, "shell-made")
	h.mustEngine("split-window", "-d", "-t", pane, "sh -c ': > "+made+"; mkdir "+made+".d; sleep 30'")
	h.waitFor("the shell's file", 5*time.Second, func() bool {
		_, err := os.Stat(made + ".d")
		return err == nil
	})
	fi, _ := os.Stat(made)
	di, _ := os.Stat(made + ".d")
	if fi == nil || di == nil || fi.Mode().Perm() != 0o644 || di.Mode().Perm() != 0o755 {
		t.Fatalf("the pane's shell made %v and %v, want 0644 and 0755", fi, di)
	}
}
