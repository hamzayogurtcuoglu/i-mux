package desktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// A helper whose stopped calls end it (macOS': it stops typing), and that is
// replaced after so many calls (D240).
func TestHelperEnds(t *testing.T) {
	bin, file := fakePS(t)
	h := &helper{name: "the stand-in", boot: "x", ends: true, most: 3, cmd: func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, bin) }}
	defer h.Close()
	starts := func() int {
		b, _ := os.ReadFile(file)
		return strings.Count(string(b), "start")
	}
	ctx := context.Background()
	for _, s := range []string{"a", "b", "c"} {
		if got, err := h.call(ctx, s); err != nil || got != s {
			t.Fatalf("%s: %q, %v", s, got, err)
		}
	}
	if n := starts(); n != 1 {
		t.Fatalf("started %d times for 3 calls", n)
	}
	if got, err := h.call(ctx, "d"); err != nil || got != "d" || starts() != 2 {
		t.Fatalf("the 4th call: %q, %v, started %d times", got, err, starts())
	}
	p := h.h.cmd
	short, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	if _, err := h.call(short, "hang"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a stopped call: %v", err)
	}
	if h.h != nil || p.ProcessState == nil {
		t.Fatal("a stopped call goes on")
	}
	if got, err := h.call(ctx, "e"); err != nil || got != "e" || starts() != 3 {
		t.Fatalf("after a stopped call: %q, %v, started %d times", got, err, starts())
	}
}
