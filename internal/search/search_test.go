package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

func tree(t *testing.T) string {
	dir := t.TempDir()
	w := func(p, s string) {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w("a.go", "package a\nfunc Foo() {}\n// foo bar\n")
	w("sub/b.txt", "nothing\nFOO upper\n")
	w("node_modules/x.js", "foo\n")
	w(".hidden/h.txt", "foo\n")
	w("bin.dat", "foo\x00bar")
	return dir
}

// find is the matches of query with o in dir's files, as "path:line:col"
// (col from 0), and whether the search was cut.
func find(t *testing.T, dir, query string, o Options, limit int) (string, bool) {
	t.Helper()
	m, err := Compile(query, o)
	if err != nil {
		t.Fatalf("%q: %v", query, err)
	}
	ms, cut := m.Find(context.Background(), dir, Files(context.Background(), dir, false), limit)
	var s []string
	for _, mt := range ms {
		s = append(s, mt.Path+":"+strconv.Itoa(mt.Line)+":"+strconv.Itoa(mt.Col))
	}
	return strings.Join(s, " "), cut
}

// TestFind (D140): case-insensitive unless Match Case, whole words, regular
// expressions on one line, every match of a line its own result, binary
// files skipped, a BOM and CRLF ends left out of the lines; the limit cuts
// the results in order.
func TestFind(t *testing.T) {
	dir := tree(t)
	testutil.WriteFile(t, filepath.Join(dir, "w.txt"), []byte("\xEF\xBB\xBFfoo foobar Foo\r\nx_foo foo\r\n"))
	files := Files(context.Background(), dir, false) // no git: a walk
	if strings.Join(files, ",") != "a.go,bin.dat,sub/b.txt,w.txt" {
		t.Fatalf("files %v", files)
	}
	for _, c := range []struct {
		query string
		o     Options
		want  string
	}{
		{"foo", Options{}, "a.go:2:5 a.go:3:3 sub/b.txt:2:0 w.txt:1:0 w.txt:1:4 w.txt:1:11 w.txt:2:2 w.txt:2:6"},
		{"foo", Options{Case: true}, "a.go:3:3 w.txt:1:0 w.txt:1:4 w.txt:2:2 w.txt:2:6"},
		{"foo", Options{Word: true}, "a.go:2:5 a.go:3:3 sub/b.txt:2:0 w.txt:1:0 w.txt:1:11 w.txt:2:6"},
		{`f\w+r`, Options{Regex: true}, "w.txt:1:4"},
		{`^foo`, Options{Regex: true, Case: true}, "w.txt:1:0"},
		{`foo$`, Options{Regex: true}, "w.txt:1:11 w.txt:2:6"}, // the lines without their \r
		{"x*", Options{Regex: true}, "w.txt:2:0"},              // empty matches are none
		{"needle", Options{}, ""},
	} {
		if got, _ := find(t, dir, c.query, c.o, MaxMatches); got != c.want {
			t.Errorf("%q %+v:\n got %s\nwant %s", c.query, c.o, got, c.want)
		}
	}
	m, _ := Compile("foo", Options{})
	ms, _ := m.Find(context.Background(), dir, []string{"w.txt"}, MaxMatches)
	if ms[0].Text != "foo foobar Foo" || ms[0].Len != 3 {
		t.Errorf("the first line: %+v", ms[0])
	}
	if got, cut := find(t, dir, "foo", Options{}, 3); got != "a.go:2:5 a.go:3:3 sub/b.txt:2:0" || !cut {
		t.Errorf("cut at 3: %s %v", got, cut)
	}
	if _, err := Compile("(", Options{Regex: true}); err == nil {
		t.Error("an invalid expression compiled")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ms, _ := m.Find(ctx, dir, files, MaxMatches); len(ms) != 0 {
		t.Errorf("a cancelled search found %d", len(ms))
	}
}

// TestFindInOrder: many files read at a time give their results in the
// files' order, and the limit keeps the first ones.
func TestFindInOrder(t *testing.T) {
	dir := t.TempDir()
	var files []string
	for i := range 300 {
		name := fmt.Sprintf("f%03d.txt", i)
		files = append(files, name)
		testutil.WriteFile(t, filepath.Join(dir, name), []byte(strings.Repeat("hit\n", i%4)))
	}
	m, _ := Compile("hit", Options{})
	all, cut := m.Find(context.Background(), dir, files, MaxMatches)
	if len(all) != 450 || cut {
		t.Fatalf("%d matches, cut %v", len(all), cut)
	}
	for i := 1; i < len(all); i++ {
		a, b := all[i-1], all[i]
		if a.Path > b.Path || a.Path == b.Path && a.Line >= b.Line {
			t.Fatalf("out of order at %d: %+v then %+v", i, a, b)
		}
	}
	for range 20 {
		some, cut := m.Find(context.Background(), dir, files, 100)
		if len(some) != 100 || !cut || some[99] != all[99] {
			t.Fatalf("the first 100: %d, cut %v, last %+v want %+v", len(some), cut, some[len(some)-1], all[99])
		}
	}
}

// TestGlobs (D140): files to include and exclude as VS Code's: a name
// anywhere, ./ at the project's folder, a folder with what is in it, * ? **
// {a,b} [ab] [!ab], without case, commas between patterns; exclude wins.
func TestGlobs(t *testing.T) {
	paths := []string{"src/a.go", "src/b_test.go", "x/src/c.go", "docs/README.md", "a.go", "Makefile", "lib/v1/x.ts", "lib/v2/y.TS"}
	for _, c := range []struct {
		include, exclude string
		want             string
	}{
		{"", "", "src/a.go src/b_test.go x/src/c.go docs/README.md a.go Makefile lib/v1/x.ts lib/v2/y.TS"},
		{"src", "", "src/a.go src/b_test.go x/src/c.go"},
		{"./src", "", "src/a.go src/b_test.go"},
		{"./src/", "", "src/a.go src/b_test.go"},
		{"*.go", "", "src/a.go src/b_test.go x/src/c.go a.go"},
		{"*.go", "*_test.go", "src/a.go x/src/c.go a.go"},
		{"src/*.go", "", "src/a.go src/b_test.go x/src/c.go"},
		{"./*.go", "", "a.go"},
		{"**/v?/*.ts", "", "lib/v1/x.ts lib/v2/y.TS"},
		{"*.{md,ts}", "", "docs/README.md lib/v1/x.ts lib/v2/y.TS"},
		{"[ab].go, makefile", "", "src/a.go a.go Makefile"},
		{"./[!s]*", "lib", "x/src/c.go docs/README.md a.go Makefile"},
		{"", "src, docs", "a.go Makefile lib/v1/x.ts lib/v2/y.TS"},
		{"./", "", "src/a.go src/b_test.go x/src/c.go docs/README.md a.go Makefile lib/v1/x.ts lib/v2/y.TS"},
	} {
		m, err := Compile("x", Options{Include: c.include, Exclude: c.exclude})
		if err != nil {
			t.Fatalf("%q %q: %v", c.include, c.exclude, err)
		}
		var got []string
		for _, p := range paths {
			if m.Wants(p) {
				got = append(got, p)
			}
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("include %q exclude %q:\n got %s\nwant %s", c.include, c.exclude, strings.Join(got, " "), c.want)
		}
	}
	var ge *GlobError
	if _, err := Compile("x", Options{Include: "[z-a].go"}); !errors.As(err, &ge) {
		t.Errorf("a bad glob: %v", err)
	}
	// Names that are not ASCII, and a folder's path as Find in Folder puts
	// it ([slug] and a comma as they are).
	for _, c := range []struct {
		include  string
		yes, not []string
	}{
		{"./Masaüstü", []string{"Masaüstü/a.txt"}, []string{"Masaustu/a.txt"}},
		{"*.şablon, dökü*", []string{"x/a.şablon", "dökümanlar/b.md"}, []string{"a.sablon"}},
		{"./" + EscapeGlob("app/[slug]"), []string{"app/[slug]/page.tsx"}, []string{"app/s/page.tsx"}},
		{"./" + EscapeGlob("docs,v2/{a}*?"), []string{"docs,v2/{a}*?/x.md"}, []string{"x/v2/c.md", "docs/a.md"}},
	} {
		m, err := Compile("x", Options{Include: c.include})
		if err != nil {
			t.Fatalf("%q: %v", c.include, err)
		}
		for _, p := range c.yes {
			if !m.Wants(p) {
				t.Errorf("%q does not take %s", c.include, p)
			}
		}
		for _, p := range c.not {
			if m.Wants(p) {
				t.Errorf("%q takes %s", c.include, p)
			}
		}
	}
}

// TestFindLongLine: a minified file's one long line is searched in time
// linear in its length, up to the limit.
func TestFindLongLine(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(dir, "min.js"), []byte(strings.Repeat("function render(e){return e}", 36000)))
	m, _ := Compile("e", Options{})
	start := time.Now()
	ms, cut := m.Find(context.Background(), dir, []string{"min.js"}, MaxMatches)
	if len(ms) != MaxMatches || !cut || ms[1].Col <= ms[0].Col {
		t.Fatalf("%d matches, cut %v", len(ms), cut)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("a 1 MB line took %v", d)
	}
	last := ms[len(ms)-1]
	if string([]rune(last.Text)[last.Col:last.Col+last.Len]) != "e" {
		t.Errorf("the last match's column: %d", last.Col)
	}
}

// TestTemplate: VS Code's $1, $&, $$ and $<name> as Go expands them.
func TestTemplate(t *testing.T) {
	for _, c := range []struct {
		in     string
		groups int
		want   string
	}{
		{"$1px", 1, "${1}px"},
		{"$12", 1, "${1}2"},
		{"$12", 12, "${12}"},
		{"<$&>", 0, "<${0}>"},
		{"$$1", 1, "$$1"},
		{"$<n>-", 1, "${n}-"},
		{"cost $", 0, "cost $$"},
		{"$x", 0, "$$x"},
	} {
		if got := Template(c.in, c.groups); got != c.want {
			t.Errorf("Template(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Unescape(`a\nb\tc\\n`); got != "a\nb\tc\\n" {
		t.Errorf("Unescape: %q", got)
	}
}

// TestReplace (D140): the matches given are replaced against the file as
// it is now (a changed line is skipped), with $1 and a new line in the
// file's own ends; the BOM and CRLF stay; a link's file is written; one
// with nothing to do is not written.
func TestReplace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.css")
	testutil.WriteFile(t, p, []byte("\xEF\xBB\xBFa { width: 10; }\r\nb { height: 20; }\r\nc { top: 3; }\r\n"))
	m, _ := Compile(`(\d+);`, Options{Regex: true})
	all, _ := m.Find(context.Background(), dir, []string{"c.css"}, MaxMatches)
	if len(all) != 3 {
		t.Fatalf("found %+v", all)
	}
	// Line 3 changes after the search: its match is skipped.
	testutil.WriteFile(t, p, []byte("\xEF\xBB\xBFa { width: 10; }\r\nb { height: 20; }\r\nc { top: 4; }\r\n"))
	done, skipped, err := m.Replace(dir, "c.css", []Match{all[0], all[2]}, `$1px;`)
	if err != nil || done != 1 || skipped != 1 {
		t.Fatalf("replaced %d, skipped %d: %v", done, skipped, err)
	}
	if got, _ := os.ReadFile(p); string(got) != "\xEF\xBB\xBFa { width: 10px; }\r\nb { height: 20; }\r\nc { top: 4; }\r\n" {
		t.Errorf("file: %q", got)
	}
	// A new line in the replacement gets CRLF; a literal query takes $ as it is.
	lit, _ := Compile("height", Options{})
	hs, _ := lit.Find(context.Background(), dir, []string{"c.css"}, MaxMatches)
	if done, _, _ := lit.Replace(dir, "c.css", hs, "$1"); done != 1 {
		t.Fatalf("literal: %d", done)
	}
	nl, _ := Compile(`\{ `, Options{Regex: true})
	ns, _ := nl.Find(context.Background(), dir, []string{"c.css"}, MaxMatches)
	if done, _, _ := nl.Replace(dir, "c.css", ns[:1], `{\n  `); done != 1 {
		t.Fatal("a new line")
	}
	if got, _ := os.ReadFile(p); string(got) != "\xEF\xBB\xBFa {\r\n  width: 10px; }\r\nb { $1: 20; }\r\nc { top: 4; }\r\n" {
		t.Errorf("file: %q", got)
	}
	// Nothing left to replace: the file is not written.
	before, _ := os.Stat(p)
	if done, skipped, _ := m.Replace(dir, "c.css", all[:1], "x"); done != 0 || skipped != 1 {
		t.Errorf("stale: %d %d", done, skipped)
	}
	if after, _ := os.Stat(p); !after.ModTime().Equal(before.ModTime()) {
		t.Error("written with nothing replaced")
	}
	// Through a link: its file is written, the link stays.
	testutil.SkipOnWindows(t, "symbolic links need a privilege on Windows")
	testutil.WriteFile(t, filepath.Join(dir, "real.txt"), []byte("one two\n"))
	if err := os.Symlink("real.txt", filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	w, _ := Compile("two", Options{})
	ws, _ := w.Find(context.Background(), dir, []string{"link.txt"}, MaxMatches)
	if done, _, err := w.Replace(dir, "link.txt", ws, "2"); done != 1 || err != nil {
		t.Fatalf("link: %d %v", done, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "real.txt")); string(got) != "one 2\n" {
		t.Errorf("the link's file: %q", got)
	}
	if fi, err := os.Lstat(filepath.Join(dir, "link.txt")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
}

// TestFilesHidden (T68.1): search and Go to File find what they found
// before with hidden files not shown (git's list, dot files included; the
// walk's hidden files, not its hidden folders) and look into hidden folders
// outside git while they are shown; .git, the system's files and (outside
// git) the skip list never; in a repository git's list keeps what the
// project tracks in a skip-list folder.
func TestFilesHidden(t *testing.T) {
	testutil.Isolate(t) // no global gitignore
	ctx := context.Background()
	dir := t.TempDir()
	for _, p := range []string{
		"a.go", ".env", ".github/workflows/ci.yml", ".DS_Store", "CVS/Entries", "Thumbs.db",
		"vendor/v.go", ".gitignore", "ignored.log", "sub/.hidden.txt",
	} {
		testutil.WriteFile(t, filepath.Join(dir, p), []byte(p+"\n"))
	}
	testutil.WriteFile(t, filepath.Join(dir, ".gitignore"), []byte("*.log\n"))
	join := func(show bool) string { return strings.Join(Files(ctx, dir, show), ",") }
	// No git: a walk.
	if got := join(false); got != ".env,.gitignore,a.go,ignored.log,sub/.hidden.txt" {
		t.Errorf("walk: %s", got)
	}
	if got := join(true); got != ".env,.github/workflows/ci.yml,.gitignore,a.go,ignored.log,sub/.hidden.txt" {
		t.Errorf("walk, hidden files shown: %s", got)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "a.go", ".github", "vendor"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if got := join(false); got != ".env,.github/workflows/ci.yml,.gitignore,a.go,sub/.hidden.txt,vendor/v.go" {
		t.Errorf("git: %s", got)
	}
	if got := join(true); got != ".env,.github/workflows/ci.yml,.gitignore,a.go,sub/.hidden.txt,vendor/v.go" {
		t.Errorf("git, hidden files shown: %s", got)
	}
}
