//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestDropOnExplorer (D218, T192.3): files dropped on the explorer come as
// their paths in a bracketed paste, as a terminal sends them; they are
// copied into the project. Text that is not all paths of files changes
// nothing, and the files dropped stay where they were.
func TestDropOnExplorer(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX paths in the paste")
	h, _, bar := explorerH(t)
	out := t.TempDir()
	a, b := filepath.Join(out, "my report.txt"), filepath.Join(out, "data.csv")
	testutil.WriteFile(t, a, []byte("report\n"))
	testutil.WriteFile(t, b, []byte("1,2\n"))

	paste := func(text string) {
		h.mustEngine("set-buffer", "-b", "drop", "--", text)
		h.mustEngine("paste-buffer", "-p", "-d", "-b", "drop", "-t", bar)
	}
	paste("not a path at all")
	paste("'" + a + "' " + b + " ")
	p := h.Homes.Project
	h.waitFor("the dropped files in the project", 10*time.Second, func() bool {
		x, err1 := os.ReadFile(filepath.Join(p, "my report.txt"))
		y, err2 := os.ReadFile(filepath.Join(p, "data.csv"))
		return err1 == nil && err2 == nil && string(x) == "report\n" && string(y) == "1,2\n"
	})
	h.rowOf(bar, "my report.txt")
	for _, f := range []string{a, b} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s moved: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(p, "not")); err == nil {
		t.Error("plain text made a file")
	}
	// Dropped again: a free name, nothing overwritten.
	paste(b)
	h.waitFor("data copy.csv", 10*time.Second, func() bool {
		_, err := os.Stat(filepath.Join(p, "data copy.csv"))
		return err == nil
	})
}

// TestUpload (D218, T192.2): Upload… copies the files the picker chose
// into the folder; a cancel (nothing chosen) copies nothing.
func TestUpload(t *testing.T) {
	testutil.SkipOnWindows(t, "the picker hook is sh")
	h := newH(t, "")
	h.startSession("claude")
	p := h.Homes.Project
	out := t.TempDir()
	a := filepath.Join(out, "photo 1.png")
	testutil.WriteFile(t, a, []byte("png"))
	if err := os.MkdirAll(filepath.Join(p, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.mustEngine("set-option", "-g", "@imux_slot_ccc333_imux_file", filepath.Join(p, "assets"))
	h.mustEngine("set-option", "-g", "@imux_slot_ccc333_imux_file_root", p)
	if _, e, err := h.imuxEnv([]string{"IMUX_PICK_COMMAND=true"}, "__file", "upload", "--slot", "ccc333"); err != nil {
		t.Fatalf("cancel: %v %s", err, e)
	}
	if ents, _ := os.ReadDir(filepath.Join(p, "assets")); len(ents) != 0 {
		t.Fatalf("a cancel copied %d files", len(ents))
	}
	if _, e, err := h.imuxEnv([]string{"IMUX_PICK_COMMAND=printf '%s\\n' '" + a + "'"}, "__file", "upload", "--slot", "ccc333"); err != nil {
		t.Fatalf("upload: %v %s", err, e)
	}
	if b, err := os.ReadFile(filepath.Join(p, "assets", "photo 1.png")); err != nil || string(b) != "png" {
		t.Fatalf("uploaded: %q %v", b, err)
	}
}
