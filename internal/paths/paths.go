// Package paths resolves imux's home directory (IMUX_HOME or ~/.imux) and the
// files inside it, and creates them with private permissions.
package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

const (
	// DirMode is used for every directory imux creates.
	DirMode os.FileMode = 0o700
	// FileMode is used for every file imux creates.
	FileMode os.FileMode = 0o600
)

// TightenHome makes Home 0700 when it exists and is looser (D215). It is
// called once at startup, in place of the umask 077 imux once set, which
// every pane, agent and git command inherited: i-mux leaves the umask to the
// user and keeps its own files private by their modes (DirMode, FileMode)
// inside this folder.
func TightenHome() {
	fi, err := os.Lstat(Home())
	if err != nil || !fi.IsDir() || !sysx.PermBits || fi.Mode().Perm()&0o077 == 0 {
		return
	}
	_ = os.Chmod(Home(), DirMode)
}

// UserHome returns $HOME (%USERPROFILE% on Windows), falling back to
// os.UserHomeDir.
func UserHome() string {
	if h := os.Getenv(sysx.HomeEnv); h != "" {
		return h
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "/"
	}
	return h
}

// Home returns imux's state directory: $IMUX_HOME, or ~/.imux.
func Home() string {
	if h := os.Getenv("IMUX_HOME"); h != "" {
		return filepath.Clean(h)
	}
	return filepath.Join(UserHome(), ".imux")
}

// Files inside Home.
func Config() string         { return filepath.Join(Home(), "config.toml") }
func State() string          { return filepath.Join(Home(), "state.json") }
func StateLock() string      { return filepath.Join(Home(), "state.lock") }
func EngineConf() string     { return filepath.Join(Home(), "engine.conf") }
func EngineLocal() string    { return filepath.Join(Home(), "engine.local.conf") }
func WatchPid() string       { return filepath.Join(Home(), "watch.pid") }
func WatchLog() string       { return filepath.Join(Home(), "watch.log") }
func Handoffs() string       { return filepath.Join(Home(), "handoffs") }
func Images() string         { return filepath.Join(Home(), "images") }
func Dropped() string        { return filepath.Join(Home(), "dropped") } // files dropped on a linked window here (D218)
func Remote() string         { return filepath.Join(Home(), "remote") }  // here agents' folders (D170)
func Launch() string         { return filepath.Join(Home(), "launch") }
func BusDir() string         { return filepath.Join(Home(), "bus") }
func Activity() string       { return filepath.Join(Home(), "activity.json") }
func PruneStamp() string     { return filepath.Join(Home(), ".pruned") }
func FoldersCache() string   { return filepath.Join(Home(), "folders.json") }
func WorkspaceFile() string  { return filepath.Join(Home(), "workspace.json") }
func ClaudeSettings() string { return filepath.Join(Home(), "claude-settings.json") }
func ClaudeUsage() string    { return filepath.Join(Home(), "usage", "claude.json") }

// ClaudeUsageOf is the reading of Claude's account in environment env
// (D214): ClaudeUsage for none, usage/claude@<env>.json for one.
func ClaudeUsageOf(env string) string {
	if env == "" {
		return ClaudeUsage()
	}
	return filepath.Join(Home(), "usage", "claude@"+env+".json")
}
func Tools() string { return filepath.Join(Home(), "tools") }
func Web() string   { return filepath.Join(Home(), "web") }
func Menus() string { return filepath.Join(Home(), "menus") }

// Ensure creates Home and its subdirectories with DirMode. Existing
// directories that are too permissive are tightened.
func Ensure() error {
	for _, d := range []string{Home(), Handoffs(), Launch()} {
		if err := EnsureDir(d); err != nil {
			return err
		}
	}
	return nil
}

// EnsureDir creates dir (and parents) with DirMode and makes sure dir itself
// is not group/world accessible.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if sysx.PermBits && fi.Mode().Perm()&0o077 != 0 {
		return os.Chmod(dir, DirMode)
	}
	return nil
}

// WriteFile atomically writes data to path with FileMode: temp file in the
// same directory, fsync, rename.
func WriteFile(path string, data []byte) error { return writeFile(path, data, true) }

// WriteScratch is WriteFile for what is good for seconds only: a reader
// sees the old file or the new one, never a part, but the data is not
// forced to the disk (D249).
func WriteScratch(path string, data []byte) error { return writeFile(path, data, false) }

func writeFile(path string, data []byte, sync bool) error {
	dir := filepath.Dir(path)
	if err := EnsureDir(dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if err := f.Chmod(FileMode); err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if sync {
		if err := f.Sync(); err != nil {
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	// On Windows a reader of path makes the rename wait (sysx.Rename).
	if err := sysx.Rename(tmp, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// Shorten replaces the user's home directory prefix with "~" for display.
func Shorten(p string) string {
	h := UserHome()
	if h == "" || h == "/" {
		return p
	}
	if p == h {
		return "~"
	}
	if strings.HasPrefix(p, h+string(filepath.Separator)) {
		return "~" + p[len(h):]
	}
	return p
}

// IsNotExist reports whether err means a missing file.
func IsNotExist(err error) bool { return errors.Is(err, os.ErrNotExist) }
