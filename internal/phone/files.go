package phone

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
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
	// MaxDownload is the largest file the phone may download (D131).
	MaxDownload = 25 << 20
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
	m := map[string]any{"text": strings.ToValidUTF8(string(b), "�"), "cut": cut, "size": fi.Size()}
	// Shown whole and as it is: it can be edited (D127).
	if !cut && utf8.Valid(b) {
		m["editable"] = true
		m["hash"] = hashOf(b)
		if bytes.Contains(b, []byte("\r\n")) {
			m["crlf"] = true
		}
	}
	return m, nil
}

// errTooLarge is a file over MaxDownload.
var errTooLarge = errors.New("phone: the file is too large to download")

// downloadFile is rel's name, type and bytes, for the phone to save (D131).
func downloadFile(root, rel string) (map[string]any, error) {
	p, err := inside(root, rel)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errors.New("phone: not a file")
	}
	if fi.Size() > MaxDownload {
		return nil, errTooLarge
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	if len(b) > MaxDownload {
		return nil, errTooLarge
	}
	// The type is the content's, never the name's (D132): a PDF opens on the
	// phone, anything else is only saved, so no page of the app's origin is
	// ever HTML or SVG from a project.
	typ := "application/octet-stream"
	if bytes.HasPrefix(b, []byte("%PDF-")) {
		typ = "application/pdf"
	}
	return map[string]any{"name": filepath.Base(p), "mime": typ, "size": len(b), "data": base64.StdEncoding.EncodeToString(b)}, nil
}

// hashOf is b's SHA-256, as the phone's edits name a file's contents.
func hashOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Errors of a save (D127).
var (
	errChanged = errors.New("phone: the file changed since it was read")
	errNotText = errors.New("phone: not a text file the phone edits")
)

// saveFile writes text to rel, an existing text file inside root, when its
// contents still hash to was (D127): beside it, its mode kept, then renamed
// over it. It gives the new hash.
func saveFile(root, rel, was, text string, crlf bool) (string, error) {
	p, err := inside(root, rel)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || fi.Size() > MaxFileText {
		return "", errNotText
	}
	old, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if len(old) > MaxFileText || bytes.IndexByte(old, 0) >= 0 || !utf8.Valid(old) {
		return "", errNotText
	}
	if hashOf(old) != was {
		return "", errChanged
	}
	if crlf {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	}
	b := []byte(text)
	if len(b) > MaxFileText || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", errNotText
	}
	f, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".imux*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(fi.Mode().Perm()); err != nil {
		return "", err
	}
	if _, err := f.Write(b); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	ok = true
	return hashOf(b), nil
}
