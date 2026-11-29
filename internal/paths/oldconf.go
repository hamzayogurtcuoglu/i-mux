package paths

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/hamzayogurtcuoglu/i-mux/internal/oldnames"
)

// MoveOldConfs moves the engine's files in Home from their old names
// (D128): the user's own local config is renamed to EngineLocal unless one
// is there already (then the old is left as it is), and the old generated
// config is removed, as EngineConf replaces it.
func MoveOldConfs() error {
	var errs []error
	old := filepath.Join(Home(), oldnames.LocalConfFile)
	if _, err := os.Lstat(old); err == nil {
		if _, err := os.Lstat(EngineLocal()); errors.Is(err, os.ErrNotExist) {
			errs = append(errs, os.Rename(old, EngineLocal()))
		}
	}
	if err := os.Remove(filepath.Join(Home(), oldnames.ConfFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
