//go:build !windows

package sysx_test

import (
	"bufio"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// TestEndOnCancel (T224.1, D250): a command is asked to end, so it can clean
// up; one with its tree is killed after the grace when it does not.
func TestEndOnCancel(t *testing.T) {
	run := func(script string, onCancel func(*exec.Cmd)) (string, time.Duration) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cmd := exec.CommandContext(ctx, "sh", "-c", script)
		onCancel(cmd)
		cmd.WaitDelay = 20 * time.Second
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		r := bufio.NewReader(out)
		if l, _ := r.ReadString('\n'); l != "ready\n" {
			t.Fatalf("said %q", l)
		}
		at := time.Now()
		cancel()
		rest, _ := r.ReadString('\n')
		_ = cmd.Wait()
		return strings.TrimSpace(rest), time.Since(at)
	}
	cleans := `trap 'echo cleaned; exit 1' TERM; echo ready; while :; do sleep 0.05; done`
	if got, _ := run(cleans, sysx.EndOnCancel); got != "cleaned" {
		t.Fatalf("ended without cleaning up: %q", got)
	}
	tree := func(cmd *exec.Cmd) { sysx.EndTreeOnCancel(cmd, 300*time.Millisecond) }
	if got, _ := run(cleans, tree); got != "cleaned" {
		t.Fatalf("the tree ended without cleaning up: %q", got)
	}
	if _, took := run(`trap '' TERM; echo ready; while :; do sleep 0.05; done`, tree); took > 10*time.Second {
		t.Fatalf("one that does not listen ended after %v", took)
	}
}
