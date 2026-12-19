package plugin

import (
	"archive/tar"
	"compress/gzip"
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

// The limits an archive is read with (D191).
const (
	MaxArchive  = 20 << 20  // the download
	MaxFiles    = 5000      // the plugin's files
	maxUnpacked = 200 << 20 // the archive unpacked: a compressed bomb stops here
)

// GitHub is where plugins are installed from: GitHub's API. Tests point it
// at a fake (httptest); IMUX_PLUGIN_GITHUB does the same for the e2e
// tests, as IMUX_UPDATE_URL does for updates.
var GitHub = apiGitHub

const apiGitHub = "https://api.github.com"

func githubBase() string {
	if u := os.Getenv("IMUX_PLUGIN_GITHUB"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return GitHub
}

// rawBase is where a repository's files are read one by one (D196):
// GitHub's raw host, or a fake GitHub's /raw.
func rawBase() string {
	if b := githubBase(); b != apiGitHub {
		return b + "/raw"
	}
	return "https://raw.githubusercontent.com"
}

// Source is where a plugin is installed from: a GitHub repository and the
// folder of its manifest in it.
type Source struct {
	Owner, Repo string
	Sub         string // "" the repository's root, else "plugins/x"
	Ref         string // a ref the link named (github.com/o/r/tree/<ref>/…)
}

// String is the source as plugins.json keeps it: owner/repo[/sub].
func (s Source) String() string {
	if s.Sub == "" {
		return s.Owner + "/" + s.Repo
	}
	return s.Owner + "/" + s.Repo + "/" + s.Sub
}

var (
	repoName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
	// gitRef is a branch, tag or commit that can go in a URL's path.
	gitRef   = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./-]{0,199}$`)
	commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// ParseSource reads owner/repo[/sub…], or a GitHub link to a repository or
// one of its folders (https://github.com/o/r, …/tree/<ref>/<sub>).
func ParseSource(s string) (Source, error) {
	bad := fmt.Errorf("not a GitHub repository: %q (owner/repo, owner/repo/folder or a github.com link)", s)
	t := strings.TrimSpace(s)
	link := false
	for _, p := range []string{"https://", "http://"} {
		if strings.HasPrefix(t, p) {
			t, link = strings.TrimPrefix(t, p), true
		}
	}
	if h, ok := strings.CutPrefix(t, "www."); ok {
		t = h
	}
	if h, ok := strings.CutPrefix(t, "github.com/"); ok {
		t, link = h, true
	} else if link {
		return Source{}, bad
	}
	if i := strings.IndexAny(t, "?#"); i >= 0 {
		t = t[:i]
	}
	parts := strings.Split(strings.Trim(t, "/"), "/")
	if len(parts) < 2 {
		return Source{}, bad
	}
	src := Source{Owner: parts[0], Repo: strings.TrimSuffix(parts[1], ".git")}
	rest := parts[2:]
	if link && len(rest) >= 2 && (rest[0] == "tree" || rest[0] == "blob") {
		src.Ref, rest = rest[1], rest[2:]
		if rest0 := len(rest); rest0 > 0 && rest[rest0-1] == ManifestFile {
			rest = rest[:rest0-1]
		}
	} else if link && len(rest) > 0 {
		return Source{}, bad
	}
	if !repoName.MatchString(src.Owner) || !repoName.MatchString(src.Repo) || src.Owner == "." || src.Owner == ".." ||
		src.Repo == "." || src.Repo == ".." || (src.Ref != "" && !validRef(src.Ref)) {
		return Source{}, bad
	}
	for _, p := range rest {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, `\:`) {
			return Source{}, bad
		}
	}
	src.Sub = strings.Join(rest, "/")
	return src, nil
}

func validRef(r string) bool {
	return gitRef.MatchString(r) && !strings.Contains(r, "..") && !strings.HasSuffix(r, "/")
}

// Staged is a plugin downloaded and unpacked beside the installed ones,
// not installed yet: shown to the user, then Install or Discard.
type Staged struct {
	Source   Source
	Ref      string // the ref asked for ("" the default branch)
	Commit   string
	Dir      string // its folder, beside the installed ones
	Manifest *Manifest
	Warnings []string
	Problem  *Problem // why it would not run here (Check)
	root     string   // what Discard removes
}

// Discard removes the download.
func (st *Staged) Discard() {
	if st != nil && st.root != "" {
		_ = os.RemoveAll(st.root)
	}
}

// LimitError is GitHub refusing more requests for a while.
type LimitError struct{ Until time.Time }

func (e *LimitError) Error() string {
	if e.Until.IsZero() {
		return "GitHub refused: its limit of requests without a sign-in is reached; try again later"
	}
	return "GitHub refused: its limit of requests without a sign-in is reached until " + e.Until.Local().Format("15:04")
}

// client is the HTTP client plugins are fetched with.
var client = &http.Client{Timeout: 2 * time.Minute}

// get asks GitHub's API for p; the caller closes the body.
func get(ctx context.Context, p, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubBase()+p, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "i-mux")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	defer func() { _ = resp.Body.Close() }()
	if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) &&
		resp.Header.Get("X-RateLimit-Remaining") == "0" {
		le := &LimitError{}
		if n, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			le.Until = time.Unix(n, 0)
		}
		return nil, le
	}
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, errNotFound
	case http.StatusUnprocessableEntity: // a ref that names no commit
		return nil, errNoCommit
	}
	return nil, fmt.Errorf("GitHub: %s", resp.Status)
}

var (
	errNotFound = errors.New("not found")
	errNoCommit = errors.New("no such commit")
)

// getJSON reads GitHub's answer for p into v.
func getJSON(ctx context.Context, p string, v any) error {
	resp, err := get(ctx, p, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}

func repoPath(src Source) string {
	return "/repos/" + url.PathEscape(src.Owner) + "/" + url.PathEscape(src.Repo)
}

// Resolve is the commit ref names in src's repository, the default
// branch's when ref is "".
func Resolve(ctx context.Context, src Source, ref string) (string, error) {
	if ref == "" {
		var repo struct {
			DefaultBranch string `json:"default_branch"`
		}
		if err := getJSON(ctx, repoPath(src), &repo); err != nil {
			if errors.Is(err, errNotFound) {
				return "", fmt.Errorf("no GitHub repository %s/%s (or it is private)", src.Owner, src.Repo)
			}
			return "", err
		}
		ref = repo.DefaultBranch
	}
	if !validRef(ref) {
		return "", fmt.Errorf("not a branch, tag or commit: %q", ref)
	}
	var c struct {
		SHA string `json:"sha"`
	}
	if err := getJSON(ctx, repoPath(src)+"/commits/"+ref, &c); err != nil {
		switch {
		case errors.Is(err, errNoCommit):
			return "", fmt.Errorf("%s/%s has no branch, tag or commit %q", src.Owner, src.Repo, ref)
		case errors.Is(err, errNotFound):
			return "", fmt.Errorf("no GitHub repository %s/%s (or it is private)", src.Owner, src.Repo)
		}
		return "", err
	}
	if !commitID.MatchString(c.SHA) {
		return "", fmt.Errorf("GitHub answered no commit for %q", ref)
	}
	return c.SHA, nil
}

// Fetch downloads src at ref's commit into a folder beside the installed
// plugins and reads its manifest. The caller shows it, then Installs or
// Discards it.
func (s *Store) Fetch(ctx context.Context, src Source, ref string) (*Staged, error) {
	if ref == "" {
		ref = src.Ref
	}
	commit, err := Resolve(ctx, src, ref)
	if err != nil {
		return nil, err
	}
	return s.download(ctx, src, ref, commit)
}

// download is Fetch once the commit is known.
func (s *Store) download(ctx context.Context, src Source, ref, commit string) (*Staged, error) {
	if err := paths.EnsureDir(filepath.Join(s.Home, "plugins")); err != nil { // private, as ~/.imux (D215)
		return nil, err
	}
	root, err := os.MkdirTemp(filepath.Join(s.Home, "plugins"), ".install-")
	if err != nil {
		return nil, err
	}
	st := &Staged{Source: src, Ref: ref, Commit: commit, Dir: filepath.Join(root, "plugin"), root: root}
	fail := func(err error) (*Staged, error) {
		st.Discard()
		return nil, err
	}
	resp, err := get(ctx, repoPath(src)+"/tarball/"+commit, "application/vnd.github+json")
	if err != nil {
		return fail(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength > MaxArchive {
		return fail(fmt.Errorf("the archive of %s is larger than %d MB", src, MaxArchive>>20))
	}
	if err := unpack(resp.Body, src.Sub, st.Dir); err != nil {
		return fail(fmt.Errorf("the archive of %s: %w", src, err))
	}
	m, warnings, err := s.load(st.Dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		where := "the repository's root"
		if src.Sub != "" {
			where = src.Sub
		}
		return fail(fmt.Errorf("%s has no %s in %s", src.Owner+"/"+src.Repo, ManifestFile, where))
	case err != nil:
		return fail(err)
	}
	st.Manifest, st.Warnings, st.Problem = m, warnings, s.Check(m)
	return st, nil
}

// counter fails a read past its limit.
type counter struct {
	r     io.Reader
	n     int64
	limit int64
	err   error
}

func (c *counter) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	if c.n > c.limit {
		return n, c.err
	}
	return n, err
}

// unpack reads a GitHub tarball (one top folder, owner-repo-commit/) and
// writes the files under sub into dir: folders and regular files only,
// within the limits; anything else is an error and dir is left partial
// (Fetch removes it).
func unpack(r io.Reader, sub, dir string) error {
	gz, err := gzip.NewReader(&counter{r: r, limit: MaxArchive, err: fmt.Errorf("larger than %d MB", MaxArchive>>20)})
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(&counter{r: gz, limit: maxUnpacked, err: fmt.Errorf("larger than %d MB unpacked", maxUnpacked>>20)})
	files := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, tar.ErrInsecurePath) && h != nil { // Go's own check (GODEBUG tarinsecurepath)
			return fmt.Errorf("a path out of its folder: %q", h.Name)
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader { // the commit's id, git archive's
			continue
		}
		name := strings.TrimSuffix(h.Name, "/")
		if strings.HasPrefix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") {
			return fmt.Errorf("a path out of its folder: %q", h.Name)
		}
		// Drop the top folder, then keep what is under sub.
		_, rest, _ := strings.Cut(name, "/")
		if sub != "" {
			r, ok := strings.CutPrefix(rest, sub)
			if !ok || (r != "" && r[0] != '/') {
				continue
			}
			rest = r
		}
		rest = strings.TrimPrefix(rest, "/")
		if rest == "" {
			continue
		}
		local := filepath.FromSlash(rest)
		if !filepath.IsLocal(local) || strings.ContainsAny(rest, `\:`) {
			return fmt.Errorf("a path out of its folder: %q", h.Name)
		}
		dst := filepath.Join(dir, local)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if files++; files > MaxFiles {
				return fmt.Errorf("more than %d files", MaxFiles)
			}
			if err := write(tr, dst, os.FileMode(h.Mode).Perm()|0o600); err != nil {
				return err
			}
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("a link: %q", rest)
		default:
			return fmt.Errorf("an entry of another kind: %q", rest)
		}
	}
	// Read to the end: gzip checks its sum there, so a cut download fails.
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755) // nothing under sub: the manifest is missing
}

func write(r io.Reader, dst string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	w, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// Install puts st in place of the plugin of its id (renamed, so a failure
// leaves the old one as it was) and records it. A linked plugin of the
// same id, or one from another source, is refused.
func (s *Store) Install(st *Staged) (Plugin, error) {
	defer st.Discard()
	id := st.Manifest.ID
	old, ok, err := s.Get(id)
	if err != nil {
		return Plugin{}, err
	}
	if err := clash(st, old, ok); err != nil {
		return Plugin{}, err
	}
	dst := s.Dir(id)
	aside := ""
	if _, err := os.Lstat(dst); err == nil {
		aside = filepath.Join(st.root, "old")
		if err := os.Rename(dst, aside); err != nil {
			return Plugin{}, err
		}
	}
	if err := os.Rename(st.Dir, dst); err != nil {
		if aside != "" {
			_ = os.Rename(aside, dst)
		}
		return Plugin{}, err
	}
	r := Installed{ID: id, Source: st.Source.String(), Ref: st.Ref, Commit: st.Commit, At: s.now().Unix()}
	if ok {
		r.Disabled = old.Disabled
	}
	if err := s.put(r); err != nil {
		_ = os.RemoveAll(dst)
		if aside != "" {
			_ = os.Rename(aside, dst)
		}
		return Plugin{}, err
	}
	return s.read(r), nil
}

// Clash is why st is not installed over the plugin of its id: a linked
// one, or one from another source (nil: it can be).
func (s *Store) Clash(st *Staged) error {
	old, ok, err := s.Get(st.Manifest.ID)
	if err != nil {
		return err
	}
	return clash(st, old, ok)
}

func clash(st *Staged, old Plugin, ok bool) error {
	if ok && (old.Linked != "" || old.Source != st.Source.String()) {
		return fmt.Errorf("a plugin %q is installed already (from %s): remove it first", st.Manifest.ID, old.From())
	}
	return nil
}

// FetchUpdate downloads the newest commit of installed plugin id's ref and
// source; nil when it has that commit already. A linked plugin is never
// updated.
func (s *Store) FetchUpdate(ctx context.Context, id string) (*Staged, error) {
	p, ok, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("no plugin %q is installed", id)
	}
	if p.Linked != "" {
		return nil, fmt.Errorf("%s is linked (%s): it is updated where it is", id, p.Linked)
	}
	src, err := ParseSource(p.Source)
	if err != nil {
		return nil, err
	}
	commit, err := Resolve(ctx, src, p.Ref)
	if err != nil {
		return nil, err
	}
	if commit == p.Commit {
		return nil, nil
	}
	st, err := s.download(ctx, src, p.Ref, commit)
	if err != nil {
		return nil, err
	}
	if st.Manifest.ID != id {
		st.Discard()
		return nil, fmt.Errorf("%s's newest commit is plugin %q, not %q", src, st.Manifest.ID, id)
	}
	return st, nil
}
