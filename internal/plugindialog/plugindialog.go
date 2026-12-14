// Package plugindialog is the Plugins view's dialog (D192): a plugin's
// details, downloaded first when it is not installed yet, with Install
// (Update for a newer commit) and Cancel; Install from a link… asks for a
// GitHub address first. It only draws and asks: the Backend `imux plugin`
// gives it does the work, as the command line's install does.
package plugindialog

import (
	"context"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// Colors from the theme (D68), set again when it changes.
var accent, green, yellow, red, muted, faint, sep, pill, filled string

func init() {
	theme.Watch(func(p theme.Palette) {
		s := theme.StylesOf(p)
		accent, green, yellow, red = s.Accent, s.Green, s.Yellow, s.Red
		muted, faint, sep = s.Muted, s.Faint, s.Sep
		pill, filled = s.Pill, s.AccentBg
	})
}

const (
	reset    = "\x1b[0m"
	bold     = "\x1b[1m"
	cursorOn = "\x1b[7m"
	cursorNo = "\x1b[27m"
)

// What the dialog is for.
const (
	ForSource    = "source"    // a GitHub source: downloaded, shown, Install
	ForInstalled = "installed" // an installed plugin: its details, Close
	ForUpdate    = "update"    // an installed plugin's newer commit: downloaded, shown, Update
	ForLink      = "link"      // a GitHub address asked first, then as ForSource
)

// Its stages.
const (
	stLink     = "link"
	stFetching = "fetching"
	stDetails  = "details"
	stWorking  = "working" // installing or updating
	stDone     = "done"
	stError    = "error"
)

// CloseAfter is how long the dialog stays once it installed.
var CloseAfter = 2500 * time.Millisecond

// Backend does what the dialog asks: imux plugin's work.
type Backend struct {
	// Fetch downloads a source's plugin to show it (plugin.Store.Fetch).
	Fetch func(ctx context.Context, source string) (*plugin.Staged, error)
	// FetchUpdate downloads an installed plugin's newer commit: nil when
	// it is up to date.
	FetchUpdate func(ctx context.Context, id string) (*plugin.Staged, error)
	// Install installs what Fetch or FetchUpdate gave and says what it did.
	Install func(st *plugin.Staged) (string, error)
	// Describe is the lines that show a downloaded plugin (D191's preview).
	Describe func(st *plugin.Staged) []string
	// Refused is why a downloaded plugin cannot be installed here (nil: it can).
	Refused func(st *plugin.Staged) error
	// Installed is the lines that show an installed plugin.
	Installed func(id string) ([]string, error)
	// State is how a downloaded plugin stands to the installed one (D201):
	// StateNew, StateCurrent or StateNewer. nil: StateNew.
	State func(st *plugin.Staged) string
}

// How a downloaded plugin stands to the installed one of its id (D201).
const (
	StateNew     = ""        // not installed, or from another source: Install
	StateCurrent = "current" // installed from this source at this commit: Close only
	StateNewer   = "newer"   // installed from this source at another commit: Update
)

// Dim starts a line drawn faint: the details after how to use (D201).
const Dim = "\x01"

// button is a button where it was drawn.
type button struct {
	id      string
	y, x, w int
}

// Model is the dialog's state.
type Model struct {
	be      Backend
	now     func() time.Time
	what    string // ForSource …
	arg     string // the source or the id
	stage   string
	field   []rune // the address (ForLink)
	staged  *plugin.Staged
	state   string // StateNew …
	lines   []string
	scroll  int
	err     string
	refused string
	ok      string
	closeAt time.Time
	focus   string
	buttons []button
	cancel  context.CancelFunc
	done    bool
}

// New makes the dialog for what (ForSource and a source, ForInstalled or
// ForUpdate and an id, ForLink).
func New(be Backend, what, arg string, now func() time.Time) *Model {
	m := &Model{be: be, what: what, arg: arg, now: now, stage: stFetching}
	switch what {
	case ForLink:
		m.stage, m.focus = stLink, "next"
	case ForInstalled:
		m.stage, m.focus = stDetails, "close"
	}
	return m
}

// Done reports whether the dialog closed.
func (m *Model) Done() bool { return m.done }

// Op is work to run off the input loop; what it returns updates the model.
type Op func() func(*Model)

// Start is the dialog's first work: the download, or an installed
// plugin's lines.
func (m *Model) Start() Op {
	switch m.what {
	case ForSource:
		return m.fetch(m.arg)
	case ForUpdate:
		return m.fetchUpdate(m.arg)
	case ForInstalled:
		lines, err := m.be.Installed(m.arg)
		if err != nil {
			m.stage, m.err, m.focus = stError, err.Error(), "close"
			return nil
		}
		m.lines = lines
	}
	return nil
}

// fetch downloads source in the background.
func (m *Model) fetch(source string) Op {
	m.stage, m.err, m.focus, m.scroll = stFetching, "", "cancel", 0
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	fetch := m.be.Fetch
	return func() func(*Model) {
		st, err := fetch(ctx, source)
		return func(m *Model) { m.fetched(st, err) }
	}
}

// fetchUpdate downloads plugin id's newer commit in the background.
func (m *Model) fetchUpdate(id string) Op {
	m.stage, m.err, m.focus = stFetching, "", "cancel"
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	fetch := m.be.FetchUpdate
	return func() func(*Model) {
		st, err := fetch(ctx, id)
		return func(m *Model) {
			if err == nil && st == nil {
				m.stage, m.ok, m.focus = stDone, i18n.T("pd.up_to_date", id), "close"
				return
			}
			m.fetched(st, err)
		}
	}
}

// fetched shows what a download gave.
func (m *Model) fetched(st *plugin.Staged, err error) {
	m.cancel = nil
	if m.done {
		if st != nil {
			st.Discard()
		}
		return
	}
	if err != nil {
		m.stage, m.err, m.focus = stError, err.Error(), "close"
		if m.what == ForLink {
			m.focus = "back"
		}
		return
	}
	m.staged, m.lines, m.stage = st, m.be.Describe(st), stDetails
	m.refused, m.focus, m.state = "", "install", StateNew
	if m.be.State != nil {
		m.state = m.be.State(st)
	}
	if m.state == StateCurrent {
		m.ok, m.focus = i18n.T("pd.current"), "close"
		return
	}
	if err := m.be.Refused(st); err != nil {
		m.refused, m.focus = err.Error(), "cancel"
	}
}

// Close ends the dialog: a download going on stops, one waiting goes.
func (m *Model) Close() {
	m.done = true
	if m.cancel != nil {
		m.cancel()
	}
	if m.staged != nil && m.stage != stWorking {
		m.staged.Discard()
		m.staged = nil
	}
}

// buttonIDs are the buttons of the stage, in their order.
func (m *Model) buttonIDs() []string {
	switch m.stage {
	case stLink:
		return []string{"next", "cancel"}
	case stFetching:
		return []string{"cancel"}
	case stDetails:
		if m.what == ForInstalled || m.state == StateCurrent {
			return []string{"close"}
		}
		if m.refused != "" {
			return []string{"cancel"}
		}
		return []string{"install", "cancel"}
	case stError:
		if m.what == ForLink {
			return []string{"back", "close"}
		}
		return []string{"close"}
	case stDone:
		return []string{"close"}
	}
	return nil
}

// Key applies a key: Enter presses the button with the focus, Tab (and
// ←→ but in the address) moves it, ↑↓, j k and the pages scroll the
// details, Esc closes; in Install from a link… the others type the
// address.
func (m *Model) Key(k string) Op {
	switch k {
	case "esc", "ctrl-c":
		if m.stage != stWorking {
			m.Close()
		}
		return nil
	case "enter":
		return m.Press(m.focus)
	case "tab", "backtab":
		m.moveFocus(k == "backtab")
		return nil
	}
	if m.stage == stLink {
		switch k {
		case "backspace":
			if len(m.field) > 0 {
				m.field = m.field[:len(m.field)-1]
			}
		case "ctrl-u":
			m.field = nil
		default:
			if r := []rune(k); len(r) == 1 && unicode.IsPrint(r[0]) && !unicode.IsSpace(r[0]) {
				m.field = append(m.field, r[0])
				m.err = ""
			}
		}
		return nil
	}
	switch k {
	case "left", "right":
		m.moveFocus(k == "left")
	case "up", "k":
		m.scroll = max(m.scroll-1, 0)
	case "down", "j":
		m.scroll++
	case "pgup":
		m.scroll = max(m.scroll-10, 0)
	case "pgdown", "space":
		m.scroll += 10
	}
	return nil
}

// moveFocus moves the focus to the next button, or the one before.
func (m *Model) moveFocus(back bool) {
	ids := m.buttonIDs()
	if len(ids) == 0 {
		return
	}
	i := 0
	for j, id := range ids {
		if id == m.focus {
			i = j
		}
	}
	d := 1
	if back {
		d = len(ids) - 1
	}
	m.focus = ids[(i+d)%len(ids)]
}

// Paste puts text in the address (ForLink), spaces left out.
func (m *Model) Paste(s string) {
	if m.stage != stLink {
		return
	}
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsPrint(r) && !unicode.IsSpace(r) {
			m.field = append(m.field, r)
		}
	}
	m.err = ""
}

