package plugin

import (
	"bytes"
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin/plugintest"
)

func TestParseSource(t *testing.T) {
	for in, want := range map[string]Source{
		"acme/tools":                         {Owner: "acme", Repo: "tools"},
		"acme/tools/plugins/x":               {Owner: "acme", Repo: "tools", Sub: "plugins/x"},
		" acme/tools/ ":                      {Owner: "acme", Repo: "tools"},
		"https://github.com/acme/tools":      {Owner: "acme", Repo: "tools"},
		"https://github.com/acme/tools.git":  {Owner: "acme", Repo: "tools"},
		"github.com/acme/tools":              {Owner: "acme", Repo: "tools"},
		"https://www.github.com/acme/tools/": {Owner: "acme", Repo: "tools"},
		"https://github.com/acme/tools/tree/v1/plugins/x": {
			Owner: "acme", Repo: "tools", Sub: "plugins/x", Ref: "v1",
		},
		"https://github.com/acme/tools/blob/main/plugins/x/imux-plugin.toml": {
			Owner: "acme", Repo: "tools", Sub: "plugins/x", Ref: "main",
		},
		"https://github.com/acme/tools?tab=readme": {Owner: "acme", Repo: "tools"},
	} {
		got, err := ParseSource(in)
		if err != nil || got != want {
			t.Errorf("ParseSource(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", "acme", "acme/", "/tools", "acme/../x", "acme/tools/../x", "acme/tools/a//b",
		"https://gitlab.com/acme/tools", "https://github.com/acme/tools/issues", "ac me/tools",
		`acme/tools/a\b`, "acme/tools/c:", "https://github.com/acme/tools/tree/../x",
	} {
		if got, err := ParseSource(in); err == nil {
			t.Errorf("ParseSource(%q) = %+v, want an error", in, got)
		}
	}
	if s := (Source{Owner: "a", Repo: "b", Sub: "c/d"}).String(); s != "a/b/c/d" {
		t.Errorf("String = %q", s)
	}
}

const ghManifest = `id = "hello"
name = "Hello"
version = "%s"
requires = ["python3"]

[[command]]
id = "hi"
title = "Say hi"
run = ["sh", "hi.sh"]
`

func manifest(version string) string { return strings.Replace(ghManifest, "%s", version, 1) }

// useGitHub points the store at a fake GitHub.
func useGitHub(t *testing.T) (*plugintest.GitHub, *Store) {
	t.Helper()
	g := plugintest.New(t)
	prev := GitHub
	GitHub = g.URL
	t.Cleanup(func() { GitHub = prev })
	t.Setenv("IMUX_PLUGIN_GITHUB", "")
	return g, testStore(t)
}

func TestInstallFromGitHub(t *testing.T) {
	g, s := useGitHub(t)
	commit := g.Push("acme", "hello", "main", map[string]plugintest.File{
		"imux-plugin.toml": {Body: manifest("1.0.0")},
		"hi.sh":            {Body: "echo hi\n", Mode: 0o755},
		"lib/x.txt":        {Body: "x"},
	})
	src, _ := ParseSource("acme/hello")
	st, err := s.Fetch(context.Background(), src, "")
	if err != nil {
		t.Fatal(err)
	}
	if st.Commit != commit || st.Manifest.ID != "hello" || st.Ref != "" || st.Problem != nil {
		t.Fatalf("staged %+v (%v)", st, st.Problem)
	}
	if !strings.HasPrefix(st.Dir, filepath.Join(s.Home, "plugins")+string(filepath.Separator)) {
		t.Errorf("staged in %s, want beside the installed plugins", st.Dir)
	}
	if ps, _ := s.List(); len(ps) != 0 {
		t.Fatalf("listed before Install: %+v", ps)
	}
	p, err := s.Install(st)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "acme/hello" || p.Commit != commit || p.Dir != s.Dir("hello") || !p.Runs() {
		t.Fatalf("installed %+v (%v)", p, p.Problem)
	}
	b, err := os.ReadFile(filepath.Join(p.Dir, "lib", "x.txt"))
	if err != nil || string(b) != "x" {
		t.Errorf("lib/x.txt = %q, %v", b, err)
	}
	if fi, err := os.Stat(filepath.Join(p.Dir, "hi.sh")); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("hi.sh lost its mode: %v", fi.Mode())
	}
	assertNoLeftovers(t, s)
}

// assertNoLeftovers checks nothing but installed plugins is in plugins/.
func assertNoLeftovers(t *testing.T, s *Store) {
	t.Helper()
	ents, _ := os.ReadDir(filepath.Join(s.Home, "plugins"))
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("left in plugins/: %s", e.Name())
		}
	}
}

