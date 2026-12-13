// Package plugintest is a fake GitHub for the plugins' tests (D191): the
// API's repository, commit and tarball answers, and the search of a topic.
package plugintest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // a commit's id, as git's
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// File is a file of a fake repository: its text and mode (0o644 when 0),
// or a link to Link.
type File struct {
	Body string
	Mode int64
	Link string
}

// Repo is a fake repository as search lists it.
type Repo struct {
	Owner, Name string
	Description string
	Stars       int
	Topics      []string
	Default     string            // its default branch
	refs        map[string]string // a branch or tag → its commit
}

// GitHub is the fake: Server.URL is its API's address.
type GitHub struct {
	*httptest.Server
	mu       sync.Mutex
	repos    map[string]*Repo
	archives map[string][]byte // owner/repo@commit → its tarball
	// Limited makes every request refused as GitHub's limit does.
	Limited bool
	// Requests are the paths asked for, in order.
	Requests []string
	n        int
}

// New starts a fake GitHub, closed with the test.
func New(t testing.TB) *GitHub {
	g := &GitHub{repos: map[string]*Repo{}, archives: map[string][]byte{}}
	g.Server = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.Close)
	return g
}

// Push makes a commit of files on owner/repo's branch (the default branch
// when it is the repository's first) and returns its id.
func (g *GitHub) Push(owner, repo, branch string, files map[string]File) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := owner + "/" + repo
	r := g.repos[key]
	if r == nil {
		r = &Repo{Owner: owner, Name: repo, Default: branch, refs: map[string]string{}, Topics: []string{"imux-plugin"}}
		g.repos[key] = r
	}
	g.n++
	sum := sha1.Sum(fmt.Appendf(nil, "%s %d", key, g.n)) //nolint:gosec // an id
	commit := hex.EncodeToString(sum[:])
	r.refs[branch] = commit
	g.archives[key+"@"+commit] = Tarball(owner+"-"+repo+"-"+commit[:7], files)
	return commit
}

// Tag points tag at commit in owner/repo.
func (g *GitHub) Tag(owner, repo, tag, commit string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.repos[owner+"/"+repo].refs[tag] = commit
}

// SetArchive replaces commit's tarball (a broken one, a large one).
func (g *GitHub) SetArchive(owner, repo, commit string, b []byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.archives[owner+"/"+repo+"@"+commit] = b
}

// Describe sets what search says of owner/repo.
func (g *GitHub) Describe(owner, repo, description string, stars int, topics ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	r := g.repos[owner+"/"+repo]
	r.Description, r.Stars = description, stars
	if len(topics) > 0 {
		r.Topics = topics
	}
}

// Asked is how many requests went to paths starting with prefix.
func (g *GitHub) Asked(prefix string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, p := range g.Requests {
		if strings.HasPrefix(p, prefix) {
			n++
		}
	}
	return n
}

func (g *GitHub) serve(w http.ResponseWriter, req *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Requests = append(g.Requests, req.URL.Path)
	if g.Limited {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "4102444800") // 2100-01-01
		http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
		return
	}
	if req.URL.Path == "/search/repositories" {
		g.search(w, req)
		return
	}
	parts := strings.Split(strings.TrimPrefix(req.URL.Path, "/repos/"), "/")
	if !strings.HasPrefix(req.URL.Path, "/repos/") || len(parts) < 2 {
		http.NotFound(w, req)
		return
	}
	r := g.repos[parts[0]+"/"+parts[1]]
	if r == nil {
		http.NotFound(w, req)
		return
	}
	switch rest := parts[2:]; {
	case len(rest) == 0:
		writeJSON(w, map[string]any{"full_name": r.Owner + "/" + r.Name, "default_branch": r.Default})
	case len(rest) >= 2 && rest[0] == "commits":
		ref := strings.Join(rest[1:], "/")
		commit, ok := r.refs[ref]
		if !ok && len(ref) == 40 && g.archives[parts[0]+"/"+parts[1]+"@"+ref] != nil {
			commit, ok = ref, true
		}
		if !ok { // GitHub's answer for a ref that names no commit
			http.Error(w, `{"message":"No commit found for SHA: `+ref+`"}`, http.StatusUnprocessableEntity)
			return
		}
		writeJSON(w, map[string]any{"sha": commit})
	case len(rest) == 2 && rest[0] == "tarball":
		b, ok := g.archives[parts[0]+"/"+parts[1]+"@"+rest[1]]
		if !ok {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Content-Type", "application/x-gzip")
		_, _ = w.Write(b)
	default:
		http.NotFound(w, req)
	}
}

// search answers /search/repositories?q=topic:<t> [words], the most stars
// first: the repositories with the topic whose name or description has
// every word.
func (g *GitHub) search(w http.ResponseWriter, req *http.Request) {
	topic, words := "", []string{}
	for _, f := range strings.Fields(req.URL.Query().Get("q")) {
		if t, ok := strings.CutPrefix(f, "topic:"); ok {
			topic = t
		} else {
			words = append(words, strings.ToLower(f))
		}
	}
	var found []*Repo
	for _, r := range g.repos {
		text := strings.ToLower(r.Owner + "/" + r.Name + " " + r.Description)
		if slices.Contains(r.Topics, topic) && !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			found = append(found, r)
		}
	}
	slices.SortFunc(found, func(a, b *Repo) int {
		if a.Stars != b.Stars {
			return b.Stars - a.Stars
		}
		return strings.Compare(a.Owner+"/"+a.Name, b.Owner+"/"+b.Name)
	})
	items := []map[string]any{}
	for _, r := range found {
		items = append(items, map[string]any{
			"full_name": r.Owner + "/" + r.Name, "name": r.Name, "owner": map[string]any{"login": r.Owner},
			"description": r.Description, "stargazers_count": r.Stars, "topics": r.Topics,
			"html_url": "https://github.com/" + r.Owner + "/" + r.Name, "default_branch": r.Default,
		})
	}
	writeJSON(w, map[string]any{"total_count": len(items), "items": items})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Tarball is a gzipped tar as GitHub's: a pax global header with the
// commit, then every file under top/.
func Tarball(top string, files map[string]File) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": top}}))
	must(tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: top + "/", Mode: 0o755}))
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		f := files[n]
		name := n
		if !strings.HasPrefix(n, "/") && !strings.HasPrefix(n, "../") {
			name = top + "/" + n
		}
		switch {
		case f.Link != "":
			must(tw.WriteHeader(&tar.Header{Typeflag: tar.TypeSymlink, Name: name, Linkname: f.Link, Mode: 0o777}))
		default:
			mode := f.Mode
			if mode == 0 {
				mode = 0o644
			}
			must(tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: mode, Size: int64(len(f.Body))}))
			_, err := tw.Write([]byte(f.Body))
			must(err)
		}
	}
	must(tw.Close())
	must(gz.Close())
	return buf.Bytes()
}
