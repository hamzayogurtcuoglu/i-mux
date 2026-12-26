package commander

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/popmenu"
	"github.com/hamzayogurtcuoglu/i-mux/internal/quickpick"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// The box a Question shows in (D224): a popup of i-mux's own, not an engine
// menu, which does not tell that it closed and whose j and k move the
// choice, so that a word being typed and its Enter could say yes.

const boxReset = "\x1b[0m"

// An Enter is no answer this soon after the box opens, nor after a key that
// means nothing here: the user was typing something else.
const (
	boxOpening = 500 * time.Millisecond
	boxTyping  = time.Second
)

// SaveQuestion keeps q for the box that shows it, under a new id.
func SaveQuestion(q Question) (string, error) {
	id, err := popmenu.NewID()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(q)
	if err != nil {
		return "", err
	}
	return id, os.WriteFile(questionFile(id), b, 0o600)
}

func questionFile(id string) string { return filepath.Join(paths.Menus(), id+".ask.json") }

// DiscardQuestion removes what the question id and its answer left; a box
// that still shows it closes.
func DiscardQuestion(id string) {
	if popmenu.ValidID(id) {
		_ = os.Remove(questionFile(id))
		quickpick.Discard(id)
	}
}

// dialog is the box's state.
type dialog struct {
	q     Question
	sel   int // 0 is No, then the choices
	since time.Time
	typed time.Time // the last key that means nothing here
	rows  map[int]int
	done  bool
}

func newDialog(q Question, now time.Time) *dialog { return &dialog{q: q, since: now} }

// answer is the choice's place in the question's Choices, -1 for No.
func (d *dialog) answer() int { return d.sel - 1 }

// key applies a key (sidebar.Parse's names).
func (d *dialog) key(k string, now time.Time) {
	n := len(d.q.Choices) + 1
	switch k {
	case "up", "backtab":
		d.sel = (d.sel + n - 1) % n
	case "down", "tab":
		d.sel = (d.sel + 1) % n
	case "esc", "ctrl-c":
		d.sel, d.done = 0, true
	case "enter":
		if now.Sub(d.since) >= boxOpening && now.Sub(d.typed) >= boxTyping {
			d.done = true
		}
	default:
		// Typed for another place: whatever it moved is undone too.
		d.sel, d.typed = 0, now
	}
}

// click chooses the row at y (1-based).
func (d *dialog) click(y int) {
	if i, ok := d.rows[y-1]; ok {
		d.sel, d.done = i, true
	}
}

// BoxSize is the popup's size for q, its border counted.
func BoxSize(q Question) (w, h int) {
	w = 44
	for _, l := range append(append([]string{q.Title, i18n.T("commander.box_keys")}, q.Text...), q.Choices...) {
		w = max(w, sidebar.DisplayWidth(l)+6)
	}
	return min(w, 76) + 2, len(q.Text) + len(q.Choices) + 6 + 2
}

// render draws the box in w×h: the title, what is asked about, No and the
// choices, the keys. Too small a window cuts the text, never the choices.
func (d *dialog) render(w, h int) []string {
	s := theme.S()
	out := []string{" " + s.Title + sidebar.Fit(d.q.Title, w-2) + boxReset, ""}
	text := d.q.Text
	if room := max(h-len(d.q.Choices)-6, 1); len(text) > room {
		text = append(append([]string{}, text[:room-1]...), "…")
	}
	for _, l := range text {
		out = append(out, "  "+s.Text+sidebar.Fit(l, w-3)+boxReset)
	}
	out = append(out, "")
	d.rows = map[int]int{}
	for i, l := range append([]string{d.q.No}, d.q.Choices...) {
		d.rows[len(out)] = i
		if i == d.sel {
			line := sidebar.Fit(" ▶ "+l, w-2)
			out = append(out, " "+s.Selected+line+strings.Repeat(" ", max(w-2-sidebar.DisplayWidth(line), 0))+boxReset)
			continue
		}
		out = append(out, "    "+s.Text+sidebar.Fit(l, w-5)+boxReset)
	}
	return append(out, "", " "+s.Faint+sidebar.Fit(i18n.T("commander.box_keys"), w-2)+boxReset)
}

// RunBox shows the question id in the popup it runs in and keeps its
// answer. It closes when the question is discarded, or after AskWait.
func RunBox(id string, in, out *os.File) error {
	if !popmenu.ValidID(id) {
		return errors.New("bad question id")
	}
	b, err := os.ReadFile(questionFile(id))
	if err != nil {
		return err
	}
	var q Question
	if err := json.Unmarshal(b, &q); err != nil {
		return err
	}
	fd := int(in.Fd())
	restore, err := sidebar.RawMode(fd)
	if err != nil {
		return err
	}
	defer restore()
	if err := quickpick.SetChosen(id, -1); err != nil { // it showed
		return err
	}
	// Alternate screen, no cursor, clicks, and pastes in one piece.
	_, _ = io.WriteString(out, "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h\x1b[?2004h")
	defer func() { _, _ = io.WriteString(out, "\x1b[?2004l\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l") }()
	winch := make(chan os.Signal, 1)
	sysx.Notify(winch, sysx.SIGWINCH)
	defer sysx.Stop(winch)

	d := newDialog(q, time.Now())
	last := ""
	var pending []byte
	for time.Since(d.since) < AskWait {
		select {
		case <-winch:
			last = ""
		default:
		}
		w, h := sidebar.Size(int(out.Fd()))
		var sc sidebar.Screen
		for _, l := range d.render(w, h) {
			sc.Lines = append(sc.Lines, sidebar.Line{Text: l})
		}
		if f := sidebar.Frame(sc, w, h); f != last {
			last = f
			_, _ = io.WriteString(out, f)
		}
		b, err := sidebar.ReadInput(fd, 100*time.Millisecond)
		if err != nil {
			return nil // the popup went away
		}
		if _, err := os.Stat(questionFile(id)); err != nil {
			return nil // nobody asks any more
		}
		if b == nil {
			continue
		}
		var evs []sidebar.Event
		evs, pending = sidebar.Parse(append(pending, b...), true)
		for _, ev := range evs {
			switch ev.Kind {
			case sidebar.EvKey:
				d.key(ev.Key, time.Now())
			case sidebar.EvPaste:
				d.key("paste", time.Now())
			case sidebar.EvClick:
				if !sidebar.EarlyClick() {
					d.click(ev.Y)
				}
			}
			if d.done {
				return quickpick.SetChosen(id, d.answer())
			}
		}
	}
	return nil
}
