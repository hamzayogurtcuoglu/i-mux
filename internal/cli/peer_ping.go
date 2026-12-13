package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
)

// pinger is a linked computer that answers a ping (peer.Client; tests
// replace it).
type pinger interface {
	Ping(ctx context.Context) (time.Duration, bool, error)
}

// pingTimeout is the longest one ping waits.
const pingTimeout = 15 * time.Second

// pingPeer measures the way to a linked computer and back (D197): n pings,
// one after another over the same connection; the first, which includes
// connecting, is said apart from the others' fastest, median and slowest.
func pingPeer(ctx context.Context, w io.Writer, name string, p pinger, n int) error {
	var ds []time.Duration
	older := false
	for range n {
		pctx, cancel := context.WithTimeout(ctx, pingTimeout)
		d, old, err := p.Ping(pctx)
		cancel()
		if err != nil {
			return fmt.Errorf("%s: %s", name, peer.Describe(err))
		}
		older = older || old
		ds = append(ds, d)
	}
	fmt.Fprintln(w, i18n.T("peer.ping_first", name, ms(ds[0])))
	if rest := ds[1:]; len(rest) > 0 {
		slices.Sort(rest)
		fmt.Fprintln(w, i18n.T("peer.ping_rest", len(rest), ms(rest[0]), ms(rest[len(rest)/2]), ms(rest[len(rest)-1])))
	}
	if older {
		fmt.Fprintln(w, i18n.T("peer.ping_older"))
	}
	return nil
}

// ms is d in whole milliseconds, at least 1 when it is not 0, so a fast
// answer does not read as none.
func ms(d time.Duration) int64 {
	if d > 0 && d < time.Millisecond {
		return 1
	}
	return d.Round(time.Millisecond).Milliseconds()
}
