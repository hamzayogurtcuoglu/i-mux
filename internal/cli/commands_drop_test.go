package cli

import (
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// TestTypedPath (D144): a path dropped on a terminal is typed as it is, or
// in single quotes when a shell would read something in it (no $, no `, no
// ! expanded); a blank follows. Panes run a POSIX shell on macOS and Linux,
// PowerShell on Windows.
func TestTypedPath(t *testing.T) {
	cases := map[string]string{
		"/home/u/p/main.go":   "/home/u/p/main.go ",
		"/home/u/my notes.md": "'/home/u/my notes.md' ",
		"/a/posts.$slug.tsx":  "'/a/posts.$slug.tsx' ",
		"/a/b`c`!.txt":        "'/a/b`c`!.txt' ",
		"/a/çiçek.md":         "/a/çiçek.md ",
	}
	if sysx.POSIXShell {
		cases["/home/u/it's.txt"] = `'/home/u/it'\''s.txt' `
		cases[`/a/back\slash`] = `'/a/back\slash' `
	} else {
		cases["C:\\Users\\u\\it's.txt"] = "'C:\\Users\\u\\it''s.txt' "
		cases[`C:\Users\u\p\main.go`] = `C:\Users\u\p\main.go `
		cases[`C:\Users\u\My Docs\a.txt`] = `'C:\Users\u\My Docs\a.txt' `
	}
	for in, want := range cases {
		if got := typedPath(in); got != want {
			t.Errorf("typedPath(%q) = %q, want %q", in, got, want)
		}
	}
}
