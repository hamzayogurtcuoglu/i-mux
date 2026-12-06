package peerview

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// Conn is what the tab needs of the other computer: its stream and its
// commands (peer.Client; tests replace it).
type Conn interface {
	Events(ctx context.Context, stream string, fn func(peer.Message)) error
	Watch(ctx context.Context, pane, stream string) error
	Send(ctx context.Context, pane, text string, keys []string) error
}

// View is the tab's state: what the other computer said last.
type View struct {
	Name string // the linked computer
	Pane string // its agent's pane

	mu       sync.Mutex
	screen   string // sanitized
	cursor   bool   // the agent's cursor is shown there (D173)
	cx, cy   int    // its place in screen
	project  string
	agent    string
	state    string
	readOnly bool
	status   string // connecting, or why not
	flash    string // a note for a moment
	flashAt  time.Time
	gone     bool // the pairing is gone there: nothing more comes
}

// Take applies a message from the other computer.
func (v *View) Take(m peer.Message) {
	v.mu.Lock()
	defer v.mu.Unlock()
	switch m.T {
	case "hello":
		v.readOnly, v.status = m.ReadOnly, ""
	case "agents":
		v.agent = ""
		for _, p := range m.Projects {
			for _, a := range p.Agents {
				if a.Pane == v.Pane {
					v.project, v.state = Sanitize(p.Name), Sanitize(a.State)
					v.agent = Sanitize(a.Name)
					if v.agent == "" {
						v.agent = Sanitize(a.CLI)
					}
				}
			}
		}
		if v.agent == "" {
			v.status = i18n.T("peerview.agent_gone")
		}
	case "screen":
		if m.Pane == v.Pane {
			v.screen = Sanitize(m.Screen.Text)
			v.cursor, v.cx, v.cy = m.Screen.Cursor, m.Screen.CursorX, m.Screen.CursorY
		}
	}
}

// Note shows a message on the status line for a few seconds.
func (v *View) Note(msg string, now time.Time) {
	v.mu.Lock()
	v.flash, v.flashAt = msg, now
	v.mu.Unlock()
}

// SetStatus says the tab is connecting, or why it cannot be.
func (v *View) SetStatus(s string, gone bool) {
	v.mu.Lock()
	v.status, v.gone = s, gone
	v.mu.Unlock()
}

// ReadOnly reports whether the other computer lets this one watch only.
func (v *View) ReadOnly() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.readOnly
}

// Render draws the tab: the status line, then the screen fitted.
func (v *View) Render(w, h int, now time.Time) []string {
	lines, _, _, _ := v.RenderCursor(w, h, now)
	return lines
}

// RenderCursor is Render with where the agent's cursor is on the tab (row
// and column from 0), when it shows one and it is in sight (D173).
func (v *View) RenderCursor(w, h int, now time.Time) (lines []string, row, col int, ok bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	s := theme.S()
	left := " 🔗 " + v.Name
	for _, part := range []string{v.project, v.agent, v.state} {
		if part != "" {
			left += " · " + part
		}
	}
	right := i18n.T("peerview.hint")
	switch {
	case v.flash != "" && now.Sub(v.flashAt) < 3*time.Second:
		right = v.flash
	case v.status != "":
		right = v.status
	case v.readOnly:
		right = "👁 " + i18n.T("peer.watching") + " · " + i18n.T("peerview.hint")
	}
	rw := sidebar.DisplayWidth(right) + 1
	if rw > w/2 {
		right = sidebar.Fit(right, max(w/2-1, 1))
		rw = sidebar.DisplayWidth(right) + 1
	}
	lw := max(w-rw, 1)
	bar := s.Selected + sidebar.Fit(left, lw) + right + " " + "\x1b[0m"
	out := []string{bar}
	if v.screen == "" {
		msg := v.status
		if msg == "" {
			msg = i18n.T("peerview.connecting")
		}
		for len(out) < h/2 {
			out = append(out, "")
		}
		pad := max((w-sidebar.DisplayWidth(msg))/2, 0)
		out = append(out, strings.Repeat(" ", pad)+s.Muted+msg+"\x1b[0m")
		for len(out) < h {
			out = append(out, "")
		}
		return out, 0, 0, false
	}
	cy := -1
	if v.cursor {
		cy = v.cy
	}
	screen, first := FitAt(v.screen, w, h-1, cy)
	row, col = 1+v.cy-first, v.cx
	ok = v.cursor && v.cy >= first && row < h && col >= 0 && col < w
	return append(out, screen...), row, col, ok
}

