package sidebar

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitinfo"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// numstatOf is gitNumstat's answer for paths of dir.
func numstatOf(t *testing.T, dir string, paths ...string) string {
	t.Helper()
	out, ok := gitNumstat(context.Background(), dir, paths)
	if !ok {
		t.Fatal("git did not answer")
	}
	return out
}

// clock is a source's time; reading a repository takes cost of it.
type clock struct {
	now   time.Time
	cost  time.Duration
	reads []string
	info  gitinfo.Info
}

func (c *clock) source() *Source {
	return &Source{Now: func() time.Time { return c.now }, Git: func(_ context.Context, dir string) gitinfo.Info {
		c.reads = append(c.reads, dir)
		c.now = c.now.Add(c.cost)
		return c.info
	}}
}

// TestSlowRepositoryRests (T223.3, D249): after a look that took a while the
// next comes ten times as long later, a minute at most.
func TestSlowRepositoryRests(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct{ cost, rest time.Duration }{
		{50 * time.Millisecond, FreshTTL}, {time.Second, 10 * time.Second}, {30 * time.Second, time.Minute},
	} {
		c := &clock{now: time.Unix(1e9, 0), cost: tt.cost, info: gitinfo.Info{Branch: "main"}}
		s := c.source()
		s.gitInfoTTL(ctx, "p", FreshTTL)
		c.now = c.now.Add(tt.rest - time.Millisecond)
		s.gitInfoTTL(ctx, "p", FreshTTL)
		if len(c.reads) != 1 {
			t.Errorf("cost %v: read again before %v", tt.cost, tt.rest)
		}
		c.now = c.now.Add(time.Millisecond)
		s.gitInfoTTL(ctx, "p", FreshTTL)
		if len(c.reads) != 2 {
			t.Errorf("cost %v: not read after %v", tt.cost, tt.rest)
		}
		s.Forget("p") // Refresh
		s.gitInfoTTL(ctx, "p", FreshTTL)
		if len(c.reads) != 3 {
			t.Errorf("cost %v: Refresh did not read at once", tt.cost)
		}
	}
}

// TestTimedOutKeepsWhatWasKnown (T223.3, D249): a look that hits its limit
// changes nothing on the panel, after Refresh too, and rests a minute.
func TestTimedOutKeepsWhatWasKnown(t *testing.T) {
	ctx := context.Background()
	c := &clock{now: time.Unix(1e9, 0), info: gitinfo.Info{Branch: "main", StatusTotal: 3}}
	s := c.source()
	s.gitInfoTTL(ctx, "p", FreshTTL)
	c.info = gitinfo.Info{State: gitinfo.TimedOut}
	s.Forget("p")
	if got := s.gitInfoTTL(ctx, "p", FreshTTL); got.Branch != "main" || got.StatusTotal != 3 || len(c.reads) != 2 {
		t.Fatalf("%+v after %d reads", got, len(c.reads))
	}
	c.now = c.now.Add(59 * time.Second)
	s.gitInfoTTL(ctx, "p", FreshTTL)
	if len(c.reads) != 2 {
		t.Fatal("asked again within a minute")
	}
	c.now = c.now.Add(time.Second)
	c.info = gitinfo.Info{State: gitinfo.NotRepo} // an answer replaces it
	if got := s.gitInfoTTL(ctx, "p", FreshTTL); got.State != gitinfo.NotRepo {
		t.Fatalf("%+v", got)
	}
	c.info = gitinfo.Info{State: gitinfo.TimedOut}
	if got := s.gitInfoTTL(ctx, "never", FreshTTL); got.State != gitinfo.TimedOut {
		t.Fatalf("nothing known: %+v", got)
	}
}

// TestUnseenAsksNothing (T223.3, D249): what was read once does for a panel
// nobody sees, however old.
func TestUnseenAsksNothing(t *testing.T) {
	ctx := context.Background()
	c := &clock{now: time.Unix(1e9, 0), info: gitinfo.Info{Branch: "main"}}
	s := c.source()
	for range 3 {
		if got := s.gitInfoTTL(ctx, "p", anyAge); got.Branch != "main" {
			t.Fatalf("%+v", got)
		}
		c.now = c.now.Add(24 * time.Hour)
	}
	if len(c.reads) != 1 {
		t.Fatalf("read %d times", len(c.reads))
	}
}

// TestLongestDue (T223.3, D249): the other projects are read one a look, the
// one read longest ago first, so that each has its turn.
func TestLongestDue(t *testing.T) {
	ctx := context.Background()
	c := &clock{now: time.Unix(1e9, 0)}
	s := c.source()
	dirs := []string{"a", "b", "c"}
	if d := s.longestDue(dirs); d != "" {
		t.Fatalf("never read: %q", d) // read by the look itself
	}
	for _, d := range []string{"b", "c", "a"} {
		s.gitInfoTTL(ctx, d, gitTTL)
		c.now = c.now.Add(time.Second)
	}
	if d := s.longestDue(dirs); d != "" {
		t.Fatalf("all fresh: %q", d)
	}
	c.now = c.now.Add(gitTTL)
	c.reads = nil
	for range 4 {
		if d := s.longestDue(dirs); d != "" {
			s.gitInfoTTL(ctx, d, gitTTL)
		}
		c.now = c.now.Add(FreshEvery)
	}
	if want := []string{"b", "c", "a"}; !reflect.DeepEqual(c.reads, want) {
		t.Fatalf("read %v, want %v", c.reads, want)
	}
}

