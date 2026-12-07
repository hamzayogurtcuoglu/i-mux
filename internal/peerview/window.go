package peerview

// A linked computer's project, whole (D168): the tab shows the other
// computer's own window for the project, drawn by its engine, and passes
// everything typed (the mouse included) to it.

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// WinConn is what the window needs of the other computer (peer.Client;
// tests replace it).
type WinConn interface {
	Events(ctx context.Context, stream string, fn func(peer.Message)) error
	TermOpen(ctx context.Context, stream, session, pane string, cols, rows int) error
	TermInput(ctx context.Context, stream string, b []byte) error
	TermSize(ctx context.Context, stream string, cols, rows int) error
	TermClose(ctx context.Context, stream string) error
}

// Term is the tab's terminal, in raw mode.
type Term interface {
	io.Writer
	// Read gives what was typed, waiting at most d: nil when nothing came;
	// an error when the terminal is gone.
	Read(d time.Duration) ([]byte, error)
	Size() (cols, rows int)
}

// Window is the project the tab shows.
type Window struct {
	Name    string // the linked computer
	Label   string // the project, as the tab says it
	Session string // its session there
	Pane    string // selected there first; "" for none
	// Pad gives the tab the other window's pad (D178): pad, the width of its
	// side panel and border, where our tab bar starts; show, how many of its
	// first row's columns show over our status line: the pad, or while its
	// status line shows a prompt or a message, as many as may. Both are at
	// most two thirds of the tab, so our tabs stay in sight. nil: none.
	Pad func(pad, show int)
	// Guess is the pad until the other computer says it (one before D178
	// never does); < 1: none.
	Guess int
}

// Reset gives the terminal back as it was: the screen, the cursor, the
// mouse and paste modes the other engine may have turned on.
const Reset = "\x1b[0m\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1004l\x1b[?2004l\x1b[?25h\x1b[?1049l"

// gather is how long typing is gathered into one message.
const gather = 10 * time.Millisecond

