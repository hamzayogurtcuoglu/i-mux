package peer

import (
	"errors"
	"os"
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

// TestStateAfterRemove (D177): the watcher's write for a computer removed,
// or linked again under its name with another pairing, leaves no state.
func TestStateAfterRemove(t *testing.T) {
	testutil.Isolate(t)
	p := Peer{Name: "box", Base: "http://b", ID: "id1", Key: "k", Computer: "Box"}
	if _, err := Add(p); err != nil {
		t.Fatal(err)
	}
	if err := WriteStateOf(p, State{Guest: true}); err != nil || !ReadState("box").Guest {
		t.Fatalf("a linked computer's state: %v", err)
	}
	if err := Remove("box"); err != nil {
		t.Fatal(err)
	}
	if err := WriteStateOf(p, State{Guest: true}); !errors.Is(err, ErrNone) {
		t.Fatalf("written after removal: %v", err)
	}
	if _, err := os.Stat(StateFile("box")); !os.IsNotExist(err) {
		t.Fatalf("its state file came back: %v", err)
	}
	if _, err := Add(Peer{Name: "box", Base: "http://b", ID: "id2", Key: "k", Computer: "Box"}); err != nil {
		t.Fatal(err)
	}
	if err := WriteStateOf(p, State{Guest: true}); !errors.Is(err, ErrNone) || ReadState("box").Guest {
		t.Fatalf("the old pairing wrote the new one's state: %v", err)
	}
}
