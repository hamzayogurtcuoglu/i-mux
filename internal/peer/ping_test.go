package peer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestPing (D197): a computer of this version answers ping, through a relay
// too; an older one's 400 is a way there and back all the same; a refusal
// is an error.
func TestPing(t *testing.T) {
	testutil.Isolate(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, relay := range []bool{false, true} {
		o := serve(t, relay)
		link := o.link(t, false)
		l, err := ParseLink(link)
		if relay {
			// As TestPair: a test relay's link is the app's, on loopback.
			l, err = ParseLink("https://u.github.io/app/#c=" + o.url + "/&p=" + strings.SplitN(link, "#p=", 2)[1])
		}
		if err != nil {
			t.Fatal(err)
		}
		c, err := Pair(ctx, nil, l, "i-mux on test")
		if err != nil {
			t.Fatal(err)
		}
		d, older, err := c.Ping(ctx)
		// 0 is a time too: Windows' clock moves every 0.5 ms or so, and a
		// ping on loopback can end within one step of it.
		if err != nil || older || d < 0 {
			t.Errorf("relay %v: %v %v %v", relay, d, older, err)
		}
		if err := o.st.Forget(c.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := c.Ping(ctx); !IsRefused(err) {
			t.Errorf("relay %v: a forgotten pairing's ping: %v", relay, err)
		}
	}

	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer old.Close()
	c := &Client{Base: old.URL + "/", ID: "dev", Key: newKey(t)}
	if _, older, err := c.Ping(ctx); err != nil || !older {
		t.Errorf("an older computer: older %v, %v", older, err)
	}
}

// TestIsNoAnswer (D197): no answer is worth sending again; a refusal and a
// request given up here are not.
func TestIsNoAnswer(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	c := &Client{Base: gone.URL + "/", ID: "dev", Key: newKey(t)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Cmd(ctx, map[string]any{"op": "ping"}); !IsNoAnswer(err) {
		t.Errorf("a computer that is not there: %v", err)
	}
	if IsNoAnswer(ErrRefused) || IsNoAnswer(errBadRequest) || IsNoAnswer(nil) {
		t.Error("a refusal counted as no answer")
	}
	done, stop := context.WithCancel(context.Background())
	stop()
	if err := c.Cmd(done, map[string]any{"op": "ping"}); IsNoAnswer(err) || !errors.Is(err, context.Canceled) {
		t.Errorf("a request given up here: %v", err)
	}
}

func newKey(t *testing.T) phone.Key {
	t.Helper()
	k, err := phone.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}
