package phone

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/gitops"
)

// Git on the phone (D119): what Source Control shows, and its commit, pull,
// push and branch switch.

// Commit is one of the last commits.
type Commit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Author  string `json:"author,omitempty"`
	When    int64  `json:"when,omitempty"` // unix seconds
	Out     bool   `json:"out,omitempty"`  // not pushed
}

// MaxCommits is how many commits the phone lists.
const MaxCommits = 20

// gitState is the project's git as the phone shows it.
func gitState(ctx context.Context, dir string) (map[string]any, error) {
	st, err := gitops.Read(ctx, dir)
	if err != nil {
		return nil, err
	}
	commits := []Commit{}
	for _, r := range st.Graph {
		if r.Hash == "" || r.In {
			continue
		}
		var when int64
		if !r.When.IsZero() {
			when = r.When.Unix()
		}
		commits = append(commits, Commit{Hash: r.Hash, Subject: r.Subject, Author: r.Author, When: when, Out: r.Out})
		if len(commits) == MaxCommits {
			break
		}
	}
	return map[string]any{
		"branch": st.Branch, "upstream": st.Upstream, "ahead": st.Ahead, "behind": st.Behind,
		"op": st.Op, "changes": len(st.Conflicts) + len(st.Staged) + len(st.Changes),
		"commits": commits,
	}, nil
}

// gitDo runs a git action: commit (a message), pull (fast-forward only),
// push, checkout (a local branch). It returns git's words.
func gitDo(ctx context.Context, dir, act, message, branch string) (string, error) {
	switch act {
	case "commit":
		msg := strings.TrimSpace(message)
		if msg == "" || len(msg) > 4000 {
			return "", errors.New("a commit needs a message")
		}
		_, err := gitops.CommitWith(ctx, dir, gitops.CommitOpts{Message: msg})
		if err != nil {
			return "", err
		}
		subject, _, _ := gitops.LastCommit(ctx, dir)
		return subject, nil
	case "pull":
		return gitops.Net(ctx, dir, "pull", "--ff-only")
	case "push":
		st, err := gitops.Read(ctx, dir)
		if err != nil {
			return "", err
		}
		if st.Branch == "" {
			return "", errors.New("not on a branch")
		}
		if st.Upstream == "" { // publish it, as Source Control does
			return gitops.Net(ctx, dir, "push", "-u", "origin", st.Branch)
		}
		return gitops.Net(ctx, dir, "push")
	case "checkout":
		bs, _, err := gitops.Branches(ctx, dir)
		if err != nil {
			return "", err
		}
		if !contains(bs, branch) {
			return "", errors.New("no such branch")
		}
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return "", gitops.Checkout(cctx, dir, branch)
	}
	return "", errors.New("no such action")
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x && x != "" {
			return true
		}
	}
	return false
}
