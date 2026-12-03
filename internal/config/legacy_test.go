package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOldSection (D128): the [workspace] section under its old name is
// read as before; with both, [workspace] wins and the old one is reported.
func TestOldSection(t *testing.T) {
	cfg, warns, err := Parse([]byte("[" + oldName + "]\nsidebar_width = 50\nicons = \"emoji\"\n"))
	if err != nil || len(warns) != 0 || cfg.Workspace.SidebarWidth != 50 || cfg.Workspace.Icons != "emoji" {
		t.Fatalf("old section: %+v %v %v", cfg.Workspace, warns, err)
	}
	if !cfg.Workspace.Sidebar || cfg.Workspace.MenuKeyPrefix != "a" {
		t.Fatalf("the old section lost the defaults: %+v", cfg.Workspace)
	}
	cfg, warns, err = Parse([]byte("[workspace]\nsidebar_width = 30\n[" + oldName + "]\nsidebar_width = 50\n"))
	if err != nil || cfg.Workspace.SidebarWidth != 30 || len(warns) != 1 || !strings.Contains(warns[0], "[workspace] is set") {
		t.Fatalf("both: %d %v %v", cfg.Workspace.SidebarWidth, warns, err)
	}
}

// TestMigrateFile (D128): the old header becomes [workspace], its keys,
// comments and mode kept; a file with [workspace], or none to move, is
// left as it is; Set moves it before writing a key.
func TestMigrateFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	old := "# mine\non_limit = \"ask\"\n\n[" + oldName + "]  # keys\n# the sidebar\nsidebar_width = 50\n\n[notify]\nenabled = true\n"
	if err := os.WriteFile(p, []byte(old), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o640); err != nil {
		t.Fatal(err)
	}
	if moved, err := MigrateFile(p); err != nil || !moved {
		t.Fatalf("moved %v: %v", moved, err)
	}
	b, _ := os.ReadFile(p)
	if want := strings.Replace(old, "["+oldName+"]", "[workspace]", 1); string(b) != want {
		t.Fatalf("migrated:\n%s\nwant:\n%s", b, want)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o640 && os.PathSeparator == '/' {
		t.Fatalf("mode: %v", fi.Mode())
	}
	if moved, err := MigrateFile(p); err != nil || moved {
		t.Fatalf("again: %v %v", moved, err)
	}
	if moved, err := MigrateFile(filepath.Join(dir, "none.toml")); err != nil || moved {
		t.Fatalf("missing: %v %v", moved, err)
	}

	// Set moves the old section first: the key lands in it, the others stay.
	if err := os.WriteFile(p, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Set(p, "workspace", "icons", Str("nerd")); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(p)
	b, _ = os.ReadFile(p)
	if err != nil || cfg.Workspace.SidebarWidth != 50 || cfg.Workspace.Icons != "nerd" || strings.Count(string(b), "[workspace]") != 1 || strings.Contains(string(b), "["+oldName+"]") {
		t.Fatalf("set on an old file:\n%s", b)
	}
}

// TestMigrateEditorComment (D151): the pre-D138 comment above `editor`,
// which said "" means micro, becomes the template's, in the file's own line
// ends; the value and the other lines stay; once.
func TestMigrateEditorComment(t *testing.T) {
	if !strings.Contains(Template, editorComment) {
		t.Fatal("the template's comment above editor is not editorComment")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	for _, nl := range []string{"\n", "\r\n"} {
		old := strings.ReplaceAll("locale = \"\"\n\n"+oldEditorComment+"editor = \"vim\"\n", "\n", nl)
		if err := os.WriteFile(p, []byte(old), 0o600); err != nil {
			t.Fatal(err)
		}
		if moved, err := MigrateFile(p); err != nil || !moved {
			t.Fatalf("moved %v: %v", moved, err)
		}
		b, _ := os.ReadFile(p)
		if want := strings.ReplaceAll("locale = \"\"\n\n"+editorComment+"editor = \"vim\"\n", "\n", nl); string(b) != want {
			t.Fatalf("%q:\n%q\nwant\n%q", nl, b, want)
		}
		if moved, _ := MigrateFile(p); moved {
			t.Fatal("again")
		}
	}
}
