package editpane

import (
	"path/filepath"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestPlace (T163.1, D185): where a file is, without its name: from the
// project's folder, from home outside it, else from the root; cut from the
// left; a # doubled in the label.
func TestPlace(t *testing.T) {
	h := testutil.Isolate(t)
	root := filepath.Join(h.Home, "src", "i-mux")
	for _, c := range []struct {
		path  string
		width int
		want  string
	}{
		{filepath.Join(root, "internal", "editview", "render.go"), 0, "i-mux › internal › editview"},
		{filepath.Join(root, "go.mod"), 0, "i-mux"},
		{filepath.Join(h.Home, ".imux", "env", "glm.env"), 0, "~ › .imux › env"},
		{filepath.Join(h.Home, "notes.txt"), 0, "~"},
		{filepath.Join(root, "internal", "editview", "render.go"), 25, "… › internal › editview"},
		{filepath.Join(root, "internal", "editview", "render.go"), 14, "… › editview"},
		{filepath.Join(root, "internal", "editview", "render.go"), 6, "…tview"},
		{filepath.Join(root, "a#b", "x.md"), 0, "i-mux › a#b"},
	} {
		if got := Place(root, c.path, c.width); got != c.want {
			t.Errorf("Place(%q, %d) = %q, want %q", c.path, c.width, got, c.want)
		}
	}
	if got := Label(root, filepath.Join(root, "a#b", "x.md"), 0); got != "i-mux › a##b" {
		t.Errorf("label %q", got)
	}
	if got := Place(root, "", 0); got != "" {
		t.Errorf("no file: %q", got)
	}
	// Outside home and the project: from the root.
	if got := Place(root, filepath.Join(string(filepath.Separator), "etc", "hosts"), 0); got != string(filepath.Separator)+" › etc" && filepath.VolumeName(root) == "" {
		t.Errorf("from the root: %q", got)
	}
	tabs := Tabs{Active: 1, Files: []TabFile{{Path: filepath.Join(root, "a.go")}, {Path: filepath.Join(root, "cmd", "imux", "main.go")}}}
	if got := tabs.Label(root); got != "i-mux › cmd › imux" {
		t.Errorf("tabs' label %q", got)
	}
}
