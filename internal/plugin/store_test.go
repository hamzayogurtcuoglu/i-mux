package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// testStore is a store in a temp home on linux, with python3 on PATH.
func testStore(t *testing.T) *Store {
	t.Helper()
	i18n.SetLocale("en")
	return &Store{
		Home:    filepath.Join(t.TempDir(), ".imux"),
		Version: "v0.104.0",
		System:  "linux",
		LookPath: func(p string) (string, error) {
			if p == "python3" {
				return "/usr/bin/python3", nil
			}
			return "", errors.New("not found")
		},
		Now: func() time.Time { return time.Unix(1_800_000_000, 0) },
	}
}

// pluginDir writes a plugin folder with manifest text.
func pluginDir(t *testing.T, text string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "src")
	testutil.WriteFile(t, filepath.Join(dir, ManifestFile), []byte(text))
	return dir
}

// TestLinkAndList (D191): a linked plugin is used in place, listed with its
// manifest, and runs; plugins.json records it.
func TestLinkAndList(t *testing.T) {
	s := testStore(t)
	dir := pluginDir(t, goodManifest)
	p, err := s.Link(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "reviewr" || p.Linked != dir || p.Dir != dir || p.Manifest == nil || !p.Runs() || p.From() != dir {
		t.Fatalf("linked %+v (problem %v)", p, p.Problem)
	}
	ps, err := s.List()
	if err != nil || len(ps) != 1 || ps[0].ID != "reviewr" || !ps[0].Runs() {
		t.Fatalf("List: %v %+v", err, ps)
	}
	b, err := os.ReadFile(filepath.Join(s.Home, "plugins.json"))
	if err != nil || !strings.Contains(string(b), `"linked": "`+filepath.ToSlash(dir)) && !strings.Contains(string(b), `"linked":`) {
		t.Fatalf("plugins.json: %v %s", err, b)
	}
	// Linked again: the same record.
	if _, err := s.Link(dir); err != nil {
		t.Fatalf("linked twice: %v", err)
	}
	if ps, _ := s.List(); len(ps) != 1 {
		t.Fatalf("%d plugins after linking twice", len(ps))
	}
}

// TestProblems (D190): why a plugin does not run: another system, a newer
// i-mux, a program missing, a bad manifest, its folder gone.
func TestProblems(t *testing.T) {
	for _, c := range []struct {
		name, text, kind, says string
		edit                   func(s *Store)
	}{
		{"platform", strings.Replace(goodManifest, `["macos", "linux", "windows"]`, `["macos"]`, 1), ProblemPlatform, "not made for linux", nil},
		{"imux", strings.Replace(goodManifest, `"0.104.0"`, `"0.200.0"`, 1), ProblemImux, "needs i-mux 0.200.0 or newer", nil},
		{"requires", goodManifest, ProblemRequires, "needs py, which is not on PATH", func(s *Store) { s.System = "windows" }},
		{"manifest", "id = \"x\"\n", ProblemManifest, "name is missing", nil},
		{"dev build", strings.Replace(goodManifest, `"0.104.0"`, `"0.200.0"`, 1), "", "", func(s *Store) { s.Version = "dev" }},
	} {
		s := testStore(t)
		if c.edit != nil {
			c.edit(s)
		}
		dir := pluginDir(t, c.text)
		if err := s.put(Installed{ID: "reviewr", Linked: dir}); err != nil {
			t.Fatal(err)
		}
		p, ok, err := s.Get("reviewr")
		if err != nil || !ok {
			t.Fatalf("%s: Get %v %v", c.name, ok, err)
		}
		if c.kind == "" {
			if p.Problem != nil {
				t.Errorf("%s: %v, want none", c.name, p.Problem)
			}
			continue
		}
		if p.Problem == nil || p.Problem.Kind != c.kind || !strings.Contains(p.Problem.String(), c.says) || p.Runs() {
			t.Errorf("%s: %+v (%v), want %s saying %q", c.name, p.Problem, p.Problem, c.kind, c.says)
		}
	}
	// Its folder gone.
	s := testStore(t)
	if err := s.put(Installed{ID: "gone", Source: "o/r"}); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := s.Get("gone"); p.Problem == nil || p.Problem.Kind != ProblemFolder {
		t.Errorf("gone: %+v", p.Problem)
	}
}

// TestEnableAndRemove (D191): disabled, a plugin does not run; removed, an
// installed one's folder and own files go, a linked one's folder stays.
func TestEnableAndRemove(t *testing.T) {
	s := testStore(t)
	dir := pluginDir(t, goodManifest)
	if _, err := s.Link(dir); err != nil {
		t.Fatal(err)
	}
	if err := s.SetEnabled("reviewr", false); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := s.Get("reviewr"); p.Runs() || !p.Disabled {
		t.Fatalf("disabled: %+v", p)
	}
	if err := s.SetEnabled("reviewr", true); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := s.Get("reviewr"); !p.Runs() {
		t.Fatalf("enabled again: %+v", p)
	}
	testutil.WriteFile(t, filepath.Join(s.DataDir("reviewr"), "state"), []byte("x"))
	if err := s.Remove("reviewr"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ManifestFile)); err != nil {
		t.Errorf("a linked plugin's folder went: %v", err)
	}
	if _, err := os.Stat(s.DataDir("reviewr")); !os.IsNotExist(err) {
		t.Errorf("its own files stayed: %v", err)
	}
	// An installed one: its folder goes too.
	testutil.WriteFile(t, filepath.Join(s.Dir("other"), ManifestFile), []byte(strings.Replace(goodManifest, `"reviewr"`, `"other"`, 1)))
	if err := s.put(Installed{ID: "other", Source: "o/r"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("other"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Dir("other")); !os.IsNotExist(err) {
		t.Errorf("an installed plugin's folder stayed: %v", err)
	}
	if ps, _ := s.List(); len(ps) != 0 {
		t.Errorf("left: %+v", ps)
	}
	if err := s.Remove("nothing"); err == nil || s.SetEnabled("nothing", true) == nil {
		t.Error("a plugin not installed: no error")
	}
}

// TestLinkRefusesAnother: a link does not replace a plugin of the same id
// installed from elsewhere.
func TestLinkRefusesAnother(t *testing.T) {
	s := testStore(t)
	testutil.WriteFile(t, filepath.Join(s.Dir("reviewr"), ManifestFile), []byte(goodManifest))
	if err := s.put(Installed{ID: "reviewr", Source: "someone/reviewr"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Link(pluginDir(t, goodManifest)); err == nil || !strings.Contains(err.Error(), "someone/reviewr") {
		t.Fatalf("Link: %v", err)
	}
}
