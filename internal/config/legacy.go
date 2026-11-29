package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/BurntSushi/toml"
)

// The names i-mux used before it ran on its own engine alone (D87, D128):
// read so that old configs keep working, and nowhere else.

// oldName is the multiplexer i-mux ran on before i-mux-core: the old name
// of the [workspace] section and an old engine.backend.
const oldName = "tmux"

// oldBackend is the engine.backend of the opt-in days (D83) that D87 ended.
const oldBackend = oldName

// oldNames are the sections read under their old names.
type oldNames struct {
	Workspace toml.Primitive `toml:"tmux"` // [workspace] (D128)
}

// read decodes the old-named sections into cfg where the new name is not
// used; with both, the new one wins and the old is reported.
func (o oldNames) read(md toml.MetaData, cfg *Config) []string {
	if !md.IsDefined(oldName) {
		return nil
	}
	if md.IsDefined("workspace") {
		return []string{fmt.Sprintf("[%s] ignored: it is [workspace] now, and [workspace] is set", oldName)}
	}
	if err := md.PrimitiveDecode(o.Workspace, &cfg.Workspace); err != nil {
		return []string{fmt.Sprintf("[%s]: %v", oldName, err)}
	}
	return nil
}

// oldHeader is the old-named section's header line, its comment kept.
var oldHeader = regexp.MustCompile(`(?m)^([ \t]*)\[[ \t]*` + oldName + `[ \t]*\]([ \t]*(#.*)?)$`)

// workspaceHeader is a [workspace] header line.
var workspaceHeader = regexp.MustCompile(`(?m)^[ \t]*\[[ \t]*workspace[ \t]*\]`)

// MigrateFile renames the old-named section's header in the config at path
// to [workspace] (D128): its keys and comments stay. Nothing changes when
// the file is missing, has no old header, or already has [workspace]. It
// reports whether the file changed.
func MigrateFile(path string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	s := string(b)
	if !oldHeader.MatchString(s) || workspaceHeader.MatchString(s) {
		return false, nil
	}
	out := oldHeader.ReplaceAllString(s, "${1}[workspace]${2}")
	if _, _, err := Parse([]byte(out)); err != nil {
		return false, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.toml")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(out); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Chmod(fi.Mode().Perm()); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	// Another imux may have moved it meanwhile: the same result.
	if cur, err := os.ReadFile(path); err != nil || string(cur) != s {
		return false, nil
	}
	return true, os.Rename(tmp.Name(), path)
}
