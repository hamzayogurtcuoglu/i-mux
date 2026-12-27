package trigger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// How often GitHub is asked for one thing: signed in, and without (60
// requests an hour for the whole address).
const (
	everySigned = 3 * time.Minute
	everyOpen   = 5 * time.Minute
	recheckGH   = 30 * time.Minute // look again whether gh is signed in
)

const (
	maxAnswer = 4 << 20
	maxDiff   = 4 << 20 // of a pull request, in its file
	maxQuoted = 8000    // of it in the prompt
)

// GitHub asks GitHub's API: through gh, which keeps the sign-in, else
// without one.
type GitHub struct {
	Base string // the API's address (tests); "" GitHub's, with gh
	GH   string // the gh program; "" the one on PATH

	noGH    time.Time // gh did not answer until then
	blocked time.Time // the limit resets
	kept    map[string]answer
}

type answer struct {
	at   time.Time
	body []byte
	err  error
}

const apiBase = "https://api.github.com"

// NewGitHub is the one the watcher asks (IMUX_GITHUB_API points tests at a
// fake one).
func NewGitHub() *GitHub { return &GitHub{Base: strings.TrimRight(os.Getenv("IMUX_GITHUB_API"), "/")} }

var origin = regexp.MustCompile(`^(?:(?:https?|ssh|git)://(?:[^@/]+@)?|(?:[^@/]+@)?)(?:www\.|ssh\.)?github\.com(?::\d+)?[:/]+([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/*$`)

// repoOf is owner/repo of a remote's address on github.com.
func repoOf(remote string) string {
	m := origin.FindStringSubmatch(strings.TrimSpace(remote))
	if m == nil || strings.Trim(m[1], ".") == "" || strings.Trim(m[2], ".") == "" {
		return ""
	}
	return m[1] + "/" + m[2]
}

// Repo is the GitHub repository of dir's origin ("" none).
func Repo(ctx context.Context, dir string) string {
	u, err := git(ctx, dir, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return repoOf(u)
}

// IsGit reports a folder in a git repository.
func IsGit(ctx context.Context, dir string) bool {
	_, err := git(ctx, dir, "rev-parse", "--git-dir")
	return err == nil
}

// repo is dir's repository; another than the last look's starts st anew.
func (g *GitHub) repo(ctx context.Context, dir string, st *state, now time.Time) (string, error) {
	r := Repo(ctx, dir)
	if r == "" {
		return "", problem(ProblemNoGitHub)
	}
	if st.Repo != r {
		*st = state{When: st.When, Since: now, Seen: now, Repo: r}
	}
	return r, nil
}

// get is the API's answer for p, asked again when the kept one is old.
func (g *GitHub) get(ctx context.Context, p, accept string, now time.Time) ([]byte, error) {
	key := accept + " " + p
	every := everyOpen
	if g.signed(now) {
		every = everySigned
	}
	if g.Base != "" {
		every = 0 // a fake one
	}
	if a, ok := g.kept[key]; ok && now.Sub(a.at) < every {
		return a.body, a.err
	}
	if now.Before(g.blocked) {
		return nil, problem(ProblemLimit)
	}
	b, err := g.ask(ctx, p, accept, now)
	if g.kept == nil {
		g.kept = map[string]answer{}
	}
	for k, a := range g.kept {
		if now.Sub(a.at) > time.Hour {
			delete(g.kept, k)
		}
	}
	g.kept[key] = answer{now, b, err}
	return b, err
}

// gh is the gh program to ask through ("" none).
func (g *GitHub) gh() string {
	if g.GH != "" || g.Base != "" {
		return g.GH
	}
	p, err := exec.LookPath("gh")
	if err != nil {
		return ""
	}
	return p
}

func (g *GitHub) signed(now time.Time) bool { return !now.Before(g.noGH) && g.gh() != "" }

func (g *GitHub) ask(ctx context.Context, p, accept string, now time.Time) ([]byte, error) {
	if g.signed(now) {
		b, err := g.askGH(ctx, p, accept)
		if err == nil || errors.As(err, new(problem)) {
			return b, err
		}
		g.noGH = now.Add(recheckGH)
	}
	return g.askOpen(ctx, p, accept, now)
}

// askGH asks through gh; an error that is no problem is gh's own (not
// signed in).
func (g *GitHub) askGH(ctx context.Context, p, accept string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, g.gh(), "api", "--hostname", "github.com", "-H", "Accept: "+accept, strings.TrimPrefix(p, "/"))
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "NO_COLOR=1", "GH_NO_UPDATE_NOTIFIER=1")
	cmd.WaitDelay = 500 * time.Millisecond
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err == nil {
		return out.Bytes(), nil
	}
	switch s := errb.String(); {
	case strings.Contains(s, "HTTP 404"):
		return nil, problem(ProblemPrivate)
	case strings.Contains(s, "rate limit"):
		return nil, problem(ProblemLimit)
	case strings.Contains(s, "HTTP 5"), strings.Contains(s, "error connecting"), ctx.Err() != nil:
		return nil, problem(ProblemOffline)
	}
	return nil, err
}

