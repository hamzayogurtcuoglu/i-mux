package gitops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// set sets *p for the test.
func set[T any](t *testing.T, p *T, v T) {
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

func hook(t *testing.T, dir, name, script string) {
	t.Helper()
	p := filepath.Join(dir, ".git", "hooks", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestCommitWithSlowHook (T224.1, D250): a commit waits for its hook, longer
// than a read may take, and not for what the hook left running.
func TestCommitWithSlowHook(t *testing.T) {
	ctx, dir := context.Background(), repo(t)
	write(t, dir, "slow.txt", "1\n")
	g(t, dir, "add", "slow.txt")
	hook(t, dir, "pre-commit", "sleep 2")
	hook(t, dir, "post-commit", "sleep 40 &")
	set(t, &Timeout, 1500*time.Millisecond)
	set(t, &endDelay, 500*time.Millisecond)
	at := time.Now()
	if _, _, err := gitOut(ctx, dir, false, nil, "commit", "-q", "-m", "slow"); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(at); d < 2*time.Second || d > 30*time.Second {
		t.Fatalf("took %v", d)
	}
	if got := g(t, dir, "log", "-1", "--format=%s"); strings.TrimSpace(got) != "slow" {
		t.Fatalf("last commit %q", got)
	}
}

// TestActionAtItsLimit (T224.1, D250): an action that never ends is stopped,
// says so, and leaves the repository usable.
func TestActionAtItsLimit(t *testing.T) {
	ctx, dir := context.Background(), repo(t)
	write(t, dir, "never.txt", "1\n")
	g(t, dir, "add", "never.txt")
	hook(t, dir, "pre-commit", "sleep 40")
	set(t, &ActionTimeout, 2*time.Second)
	set(t, &endDelay, time.Second)
	at := time.Now()
	_, err := CommitWith(ctx, dir, CommitOpts{Message: "never"})
	if err == nil || !strings.Contains(err.Error(), "had not finished after 2s") {
		t.Fatalf("error %v", err)
	}
	if d := time.Since(at); d > 30*time.Second {
		t.Fatalf("took %v", d)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "index.lock")); err == nil {
		t.Fatal("index.lock left")
	}
	set(t, &ActionTimeout, time.Minute)
	hook(t, dir, "pre-commit", "exit 0")
	if _, err := CommitWith(ctx, dir, CommitOpts{Message: "then"}); err != nil {
		t.Fatal(err)
	}
}

// TestNetAtItsLimit (T224.2, D250): a pull and a push whose connection never
// answers return at the limit, and what waited for it is gone.
func TestNetAtItsLimit(t *testing.T) {
	ctx, dir := context.Background(), repo(t)
	beat := filepath.ToSlash(filepath.Join(t.TempDir(), "beat"))
	ssh := filepath.Join(t.TempDir(), "ssh.sh")
	// It says it lives five times a second, as long as it does.
	if err := os.WriteFile(ssh, []byte("i=0; while [ $i -lt 200 ]; do echo x >> '"+beat+"'; sleep 0.2; i=$((i+1)); done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_SSH_COMMAND", "sh '"+filepath.ToSlash(ssh)+"'")
	t.Setenv("GIT_SSH_VARIANT", "simple")
	g(t, dir, "remote", "add", "origin", "ssh://nobody.invalid/r")
	branch := strings.TrimSpace(g(t, dir, "symbolic-ref", "--short", "HEAD"))
	g(t, dir, "update-ref", "refs/remotes/origin/"+branch, "HEAD")
	g(t, dir, "config", "branch."+branch+".remote", "origin")
	g(t, dir, "config", "branch."+branch+".merge", "refs/heads/"+branch)
	set(t, &NetTimeout, 3*time.Second)
	set(t, &endDelay, 2*time.Second)
	for name, do := range map[string]func() (string, error){
		"pull": func() (string, error) { return Pull(ctx, dir) },
		"push": func() (string, error) { return Net(ctx, dir, "push") },
	} {
		_ = os.Remove(beat)
		at := time.Now()
		said, err := do()
		if err == nil || !strings.Contains(said, "had not finished after 3s") {
			t.Fatalf("%s: %v, said %q", name, err, said)
		}
		if d := time.Since(at); d > 25*time.Second {
			t.Fatalf("%s took %v", name, d)
		}
		time.Sleep(1500 * time.Millisecond) // the grace
		a, err := os.Stat(beat)
		if err != nil {
			t.Fatalf("%s: the connection was not tried: %v", name, err)
		}
		time.Sleep(time.Second)
		if b, _ := os.Stat(beat); b.Size() != a.Size() {
			t.Fatalf("%s: its connection goes on", name)
		}
	}
}

// TestPull (T224.2, D250): Pull does what git pull --ff-only does.
func TestPull(t *testing.T) {
	ctx, there := context.Background(), repo(t)
	here := filepath.Join(t.TempDir(), "here")
	g(t, there, "clone", "-q", there, here)
	g(t, here, "config", "user.name", "t")
	g(t, here, "config", "user.email", "t@example.com")
	write(t, there, "new.txt", "from there\n")
	g(t, there, "add", "new.txt")
	g(t, there, "commit", "-q", "-m", "there")
	if said, err := Pull(ctx, here); err != nil || !strings.Contains(said, "Fast-forward") {
		t.Fatalf("%v, said %q", err, said)
	}
	if b, err := os.ReadFile(filepath.Join(here, "new.txt")); err != nil || strings.TrimSpace(string(b)) != "from there" {
		t.Fatalf("file %q %v", b, err)
	}
	if said, err := Pull(ctx, here); err != nil || !strings.Contains(said, "up to date") {
		t.Fatalf("again: %v, said %q", err, said)
	}
	// Apart: nothing is merged.
	g(t, there, "commit", "-q", "--allow-empty", "-m", "theirs")
	g(t, here, "commit", "-q", "--allow-empty", "-m", "ours")
	if said, err := Pull(ctx, here); err == nil || !strings.Contains(said, "fast-forward") {
		t.Fatalf("apart: %v, said %q", err, said)
	}
	if got := strings.TrimSpace(g(t, here, "log", "-1", "--format=%s")); got != "ours" {
		t.Fatalf("last commit %q", got)
	}
	// No upstream: git says what is missing.
	g(t, here, "switch", "-q", "-c", "alone")
	if said, err := Pull(ctx, here); err == nil || !strings.Contains(said, "no tracking information") {
		t.Fatalf("alone: %v, said %q", err, said)
	}
}

// TestOutputTakesNoLock (T224.3, D250): a read leaves git's index as it was.
func TestOutputTakesNoLock(t *testing.T) {
	dir := repo(t)
	write(t, dir, "seen.txt", "1\n")
	g(t, dir, "add", "seen.txt")
	g(t, dir, "commit", "-q", "-m", "seen")
	old := time.Now().Add(-time.Hour)
	index := filepath.Join(dir, ".git", "index")
	for _, p := range []string{filepath.Join(dir, "seen.txt"), index} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	was, _ := os.Stat(index)
	if _, err := Output(context.Background(), dir, "diff", "--stat", "HEAD"); err != nil {
		t.Fatal(err)
	}
	if is, _ := os.Stat(index); !is.ModTime().Equal(was.ModTime()) {
		t.Fatal("the read wrote the index")
	}
}