// RunWindow is the tab until the window is detached there, the terminal
// goes away, or a key is pressed once it cannot go on. resized says the
// terminal's size changed.
func RunWindow(ctx context.Context, w Window, c WinConn, t Term, resized <-chan struct{}) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream := streamName()

	var outMu sync.Mutex
	write := func(s string) {
		outMu.Lock()
		_, _ = io.WriteString(t, s)
		outMu.Unlock()
	}
	write("\x1b[?1049h")
	defer func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = c.TermClose(cctx, stream)
		ccancel()
		write(Reset)
	}()

	var mu sync.Mutex
	live, readOnly, quit := false, false, false
	ended := "" // why it cannot go on: a key closes the tab
	note := i18n.T("peerview.connecting")
	poke := make(chan struct{}, 1)
	wake := func() {
		select {
		case poke <- struct{}{}:
		default:
		}
	}
	end := func(msg string) {
		mu.Lock()
		live, ended = false, msg
		mu.Unlock()
		wake()
	}
	// notice draws a line in the middle of the tab while no window shows.
	notice := func(msg string) {
		cols, rows := t.Size()
		var b strings.Builder
		b.WriteString("\x1b[0m\x1b[H\x1b[2J\x1b[?25l")
		head := "🔗 " + w.Name
		if w.Label != "" {
			head += " · " + w.Label
		}
		for i, l := range []string{head, "", msg, "", i18n.T("peerview.hint")} {
			pad := max((cols-sidebar.DisplayWidth(l))/2, 0)
			fmt.Fprintf(&b, "\x1b[%d;%dH%s", max(rows/2-2+i, 1), pad+1, l)
		}
		write(b.String())
	}

	// The other window's pad as it came (-1: none yet) and as last given to
	// the tab (D178); given again when the tab's width changes.
	var padMu sync.Mutex
	padIn, busyIn := -1, false
	if w.Guess > 0 {
		padIn = w.Guess
	}
	given := [2]int{-1, -1}
	givePad := func() {
		if w.Pad == nil {
			return
		}
		cols, _ := t.Size()
		most := cols * 2 / 3
		padMu.Lock()
		pad := min(padIn, most)
		show := pad
		if busyIn {
			show = most
		}
		if padIn < 0 || given == [2]int{pad, show} {
			padMu.Unlock()
			return
		}
		given = [2]int{pad, show}
		padMu.Unlock()
		w.Pad(pad, show)
	}

	givePad()

	// The stream, again after a drop; the window opened on each.
	go func() {
		pane := w.Pane // selected the first time only
		for ctx.Err() == nil {
			var f Filter
			opened, first := false, true
			err := c.Events(ctx, stream, func(m peer.Message) {
				switch m.T {
				case "hello":
					if m.Guest || !m.Term {
						end(i18n.T("peerview.no_window"))
						cancel()
						return
					}
					mu.Lock()
					readOnly = m.ReadOnly
					mu.Unlock()
					if opened {
						return // a new hello on the same stream: read only changed
					}
					opened = true
					go func(p string) {
						cols, rows := t.Size()
						if err := c.TermOpen(ctx, stream, w.Session, p, cols, rows); err != nil && ctx.Err() == nil {
							end(i18n.T("peerview.open_failed", peer.Describe(err)))
						}
					}(pane)
					pane = ""
				case "term":
					b, err := base64.StdEncoding.DecodeString(m.B)
					if err != nil {
						return
					}
					if first {
						first = false
						write("\x1b[0m\x1b[H\x1b[2J") // the window draws itself whole
						mu.Lock()
						live = true
						mu.Unlock()
					}
					if out := f.Write(b); len(out) > 0 {
						write(string(out))
					}
				case "term-pad":
					if m.N < 0 {
						return
					}
					padMu.Lock()
					padIn, busyIn = m.N, m.Busy
					padMu.Unlock()
					givePad()
				case "term-end":
					if m.Reason == "detached" {
						mu.Lock()
						quit = true
						mu.Unlock()
						wake()
						cancel()
						return
					}
					why := machineClean(m.Reason)
					if why == "" {
						why = "?"
					}
					end(i18n.T("peerview.window_ended", why))
					cancel()
				}
			})
			if ctx.Err() != nil {
				return
			}
			if peer.IsRefused(err) {
				end(i18n.T("peerview.refused"))
				return
			}
			mu.Lock()
			live, note = false, i18n.T("peerview.reconnecting")
			mu.Unlock()
			wake()
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()

	// Typing, gathered and sent in order.
	var qmu sync.Mutex
	var queue []byte
	var timer *time.Timer
	sending := make(chan struct{}, 1)
	sending <- struct{}{}
	flush := func() {
		qmu.Lock()
		b := queue
		queue, timer = nil, nil
		qmu.Unlock()
		<-sending
		defer func() { sending <- struct{}{} }()
		for len(b) > 0 {
			n := min(len(b), phone.MaxTermIn)
			if err := c.TermInput(ctx, stream, b[:n]); err != nil {
				return
			}
			b = b[n:]
		}
	}

	shown := ""
	for {
		b, err := t.Read(50 * time.Millisecond)
		if err != nil {
			return nil // the tab went away
		}
		select {
		case <-resized:
			givePad()
			mu.Lock()
			l := live
			mu.Unlock()
			if l {
				cols, rows := t.Size()
				go func() { _ = c.TermSize(ctx, stream, cols, rows) }()
			} else {
				shown = ""
			}
		case <-poke:
		default:
		}
		mu.Lock()
		l, ro, q, e, n := live, readOnly, quit, ended, note
		mu.Unlock()
		if q {
			return nil
		}
		if e != "" {
			if shown != e {
				shown = e
				notice(e)
			}
			if b != nil {
				return nil
			}
			continue
		}
		if !l {
			if shown != n {
				shown = n
				notice(n)
			}
			if b != nil && strings.IndexByte(string(b), 0x11) >= 0 { // Ctrl+Q
				return nil
			}
			continue
		}
		shown = ""
		if b == nil || ro {
			continue
		}
		qmu.Lock()
		queue = append(queue, b...)
		if timer == nil {
			timer = time.AfterFunc(gather, flush)
		}
		qmu.Unlock()
	}
}

// machineClean is a reason the other computer gave, as text to show.
func machineClean(s string) string {
	s = string(new(Filter).Write([]byte(s)))
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x1b {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return strings.TrimSpace(s)
}
