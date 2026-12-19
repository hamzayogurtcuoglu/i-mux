package handoff

import (
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// TestSaveSameSecond (D213, T187.1): switches in the same second, between
// the same agents, each get a file of their own holding their own text.
func TestSaveSameSecond(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	at := time.Date(2026, 12, 19, 10, 15, 0, 0, time.UTC)
	const n = 20
	paths := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			paths[i], errs[i] = Save("pane "+strconv.Itoa(i), session.Claude, session.Codex, at)
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("save %d: %v", i, errs[i])
		}
		if seen[paths[i]] {
			t.Errorf("two saves share %s", paths[i])
		}
		seen[paths[i]] = true
		b, err := os.ReadFile(paths[i])
		if err != nil || string(b) != "pane "+strconv.Itoa(i) {
			t.Errorf("save %d's file holds %q (%v)", i, b, err)
		}
	}
}