// Run is the tab on the terminal (in, out) until Ctrl+Q, the popup going
// away, or the pairing gone and a key pressed: the stream followed (again
// after a drop), the agent watched, the keys sent gathered for 25 ms.
func Run(ctx context.Context, v *View, c Conn, in, out *os.File) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	fd := int(in.Fd())
	restore, err := sidebar.RawMode(fd)
	if err != nil {
		return err
	}
	defer restore()
	_, _ = io.WriteString(out, "\x1b[?1049h\x1b[?25l\x1b[?2004h")
	defer func() { _, _ = io.WriteString(out, "\x1b[?2004l\x1b[?25h\x1b[?1049l") }()
	winch := make(chan os.Signal, 1)
	sysx.Notify(winch, sysx.SIGWINCH)
	defer sysx.Stop(winch)
	redraw := make(chan struct{}, 1)
	poke := func() {
		select {
		case redraw <- struct{}{}:
		default:
		}
	}
	// The stream, again after a drop; the watch sent once it is open. The
	// stream names itself, so this tab's pane is its own (D165).
	stream := streamName()
	go func() {
		for ctx.Err() == nil {
			v.SetStatus(i18n.T("peerview.connecting"), false)
			poke()
			opened := false
			err := c.Events(ctx, stream, func(m peer.Message) {
				if !opened && m.T == "hello" {
					opened = true
					go func() { _ = c.Watch(ctx, v.Pane, stream) }()
				}
				v.Take(m)
				poke()
			})
			if ctx.Err() != nil {
				return
			}
			if peer.IsRefused(err) {
				v.SetStatus(i18n.T("peerview.refused"), true)
				poke()
				return
			}
			v.SetStatus(i18n.T("peerview.reconnecting"), false)
			poke()
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
	var mu sync.Mutex
	var queue []Item
	var timer *time.Timer
	sending := make(chan struct{}, 1)
	sending <- struct{}{}
	flush := func() {
		mu.Lock()
		items := queue
		queue, timer = nil, nil
		mu.Unlock()
		<-sending // one batch at a time, in order
		defer func() { sending <- struct{}{} }()
		for _, r := range Batches(items) {
			err := c.Send(ctx, v.Pane, r.Text, r.Keys)
			if err != nil {
				msg := i18n.T("peerview.not_sent")
				if errors.Is(err, peer.ErrForbidden) {
					msg = i18n.T("peerview.watch_only")
				}
				v.Note(msg, time.Now())
				poke()
				return
			}
		}
	}
	last := ""
	draw := func() {
		w, h := sidebar.Size(int(out.Fd()))
		var b strings.Builder
		b.WriteString("\x1b[?2026h\x1b[?25l\x1b[H")
		lines, row, col, ok := v.RenderCursor(w, h, time.Now())
		for i, l := range lines {
			if i > 0 {
				b.WriteString("\r\n")
			}
			b.WriteString(l + "\x1b[0m\x1b[K")
		}
		if ok {
			// The agent's cursor where it is there (D173): its prompt.
			fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[?25h", row+1, col+1)
		}
		b.WriteString("\x1b[?2026l")
		if f := b.String(); f != last {
			last = f
			_, _ = io.WriteString(out, f)
		}
	}
	var pending []byte
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	draw()
	for {
		b, err := sidebar.ReadInput(fd, 50*time.Millisecond)
		if err != nil {
			return nil // the tab went away
		}
		select {
		case <-winch:
			last = ""
		case <-redraw:
		case <-tick.C: // the note's time
		default:
		}
		if b != nil {
			var items []Item
			items, pending = Input(append(pending, b...), true)
			for _, it := range items {
				switch {
				case it.Quit:
					return nil
				case v.gone:
					return nil // a key closes a tab whose pairing is gone
				case v.ReadOnly():
					v.Note(i18n.T("peerview.watch_only"), time.Now())
				default:
					mu.Lock()
					queue = append(queue, it)
					if timer == nil {
						timer = time.AfterFunc(25*time.Millisecond, flush)
					}
					mu.Unlock()
				}
			}
		}
		draw()
	}
}

// streamName is a tab's stream's name: 12 random URL-safe characters.
func streamName() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
