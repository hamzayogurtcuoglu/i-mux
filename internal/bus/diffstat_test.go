package bus

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestDiffStatTakesNoLock (T224.3, D250): counting what a task changed shows
// it and leaves git's index alone: the agent may be committing.
func TestDiffStatTakesNoLock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, ".gitconfig-none"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	g := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	put := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("same.txt", "1\n")
	put("changed.txt", "1\n")
	g("init", "-q")
	g("add", "-A")
	g("commit", "-q", "-m", "x")
	put("changed.txt", "1\n2\n")
	old := time.Now().Add(-time.Hour)
	index := filepath.Join(dir, ".git", "index")
	for _, p := range []string{filepath.Join(dir, "same.txt"), index} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	was, _ := os.Stat(index)
	if got := diffStat(context.Background(), dir); !strings.Contains(got, "changed.txt") || strings.Contains(got, "same.txt") {
		t.Fatalf("diff stat %q", got)
	}
	if is, _ := os.Stat(index); !is.ModTime().Equal(was.ModTime()) {
		t.Fatal("the count wrote the index")
	}
}
