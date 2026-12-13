package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// Topic is the GitHub topic that makes a repository a plugin the Plugins
// view finds (D192).
const Topic = "imux-plugin"

// CollectionTopic, beside Topic, makes a repository a collection: its top
// folders are plugins, each listed on its own (D196).
const CollectionTopic = "imux-plugin-collection"

// SearchFresh is how long a search's answer is used again (D192).
const SearchFresh = 10 * time.Minute

// maxFound bounds the repositories a search lists; maxSearches the
// searches kept; maxCollections the collections a search reads,
// maxCollected the plugins of each, maxRawManifest a manifest read.
const (
	maxFound       = 50
	maxSearches    = 20
	maxCollections = 5
	maxCollected   = 50
	maxRawManifest = 64 << 10
)

// Found is a repository GitHub's search found, or a plugin of a
// collection (Path, its folder).
type Found struct {
	Owner       string `json:"owner"`
	Repo        string `json:"repo"`
	Path        string `json:"path,omitempty"`
	Description string `json:"description,omitempty"`
	Stars       int    `json:"stars"`
}

// Name is owner/repo[/folder], what installs it.
func (f Found) Name() string {
	if f.Path != "" {
		return f.Owner + "/" + f.Repo + "/" + f.Path
	}
	return f.Owner + "/" + f.Repo
}

// Search asks GitHub for the public repositories with Topic and words
// (its search's own words), the most stars first; a collection's plugins
// take its place, each on its own.
func Search(ctx context.Context, words string) ([]Found, error) {
	q := strings.TrimSpace("topic:" + Topic + " " + SearchKey(words))
	var res struct {
		Items []struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
			Description string   `json:"description"`
			Stars       int      `json:"stargazers_count"`
			Topics      []string `json:"topics"`
			Branch      string   `json:"default_branch"`
		} `json:"items"`
	}
	p := "/search/repositories?q=" + url.QueryEscape(q) + "&sort=stars&order=desc&per_page=" + strconv.Itoa(maxFound)
	if err := getJSON(ctx, p, &res); err != nil {
		return nil, err
	}
	out := []Found{}
	collections := 0
	for _, it := range res.Items {
		if it.Owner.Login == "" || it.Name == "" {
			continue
		}
		f := Found{Owner: it.Owner.Login, Repo: it.Name, Description: it.Description, Stars: it.Stars}
		if slices.Contains(it.Topics, CollectionTopic) && collections < maxCollections {
			collections++
			if fs := collection(ctx, f, it.Branch, words); len(fs) > 0 {
				out = append(out, fs...)
				continue
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// pluginFolder is a collection's folder a plugin can be in: a name at
// its top.
var pluginFolder = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,99}$`)

// collection is the plugins of the collection f at branch (D196): its top
// folders with a manifest, from one request of the API (its tree) and
// their manifests from the raw host; with words, those that have every
// word (all when none has). Nil when the tree cannot be read: f stays a
// repository's row.
func collection(ctx context.Context, f Found, branch, words string) []Found {
	if !validRef(branch) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}
	if err := getJSON(ctx, repoPath(Source{Owner: f.Owner, Repo: f.Repo})+"/git/trees/"+branch+"?recursive=1", &tree); err != nil {
		return nil
	}
	var dirs []string
	for _, e := range tree.Tree {
		if dir, ok := strings.CutSuffix(e.Path, "/"+ManifestFile); ok && e.Type == "blob" && pluginFolder.MatchString(dir) {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	if len(dirs) > maxCollected {
		dirs = dirs[:maxCollected]
	}
	var all, matching []Found
	want := strings.Fields(SearchKey(words))
	for _, d := range dirs {
		m, err := rawManifest(ctx, f, branch, d)
		if err != nil {
			continue
		}
		p := Found{Owner: f.Owner, Repo: f.Repo, Path: d, Description: m.Description, Stars: f.Stars}
		all = append(all, p)
		text := strings.ToLower(strings.Join([]string{m.ID, m.Name, m.Description, d}, " "))
		if !slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(text, w) }) {
			matching = append(matching, p)
		}
	}
	if len(matching) > 0 {
		return matching
	}
	return all
}

// rawManifest reads the manifest in dir of f's repository at branch from
// the raw host, which GitHub's API limit does not count.
func rawManifest(ctx context.Context, f Found, branch, dir string) (*Manifest, error) {
	u := rawBase() + "/" + url.PathEscape(f.Owner) + "/" + url.PathEscape(f.Repo) + "/" + branch + "/" + url.PathEscape(dir) + "/" + ManifestFile
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "i-mux")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxRawManifest+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxRawManifest {
		return nil, fmt.Errorf("%s: larger than %d bytes", u, maxRawManifest)
	}
	m, _, err := Parse(b)
	return m, err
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