// repo makes a repository with one commit of files.
func repo(t *testing.T, files ...string) (dir string, git func(args ...string) string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir = t.TempDir()
	git = func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q", "-b", "main")
	for _, f := range files {
		put(t, dir, f, "a\nb\nc\nd\n"+f+"\n"+f+"\n") // of its own: git sees no renames between them
	}
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	return dir, git
}

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestNumstatAsGitDiff (T223.2, D249): the lines read for the changed files
// alone are those of the whole tree's git diff: names with spaces, with
// characters a pathspec would take as a pattern, a rename, a deletion, a
// staged and an untracked file.
func TestNumstatAsGitDiff(t *testing.T) {
	names := []string{"a.txt", "with space.txt", "ğüş.txt", "[ab].txt", "sub/deep.txt", "old name.txt", "gone.txt", "same.txt", "b.txt"}
	colon := ":x.txt" // a pathspec's magic, unless taken as it is
	if os.PathSeparator == '\\' {
		colon = "x.txt" // no colon in a name there
	}
	dir, git := repo(t, append(names, colon)...)
	put(t, dir, colon, "1\n")
	for i, f := range names[:5] {
		put(t, dir, f, "a\nb\nc\nd\n"+strings.Repeat("x\n", i+1))
	}
	git("mv", "old name.txt", "new name.txt")
	put(t, dir, "new name.txt", "a\nb\nc\nd\nold name.txt\nold name.txt\ne\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "staged.txt", "1\n2\n")
	git("add", "staged.txt")
	put(t, dir, "untracked.txt", "1\n")
	info := gitinfo.Status(context.Background(), dir)
	if info.State != gitinfo.OK || info.Branch != "main" || info.StatusTotal != 10 {
		t.Fatalf("%+v", info)
	}
	want := gitops.ParseNumstat(git("diff", "--numstat", "-z", "HEAD"))
	s := &Source{Now: time.Now}
	if got := s.numstat(context.Background(), dir, info.Status, FreshTTL); !reflect.DeepEqual(got, want) || len(want) != 9 {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	// As the panel joins them: every tracked change has its lines.
	got := s.numstat(context.Background(), dir, info.Status, FreshTTL)
	for _, c := range ParseStatus(info.Status) {
		if _, ok := got[c.Path]; !ok && c.Status != "?" {
			t.Errorf("no lines for %q", c.Path)
		}
	}
}

// TestNumstatOnlyWhenChanged (T223.2, D249): git is asked for the lines
// again when a changed file or the list changed, and every gitTTL.
func TestNumstatOnlyWhenChanged(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	put(t, dir, "a.txt", "1\n")
	put(t, dir, "b.txt", "1\n")
	c := &clock{now: time.Unix(1e9, 0)}
	s := c.source()
	asked, ok := 0, true
	s.Numstat = func(_ context.Context, _ string, paths []string) (string, bool) {
		asked++
		return strings.Repeat("1", asked) + "\t0\t" + paths[0] + "\x00", ok
	}
	look := func(what string, want int, lines ...string) {
		t.Helper()
		got := s.numstat(ctx, dir, lines, FreshTTL)
		if asked != want {
			t.Fatalf("%s: asked %d times, want %d", what, asked, want)
		}
		if n := len(got); n == 0 != (len(lines) == 1 && strings.HasPrefix(lines[0], "??")) {
			t.Fatalf("%s: %v", what, got)
		}
		c.now = c.now.Add(FreshEvery)
	}
	look("first", 1, " M a.txt")
	look("nothing changed", 1, " M a.txt")
	put(t, dir, "a.txt", "1\n2\n")
	look("the file changed", 2, " M a.txt")
	look("another one", 3, " M a.txt", " M b.txt")
	look("staged", 4, "M  a.txt", " M b.txt")
	look("nothing changed again", 4, "M  a.txt", " M b.txt")
	c.now = c.now.Add(gitTTL)
	look("a while later", 5, "M  a.txt", " M b.txt")
	ok = false
	put(t, dir, "a.txt", "1\n2\n3\n")
	look("no answer keeps the lines", 6, "M  a.txt", " M b.txt")
	ok = true
	look("and asks again", 7, "M  a.txt", " M b.txt")
	look("only an untracked file", 7, "?? c.txt")
}

// TestSourceControlRests (T223.3, D249): a ticker's look takes the last
// answer while the repository rests or nobody sees the panel; a redraw
// something caused reads it at once.
func TestSourceControlRests(t *testing.T) {
	ctx := context.Background()
	dir, _ := repo(t, "a.txt")
	now := time.Unix(1e9, 0)
	s := &Source{Now: func() time.Time { return now }}
	changes := func(visible bool) int { return len(s.scmStatus(ctx, dir, visible).Changes) }
	if n := changes(true); n != 0 {
		t.Fatal(n)
	}
	put(t, dir, "a.txt", "changed\n")
	s.Timed = true
	s.scm.rest = 10 * time.Second // a slow one
	if n := changes(true); n != 0 {
		t.Fatal("a ticker did not let it rest")
	}
	now = now.Add(10 * time.Second)
	if n := changes(false); n != 0 {
		t.Fatal("read for nobody")
	}
	if n := changes(true); n != 1 {
		t.Fatal("not read after its rest")
	}
	put(t, dir, "b.txt", "new\n")
	s.scm.rest, s.Timed = time.Minute, false
	if n := changes(false); n != 1 {
		t.Fatal("read for nobody after something happened")
	}
	if n := changes(true); n != 2 {
		t.Fatal("what happened did not read it at once")
	}
}

// seen makes every look believe a client shows the panel, when on.
type seen struct {
	engine.Runner
	on bool
}

func (r *seen) Run(ctx context.Context, bin string, args []string) ([]byte, []byte, error) {
	if r.on {
		args = slices.Clone(args)
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "\t#{window_active}\t#{session_attached}\t#{"+OptSCMView, "\t1\t1\t#{"+OptSCMView)
		}
	}
	return r.Runner.Run(ctx, bin, args)
}

