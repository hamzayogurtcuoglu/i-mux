package remotedialog

import (
	"io"
	"os"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// Run shows the dialog on the terminal (in, out) until it closes: keys,
// clicks and pastes; the devices looked at every half second; what a
// button asks run in the background, one thing at a time.
func Run(m *Model, in, out *os.File) error {
	fd := int(in.Fd())
	restore, err := sidebar.RawMode(fd)
	if err != nil {
		return err
	}
	defer restore()
	// Alternate screen, no cursor, clicks, and pastes in one piece.
	_, _ = io.WriteString(out, "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h\x1b[?2004h")
	defer func() { _, _ = io.WriteString(out, "\x1b[?2004l\x1b[?1000l\x1b[?1006l\x1b[?25h\x1b[?1049l") }()
	winch := make(chan os.Signal, 1)
	sysx.Notify(winch, sysx.SIGWINCH)
	defer sysx.Stop(winch)
	results := make(chan func(*Model), 1)
	start := func(op Op) {
		if op != nil {
			go func() { results <- op() }()
		}
	}
	last := ""
	draw := func() {
		w, h := sidebar.Size(int(out.Fd()))
		var sc sidebar.Screen
		for _, l := range m.Render(w, h) {
			sc.Lines = append(sc.Lines, sidebar.Line{Text: l})
		}
		if f := sidebar.Frame(sc, w, h); f != last {
			last = f
			_, _ = io.WriteString(out, f)
		}
	}
	defer func() {
		if !m.Done() {
			m.Close()
		}
	}()
	if m.NeedsPairing() {
		start(m.StartPairing())
	}
	draw()
	var pending []byte
	nextTick := time.Now()
	for !m.Done() {
		b, err := sidebar.ReadInput(fd, 50*time.Millisecond)
		if err != nil {
			return nil // the popup went away
		}
		select {
		case <-winch:
			last = ""
		case f := <-results:
			f(m)
		default:
		}
		if time.Now().After(nextTick) {
			nextTick = time.Now().Add(500 * time.Millisecond)
			m.Tick()
		}
		if b != nil {
			var evs []sidebar.Event
			evs, pending = sidebar.Parse(append(pending, b...), true)
			for _, ev := range evs {
				switch ev.Kind {
				case sidebar.EvKey:
					start(m.Key(ev.Key))
				case sidebar.EvPaste:
					m.Paste(ev.Text)
				case sidebar.EvClick:
					if !sidebar.EarlyClick() {
						start(m.Click(ev.X, ev.Y))
					}
				}
			}
		}
		if m.NeedsPairing() {
			start(m.StartPairing())
		}
		if !m.Done() {
			draw()
		}
	}
	return nil
}
