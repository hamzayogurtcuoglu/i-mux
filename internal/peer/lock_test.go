package peer

import (
	"strconv"
	"sync"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestConcurrentChanges (D177): computers linked and changed at once all
// stay, each change made on the list as the one before left it.
func TestConcurrentChanges(t *testing.T) {
	testutil.Isolate(t)
	const n = 24
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := strconv.Itoa(i)
			if _, err := Add(Peer{Name: "box" + s, Base: "http://b" + s, ID: "id" + s, Key: "k", Computer: "Box " + s}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	ps, err := Load()
	if err != nil || len(ps) != n {
		t.Fatalf("%d of %d stayed: %v", len(ps), n, err)
	}
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := SetOff("box"+strconv.Itoa(i), true); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	ps, _ = Load()
	for _, p := range ps {
		if !p.Off {
			t.Errorf("%s: its change was undone", p.Name)
		}
	}
}