func TestInstallSubfolderAndRef(t *testing.T) {
	g, s := useGitHub(t)
	g.Push("acme", "tools", "main", map[string]plugintest.File{"README.md": {Body: "old"}})
	commit := g.Push("acme", "tools", "dev", map[string]plugintest.File{
		"README.md":                       {Body: "tools"},
		"plugins/hello/imux-plugin.toml":  {Body: manifest("2.0.0")},
		"plugins/hello/hi.sh":             {Body: "echo hi"},
		"plugins/hello-other/x":           {Body: "not this one"},
		"plugins/other/imux-plugin.toml":  {Body: "id = \"other\""},
		"plugins/other/link-outside-ours": {Link: "/etc/passwd"},
	})
	g.Tag("acme", "tools", "v2", commit)
	src, _ := ParseSource("https://github.com/acme/tools/tree/v2/plugins/hello")
	st, err := s.Fetch(context.Background(), src, "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Install(st)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "acme/tools/plugins/hello" || p.Ref != "v2" || p.Commit != commit {
		t.Fatalf("installed %+v", p.Installed)
	}
	ents, _ := os.ReadDir(p.Dir)
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "hi.sh imux-plugin.toml" {
		t.Errorf("installed files %v, want only the subfolder's", names)
	}
	// A subfolder without a manifest says so.
	src, _ = ParseSource("acme/tools/plugins/missing")
	if _, err := s.Fetch(context.Background(), src, "dev"); err == nil || !strings.Contains(err.Error(), "plugins/missing") {
		t.Errorf("a folder without a manifest: %v", err)
	}
	assertNoLeftovers(t, s)
}

func TestFetchErrors(t *testing.T) {
	g, s := useGitHub(t)
	g.Push("acme", "hello", "main", map[string]plugintest.File{"imux-plugin.toml": {Body: manifest("1.0.0")}})
	ctx := context.Background()
	for _, c := range []struct {
		src, ref, want string
	}{
		{"acme/nothing", "", "no GitHub repository acme/nothing"},
		{"acme/hello", "nope", `no branch, tag or commit "nope"`},
		{"acme/hello", "-x", "not a branch, tag or commit"},
	} {
		src, _ := ParseSource(c.src)
		if _, err := s.Fetch(ctx, src, c.ref); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Fetch(%s, %q) = %v, want %q", c.src, c.ref, err, c.want)
		}
	}
	g.Limited = true
	src, _ := ParseSource("acme/hello")
	_, err := s.Fetch(ctx, src, "")
	var le *LimitError
	if !errors.As(err, &le) || le.Until.Year() != 2100 {
		t.Errorf("a limited GitHub: %v", err)
	}
	assertNoLeftovers(t, s)
}

