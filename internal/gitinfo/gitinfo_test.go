package gitinfo

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func needGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func TestRepo(t *testing.T) {
	needGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "feature/x")
	for i := 0; i < 50; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%02d.txt", i)), []byte("a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
	for i := 0; i < 30; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%02d.txt", i)), []byte("a\nb\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 15; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("new%02d.txt", i)), []byte("n\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	info := Collect(context.Background(), dir)
	if info.State != OK || info.Branch != "feature/x" {
		t.Fatalf("%+v", info)
	}
	if len(info.Status) != MaxStatusLines || info.StatusTotal != 45 || info.StatusMore() != 5 {
		t.Fatalf("status %d/%d", len(info.Status), info.StatusTotal)
	}
	if len(info.DiffStat) != MaxDiffLines || info.DiffTotal != 31 || !strings.Contains(info.DiffStat[len(info.DiffStat)-1], "files changed") {
		t.Fatalf("diff %d/%d %q", len(info.DiffStat), info.DiffTotal, info.DiffStat[len(info.DiffStat)-1])
	}
}

func TestRepoWithoutCommits(t *testing.T) {
	needGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	_ = os.WriteFile(filepath.Join(dir, "a"), []byte("x"), 0o600)
	info := Collect(context.Background(), dir)
	if info.State != OK || info.Branch != "main" || len(info.Status) != 1 {
		t.Fatalf("%+v", info)
	}
}

func TestNotRepo(t *testing.T) {
	needGit(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	info := Collect(context.Background(), t.TempDir())
	if info.State != NotRepo {
		t.Fatalf("%+v", info)
	}
}

func TestNoGit(t *testing.T) {
	old := GitBinary
	GitBinary = "definitely-not-git-imux"
	defer func() { GitBinary = old }()
	if info := Collect(context.Background(), t.TempDir()); info.State != NoGit {
		t.Fatalf("%+v", info)
	}
}

func TestTimeout(t *testing.T) {
	testutil.SkipOnWindows(t, "the slow git is an sh script")
	dir := t.TempDir()
	slow := filepath.Join(dir, "slowgit")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldBin, oldT := GitBinary, Timeout
	GitBinary, Timeout = slow, 100*time.Millisecond
	defer func() { GitBinary, Timeout = oldBin, oldT }()
	start := time.Now()
	info := Collect(context.Background(), dir)
	if info.State != TimedOut || time.Since(start) > 3*time.Second {
		t.Fatalf("%+v after %v", info, time.Since(start))
	}
}

// TestCollectTakesNoLock (T65.3): Collect, which the sidebar runs every few
// seconds, leaves the index alone: git diff would rewrite it under
// .git/index.lock, and a stage or checkout run meanwhile would fail.
func TestCollectTakesNoLock(t *testing.T) {
	needGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	f := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(f, []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
	index := filepath.Join(dir, ".git", "index")
	stale := func(ago time.Duration) os.FileInfo {
		when := time.Now().Add(-ago)
		if err := os.Chtimes(f, when, when); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(index)
		if err != nil {
			t.Fatal(err)
		}
		return fi
	}
	before := stale(time.Hour)
	git(t, dir, "diff", "--stat", "HEAD")
	if after, _ := os.Stat(index); os.SameFile(before, after) {
		t.Skip("this git's diff does not rewrite the index: nothing to check")
	}
	before = stale(2 * time.Hour)
	if info := Collect(context.Background(), dir); info.State != OK {
		t.Fatalf("%+v", info)
	}
	if after, _ := os.Stat(index); !os.SameFile(before, after) {
		t.Fatal("Collect rewrote the index: it took .git/index.lock")
	}
}

// TestStatusAsCollect (T223.2, D249): the sidebar's one git says what
// Collect's four do, but for the diff.
func TestStatusAsCollect(t *testing.T) {
	needGit(t)
	put := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	same := func(what, dir, branch string, files int) {
		t.Helper()
		got, want := Status(context.Background(), dir), Collect(context.Background(), dir)
		want.DiffStat, want.DiffTotal = nil, 0
		if !reflect.DeepEqual(got, want) || got.State != OK || got.Branch != branch || got.StatusTotal != files {
			t.Errorf("%s:\ngot  %+v\nwant %+v", what, got, want)
		}
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "feat/new.thing")
	same("empty", dir, "feat/new.thing", 0)
	put(filepath.Join(dir, "a b.txt"), "1\n")
	put(filepath.Join(dir, "sub", "c.txt"), "1\n")
	same("no commits", dir, "feat/new.thing", 2)
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "x")
	same("clean", dir, "feat/new.thing", 0)
	put(filepath.Join(dir, "sub", "c.txt"), "2\n")
	git(t, dir, "mv", "a b.txt", "ğ.txt")
	for i := range MaxStatusLines {
		put(filepath.Join(dir, fmt.Sprintf("n%d", i)), "1\n")
	}
	same("many", dir, "feat/new.thing", MaxStatusLines+2)
	same("a subfolder", filepath.Join(dir, "sub"), "feat/new.thing", MaxStatusLines+2)
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "y")

	clone := filepath.Join(t.TempDir(), "clone")
	git(t, dir, "clone", "-q", dir, clone)
	same("with an upstream", clone, "feat/new.thing", 0)
	git(t, clone, "commit", "-q", "--allow-empty", "-m", "z")
	same("ahead", clone, "feat/new.thing", 0)
	git(t, clone, "update-ref", "-d", "refs/remotes/origin/feat/new.thing")
	same("the upstream gone", clone, "feat/new.thing", 0)
	git(t, clone, "config", "color.status", "always")
	put(filepath.Join(clone, "new"), "1\n")
	if got := Status(context.Background(), clone); got.Branch != "feat/new.thing" || len(got.Status) != 1 || got.Status[0] != "?? new" {
		t.Errorf("colors always on: %+v", got)
	}
	git(t, clone, "checkout", "-q", "--detach")
	if got := Status(context.Background(), clone); got.State != OK || got.Branch != "" {
		t.Errorf("detached: %+v", got)
	}

	if got := Status(context.Background(), filepath.Join(dir, ".git")); got.State != NotRepo {
		t.Errorf("inside .git: %+v", got)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	if got := Status(context.Background(), t.TempDir()); got.State != NotRepo {
		t.Errorf("not a repository: %+v", got)
	}
}
