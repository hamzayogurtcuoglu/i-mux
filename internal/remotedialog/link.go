package remotedialog

import (
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// LinkModel is OTHER COMPUTERS' With a link… (D161): a field for the link
// another i-mux's Connect dialog shows, and Link. It only asks: add does
// the linking and says what it gave.
type LinkModel struct {
	add     func(link string) (string, error)
	now     func() time.Time
	field   []rune
	focus   string // "link" or "cancel"
	buttons []button
	busy    bool
	err     string
	ok      string    // what linking gave
	closeAt time.Time // when the dialog closes after it linked
	done    bool
}

// NewLink makes the dialog; add links a computer from its link.
func NewLink(add func(link string) (string, error), now func() time.Time) *LinkModel {
	return &LinkModel{add: add, now: now, focus: "link"}
}

// Done reports whether the dialog closed.
func (m *LinkModel) Done() bool { return m.done }

// LinkOp is linking, to run off the input loop.
type LinkOp func() func(*LinkModel)

// Key applies a key; Enter links, Esc closes.
func (m *LinkModel) Key(k string) LinkOp {
	switch k {
	case "esc", "ctrl-c":
		m.done = true
	case "enter":
		return m.Press(m.focus)
	case "tab", "backtab":
		if m.focus == "link" {
			m.focus = "cancel"
		} else {
			m.focus = "link"
		}
	case "backspace":
		if len(m.field) > 0 && !m.busy {
			m.field = m.field[:len(m.field)-1]
		}
	case "ctrl-u":
		m.field = nil
	default:
		if r := []rune(k); len(r) == 1 && unicode.IsPrint(r[0]) && !m.busy {
			m.field = append(m.field, r[0])
			m.err = ""
		}
	}
	return nil
}

// Paste puts text in the field (spaces and line ends around it dropped).
func (m *LinkModel) Paste(s string) {
	if m.busy {
		return
	}
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsPrint(r) && !unicode.IsSpace(r) {
			m.field = append(m.field, r)
		}
	}
	m.err = ""
}

// Click presses the button at column x, row y (1-based).
func (m *LinkModel) Click(x, y int) LinkOp {
	for _, b := range m.buttons {
		if y-1 == b.y && x-1 >= b.x && x-1 < b.x+b.w {
			m.focus = b.id
			return m.Press(b.id)
		}
	}
	return nil
}

// Press does what button id does.
func (m *LinkModel) Press(id string) LinkOp {
	switch {
	case id == "cancel":
		m.done = true
	case id == "link" && !m.busy && m.ok == "":
		link := strings.TrimSpace(string(m.field))
		if link == "" {
			m.err = i18n.T("link.empty")
			return nil
		}
		m.busy, m.err = true, ""
		add := m.add
		return func() func(*LinkModel) {
			msg, err := add(link)
			return func(m *LinkModel) {
				m.busy = false
				if err != nil {
					m.err = err.Error()
					return
				}
				m.ok, m.closeAt = msg, m.now().Add(2500*time.Millisecond)
			}
		}
	}
	return nil
}

// Tick closes the dialog a while after it linked.
func (m *LinkModel) Tick() {
	if m.ok != "" && !m.now().Before(m.closeAt) {
		m.done = true
	}
}

// Render draws the dialog for w columns and h rows.
func (m *LinkModel) Render(w, h int) []string {
	w, h = max(w, 30), max(h, 10)
	f := &frame{w: w, focus: m.focus}
	f.add(" " + accent + "🔗 " + reset + bold + sidebar.Fit(i18n.T("link.title"), w-5) + reset)
	f.add(" " + sep + strings.Repeat("─", w-2) + reset)
	f.add("")
	f.text(i18n.T("link.how"), muted, 1)
	f.add("")
	bw := w - 8
	border := sep
	if m.focus == "link" && !m.busy && m.ok == "" {
		border = accent
	}
	f.add("   " + border + "╭" + strings.Repeat("─", bw+2) + "╮" + reset)
	f.add("   " + border + "│" + reset + " " + field(m.field, bw) + " " + border + "│" + reset)
	f.add("   " + border + "╰" + strings.Repeat("─", bw+2) + "╯" + reset)
	switch {
	case m.busy:
		f.add("   " + muted + "⋯ " + i18n.T("link.linking") + reset)
	case m.ok != "":
		for _, l := range sidebar.WrapWords(m.ok, w-7) {
			f.add("   " + green + "✓ " + sidebar.Fit(l, w-7) + reset)
		}
	case m.err != "":
		for _, l := range sidebar.WrapWords(m.err, w-7) {
			f.add("   " + red + "✕ " + sidebar.Fit(l, w-7) + reset)
		}
	default:
		f.add("")
	}
	f.add("")
	if m.ok == "" {
		f.buttonRow("", 0, true, spec{"link", i18n.T("link.do")}, spec{"cancel", i18n.T("rd.cancel")})
	}
	f.add("")
	f.text(i18n.T("link.safety"), faint, 1)
	rows := f.rows
	foot := []string{" " + sep + strings.Repeat("─", w-2) + reset, " " + faint + sidebar.Fit(i18n.T("link.hint"), w-2) + reset}
	if len(rows) > h-len(foot) {
		rows = rows[:max(h-len(foot), 0)]
	}
	for len(rows) < h-len(foot) {
		rows = append(rows, "")
	}
	m.buttons = f.buttons
	return append(rows, foot...)
}

// RunLink shows the dialog on the terminal (in, out) until it closes.
func RunLink(m *LinkModel, in, out *os.File) error {
	fd := int(in.Fd())
	restore, err := sidebar.RawMode(fd)
	if err != nil {
		return err
	}
	defer restore()
	_, _ = io.WriteString(out, "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h\x1b[?2004h")
	defer func() { _, _ = io.WriteString(out, "\x1b[?2004l\x1b[?1000l\x1b[?1006l\x1b[?25h\x1b[?1049l") }()
	winch := make(chan os.Signal, 1)
	sysx.Notify(winch, sysx.SIGWINCH)
	defer sysx.Stop(winch)
	results := make(chan func(*LinkModel), 1)
	start := func(op LinkOp) {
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
	draw()
	var pending []byte
	for !m.Done() {
		b, err := sidebar.ReadInput(fd, 50*time.Millisecond)
		if err != nil {
			return nil
		}
		select {
		case <-winch:
			last = ""
		case f := <-results:
			f(m)
		default:
		}
		m.Tick()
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
		if !m.Done() {
			draw()
		}
	}
	return nil
}