// TestLooksAtRepositories (T223.3, D249): with three projects open, a panel
// nobody sees reads each repository once, ever; a shown one reads its own at
// every look and at most one of the others with it, each in its turn.
func TestLooksAtRepositories(t *testing.T) {
	testutil.Isolate(t)
	c := realEngine(t)
	r := &seen{Runner: c.Runner}
	c.Runner = r
	ctx := context.Background()
	bar := ""
	var dirs []string
	for _, name := range []string{"one", "two", "three"} {
		dir := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, dir)
		out, err := c.Run(ctx, engine.Cmd{"new-session", "-d", "-s", name, "-x", "120", "-y", "40", "-c", dir, "-P", "-F", "#{pane_id}", "sh"})
		if err != nil {
			t.Fatal(err)
		}
		pane := strings.TrimSpace(out)
		if _, err := c.Run(ctx, engine.Cmd{"set-option", "-p", "-t", pane, "@imux_agent", "claude"},
			engine.Cmd{"set-option", "-p", "-t", pane, "@imux_cwd", dir}); err != nil {
			t.Fatal(err)
		}
		if name == "one" {
			out, err = c.Run(ctx, engine.Cmd{"split-window", "-h", "-b", "-f", "-d", "-l", "30", "-t", pane, "-P", "-F", "#{pane_id}", "sh"})
			if err != nil {
				t.Fatal(err)
			}
			bar = strings.TrimSpace(out)
			if _, err := c.Run(ctx, engine.Cmd{"set-option", "-p", "-t", bar, OptRole, RoleSidebar}); err != nil {
				t.Fatal(err)
			}
		}
	}
	k := &clock{now: testutil.FrozenTime, info: gitinfo.Info{Branch: "main"}}
	s := k.source()
	s.T, s.Cfg = c, config.Default()
	s.Resolve = func(*config.Config, *state.State) map[session.AgentID]agent.Resolved { return nil }
	look := func() []string {
		t.Helper()
		k.reads = nil
		m, w, err := s.Gather(ctx, bar)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Projects) != 3 || m.Branch != "main" || w.Visible != r.on {
			t.Fatalf("%d projects, branch %q, visible %v", len(m.Projects), m.Branch, w.Visible)
		}
		for _, p := range m.Projects {
			if p.Branch != "main" {
				t.Fatalf("%s shows branch %q", p.Name, p.Branch)
			}
		}
		return k.reads
	}
	if got := look(); len(got) != 3 {
		t.Fatalf("the first look read %v", got)
	}
	for range 3 {
		k.now = k.now.Add(time.Hour)
		if got := look(); len(got) != 0 {
			t.Fatalf("read for nobody: %v", got)
		}
	}
	r.on = true
	times := map[string]int{}
	for i := range 20 { // a minute
		got := look()
		if len(got) == 0 || len(got) > 2 || !slices.Contains(got, dirs[0]) {
			t.Fatalf("look %d read %v", i, got)
		}
		for _, d := range got {
			times[d]++
		}
		k.now = k.now.Add(FreshEvery)
	}
	if times[dirs[0]] != 20 || times[dirs[1]] != 3 || times[dirs[2]] != 3 {
		t.Fatalf("in a minute: %v", times)
	}
}