// Scroll scrolls the details by a wheel notch.
func (m *Model) Scroll(up bool) {
	if up {
		m.scroll = max(m.scroll-3, 0)
	} else {
		m.scroll += 3
	}
}

// Click presses the button at column x, row y (1-based).
func (m *Model) Click(x, y int) Op {
	for _, b := range m.buttons {
		if y-1 == b.y && x-1 >= b.x && x-1 < b.x+b.w {
			m.focus = b.id
			return m.Press(b.id)
		}
	}
	return nil
}

// Press does what button id does.
func (m *Model) Press(id string) Op {
	switch id {
	case "cancel", "close":
		m.Close()
	case "back":
		m.stage, m.err, m.focus = stLink, "", "next"
	case "next":
		if m.stage != stLink {
			return nil
		}
		src := strings.TrimSpace(string(m.field))
		if src == "" {
			m.err = i18n.T("pd.no_address")
			return nil
		}
		if _, err := plugin.ParseSource(src); err != nil {
			m.err = err.Error()
			return nil
		}
		m.arg = src
		return m.fetch(src)
	case "install":
		if m.stage != stDetails || m.staged == nil || m.refused != "" || m.what == ForInstalled || m.state == StateCurrent {
			return nil
		}
		m.stage, m.focus = stWorking, ""
		st, install := m.staged, m.be.Install
		return func() func(*Model) {
			msg, err := install(st)
			return func(m *Model) {
				m.staged = nil
				if err != nil {
					st.Discard()
					m.stage, m.err, m.focus = stError, err.Error(), "close"
					return
				}
				m.stage, m.ok, m.focus = stDone, msg, "close"
				m.closeAt = m.now().Add(CloseAfter)
			}
		}
	}
	return nil
}

