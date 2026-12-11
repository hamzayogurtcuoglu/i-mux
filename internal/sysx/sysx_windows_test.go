//go:build windows

package sysx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A file runs on Windows when PATHEXT names its extension: file modes have
// no execute bits there.
func TestExecutableByExtension(t *testing.T) {
	t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	dir := t.TempDir()
	for name, want := range map[string]bool{"imux.exe": true, "claude.CMD": true, "notes.txt": false, "imux": false} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := Executable(fi); got != want {
			t.Errorf("Executable(%s) = %v, want %v", name, got, want)
		}
	}
}

// The shell an agent exits to is i-mux-core's choice (§9.2a): a
// default-shell that does not exist (the engine's /bin/sh) gives PowerShell with
// -NoLogo, else cmd.exe; one that exists is kept.
func TestShellArgv(t *testing.T) {
	argv := ShellArgv("/bin/sh")
	if !filepath.IsAbs(argv[0]) {
		t.Fatalf("not a path: %q", argv)
	}
	switch strings.TrimSuffix(strings.ToLower(filepath.Base(argv[0])), ".exe") {
	case "pwsh", "powershell":
		if len(argv) != 2 || argv[1] != "-NoLogo" {
			t.Fatalf("%q", argv)
		}
	case "cmd":
		if len(argv) != 2 || argv[1] != "/a" {
			t.Fatalf("%q", argv)
		}
	default:
		t.Fatalf("not a Windows shell: %q", argv)
	}
	// Always a word more than the program (T90.11): one word alone is a shell
	// command line to the engine.
	cmd := filepath.Join(systemRoot(), "System32", "cmd.exe")
	if got := ShellArgv(cmd); len(got) != 2 || got[0] != cmd || got[1] != "/a" {
		t.Fatalf("ShellArgv(cmd.exe) = %q", got)
	}
	sh := filepath.Join(t.TempDir(), "sh.exe")
	if err := os.WriteFile(sh, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ShellArgv(sh); len(got) != 2 || got[0] != sh || got[1] != "-l" {
		t.Fatalf("ShellArgv(sh.exe) = %q", got)
	}
}

// TestRenameWaitsForAReader (T159.2): a file open in another place (Go opens
// files without FILE_SHARE_DELETE) is replaced once its reader closes it,
// not refused; one held past renameFor gives the error.
func TestRenameWaitsForAReader(t *testing.T) {
	dir := t.TempDir()
	path, tmp := filepath.Join(dir, "state.json"), filepath.Join(dir, ".state.json.tmp")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err == nil || !inUse(err) {
		r.Close()
		t.Fatalf("a plain rename over an open file: %v (the test needs Windows to refuse it)", err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		r.Close()
	}()
	if err := Rename(tmp, path); err != nil {
		t.Fatalf("rename once the reader closed: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Errorf("the file has %q", b)
	}

	old := renameFor
	renameFor = 30 * time.Millisecond
	t.Cleanup(func() { renameFor = old })
	if err := os.WriteFile(tmp, []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	start := time.Now()
	if err := Rename(tmp, path); err == nil || !inUse(err) {
		t.Errorf("a file held open: %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("gave up after %v", d)
	}
}

// TestRemoveWaitsForAReader (T159.9): a file open in another place is
// removed once its reader closes it, not refused; one held past renameFor
// gives the error.
func TestRemoveWaitsForAReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relay.json")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err == nil || !inUse(err) {
		r.Close()
		t.Fatalf("a plain remove of an open file: %v (the test needs Windows to refuse it)", err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		r.Close()
	}()
	if err := Remove(path); err != nil {
		t.Fatalf("remove once the reader closed: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("still there: %v", err)
	}

	old := renameFor
	renameFor = 30 * time.Millisecond
	t.Cleanup(func() { renameFor = old })
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	start := time.Now()
	if err := Remove(path); err == nil || !inUse(err) {
		t.Errorf("a file held open: %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("gave up after %v", d)
	}
}
