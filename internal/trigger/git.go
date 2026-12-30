package trigger

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/auto"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitinfo"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// maxCommits are listed in a prompt; maxMoves of HEAD are read back.
const (
	maxCommits = 20
	maxMoves   = 200
)

// git is what git prints in dir, without taking its locks.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitinfo.GitBinary, append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	sysx.KillTreeOnCancel(cmd)
	cmd.WaitDelay = 500 * time.Millisecond
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// gitPath is a path in dir's git folder.
func gitPath(ctx context.Context, dir, name string) string {
	p, err := git(ctx, dir, "rev-parse", "--git-path", name)
	if err != nil || p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return p
}

// branch is the branch checked out ("" none).
func branch(ctx context.Context, dir string) string {
	b, _ := git(ctx, dir, "symbolic-ref", "--short", "-q", "HEAD")
	return b
}

// commits tells of the commits that came to dir's HEAD since st.
func commits(ctx context.Context, dir string, st *state) (*Event, error) {
	if _, err := git(ctx, dir, "rev-parse", "--git-dir"); err != nil {
		return nil, problem(ProblemNoGit)
	}
	st.Problem = ""
	head, _ := git(ctx, dir, "rev-parse", "--verify", "-q", "HEAD^{commit}") // "" before the first commit
	first := !st.Looked
	if st.Looked = true; first || head == "" || head == st.Head {
		st.Head = head
		return nil, nil
	}
	for _, p := range []string{"rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(gitPath(ctx, dir, p)); err == nil {
			return nil, errWait
		}
	}
	news := moved(ctx, dir, st.Head, head)
	st.Head = head
	if len(news) == 0 {
		return nil, nil
	}
	more := ""
	if n := len(news) - maxCommits; n > 0 {
		news, more = news[n:], fmt.Sprintf("\n(and %d older ones)", n)
	}
	out, err := git(ctx, dir, append([]string{"log", "--no-walk=unsorted", "--format=%h %s (%an)"}, news...)...)
	if err != nil {
		return nil, nil // gone again
	}
	var b strings.Builder
	where := branch(ctx, dir)
	if where == "" {
		where = "a detached HEAD"
	}
	fmt.Fprintf(&b, "New commits on %s, the oldest first (see them with git show):\n", line(where, 100))
	for _, l := range strings.Split(out, "\n") {
		b.WriteString("\n> " + line(l, 200))
	}
	return &Event{Text: b.String() + more}, nil
}

// moved are the commits that came to HEAD between old and head, the oldest
// first: by a commit, merge, pull, rebase or the like of the user's, not by
// changing branches, a reset or a job.
func moved(ctx context.Context, dir, old, head string) []string {
	between := func(from, to string) []string {
		if from == "" {
			return []string{to}
		}
		out, err := git(ctx, dir, "rev-list", "--reverse", "--max-count=500", to, "^"+from)
		if err != nil || out == "" {
			return nil
		}
		return strings.Split(out, "\n")
	}
	log, _ := git(ctx, dir, "log", "-g", "--format=%H %gs", fmt.Sprintf("--max-count=%d", maxMoves), "HEAD", "--")
	if log == "" { // a repository without a reflog
		return between(old, head)
	}
	type move struct{ to, how string }
	var ms []move
	for _, l := range strings.Split(log, "\n") {
		to, how, _ := strings.Cut(l, " ")
		ms = append(ms, move{to, how})
		if to == old {
			break
		}
	}
	var out []string
	for i := len(ms) - 1; i >= 0; i-- { // the oldest move first
		if !brings(ms[i].how) {
			continue
		}
		from := ""
		if i+1 < len(ms) {
			from = ms[i+1].to
		} else if ms[i].to == old || len(ms) == maxMoves {
			continue // where the last look was
		}
		for _, c := range between(from, ms[i].to) {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// brings reports a move of HEAD that brings commits.
func brings(how string) bool {
	if strings.HasPrefix(how, auto.ReflogAction) {
		return false
	}
	for _, p := range []string{"commit", "merge", "pull", "rebase", "cherry-pick", "revert", "am"} {
		if rest, ok := strings.CutPrefix(how, p); ok && (rest == "" || strings.ContainsAny(rest[:1], ": (")) {
			return true
		}
	}
	return false
}