// Tick closes the dialog a while after it installed.
func (m *Model) Tick() {
	if m.stage == stDone && !m.closeAt.IsZero() && !m.now().Before(m.closeAt) {
		m.done = true
	}
}

// title is the dialog's title.
func (m *Model) title() string {
	switch {
	case m.staged != nil && m.staged.Manifest != nil:
		mf := m.staged.Manifest
		return mf.Name + " " + mf.Version
	case m.what == ForLink && m.stage == stLink:
		return i18n.T("pd.link_title")
	case m.what == ForUpdate:
		return i18n.T("pd.update_title", m.arg)
	}
	return m.arg
}

// Render draws the dialog for w columns and h rows.
func (m *Model) Render(w, h int) []string {
	w, h = max(w, 30), max(h, 10)
	f := &frame{w: w, focus: m.focus}
	icon := "📦 "
	if m.what == ForLink && m.staged == nil {
		icon = "🔗 "
	}
	f.add(" " + accent + icon + reset + bold + sidebar.Fit(m.title(), w-5) + reset)
	f.add(" " + sep + strings.Repeat("─", w-2) + reset)
	var body []string
	switch m.stage {
	case stLink:
		body = m.linkRows(w)
	case stFetching:
		body = []string{"", "   " + muted + "⋯ " + sidebar.Fit(i18n.T("plugin.fetching", m.arg), w-7) + reset}
	default:
		for _, l := range m.lines {
			color, end := "", ""
			if rest, ok := strings.CutPrefix(l, Dim); ok {
				l, color, end = rest, faint, reset
			}
			l = printable(l)
			if strings.TrimSpace(l) == "" {
				body = append(body, "")
				continue
			}
			lead := len(l) - len(strings.TrimLeft(l, " "))
			for _, part := range sidebar.WrapWords(strings.TrimLeft(l, " "), w-lead-3) {
				body = append(body, " "+strings.Repeat(" ", lead)+color+sidebar.Fit(part, w-lead-3)+end)
			}
		}
	}
	// What the work said, and the buttons, stay at the bottom.
	var status []string
	add := func(color, mark, text string) {
		for _, l := range sidebar.WrapWords(text, w-6) {
			status = append(status, "  "+color+mark+" "+sidebar.Fit(l, w-6)+reset)
			mark = " "
		}
	}
	switch {
	case m.stage == stWorking:
		add(muted, "⋯", i18n.T("pd.installing"))
	case m.err != "":
		add(red, "✕", m.err)
	case m.refused != "":
		add(yellow, "⚠", m.refused)
	case m.ok != "":
		add(green, "✓", m.ok)
	}
	foot := []string{" " + sep + strings.Repeat("─", w-2) + reset, " " + faint + sidebar.Fit(i18n.T("pd.hint"), w-2) + reset}
	room := h - len(f.rows) - len(status) - 2 - len(foot) // a blank row and the buttons' row
	room = max(room, 1)
	if m.scroll > max(len(body)-room, 0) {
		m.scroll = max(len(body)-room, 0)
	}
	shown := body[min(m.scroll, len(body)):]
	if len(shown) > room {
		shown = shown[:room]
	}
	for _, l := range shown {
		f.add(l)
	}
	for len(f.rows) < h-len(status)-2-len(foot) {
		f.add("")
	}
	for _, l := range status {
		f.add(l)
	}
	f.add("")
	var specs []spec
	for _, id := range m.buttonIDs() {
		specs = append(specs, spec{id, m.label(id)})
	}
	f.buttonRow(specs...)
	m.buttons = f.buttons
	rows := append(f.rows, foot...)
	if len(rows) > h {
		rows = rows[:h]
	}
	return rows
}