func TestArchiveLimits(t *testing.T) {
	g, s := useGitHub(t)
	ok := map[string]plugintest.File{"imux-plugin.toml": {Body: manifest("1.0.0")}}
	many := map[string]plugintest.File{"imux-plugin.toml": {Body: manifest("1.0.0")}}
	for i := range MaxFiles {
		many[filepath.ToSlash(filepath.Join("f", string(rune('a'+i%26)), strings.Repeat("x", 1+i/26)))] = plugintest.File{}
	}
	noise := make([]byte, MaxArchive+1)
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // test data
	for i := range noise {
		noise[i] = byte(r.Uint32())
	}
	for name, files := range map[string]map[string]plugintest.File{
		"a link":                    {"imux-plugin.toml": {Body: manifest("1.0.0")}, "lib": {Link: "../../.."}},
		"a path out of its folder":  {"imux-plugin.toml": {Body: manifest("1.0.0")}, "../evil": {Body: "x"}},
		"a path out of its folder ": {"imux-plugin.toml": {Body: manifest("1.0.0")}, "/abs": {Body: "x"}},
		"more than 5000 files":      many,
		"larger than 20 MB":         {"imux-plugin.toml": {Body: manifest("1.0.0")}, "big": {Body: string(noise)}},
		"gzip: invalid header":      nil,
		"unexpected EOF":            ok,
	} {
		commit := g.Push("acme", "x", "main", files)
		switch name {
		case "gzip: invalid header":
			g.SetArchive("acme", "x", commit, []byte("not an archive"))
		case "unexpected EOF":
			b := plugintest.Tarball("acme-x-1", ok)
			g.SetArchive("acme", "x", commit, b[:len(b)/2])
		}
		src, _ := ParseSource("acme/x")
		_, err := s.Fetch(context.Background(), src, "")
		if err == nil || !strings.Contains(err.Error(), strings.TrimSpace(name)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	assertNoLeftovers(t, s)
}

func TestUpdate(t *testing.T) {
	g, s := useGitHub(t)
	ctx := context.Background()
	v1 := g.Push("acme", "hello", "main", map[string]plugintest.File{
		"imux-plugin.toml": {Body: manifest("1.0.0")}, "hi.sh": {Body: "v1"},
	})
	src, _ := ParseSource("acme/hello")
	st, err := s.Fetch(ctx, src, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Install(st); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.DataDir("hello"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.DataDir("hello"), "state"), []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.SetEnabled("hello", false); err != nil {
		t.Fatal(err)
	}
	// Up to date: nothing downloaded.
	if st, err := s.FetchUpdate(ctx, "hello"); st != nil || err != nil {
		t.Fatalf("up to date: %+v, %v", st, err)
	}
	if n := g.Asked("/repos/acme/hello/tarball/"); n != 1 {
		t.Errorf("%d archives downloaded, want 1", n)
	}
	// A broken download leaves v1 as it was.
	v2 := g.Push("acme", "hello", "main", map[string]plugintest.File{
		"imux-plugin.toml": {Body: manifest("2.0.0")}, "hi.sh": {Body: "v2"},
	})
	good := plugintest.Tarball("acme-hello-2", map[string]plugintest.File{
		"imux-plugin.toml": {Body: manifest("2.0.0")}, "hi.sh": {Body: "v2"},
	})
	g.SetArchive("acme", "hello", v2, good[:len(good)-30])
	if _, err := s.FetchUpdate(ctx, "hello"); err == nil {
		t.Fatal("a broken archive was taken")
	}
	assertFile(t, filepath.Join(s.Dir("hello"), "hi.sh"), "v1")
	if p, _, _ := s.Get("hello"); p.Commit != v1 {
		t.Errorf("commit after a failed update = %s, want %s", p.Commit, v1)
	}
	// The good one updates it: the data, and its being off, are kept.
	g.SetArchive("acme", "hello", v2, good)
	st, err = s.FetchUpdate(ctx, "hello")
	if err != nil || st == nil || st.Manifest.Version != "2.0.0" {
		t.Fatalf("update: %+v, %v", st, err)
	}
	p, err := s.Install(st)
	if err != nil {
		t.Fatal(err)
	}
	if p.Commit != v2 || !p.Disabled || p.Manifest.Version != "2.0.0" {
		t.Errorf("updated %+v", p.Installed)
	}
	assertFile(t, filepath.Join(s.Dir("hello"), "hi.sh"), "v2")
	assertFile(t, filepath.Join(s.DataDir("hello"), "state"), "kept")
	assertNoLeftovers(t, s)
	// A newest commit of another id is refused.
	g.Push("acme", "hello", "main", map[string]plugintest.File{"imux-plugin.toml": {Body: strings.Replace(manifest("3.0.0"), `"hello"`, `"bye"`, 1)}})
	if _, err := s.FetchUpdate(ctx, "hello"); err == nil || !strings.Contains(err.Error(), `"bye"`) {
		t.Errorf("another id: %v", err)
	}
	assertNoLeftovers(t, s)
}

func assertFile(t *testing.T, file, want string) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(b, []byte(want)) {
		t.Errorf("%s = %q, %v; want %q", file, b, err, want)
	}
}

func TestInstallRefusesAnotherSource(t *testing.T) {
	g, s := useGitHub(t)
	ctx := context.Background()
	for _, repo := range []string{"hello", "fork"} {
		g.Push("acme", repo, "main", map[string]plugintest.File{"imux-plugin.toml": {Body: manifest("1.0.0")}})
	}
	src, _ := ParseSource("acme/hello")
	st, _ := s.Fetch(ctx, src, "")
	if _, err := s.Install(st); err != nil {
		t.Fatal(err)
	}
	// The same source again is an update: no clash.
	src, _ = ParseSource("acme/hello")
	again, _ := s.Fetch(ctx, src, "")
	if err := s.Clash(again); err != nil {
		t.Errorf("the same source clashes: %v", err)
	}
	again.Discard()
	src, _ = ParseSource("acme/fork")
	st, _ = s.Fetch(ctx, src, "")
	if err := s.Clash(st); err == nil || !strings.Contains(err.Error(), "remove it first") {
		t.Errorf("Clash of another source of the same id: %v", err)
	}
	if _, err := s.Install(st); err == nil || !strings.Contains(err.Error(), "remove it first") {
		t.Errorf("another source of the same id: %v", err)
	}
	if p, _, _ := s.Get("hello"); p.Source != "acme/hello" {
		t.Errorf("source now %s", p.Source)
	}
	// A linked plugin is not updated.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "imux-plugin.toml"), []byte(strings.Replace(manifest("1.0.0"), `"hello"`, `"mine"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Link(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FetchUpdate(ctx, "mine"); err == nil || !strings.Contains(err.Error(), "linked") {
		t.Errorf("updating a linked plugin: %v", err)
	}
	assertNoLeftovers(t, s)
}
