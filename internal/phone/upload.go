package phone

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/clipimage"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// MaxImage is the largest photo a phone may send (D118); the app scales
// its photos to far less.
const MaxImage = 8 << 20

// imageTypes are the photos taken, by their first bytes.
var imageTypes = []struct {
	ext   string
	magic []byte
}{
	{".jpg", []byte{0xff, 0xd8, 0xff}},
	{".png", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}},
	{".webp", []byte("RIFF")},
	{".gif", []byte("GIF8")},
}

// upload takes a photo for an agent (D118): sealed like every message, it
// is kept where pasted images are and its path typed into the agent, as a
// pasted image arrives, without Enter.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	var req struct{ D, M string }
	// Base64 twice (the image in the message, the message sealed) and JSON.
	if err := json.NewDecoder(io.LimitReader(r.Body, MaxImage*2+(1<<20))).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	d, k, code := s.device(r, req.D)
	if d == nil {
		http.Error(w, "not paired", code)
		return
	}
	var c struct {
		Op   string `json:"op"`
		Pane string `json:"pane"`
		Name string `json:"name"`
		Data string `json:"data"`
	}
	if err := OpenChecked(k, d.ID, req.M, &s.guard, s.now(), &c); err != nil || (c.Op != "upload" && c.Op != "put") {
		http.Error(w, "refused", http.StatusUnauthorized)
		return
	}
	s.Store.Touch(d.ID, s.now())
	switch {
	case s.isLocked(d):
		http.Error(w, "locked", http.StatusLocked)
		return
	case d.ReadOnly:
		http.Error(w, "this phone only watches", http.StatusForbidden)
		return
	case d.Guest:
		// A photo is a file on this computer: the owner's (D160).
		http.Error(w, "a guest may not", http.StatusForbidden)
		return
	case c.Op == "put":
		s.put(w, d, k, c.Name, c.Data)
		return
	case s.Images == "":
		http.Error(w, "no photos here", http.StatusNotImplemented)
		return
	}
	ctx := r.Context()
	a := s.agent(ctx, c.Pane)
	if a == nil {
		http.Error(w, "no such agent", http.StatusNotFound)
		return
	}
	data, err := base64.StdEncoding.DecodeString(c.Data)
	if err != nil || len(data) == 0 || len(data) > MaxImage {
		http.Error(w, "bad image", http.StatusBadRequest)
		return
	}
	ext := ""
	for _, t := range imageTypes {
		if bytes.HasPrefix(data, t.magic) {
			ext = t.ext
			break
		}
	}
	if ext == "" {
		http.Error(w, "not an image", http.StatusUnsupportedMediaType)
		return
	}
	p, err := (&clipimage.Reader{Dir: s.Images}).Save(data, ext)
	if err != nil {
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	if err := s.Engine.Send(ctx, c.Pane, clipimage.Text(a.CLI == "antigravity", []string{p}), nil); err != nil {
		http.Error(w, "could not send", http.StatusBadGateway)
		return
	}
	if d.Lock != nil {
		s.keepUnlocked(d.ID)
	}
	s.wake(d.ID)
	w.WriteHeader(http.StatusNoContent)
}

// put keeps a file dropped on another computer's window of this one
// (D218): under Dropped, in a folder of its own with its name cleaned, and
// answers its path, which that window then pastes here.
func (s *Server) put(w http.ResponseWriter, d *Device, k Key, name, data string) {
	if s.Dropped == "" {
		http.Error(w, "no drops here", http.StatusNotImplemented)
		return
	}
	name, ok := DropName(name)
	if !ok {
		http.Error(w, "bad name", http.StatusBadRequest)
		return
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(b) > MaxImage {
		http.Error(w, "bad file", http.StatusBadRequest)
		return
	}
	p, err := keepDropped(s.Dropped, name, b, s.now())
	if err != nil {
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	if d.Lock != nil {
		s.keepUnlocked(d.ID)
	}
	s.wake(d.ID)
	s.reply(w, k, d.ID, map[string]string{"path": p})
}

// DropName is a dropped file's name as kept: its last element, without
// control characters; false for one that names no file.
func DropName(name string) (string, bool) {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || strings.ContainsRune(`<>:"|?*`, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || len(name) > 200 {
		return "", false
	}
	return name, true
}

// keepDropped writes b as dir/<new folder>/name (folders 0700, the file
// 0600) and removes the drops older than clipimage.KeepFor.
func keepDropped(dir, name string, b []byte, now time.Time) (string, error) {
	if err := paths.EnsureDir(dir); err != nil {
		return "", err
	}
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if fi, err := e.Info(); err == nil && e.IsDir() && now.Sub(fi.ModTime()) > clipimage.KeepFor {
				_ = os.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
	}
	sub, err := os.MkdirTemp(dir, now.Format("20060102-150405-"))
	if err != nil {
		return "", err
	}
	p := filepath.Join(sub, name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		_ = os.RemoveAll(sub)
		return "", err
	}
	return p, nil
}
