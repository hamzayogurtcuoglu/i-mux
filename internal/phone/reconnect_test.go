package phone

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
)

// TestStreamReconnectKeepsNew (D212, T186.1): a tab reconnects under its stream's name
// (peerview does after a drop); the old connection, ending after the new
// one opened, must not close the new one's window.
func TestStreamReconnectKeepsNew(t *testing.T) {
	eng := &attachEngine{}
	p, _ := newPhone(t, eng)
	ctx1, cancel1 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel1()
	ch1 := openWindow(t, p, ctx1, "tabR", nil)
	termText(t, ch1, "window of api-1")

	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	ch2 := openWindow(t, p, ctx2, "tabR", nil)
	termText(t, ch2, "window of api-1")
	f2 := eng.last()

	cancel1() // the old connection is found dead only now
	time.Sleep(500 * time.Millisecond)

	if c, _ := p.post(termIn("tabR", 0, "x")); c != http.StatusNoContent {
		t.Fatalf("typing into the new window after the old connection ended: %d", c)
	}
	if got := f2.typed(); got != "x" {
		t.Errorf("the new window typed %q, want x", got)
	}
}

// slowAttachEngine writes the window's first output while it attaches and
// only then returns, slowly.
type slowAttachEngine struct{ attachEngine }

func (e *slowAttachEngine) Attach(ctx context.Context, session, pane, name string, cols, rows int, out io.Writer) (engine.Stream, error) {
	st, err := e.attachEngine.Attach(ctx, session, pane, name, cols, rows, out)
	time.Sleep(300 * time.Millisecond)
	return st, err
}

// TestTermFirstOutputWhileAttaching (D212, T186.2): output the client wrote
// while term-open still attached it goes out, on a server that looks at
// nothing on its own.
func TestTermFirstOutputWhileAttaching(t *testing.T) {
	eng := &slowAttachEngine{}
	p, _ := newPhoneQuiet(t, eng)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ch := openWindow(t, p, ctx, "tabF", nil)
	termText(t, ch, "window of api-1")
}
