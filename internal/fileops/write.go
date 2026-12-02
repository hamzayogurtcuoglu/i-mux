package fileops

import (
	"os"
	"path/filepath"
)

// WriteKeep writes data to the file at path as an editor saves it: through
// a temporary file beside it, renamed over it, its mode kept and a link
// followed. Where that cannot be done (a folder not ours to write in, a
// file another program holds open on Windows) it writes the file in place.
func WriteKeep(path string, data []byte) error {
	real := Target(path)
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(real); err == nil {
		mode = fi.Mode().Perm()
	} else if dir := filepath.Dir(real); !exists(dir) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(real), "."+filepath.Base(real)+".imux-*")
	if err != nil {
		return os.WriteFile(real, data, mode)
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil && cerr == nil {
		_ = os.Chmod(name, mode)
		if err := os.Rename(name, real); err == nil {
			return nil
		}
	}
	_ = os.Remove(name)
	if werr != nil {
		return werr
	}
	return os.WriteFile(real, data, mode)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Target is the file a path names: links followed, to a file that may not
// be there yet (a link made before its target was written).
func Target(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	p := path
	for range 40 {
		fi, err := os.Lstat(p)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			return p
		}
		to, err := os.Readlink(p)
		if err != nil {
			return p
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(p), to)
		}
		p = to
	}
	return p
}
