package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestUILog (D124): failures are appended, the log kept under UILogMax by
// dropping its older half at a line's start, and the last ones read back.
func TestUILog(t *testing.T) {
	testutil.Isolate(t)
	if LastUIFailures(5) != nil {
		t.Fatal("failures before any")
	}
	appendUILog("2026-11-29T10:00:00Z imux __file open: no file chosen\n")
	appendUILog("2026-11-29T10:00:01Z imux __skill trash: no project chosen\n")
	if got := LastUIFailures(1); len(got) != 1 || !strings.Contains(got[0], "__skill trash") {
		t.Fatalf("last: %q", got)
	}
	big := strings.Repeat("x", 1000) + "\n"
	for i := 0; i < UILogMax/1000+10; i++ {
		appendUILog(big)
	}
	fi, err := os.Stat(UILog())
	if err != nil || fi.Size() > UILogMax+2000 {
		t.Fatalf("not kept small: %v %d", err, fi.Size())
	}
	if b, _ := os.ReadFile(UILog()); !strings.HasPrefix(string(b), "x") {
		t.Fatal("cut inside a line")
	}
}

// TestUIArgs: the client named in the arguments, and the name the user
// knows a command by.
func TestUIArgs(t *testing.T) {
	args := []string{"__file", "open", "--slot", "ab12", "--client", "/dev/ttys002"}
	if flagValue(args, "--client") != "/dev/ttys002" || flagValue([]string{"x", "--client=c1"}, "--client") != "c1" || flagValue(args, "--pane") != "" {
		t.Fatal("flagValue")
	}
	if uiName(args) != "file open" || uiName([]string{"switch", "--pane", "%1"}) != "switch" {
		t.Fatalf("uiName %q", uiName(args))
	}
}
