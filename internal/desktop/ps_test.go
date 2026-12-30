package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakePS is a stand-in for powershell.exe that speaks psLoop's lines: it
// answers a statement with itself, "slow" after a second, and "die" and
// "hang" not at all. Each start adds a line to starts.
func fakePS(t *testing.T) (bin, starts string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a shell script; TestDesktopHere has the real one")
	}
	dir := t.TempDir()
	bin, starts = filepath.Join(dir, "powershell"), filepath.Join(dir, "starts")
	script := `#!/bin/sh
echo start >> '` + starts + `'
read -r boot
echo READY
while read -r l; do
	c=$(printf %s "$l" | base64 -d)
	case $c in
	slow) sleep 1 ;;
	die) exit 1 ;;
	hang) sleep 60 ;;
	esac
	echo "OK $l"
done
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, starts
}

func psOf(t *testing.T) (p *ps, starts func() int) {
	t.Helper()
	bin, file := fakePS(t)
	p, err := startPS(context.Background(), bin, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p, func() int {
		b, _ := os.ReadFile(file)
		return strings.Count(string(b), "start")
	}
}

// says calls stmt, which the stand-in answers with itself.
func says(t *testing.T, p *ps, stmt string) {
	t.Helper()
	if s, err := p.call(context.Background(), stmt); err != nil || s != stmt {
		t.Fatalf("%s: %q, %v", stmt, s, err)
	}
}

// A call the user stops (Esc) leaves the helper as it is: the next one gets
// its own answer, not the late one (T211.1).
func TestPSCancelled(t *testing.T) {
	p, starts := psOf(t)
	ctx, stop := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer stop()
	if _, err := p.call(ctx, "slow"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a stopped call: %v", err)
	}
	if _, err := p.call(ctx, "never"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a call stopped before it began: %v", err)
	}
	says(t, p, "next")
	says(t, p, "and another")
	if n := starts(); n != 1 {
		t.Errorf("started %d times", n)
	}
}

// A helper that ended, or does not answer, is replaced at the next call.
func TestPSReplaced(t *testing.T) {
	p, starts := psOf(t)
	if _, err := p.call(context.Background(), "die"); err == nil {
		t.Fatal("no error from a helper that ended")
	}
	says(t, p, "again")
	old := helperWait
	helperWait = 200 * time.Millisecond
	t.Cleanup(func() { helperWait = old })
	if _, err := p.call(context.Background(), "hang"); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("a helper that hangs: %v", err)
	}
	helperWait = old
	says(t, p, "once more")
	// Ended between two calls: the statement goes to the next helper.
	_ = p.h.cmd.Process.Kill()
	time.Sleep(200 * time.Millisecond)
	if s, err := p.call(context.Background(), "after a kill"); err != nil || s != "after a kill" {
		if s, err = p.call(context.Background(), "after a kill"); err != nil || s != "after a kill" {
			t.Fatalf("after a kill: %q, %v", s, err)
		}
	}
	if n := starts(); n != 4 {
		t.Errorf("started %d times, want 4", n)
	}
	_ = p.Close()
	if _, err := p.call(context.Background(), "closed"); err == nil {
		t.Error("a closed desktop still answers")
	}
}

// Windows takes a command line of 32,767 characters; the script goes in
// through the helper's input.
func TestPSCommandLine(t *testing.T) {
	if n := len(encodedCommand(psBoot)); n > 2000 {
		t.Errorf("the command is %d characters", n)
	}
}
