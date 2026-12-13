package peerview

import (
	"os"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// tty is this tab's terminal (in, out) in raw mode, for RunWindow.
type tty struct {
	in, out *os.File
}

func (t *tty) Write(b []byte) (int, error) { return t.out.Write(b) }

// Read gives what was typed, waiting at most d: nil when nothing came.
func (t *tty) Read(d time.Duration) ([]byte, error) {
	return sidebar.ReadInput(int(t.in.Fd()), d)
}

// Size is the terminal's columns and rows.
func (t *tty) Size() (int, int) { return sidebar.Size(int(t.out.Fd())) }

// OpenTTY puts the terminal (in, out) in raw mode for RunWindow (D168): its
// Term, the restore to call when done, and a channel that says when its size
// changed. The same on every system (sysx's raw mode and resize signal).
func OpenTTY(in, out *os.File) (Term, func(), <-chan struct{}, error) {
	restore, err := sidebar.RawMode(int(in.Fd()))
	if err != nil {
		return nil, nil, nil, err
	}
	// The other engine's output as it is (D198): a line feed it sends keeps
	// the column, so the system must not make it a new line.
	restoreOut, err := sidebar.RawOutput(int(out.Fd()))
	if err != nil {
		restore()
		return nil, nil, nil, err
	}
	winch := make(chan os.Signal, 1)
	sysx.Notify(winch, sysx.SIGWINCH)
	resized := make(chan struct{}, 1)
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-winch:
				select {
				case resized <- struct{}{}:
				default:
				}
			}
		}
	}()
	done := func() {
		close(stop)
		sysx.Stop(winch)
		restoreOut()
		restore()
	}
	return &tty{in: in, out: out}, done, resized, nil
}
