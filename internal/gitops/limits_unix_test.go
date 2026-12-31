//go:build !windows

package gitops

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestActionLeavesNoLock (T224.1, D250): a git stopped while it holds
// index.lock, as `commit -a` does during its hook, takes it away.
func TestActionLeavesNoLock(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.go", "changed\n")
	lock := filepath.Join(dir, ".git", "index.lock")
	held := filepath.Join(t.TempDir(), "held")
	hook(t, dir, "pre-commit", "[ -e '"+lock+"' ] && : > '"+held+"'; sleep 20")
	set(t, &ActionTimeout, 2*time.Second)
	set(t, &endDelay, time.Second)
	if _, _, err := gitOut(context.Background(), dir, false, nil, "commit", "-a", "-q", "-m", "x"); err == nil {
		t.Fatal("the commit was made")
	}
	if _, err := os.Stat(held); err != nil {
		t.Fatal("git held no lock during the hook: this tests nothing")
	}
	if _, err := os.Stat(lock); err == nil {
		t.Fatal("index.lock left")
	}
}
