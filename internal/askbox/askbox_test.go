package askbox

import (
	"errors"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestFirstAnswer (D229): of many answers at once one counts, for the
// question as it was asked and one of its choices only.
func TestFirstAnswer(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	now := time.Now()
	id, err := Save(Question{Title: "Buy?", No: "No", Choices: []string{"Yes", "Yes, Auto"}, Pane: "%2", At: now})
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(file(id)); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("the question's file: %v %v", st, err)
	}
	ps := List(now)
	if len(ps) != 1 || ps[0].ID != id || ps[0].Pane != "%2" || len(ps[0].Hash) != 64 || !Waits(id) {
		t.Fatalf("List = %+v", ps)
	}
	hash := ps[0].Hash
	for name, err := range map[string]error{
		"another hash":  Answer(id, hash[1:]+"0", Reply{}),
		"no hash":       Answer(id, "", Reply{}),
		"another place": Answer(id, hash, Reply{N: 2}),
		"another id":    Answer("0123456789abcdef", hash, Reply{}),
		"a path":        Answer("../devices", hash, Reply{}),
	} {
		if !errors.Is(err, ErrGone) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, ok := Answered(id); ok {
		t.Fatal("answered by a refused answer")
	}
	var won atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if Answer(id, hash, Reply{N: i%3 - 1, From: "phone"}) == nil {
				won.Add(1)
			}
		}()
	}
	wg.Wait()
	if r, ok := Answered(id); won.Load() != 1 || !ok || r.From != "phone" {
		t.Errorf("%d answers counted, %+v %v", won.Load(), r, ok)
	}
	if len(List(now)) != 0 || Waits(id) {
		t.Error("an answered question still waits")
	}
	Discard(id)
	if _, ok := Answered(id); ok || !errors.Is(Answer(id, hash, Reply{}), ErrGone) {
		t.Error("a discarded question is answered")
	}
}

// TestOldQuestion: one whose asker ended without removing it is not shown.
func TestOldQuestion(t *testing.T) {
	t.Setenv("IMUX_HOME", t.TempDir())
	now := time.Now()
	if _, err := Save(Question{No: "No", At: now.Add(-Wait - time.Second)}); err != nil {
		t.Fatal(err)
	}
	if ps := List(now); len(ps) != 0 {
		t.Errorf("List = %+v", ps)
	}
}
