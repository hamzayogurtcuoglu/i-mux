package paths

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

func TestHomeOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("IMUX_HOME", filepath.Join(dir, "x"))
	if got := Home(); got != filepath.Join(dir, "x") {
		t.Fatalf("Home() = %q", got)
	}
	t.Setenv("IMUX_HOME", "")
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir) // the home on Windows
	if got := Home(); got != filepath.Join(dir, ".imux") {
		t.Fatalf("Home() = %q", got)
	}
}

func TestModes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("IMUX_HOME", filepath.Join(dir, "home"))
	if err := Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{Home(), Handoffs(), Launch()} {
		fi, err := os.Stat(d)
		if err != nil {
			t.Fatal(err)
		}
		if testutil.ModesApply && fi.Mode().Perm() != DirMode {
			t.Errorf("%s mode %v, want %v", d, fi.Mode().Perm(), DirMode)
		}
	}
	if err := WriteFile(State(), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(State())
	if err != nil {
		t.Fatal(err)
	}
	if testutil.ModesApply && fi.Mode().Perm() != FileMode {
		t.Errorf("file mode %v, want %v", fi.Mode().Perm(), FileMode)
	}
}

func TestEnsureTightensPermissiveDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "loose")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDir(dir); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(dir)
	if testutil.ModesApply && fi.Mode().Perm() != DirMode {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}

func TestShorten(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX path fixtures (/home/test)")
	t.Setenv("HOME", "/home/test")
	if got := Shorten("/home/test/proj"); got != "~/proj" {
		t.Fatalf("got %q", got)
	}
	if got := Shorten("/home/testing"); got != "/home/testing" {
		t.Fatalf("got %q", got)
	}
}

// TestWriteScratch (T223.4, D249): what is not forced to the disk is still
// replaced whole, for the user only, and leaves no temporary file.
func TestWriteScratch(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "a.json")
	for _, text := range []string{"a longer first text", "second"} {
		if err := WriteScratch(p, []byte(text)); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(p); err != nil || string(b) != text {
			t.Fatalf("%q %v", b, err)
		}
	}
	if fi, err := os.Stat(p); err != nil || sysx.PermBits && fi.Mode().Perm() != FileMode {
		t.Fatalf("%v %v", fi, err)
	}
	if es, err := os.ReadDir(filepath.Dir(p)); err != nil || len(es) != 1 {
		t.Fatalf("%v %v", es, err)
	}
}
