package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// Topic is the GitHub topic that makes a repository a plugin the Plugins
// view finds (D192).
const Topic = "imux-plugin"

// SearchFresh is how long a search's answer is used again (D192).
const SearchFresh = 10 * time.Minute

// maxFound bounds the repositories a search lists; maxSearches the
// searches kept.
const (
	maxFound    = 50
	maxSearches = 20
)

// Found is a repository GitHub's search found.
type Found struct {
	Owner       string `json:"owner"`
	Repo        string `json:"repo"`
	Description string `json:"description,omitempty"`
	Stars       int    `json:"stars"`
}

// Name is owner/repo, what installs it.
func (f Found) Name() string { return f.Owner + "/" + f.Repo }

// Search asks GitHub for the public repositories with Topic and words
// (its search's own words), the most stars first.
func Search(ctx context.Context, words string) ([]Found, error) {
	q := strings.TrimSpace("topic:" + Topic + " " + SearchKey(words))
	var res struct {
		Items []struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
			Description string `json:"description"`
			Stars       int    `json:"stargazers_count"`
		} `json:"items"`
	}
	p := "/search/repositories?q=" + url.QueryEscape(q) + "&sort=stars&order=desc&per_page=" + strconv.Itoa(maxFound)
	if err := getJSON(ctx, p, &res); err != nil {
		return nil, err
	}
	out := []Found{}
	for _, it := range res.Items {
		if it.Owner.Login == "" || it.Name == "" {
			continue
		}
		out = append(out, Found{Owner: it.Owner.Login, Repo: it.Name, Description: it.Description, Stars: it.Stars})
	}
	return out, nil
}

// SearchKey is what a search's words come to: lower case, one space
// between them.
func SearchKey(words string) string { return strings.ToLower(strings.Join(strings.Fields(words), " ")) }

// Searched is a search's answer as it was kept: what it found, or GitHub's
// refusal and until when (Limit), or another error.
type Searched struct {
	At    time.Time `json:"at"`
	Found []Found   `json:"found,omitempty"`
	Limit time.Time `json:"limit,omitempty"` // refused by GitHub's limit until then (zero: not refused)
	Err   string    `json:"error,omitempty"`
}

// Fresh reports whether s is used again at now: a refusal until its
// limit ends (SearchFresh when it said no end), the rest SearchFresh.
func (s Searched) Fresh(now time.Time) bool {
	if s.At.IsZero() {
		return false
	}
	if !s.Limit.IsZero() && now.Before(s.Limit) {
		return true
	}
	return now.Sub(s.At) < SearchFresh
}

// Error is the search's error, nil when it found what it found.
func (s Searched) Error() error {
	switch {
	case !s.Limit.IsZero():
		le := &LimitError{Until: s.Limit}
		if s.Limit.Equal(noEnd) {
			le.Until = time.Time{}
		}
		return le
	case s.Err != "":
		return errors.New(s.Err)
	}
	return nil
}

// noEnd marks a refusal that said no end: kept SearchFresh.
var noEnd = time.Unix(1, 0)

func (s *Store) searchFile() string { return filepath.Join(s.Home, "plugin-search.json") }

type searchDoc struct {
	Searches map[string]Searched `json:"searches"`
}

func (s *Store) searches() searchDoc {
	var d searchDoc
	if b, err := os.ReadFile(s.searchFile()); err == nil {
		_ = json.Unmarshal(b, &d)
	}
	if d.Searches == nil {
		d.Searches = map[string]Searched{}
	}
	return d
}

// Cached is the kept answer of a search for words (At zero: none).
func (s *Store) Cached(words string) Searched {
	return s.searches().Searches[SearchKey(words)]
}

// SearchNow searches GitHub for words and keeps the answer, a refusal
// included, for the views and the next SearchFresh (D192).
func (s *Store) SearchNow(ctx context.Context, words string) Searched {
	now := s.now()
	found, err := Search(ctx, words)
	r := Searched{At: now, Found: found}
	var le *LimitError
	switch {
	case errors.As(err, &le):
		r.Found, r.Limit = nil, le.Until
		if r.Limit.IsZero() || !r.Limit.After(now) {
			r.Limit = noEnd
			if le.Until.After(now) {
				r.Limit = le.Until
			}
		}
	case err != nil:
		if ctx.Err() != nil {
			return Searched{Err: err.Error()} // stopped: nothing to keep
		}
		r.Found, r.Err = nil, err.Error()
	}
	d := s.searches()
	d.Searches[SearchKey(words)] = r
	if len(d.Searches) > maxSearches {
		keys := make([]string, 0, len(d.Searches))
		for k := range d.Searches {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b string) int { return d.Searches[a].At.Compare(d.Searches[b].At) })
		for _, k := range keys[:len(keys)-maxSearches] {
			delete(d.Searches, k)
		}
	}
	if b, err := json.Marshal(d); err == nil {
		_ = paths.EnsureDir(s.Home)
		_ = paths.WriteFile(s.searchFile(), b)
	}
	return r
}

// Lookup is Cached when it is fresh, else SearchNow.
func (s *Store) Lookup(ctx context.Context, words string) Searched {
	if c := s.Cached(words); c.Fresh(s.now()) {
		return c
	}
	return s.SearchNow(ctx, words)
}
