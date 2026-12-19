//go:build !windows

package paths

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestPrivateUnderUserUmask (D215): under a user's usual umask 022, the
// folders and files i-mux keeps are still private by their own modes, and a
// loose ~/.imux is tightened at start without anything else changing.
func TestPrivateUnderUserUmask(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
	t.Setenv("IMUX_HOME", filepath.Join(t.TempDir(), "home"))

	TightenHome() // no ~/.imux yet: nothing is made
	if _, err := os.Stat(Home()); !os.IsNotExist(err) {
		t.Fatalf("TightenHome made %s: %v", Home(), err)
	}
	if err := WriteFile(filepath.Join(Handoffs(), "h.md"), []byte("secret")); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{Home(): DirMode, Handoffs(): DirMode, filepath.Join(Handoffs(), "h.md"): FileMode} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != want {
			t.Errorf("%s mode %v, want %v", p, fi.Mode().Perm(), want)
		}
	}

	if err := os.Chmod(Home(), 0o755); err != nil {
		t.Fatal(err)
	}
	TightenHome()
	if fi, _ := os.Stat(Home()); fi.Mode().Perm() != DirMode {
		t.Errorf("a loose home stays %v", fi.Mode().Perm())
	}
	if got := syscall.Umask(0o022); got != 0o022 {
		t.Errorf("the umask changed to %o", got)
	}
}
