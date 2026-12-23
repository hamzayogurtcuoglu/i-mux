package phone

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/clipimage"
)

// TestKeepDropped (D218): a drop is kept in a folder of its own; drops
// older than clipimage.KeepFor go; names are cleaned.
func TestKeepDropped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dropped")
	now := time.Now()
	old, err := keepDropped(dir, "old.txt", []byte("o"), now)
	if err != nil {
		t.Fatal(err)
	}
	past := now.Add(-clipimage.KeepFor - time.Hour)
	if err := os.Chtimes(filepath.Dir(old), past, past); err != nil {
		t.Fatal(err)
	}
	p, err := keepDropped(dir, "old.txt", []byte("n"), now)
	if err != nil || p == old {
		t.Fatalf("%q %v", p, err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("an old drop stayed")
	}
	if b, _ := os.ReadFile(p); string(b) != "n" {
		t.Errorf("kept %q", b)
	}
	for in, want := range map[string]string{
		"a.txt":             "a.txt",
		"/x/y/b c.png":      "b c.png",
		`C:\Users\x\d.pdf`:  "d.pdf",
		"e\x1b[31m.txt":     "e[31m.txt",
		`what?<now>|"*.txt`: "whatnow.txt",
	} {
		if got, ok := DropName(in); !ok || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", " ", ".", "..", "x/", "\x00"} {
		if got, ok := DropName(bad); ok {
			t.Errorf("%q taken as %q", bad, got)
		}
	}
}
