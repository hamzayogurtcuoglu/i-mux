package peer

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// TestPut (D218, T192.5): a file dropped on a linked window here is kept
// there under its clean name in a folder of its own (0700, the file 0600),
// and its path answered; through a relay's prefix too. A bad name, too big
// a file, a watching or a guest device: refused, nothing kept.
func TestPut(t *testing.T) {
	for _, relay := range []bool{false, true} {
		drops := filepath.Join(t.TempDir(), "dropped")
		st := &phone.Store{Dir: t.TempDir()}
		s := &phone.Server{Store: st, Engine: &engine{name: "fix"}, Computer: "ahmet-pc", Dropped: drops, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
		h := s.Handler()
		prefix := ""
		if relay {
			prefix = "/r/AAAAAAAAAAAAAAAAAAAAAA"
			inner := h
			h = http.StripPrefix(prefix, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Header.Set("X-Imux-Relay", "v1")
				inner.ServeHTTP(w, r)
			}))
		}
		srv := httptest.NewServer(h)
		o := &other{st: st, url: srv.URL + prefix}
		ctx := context.Background()
		parse := func(guest bool) Link {
			link := o.link(t, guest)
			if relay { // the app's link, as a relay gives it
				link = "https://u.github.io/app/#c=" + o.url + "/&p=" + strings.SplitN(link, "#p=", 2)[1]
			}
			l, err := ParseLink(link)
			if err != nil {
				t.Fatal(err)
			}
			return l
		}
		l := parse(false)
		c, err := Pair(ctx, nil, l, "mac")
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Put(ctx, `..\evil/report 1.txt`, []byte("hello"))
		if err != nil {
			t.Fatalf("relay %v: %v", relay, err)
		}
		if filepath.Base(p) != "report 1.txt" || filepath.Dir(filepath.Dir(p)) != drops {
			t.Errorf("kept at %q", p)
		}
		if b, err := os.ReadFile(p); err != nil || string(b) != "hello" {
			t.Errorf("kept %q %v", b, err)
		}
		if fi, err := os.Stat(filepath.Dir(p)); err != nil || (os.PathSeparator == '/' && fi.Mode().Perm() != 0o700) {
			t.Errorf("its folder: %v %v", fi, err)
		}
		for _, name := range []string{"", "..", "a/..", "\x01\x02"} {
			if _, err := c.Put(ctx, name, []byte("x")); err == nil {
				t.Errorf("name %q taken", name)
			}
		}
		if _, err := c.Put(ctx, "big.bin", bytes.Repeat([]byte{1}, phone.MaxImage+1)); !errors.Is(err, ErrTooBig) {
			t.Errorf("too big: %v", err)
		}
		_ = st.SetReadOnly(c.ID, true)
		if _, err := c.Put(ctx, "w.txt", []byte("x")); err == nil {
			t.Error("a watching device put a file")
		}
		g, err := Pair(ctx, nil, parse(true), "guest")
		if err != nil {
			t.Fatal(err)
		}
		_ = st.SetReadOnly(g.ID, false)
		if _, err := g.Put(ctx, "g.txt", []byte("x")); err == nil {
			t.Error("a guest put a file")
		}
		ents, _ := os.ReadDir(drops)
		if len(ents) != 1 {
			t.Errorf("relay %v: %d drops kept", relay, len(ents))
		}
		close(s.Done)
		srv.Close()
	}
}