var client = &http.Client{Timeout: 30 * time.Second}

func (g *GitHub) askOpen(ctx context.Context, p, accept string, now time.Time) ([]byte, error) {
	base := g.Base
	if base == "" {
		base = apiBase
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+p, nil)
	if err != nil {
		return nil, problem(ProblemOffline)
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "i-mux")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := client.Do(req)
	if err != nil {
		return nil, problem(ProblemOffline)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
		if err != nil {
			return nil, problem(ProblemOffline)
		}
		return b, nil
	case http.StatusNotFound:
		return nil, problem(ProblemPrivate)
	case http.StatusForbidden, http.StatusTooManyRequests:
		g.blocked = now.Add(15 * time.Minute)
		if n, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && resp.Header.Get("X-RateLimit-Remaining") == "0" {
			if t := time.Unix(n, 0); t.After(now) && t.Before(now.Add(2*time.Hour)) {
				g.blocked = t
			}
		}
		return nil, problem(ProblemLimit)
	}
	return nil, problem(ProblemOffline)
}

func (g *GitHub) json(ctx context.Context, p string, now time.Time, v any) error {
	b, err := g.get(ctx, p, "application/vnd.github+json", now)
	if err != nil {
		return err
	}
	if json.Unmarshal(b, v) != nil {
		return problem(ProblemOffline)
	}
	return nil
}

type pullRequest struct {
	Number int
	Title  string
	User   struct{ Login string }
	Assoc  string `json:"author_association"`
	Head   struct{ Ref string }
	Base   struct{ Ref string }
}

// pull tells of the oldest pull request opened since st.
func (g *GitHub) pull(ctx context.Context, dir string, st *state, now time.Time) (*Event, error) {
	repo, err := g.repo(ctx, dir, st, now)
	if err != nil {
		return nil, err
	}
	var prs []pullRequest
	if err := g.json(ctx, "/repos/"+repo+"/pulls?state=open&sort=created&direction=desc&per_page=30", now, &prs); err != nil {
		return nil, err
	}
	st.Problem = ""
	first := !st.Looked
	st.Looked = true
	slices.SortFunc(prs, func(a, b pullRequest) int { return a.Number - b.Number })
	if first {
		if n := len(prs); n > 0 {
			st.PR = prs[n-1].Number
		}
		return nil, nil
	}
	for _, p := range prs {
		if p.Number <= st.PR {
			continue
		}
		diff, err := g.get(ctx, fmt.Sprintf("/repos/%s/pulls/%d", repo, p.Number), "application/vnd.github.diff", now)
		if err != nil {
			var pr problem
			if errors.As(err, &pr) && pr != ProblemPrivate {
				return nil, err // later
			}
			diff = nil // too large for GitHub to show, or gone
		}
		st.PR = p.Number
		var b strings.Builder
		fmt.Fprintf(&b, "Pull request #%d was opened by %s, from %s into %s: https://github.com/%s/pull/%d\nIts title:\n\n%s\n",
			p.Number, line(p.User.Login, 60), line(p.Head.Ref, 100), line(p.Base.Ref, 100), repo, p.Number, quote(line(p.Title, 300)))
		writeDiff(ctx, &b, dir, p.Number, string(diff))
		return &Event{Text: strings.TrimSpace(b.String()), Outside: !slices.Contains([]string{"OWNER", "MEMBER", "COLLABORATOR"}, p.Assoc)}, nil
	}
	return nil, nil
}

// writeDiff puts a pull request's diff into a file in the git folder, where
// an agent that may only read the project reaches it, and its start into b.
func writeDiff(ctx context.Context, b *strings.Builder, dir string, n int, diff string) {
	diff = text(diff)
	if diff == "" {
		b.WriteString("\nIts diff could not be read; see its page.")
		return
	}
	if len(diff) > maxDiff {
		diff = strings.ToValidUTF8(diff[:maxDiff], "")
	}
	if p := gitPath(ctx, dir, fmt.Sprintf("imux/pr-%d.diff", n)); p != "" {
		if paths.EnsureDir(filepath.Dir(p)) == nil && paths.WriteFile(p, []byte(diff)) == nil {
			fmt.Fprintf(b, "\nIts whole diff is in the file %s\n", p)
		}
	}
	if len(diff) <= maxQuoted {
		b.WriteString("\nIts diff:\n\n" + quote(diff))
		return
	}
	fmt.Fprintf(b, "\nIts diff, the first part of %d KB:\n\n%s\n> …", len(diff)>>10, quote(strings.ToValidUTF8(diff[:maxQuoted], "")))
}

