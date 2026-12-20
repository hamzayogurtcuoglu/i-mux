package accounts

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/usage"
)

func write(t *testing.T, name, text string) {
	t.Helper()
	testutil.WriteFile(t, envfile.Path(name), []byte(text))
}

// TestClaudeAccounts (D217): Main, then the environments that give Claude
// another login, provider or key, by their keys alone; others are not
// accounts.
func TestClaudeAccounts(t *testing.T) {
	testutil.Isolate(t)
	i18n.SetLocale("en")
	write(t, "glm", "ANTHROPIC_BASE_URL=https://example.invalid\nANTHROPIC_AUTH_TOKEN=secret\n")
	write(t, "proxy", "HTTPS_PROXY=http://proxy.invalid\n")
	write(t, "work", "CLAUDE_CONFIG_DIR=/somewhere\n")
	got := Claude()
	var names []string
	for _, a := range got {
		names = append(names, a.Env+"="+a.Label)
	}
	if strings.Join(names, ",") != "=Main,glm=Glm,work=Work" {
		t.Fatalf("accounts %v", names)
	}
	if err := SetLabel("", "  Work \x1b[31m"); !errors.Is(err, ErrLabel) {
		t.Fatalf("a name with an escape: %v", err)
	}
	if err := SetLabel("", " Company "); err != nil {
		t.Fatal(err)
	}
	if err := SetLabel("glm", strings.Repeat("g", 40)); err != nil {
		t.Fatal(err)
	}
	if Label("") != "Company" || Label("glm") != strings.Repeat("g", MaxLabel) || Label("work") != "Work" {
		t.Fatalf("labels %q %q %q", Label(""), Label("glm"), Label("work"))
	}
	if testutil.ModesApply {
		if fi, err := os.Stat(File()); err != nil || fi.Mode().Perm() != paths.FileMode {
			t.Fatalf("accounts.json %v %v", fi, err)
		}
	}
	_ = SetLabel("", "")
	if Label("") != "Main" {
		t.Fatalf("default name back: %q", Label(""))
	}
}

// TestAdd (D217): a new login's folder links what it shares with Main's,
// only what exists, never the login; the environment points Claude at it;
// a taken name is refused and leaves nothing.
func TestAdd(t *testing.T) {
	testutil.SkipOnWindows(t, "symlinks need Developer Mode on Windows")
	h := testutil.Isolate(t)
	testutil.WriteFile(t, filepath.Join(h.Claude, "settings.json"), []byte("{}"))
	testutil.WriteFile(t, filepath.Join(h.Claude, "skills", "s", "SKILL.md"), []byte("x"))
	testutil.WriteFile(t, filepath.Join(h.Claude, ".credentials.json"), []byte("login"))
	testutil.WriteFile(t, filepath.Join(h.Claude, ".claude.json"), []byte("{}"))
	dir, err := Add("personal")
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(h.Imux, "accounts", "claude", "personal") {
		t.Fatalf("folder %s", dir)
	}
	for _, item := range []string{"projects", "settings.json", "skills"} {
		got, err := os.Readlink(filepath.Join(dir, item))
		if err != nil || got != filepath.Join(h.Claude, item) {
			t.Errorf("%s links to %q (%v)", item, got, err)
		}
	}
	for _, item := range []string{".credentials.json", ".claude.json", "CLAUDE.md", "agents"} {
		if _, err := os.Lstat(filepath.Join(dir, item)); err == nil {
			t.Errorf("%s is in the new account's folder", item)
		}
	}
	if fi, err := os.Stat(filepath.Join(h.Claude, "projects")); err != nil || !fi.IsDir() {
		t.Fatalf("Main's projects not made: %v", err)
	}
	e, err := envfile.Read("personal")
	if err != nil || e.Map()[ConfigVar] != dir || len(e.Problems) > 0 || !IsClaude(e) {
		t.Fatalf("environment %+v %v", e, err)
	}
	if testutil.ModesApply {
		if fi, _ := os.Stat(dir); fi.Mode().Perm() != paths.DirMode {
			t.Errorf("folder mode %v", fi.Mode().Perm())
		}
	}
	if _, err := Add("personal"); !errors.Is(err, ErrExists) {
		t.Fatalf("a taken name: %v", err)
	}
	if _, err := Add("Bad Name"); err == nil {
		t.Fatal("a bad name was taken")
	}
	// imux run from the account's own pane links from Main, not itself.
	t.Setenv(ConfigVar, dir)
	if MainHome() != filepath.Join(h.Home, ".claude") {
		t.Fatalf("Main's folder from an account's pane: %s", MainHome())
	}
}

// TestUseOf (D217): an account's use is its highest window that still
// holds; none without a reading.
func TestUseOf(t *testing.T) {
	testutil.Isolate(t)
	now := testutil.FrozenTime
	if u := UseOf("work", now); u.Known {
		t.Fatalf("use without a reading: %+v", u)
	}
	_ = usage.Save(paths.ClaudeUsageOf(""), &usage.Snapshot{
		At:       now,
		FiveHour: &usage.Window{UsedPercent: 90, ResetsAt: now.Add(-time.Minute)},
		Weekly:   &usage.Window{UsedPercent: 40, ResetsAt: now.Add(48 * time.Hour)},
	})
	_ = usage.Save(paths.ClaudeUsageOf("work"), &usage.Snapshot{
		At:    now,
		Spend: &usage.Spend{Window: usage.Window{UsedPercent: 112, ResetsAt: now.Add(time.Hour)}},
	})
	if u := UseOf("", now); !u.Known || u.Percent != 40 {
		t.Fatalf("Main's use %+v (a past window counted?)", u)
	}
	if u := UseOf("work", now); !u.Known || u.Percent != 112 || !u.ResetsAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("work's use %+v", u)
	}
}
