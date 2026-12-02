// Package search finds text in a project's files, the way an editor's search
// view does (ARCHITECTURE D26, D140, §9.3 "Search in the side panel"), and
// replaces what it found.
package search

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/folders"
)

// Limits.
const (
	MaxFileBytes = 2 << 20
	MaxMatches   = 10000
	MaxFiles     = 50000
)

// Match is one match: a line can have several.
type Match struct {
	Path string // relative to the project folder, with "/"
	Line int    // from 1
	Col  int    // rune offset of the match in Text
	Len  int    // match length in runes
	Text string // the whole line (no line end, no BOM)
}

// Files lists the project's files, relative to dir: git's tracked and
// untracked (not ignored) files in a repository, else a walk that skips the
// explorer's skip list and, unless showHidden, hidden folders. The always
// hidden names (.git, .DS_Store ...) are left out (§9.3 "Explorer title and
// hidden files").
func Files(ctx context.Context, dir string, showHidden bool) []string {
	gitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(gitCtx, "git", "-C", dir, "ls-files", "-co", "--exclude-standard", "-z")
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0") // a read: never .git/index.lock
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil // stopped: no walk to do instead
	}
	if err == nil {
		var files []string
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" && len(files) < MaxFiles && !folders.ExcludedPath(f) {
				files = append(files, f)
			}
		}
		sort.Strings(files)
		return files
	}
	var files []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
		if err != nil || len(files) >= MaxFiles {
			return filepath.SkipDir
		}
		if p == dir {
			return nil
		}
		// Hidden files are found as before; hidden folders only while
		// hidden files are shown.
		if folders.Hidden(d.Name(), d.IsDir(), showHidden || !d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if rel, err := filepath.Rel(dir, p); err == nil {
			files = append(files, filepath.ToSlash(rel)) // as git lists them
		}
		return nil
	})
	sort.Strings(files)
	return files
}