type ciRun struct {
	ID         int64
	Name       string
	SHA        string    `json:"head_sha"`
	Conclusion string    `json:"conclusion"`
	URL        string    `json:"html_url"`
	Created    time.Time `json:"created_at"`
	Updated    time.Time `json:"updated_at"`
	HeadRepo   struct {
		FullName string `json:"full_name"`
	} `json:"head_repository"`
}

func (r ciRun) red() bool {
	return slices.Contains([]string{"failure", "timed_out", "startup_failure"}, r.Conclusion)
}

// ci tells of the newest commit of the branch checked out whose CI turned
// red since st.
func (g *GitHub) ci(ctx context.Context, dir string, st *state, now time.Time) (*Event, error) {
	repo, err := g.repo(ctx, dir, st, now)
	if err != nil {
		return nil, err
	}
	on := branch(ctx, dir)
	if on == "" {
		return nil, nil
	}
	var page struct {
		Runs []ciRun `json:"workflow_runs"`
	}
	if err := g.json(ctx, "/repos/"+repo+"/actions/runs?status=completed&per_page=30&branch="+url.QueryEscape(on), now, &page); err != nil {
		return nil, err
	}
	if st.Problem != ProblemRed {
		st.Problem = ""
	}
	runs := slices.DeleteFunc(page.Runs, func(r ciRun) bool { return !strings.EqualFold(r.HeadRepo.FullName, repo) }) // a fork's branch of the same name
	slices.SortStableFunc(runs, func(a, b ciRun) int { return b.Created.Compare(a.Created) })
	first, seen := !st.Looked, st.Runs
	st.Looked, st.Runs = true, nil
	for _, r := range runs {
		st.Runs = append(st.Runs, r.ID)
	}
	// Each workflow that was red is green again: the count starts anew. One
	// of two alone (lint, seconds after the push) does not say so.
	if st.Red > 0 && !slices.ContainsFunc(st.RedOf, func(name string) bool {
		i := slices.IndexFunc(runs, func(r ciRun) bool { return r.Name == name })
		return i < 0 || runs[i].Conclusion != "success"
	}) {
		st.Red, st.RedOf, st.Problem = 0, nil, ""
	}
	if first {
		return nil, nil
	}
	i := slices.IndexFunc(runs, func(r ciRun) bool {
		return r.red() && r.SHA != st.SHA && !slices.Contains(seen, r.ID) && r.Updated.After(st.Since.Add(-time.Minute))
	})
	if i < 0 || runs[i].SHA != runs[0].SHA { // an older commit's: a newer one has its own
		return nil, nil
	}
	if st.Red >= MaxRed {
		st.Problem = ProblemRed
		return nil, nil
	}
	sha := runs[i].SHA
	var b strings.Builder
	fmt.Fprintf(&b, "CI failed on GitHub for %s at commit %s:\n", line(on, 100), line(sha, 12))
	for _, r := range runs {
		if r.SHA != sha || !r.red() {
			continue
		}
		if !slices.Contains(st.RedOf, r.Name) {
			st.RedOf = append(st.RedOf, r.Name)
		}
		fmt.Fprintf(&b, "\n> %s: https://github.com/%s/actions/runs/%d", line(r.Name, 100), repo, r.ID)
		g.jobs(ctx, &b, repo, r.ID, now)
	}
	if g.signed(now) {
		b.WriteString("\n\nThe log of a run: gh run view <the number at the end of its address> --log-failed")
	}
	st.SHA = sha
	st.Red++
	return &Event{Text: b.String()}, nil
}

// jobs lists a red run's red jobs and their red steps.
func (g *GitHub) jobs(ctx context.Context, b *strings.Builder, repo string, id int64, now time.Time) {
	type part struct {
		Name       string
		Conclusion string
	}
	var page struct {
		Jobs []struct {
			part
			Steps []part
		}
	}
	if g.json(ctx, fmt.Sprintf("/repos/%s/actions/runs/%d/jobs?per_page=50", repo, id), now, &page) != nil {
		return
	}
	for _, j := range page.Jobs {
		if j.Conclusion != "failure" && j.Conclusion != "timed_out" {
			continue
		}
		fmt.Fprintf(b, "\n>   job %q", line(j.Name, 100))
		for _, s := range j.Steps {
			if s.Conclusion == "failure" {
				fmt.Fprintf(b, ", step %q", line(s.Name, 100))
			}
		}
	}
}