// printable is l without control characters (a manifest's words could
// hold escapes that would move the cursor or retitle the terminal); a tab
// is a space.
func printable(l string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, l)
}

// label is button id's word: Install is Update for a newer commit.
func (m *Model) label(id string) string {
	switch id {
	case "next":
		return i18n.T("pd.btn_next")
	case "back":
		return i18n.T("pd.btn_back")
	case "install":
		if m.what == ForUpdate || m.state == StateNewer {
			return i18n.T("pd.btn_update")
		}
		return i18n.T("pd.btn_install")
	case "close":
		return i18n.T("pd.btn_close")
	}
	return i18n.T("pd.btn_cancel")
}

// linkRows are Install from a link…'s rows: what to paste, the field.
func (m *Model) linkRows(w int) []string {
	var out []string
	out = append(out, "")
	for _, l := range sidebar.WrapWords(i18n.T("pd.link_how"), w-4) {
		out = append(out, "  "+muted+sidebar.Fit(l, w-4)+reset)
	}
	out = append(out, "")
	bw := max(w-8, 10)
	border := accent
	out = append(out,
		"   "+border+"╭"+strings.Repeat("─", bw+2)+"╮"+reset,
		"   "+border+"│"+reset+" "+field(m.field, bw)+" "+border+"│"+reset,
		"   "+border+"╰"+strings.Repeat("─", bw+2)+"╯"+reset)
	return out
}

// field is the address with the cursor at its end, bw columns.
func field(r []rune, bw int) string {
	if len(r) == 0 {
		return cursorOn + " " + cursorNo + faint + sidebar.Fit(" owner/repo", bw-1) + reset
	}
	start := max(len(r)-(bw-1), 0)
	s := string(r[start:])
	return s + cursorOn + " " + cursorNo + strings.Repeat(" ", max(bw-1-sidebar.DisplayWidth(s), 0))
}

// frame gathers the dialog's rows and where its buttons are.
type frame struct {
	w       int
	rows    []string
	buttons []button
	focus   string
}

func (f *frame) add(s string) { f.rows = append(f.rows, s) }

type spec struct{ id, label string }

// buttonRow adds a row of buttons on the right: the one with the focus
// filled with the accent, the others on a pill.
func (f *frame) buttonRow(bs ...spec) {
	total := 0
	for i, b := range bs {
		total += sidebar.DisplayWidth(b.label) + 2
		if i > 0 {
			total += 2
		}
	}
	x := max(f.w-2-total, 1)
	var sb strings.Builder
	sb.WriteString(strings.Repeat(" ", x))
	for i, b := range bs {
		if i > 0 {
			sb.WriteString("  ")
			x += 2
		}
		bw := sidebar.DisplayWidth(b.label) + 2
		f.buttons = append(f.buttons, button{id: b.id, y: len(f.rows), x: x, w: bw})
		style := pill
		if b.id == f.focus {
			style = filled + bold
		}
		sb.WriteString(style + " " + b.label + " " + reset)
		x += bw
	}
	f.add(sb.String())
}

// Run shows the dialog on the terminal (in, out) until it closes: keys,
// clicks, the wheel and pastes; what a button asks runs in the
// background, one thing at a time.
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
	running := false
	start := func(op Op) {
		if op != nil && !running {
			running = true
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
	start(m.Start())
	draw()
	var pending []byte
	for !m.Done() {
		b, err := sidebar.ReadInput(fd, 50*time.Millisecond)
		if err != nil {
			return nil // the popup went away
		}
		select {
		case <-winch:
			last = ""
		case f := <-results:
			running = false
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
				case sidebar.EvScroll:
					m.Scroll(ev.Key == "up")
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
	// An install still going on finishes before the popup closes.
	if running {
		if f := <-results; f != nil {
			f(m)
		}
	}
	return nil
}
