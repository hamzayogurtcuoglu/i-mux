package phone

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// The project's files on the phone (D119): a folder's entries and a file,
// read only, and only inside the project folder.

// Entry is a folder's entry.
type Entry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir,omitempty"`
	Size int64  `json:"size,omitempty"`
}

// Limits of what the phone is shown.
const (
	MaxEntries   = 2000
	MaxFileText  = 256 << 10
	MaxImageView = 2 << 20
)

var errOutside = errors.New("phone: not inside the project")

// inside is rel (with "/") in root, symlinks resolved, or errOutside.
func inside(root, rel string) (string, error) {
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	clean := path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	if clean == "/.git" || strings.HasPrefix(clean, "/.git/") {
		return "", errOutside
	}
	p, err := filepath.EvalSymlinks(filepath.Join(r, filepath.FromSlash(clean)))
	if err != nil {
		return "", err
	}
	if p != r && !strings.HasPrefix(p, r+string(filepath.Separator)) {
		return "", errOutside
	}
	return p, nil
}

// listDir is rel's entries: folders first, by name; .git left out.
func listDir(root, rel string) ([]Entry, bool, error) {
	p, err := inside(root, rel)
	if err != nil {
		return nil, false, err
	}
	des, err := os.ReadDir(p)
	if err != nil {
		return nil, false, err
	}
	out := make([]Entry, 0, len(des))
	for _, d := range des {
		if d.Name() == ".git" {
			continue
		}
		e := Entry{Name: d.Name(), Dir: d.IsDir()}
		if !e.Dir {
			if fi, err := d.Info(); err == nil {
				if fi.Mode()&os.ModeSymlink != 0 {
					// A link out of the project is not listed: it opens nothing.
					if _, err := inside(root, path.Join(rel, d.Name())); err != nil {
						continue
					}
					if st, err := os.Stat(filepath.Join(p, d.Name())); err == nil {
						e.Dir, fi = st.IsDir(), st
					}
				}
				if !e.Dir {
					e.Size = fi.Size()
				}
			}
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	cut := len(out) > MaxEntries
	if cut {
		out = out[:MaxEntries]
	}
	return out, cut, nil
}

// imageMIME are the images the phone shows as pictures, by extension.
var imageMIME = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".svg": "image/svg+xml",
}

// readFile is rel as the phone shows it: {text, cut} for text, {image:
// data URL} for a picture, {binary: true, size} otherwise.
func readFile(root, rel string) (map[string]any, error) {
	p, err := inside(root, rel)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return nil, errors.New("phone: a folder")
	}
	if mime := imageMIME[strings.ToLower(filepath.Ext(p))]; mime != "" && fi.Size() <= MaxImageView {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		return map[string]any{"image": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b), "size": fi.Size()}, nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, MaxFileText+1)
	n, _ := io.ReadFull(f, b)
	b = b[:n]
	if bytes.IndexByte(b, 0) >= 0 {
		return map[string]any{"binary": true, "size": fi.Size()}, nil
	}
	cut := n > MaxFileText
	if cut {
		b = b[:MaxFileText]
	}
	return map[string]any{"text": strings.ToValidUTF8(string(b), "�"), "cut": cut, "size": fi.Size()}, nil
}
