package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// fakePinger answers with the times given, in turn.
type fakePinger struct {
	times []time.Duration
	older bool
	err   error
	n     int
}

func (f *fakePinger) Ping(context.Context) (time.Duration, bool, error) {
	d := f.times[f.n%len(f.times)]
	f.n++
	return d, f.older, f.err
}

// TestPingPeer (D197): the first answer apart, then the fastest, median and
// slowest of the others; an older i-mux said; a failure is the error.
func TestPingPeer(t *testing.T) {
	i18n.Init("en")
	var out strings.Builder
	p := &fakePinger{times: []time.Duration{180 * time.Millisecond, 30 * time.Millisecond, 10 * time.Millisecond, 20*time.Millisecond + 400*time.Microsecond}}
	if err := pingPeer(context.Background(), &out, "home", p, 4); err != nil {
		t.Fatal(err)
	}
	want := "home: the first answer in 180 ms (with connecting)\nThe other 3: the fastest 10 ms, the median 20 ms, the slowest 30 ms\n"
	if out.String() != want || p.n != 4 {
		t.Errorf("%d pings printed\n%s\nwant\n%s", p.n, out.String(), want)
	}

	out.Reset()
	if err := pingPeer(context.Background(), &out, "home", &fakePinger{times: []time.Duration{200 * time.Microsecond}, older: true}, 1); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.HasPrefix(got, "home: the first answer in 1 ms") || strings.Contains(got, "The other") || !strings.Contains(got, "older") {
		t.Errorf("one ping to an older i-mux:\n%s", got)
	}

	out.Reset()
	err := pingPeer(context.Background(), &out, "home", &fakePinger{times: []time.Duration{0}, err: errors.New("refused\nmore")}, 3)
	if err == nil || err.Error() != "home: refused" || out.Len() != 0 {
		t.Errorf("a failure: %v, printed %q", err, out.String())
	}
}
