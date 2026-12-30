package gitops

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestCountsAsWholeTree (T223.2, D249): Source Control's lines, asked for the
// changed files only, are those of the whole tree's git diff, from a
// subfolder too.
func TestCountsAsWholeTree(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, _, err := gitOut(context.Background(), dir, false, []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_SYSTEM=" + os.DevNull},
			append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "core.autocrlf=false"}, args...)...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	put := func(name, text string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names := []string{"a.txt", "sub/b c.txt", "[ab].txt", "ğ.txt", ":x.txt", "clean.txt"}
	if os.PathSeparator == '\\' {
		names[4] = "x.txt" // no colon in a name there
	}
	git("init", "-q", "-b", "main")
	for _, n := range names {
		put(n, "1\n2\n"+n+"\n")
	}
	git("add", "-A")
	git("commit", "-q", "-m", "x")
	for i, n := range names[:5] {
		put(n, "1\n2\n"+n+"\n"+strings.Repeat("new\n", i+1))
	}
	git("add", "a.txt")
	put("a.txt", "1\n")
	put("untracked.txt", "1\n")
	staged, work := ParseNumstat(git("diff", "--cached", "--numstat", "-z")), ParseNumstat(git("diff", "--numstat", "-z"))
	if len(staged) != 1 || len(work) != 5 {
		t.Fatalf("%v %v", staged, work)
	}
	for _, from := range []string{dir, filepath.Join(dir, "sub")} {
		st, err := Read(context.Background(), from)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][2]int{}
		for _, c := range st.Changes {
			if !c.Untracked {
				got[c.Path] = [2]int{c.Added, c.Removed}
			}
		}
		if !reflect.DeepEqual(got, work) || len(st.Staged) != 1 || st.Staged[0].Added != staged["a.txt"][0] {
			t.Errorf("from %s: %v staged %v, want %v %v", from, got, st.Staged, work, staged)
		}
	}
}

// TestCountArgs (T223.2, D249): only untracked files ask nothing; a rename in
// the work tree, or more names than a command line takes, asks for all.
func TestCountArgs(t *testing.T) {
	whole := []string{"diff", "--numstat", "-z"}
	long := make([]Change, 200)
	for i := range long {
		long[i] = Change{Status: "M", Path: strings.Repeat("d/", 50) + "f"}
	}
	for name, tt := range map[string]struct {
		cs   []Change
		want []string
	}{
		"none":      {nil, nil},
		"untracked": {[]Change{{Status: "?", Path: "a", Untracked: true}}, nil},
		"one":       {[]Change{{Status: "M", Path: "a b"}, {Status: "?", Path: "c", Untracked: true}}, append(whole[:3:3], "--", ":(top,literal)a b")},
		"a rename":  {[]Change{{Status: "M", Path: "a"}, {Status: "R", Path: "b"}}, whole},
		"many":      {long, whole},
	} {
		if got, ok := countArgs(tt.cs); ok != (tt.want != nil) || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v %v", name, got, ok)
		}
	}
}
