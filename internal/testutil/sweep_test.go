package testutil

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSweepBuilt (D177): an old folder Engine built an engine in goes; a
// new one, and an old one holding something else, stay.
func TestSweepBuilt(t *testing.T) {
	tmp := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	mk := func(name string, files ...string) string {
		d := filepath.Join(tmp, name)
		for _, f := range files {
			WriteFile(t, filepath.Join(d, f), []byte("x"))
		}
		_ = os.MkdirAll(d, 0o700)
		return d
	}
	gone := mk("imux-engine-1", Exe("imux-core"))
	empty := mk("imux-engine-2")
	fresh := mk("imux-engine-3", Exe("imux-core"))
	other := mk("imux-engine-4", Exe("imux-core"), "notes")
	stranger := mk("something-else", Exe("imux-core"))
	for _, d := range []string{gone, empty, other, stranger} {
		_ = os.Chtimes(d, old, old)
	}
	sweepBuilt(tmp, time.Now().Add(-time.Hour))
	for d, want := range map[string]bool{gone: false, empty: false, fresh: true, other: true, stranger: true} {
		if _, err := os.Stat(d); (err == nil) != want {
			t.Errorf("%s: there %v, want %v", filepath.Base(d), err == nil, want)
		}
	}
}
