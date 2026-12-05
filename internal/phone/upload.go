package phone

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"

	"github.com/hamzayogurtcuoglu/i-mux/internal/clipimage"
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
		Data string `json:"data"`
	}
	if err := OpenChecked(k, d.ID, req.M, &s.guard, s.now(), &c); err != nil || c.Op != "upload" {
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
