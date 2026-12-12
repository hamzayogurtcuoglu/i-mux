// Package remotedialog is the Connect dialog (D156): Remote's popup to
// connect a device (a QR code and its link, the time left) and to set up
// how devices reach this computer (access, a relay, Tailscale's https, the
// paired devices). It only draws and asks; what it asks is done by the
// Backend `imux remote` gives it.
package remotedialog

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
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
	reset     = "\x1b[0m"
	bold      = "\x1b[1m"
	underline = "\x1b[4m"
	cursorOn  = "\x1b[7m"
	cursorNo  = "\x1b[27m"
)

// Pages of the dialog.
const (
	PageConnect    = 0
	PageConnection = 1
)

// Device is a paired device.
type Device struct {
	ID, Name string
	Seen     time.Time // zero: never
	ReadOnly bool
	Guest    bool // someone else's (D160)
}

// Status is how this computer can be reached, as the Backend reads it.
type Status struct {
	On, Running bool
	Via         string // "relay", "https" (Tailscale's), "lan"
	Relay       string // the relay's host
	RelayState  string // "connected", "connecting", "refused"
	HTTPS       bool
	Devices     []Device
}

// Pairing is a code to connect a device with.
type Pairing struct {
	URL     string
	Via     string // "relay", "https", "tailscale", "lan"
	Expires time.Time
}

// Backend does what the dialog asks: `imux remote`'s functions.
type Backend interface {
	Status() Status
	// Pair turns access on when it is off and makes a pairing: for one of
	// the user's devices, or for a guest (D160).
	Pair(guest bool) (Pairing, error)
	CancelPairing()
	// QR is the code of url as terminal lines (each the same width), in
	// half blocks and a third smaller in sextants (D189).
	QR(url string) (lines, small []string, err error)
	Copy(text string) error
	SetOn(on bool) error
	SetRelay(link string) error
	RelayOff() error
	SetHTTPS(on bool) error
	SetReadOnly(id string, ro bool) error
	Forget(id string) error
}

// button is a button drawn on the last frame: its id, row and columns.
type button struct {
	id      string
	y, x, w int
}

// Model is the dialog's state.
type Model struct {
	be   Backend
	now  func() time.Time
	page int
	st   Status

	pair      *Pairing
	guest     bool // the code is for someone else (D160)
	qr        []string
	qrSmall   []string // the code a third smaller, for a short popup (D189)
	pairErr   string
	known     map[string]bool // the devices paired before this code
	connected string          // the device that paired with it
	closeAt   time.Time       // when the dialog closes after it paired
	copiedAt  time.Time
	copied    bool // the code's link was copied: closing keeps it (D163)

	focus   string
	buttons []button // the last frame's, in order
	busy    string   // what runs in the background ("" none)
	note    string   // the last thing done, or what went wrong
	noteBad bool
	field   []rune // the relay's link being typed
	fieldOn bool
	confirm string // the device whose Remove is being asked
	done    bool
}

// New makes the dialog on page with backend be; now is the clock.
func New(be Backend, page int, now func() time.Time) *Model {
	m := &Model{be: be, page: page, now: now}
	m.st = be.Status()
	return m
}

// Done reports whether the dialog closed.
func (m *Model) Done() bool { return m.done }

// Page is the page shown.
func (m *Model) Page() int { return m.page }

// Op is work the dialog asked for, to run off the input loop: it returns
// what the dialog does with its result.
type Op func() func(*Model)

// NeedsPairing reports whether the Connect page waits for a code.
func (m *Model) NeedsPairing() bool {
	return m.page == PageConnect && m.pair == nil && m.pairErr == "" && m.busy == "" && !m.done
}

// StartPairing is the Op that makes a code (and turns access on).
func (m *Model) StartPairing() Op {
	m.busy, m.pairErr, m.connected, m.copied = i18n.T("rd.making"), "", "", false
	guest := m.guest
	m.known = map[string]bool{}
	for _, d := range m.be.Status().Devices {
		m.known[d.ID] = true
	}
	be := m.be
	return func() func(*Model) {
		p, err := be.Pair(guest)
		var lines, small []string
		if err == nil {
			lines, small, err = be.QR(p.URL)
		}
		return func(m *Model) {
			m.busy = ""
			if err != nil {
				m.pairErr, m.pair = err.Error(), nil
				return
			}
			m.pair, m.qr, m.qrSmall = &p, lines, small
			m.focus = "copy"
		}
	}
}

// Tick looks at the devices again (every half second): a new one paired
// with the code. It reports whether something changed.
func (m *Model) Tick() bool {
	st := m.be.Status()
	changed := !sameStatus(st, m.st)
	m.st = st
	if m.pair != nil && m.connected == "" {
		for _, d := range st.Devices {
			if !m.known[d.ID] {
				m.connected = d.Name
				m.closeAt = m.now().Add(1500 * time.Millisecond)
				changed = true
			}
		}
	}
	if m.connected != "" && !m.closeAt.IsZero() && !m.now().Before(m.closeAt) {
		m.done = true
		changed = true
	}
	return changed || m.page == PageConnect && m.pair != nil // the countdown
}

func sameStatus(a, b Status) bool {
	if a.On != b.On || a.Running != b.Running || a.Via != b.Via || a.Relay != b.Relay || a.RelayState != b.RelayState ||
		a.HTTPS != b.HTTPS || len(a.Devices) != len(b.Devices) {
		return false
	}
	for i := range a.Devices {
		if a.Devices[i] != b.Devices[i] {
			return false
		}
	}
	return true
}

// expired reports whether the code ran out.
func (m *Model) expired() bool { return m.pair != nil && !m.now().Before(m.pair.Expires) }

// Close ends the dialog; a code nobody used goes with it.
//
// A code whose link was copied stays valid for the rest of its time (D163):
// it may have been sent on, or be pasted into this i-mux's With a link….
func (m *Model) Close() {
	if m.pair != nil && m.connected == "" && !m.copied {
		m.be.CancelPairing()
	}
	m.done = true
}

// Key applies a key (sidebar.Parse's names) and returns work to run, or
// nil.
func (m *Model) Key(k string) Op {
	if m.fieldOn {
		return m.fieldKey(k)
	}
	switch k {
	case "esc", "ctrl-c", "q":
		if m.confirm != "" && k == "esc" {
			m.confirm = ""
			return nil
		}
		m.Close()
	case "tab", "right", "down":
		m.move(1)
	case "backtab", "left", "up":
		m.move(-1)
	case "enter", " ":
		return m.Press(m.focus)
	case "1":
		return m.Press("tab:connect")
	case "2":
		return m.Press("tab:connection")
	case "c":
		return m.Press("copy")
	case "n":
		return m.Press("new")
	}
	return nil
}

// fieldKey types into the relay's link field.
func (m *Model) fieldKey(k string) Op {
	switch k {
	case "esc", "ctrl-c":
		m.fieldOn, m.field = false, nil
		m.focus = "relay:connect"
	case "enter":
		return m.Press("relay:ok")
	case "backspace":
		if len(m.field) > 0 {
			m.field = m.field[:len(m.field)-1]
		}
	case "ctrl-u":
		m.field = nil
	case "tab", "backtab", "down", "up":
		m.move(map[bool]int{true: 1, false: -1}[k == "tab" || k == "down"])
	default:
		if r := []rune(k); len(r) == 1 && unicode.IsPrint(r[0]) {
			m.field = append(m.field, r[0])
		}
	}
	return nil
}

// Paste puts text in the relay's link field, when it is open.
func (m *Model) Paste(s string) {
	if !m.fieldOn {
		return
	}
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsPrint(r) {
			m.field = append(m.field, r)
		}
	}
}

// move gives the focus to the next (d 1) or previous (-1) button.
func (m *Model) move(d int) {
	if len(m.buttons) == 0 {
		return
	}
	i := -1
	for j, b := range m.buttons {
		if b.id == m.focus {
			i = j
		}
	}
	if i < 0 {
		m.focus = m.buttons[0].id
		return
	}
	m.focus = m.buttons[(i+d+len(m.buttons))%len(m.buttons)].id
}

// Click presses the button at column x, row y (1-based) of the last frame.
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
	if m.busy != "" && id != "close" && !strings.HasPrefix(id, "tab:") {
		return nil
	}
	m.note, m.noteBad = "", false
	switch {
	case id == "tab:connect":
		m.page, m.confirm, m.fieldOn = PageConnect, "", false
		if m.pair == nil || m.expired() {
			m.pair = nil
		}
	case id == "tab:connection":
		m.page = PageConnection
		m.focus = ""
	case id == "close":
		m.Close()
	case id == "copy":
		if m.pair != nil && !m.expired() {
			if err := m.be.Copy(m.pair.URL); err != nil {
				m.note, m.noteBad = err.Error(), true
			} else {
				m.copiedAt, m.copied = m.now(), true
			}
		}
	case id == "new":
		m.pair = nil
		return m.StartPairing()
	case id == "for:me", id == "for:guest":
		// Who the code is for (D160): another choice, another code.
		if g := id == "for:guest"; g != m.guest {
			m.guest = g
			if m.pair != nil {
				m.be.CancelPairing()
			}
			m.pair, m.qr, m.qrSmall, m.pairErr = nil, nil, nil, ""
			return m.StartPairing()
		}
	case id == "on", id == "off":
		on := id == "on"
		return m.run(func(be Backend) error { return be.SetOn(on) }, map[bool]string{true: "rd.turned_on", false: "rd.turned_off"}[on])
	case id == "relay:connect":
		m.fieldOn, m.field, m.focus = true, nil, "relay:ok"
	case id == "relay:cancel":
		m.fieldOn, m.field, m.focus = false, nil, "relay:connect"
	case id == "relay:ok":
		link := strings.TrimSpace(string(m.field))
		if link == "" {
			return nil
		}
		m.fieldOn, m.field = false, nil
		return m.run(func(be Backend) error { return be.SetRelay(link) }, "rd.relay_set")
	case id == "relay:off":
		return m.run(func(be Backend) error { return be.RelayOff() }, "rd.relay_removed")
	case id == "https:on", id == "https:off":
		on := id == "https:on"
		return m.run(func(be Backend) error { return be.SetHTTPS(on) }, map[bool]string{true: "rd.https_turned_on", false: "rd.https_turned_off"}[on])
	case strings.HasPrefix(id, "ro:"):
		dev := strings.TrimPrefix(id, "ro:")
		ro := true
		for _, d := range m.st.Devices {
			if d.ID == dev {
				ro = !d.ReadOnly
			}
		}
		return m.run(func(be Backend) error { return be.SetReadOnly(dev, ro) }, "")
	case strings.HasPrefix(id, "rm:"):
		m.confirm = strings.TrimPrefix(id, "rm:")
		m.focus = "rm-no"
	case id == "rm-no":
		m.focus, m.confirm = "rm:"+m.confirm, ""
	case strings.HasPrefix(id, "rm-yes:"):
		dev := strings.TrimPrefix(id, "rm-yes:")
		m.confirm, m.focus = "", ""
		return m.run(func(be Backend) error { return be.Forget(dev) }, "rd.removed")
	}
	return nil
}

// run is an Op that calls f in the background, then reads the status again
// and says done (the note key, "" none) or what went wrong.
func (m *Model) run(f func(Backend) error, done string) Op {
	m.busy = i18n.T("rd.working")
	be := m.be
	return func() func(*Model) {
		err := f(be)
		st := be.Status()
		return func(m *Model) {
			m.busy, m.st = "", st
			switch {
			case err != nil:
				m.note, m.noteBad = err.Error(), true
			case done != "":
				m.note = i18n.T(done)
			}
		}
	}
}

// --- drawing ---------------------------------------------------------------

// frame collects the rows of a frame and its buttons.
type frame struct {
	w       int
	rows    []string
	buttons []button
	focus   string
	tight   bool // no room for the keys' hint at the bottom (D158)
}

func (f *frame) add(s string) { f.rows = append(f.rows, s) }

// text adds text broken between words, in color, indented by in.
func (f *frame) text(s, color string, in int) {
	for _, l := range sidebar.WrapWords(s, f.w-in-2) {
		f.add(strings.Repeat(" ", in) + color + sidebar.Fit(l, f.w-in-2) + reset)
	}
}

// btn is a button's cell: filled with the accent when it has the focus,
// on a pill otherwise; it is recorded at row y, column x.
func (f *frame) btn(id, label string, x int) (string, int) {
	w := sidebar.DisplayWidth(label) + 2
	f.buttons = append(f.buttons, button{id: id, y: len(f.rows), x: x, w: w})
	style := pill
	if id == f.focus {
		style = filled + bold
	}
	return style + " " + label + " " + reset, w
}

// line adds a row of buttons, right-aligned when right, after left (drawn,
// lw columns).
type spec struct{ id, label string }

func (f *frame) buttonRow(left string, lw int, right bool, bs ...spec) {
	total := 0
	for i, b := range bs {
		total += sidebar.DisplayWidth(b.label) + 2
		if i > 0 {
			total += 2
		}
	}
	if lw > 0 && lw+1+total > f.w-1 {
		// No room beside it: the buttons go on a row of their own.
		f.add(left)
		left, lw = "", 0
	}
	x := lw
	if right {
		x = max(f.w-2-total, lw+1)
	}
	var sb strings.Builder
	sb.WriteString(left + strings.Repeat(" ", max(x-lw, 0)))
	for i, b := range bs {
		if i > 0 {
			sb.WriteString("  ")
			x += 2
		}
		t, w := f.btn(b.id, b.label, x)
		sb.WriteString(t)
		x += w
	}
	f.add(sb.String())
}

// Render draws the dialog for w columns and h rows.
func (m *Model) Render(w, h int) []string {
	w, h = max(w, 30), max(h, 10)
	f := &frame{w: w, focus: m.focus}
	f.add(" " + accent + "📡 " + reset + bold + sidebar.Fit(i18n.T("rd.title"), w-5) + reset)
	m.tabs(f)
	f.add(" " + sep + strings.Repeat("─", w-2) + reset)
	if m.page == PageConnect {
		m.connectPage(f, h)
	} else {
		m.connectionPage(f)
	}
	// The bottom: the note, then the hint.
	foot := []string{}
	switch {
	case m.busy != "" && m.page == PageConnection:
		foot = append(foot, " "+muted+"⋯ "+sidebar.Fit(m.busy, w-4)+reset)
	case m.note != "" && m.noteBad:
		for _, l := range sidebar.WrapWords(m.note, w-5) {
			foot = append(foot, " "+red+"✕ "+sidebar.Fit(l, w-4)+reset)
		}
	case m.note != "":
		foot = append(foot, " "+green+"✓ "+sidebar.Fit(m.note, w-4)+reset)
	}
	if !f.tight {
		foot = append(foot, " "+sep+strings.Repeat("─", w-2)+reset, " "+faint+sidebar.Fit(i18n.T("rd.hint"), w-2)+reset)
	}
	rows := f.rows
	if len(rows) > h-len(foot) {
		rows = rows[:max(h-len(foot), 0)]
		var bs []button
		for _, b := range f.buttons {
			if b.y < len(rows) {
				bs = append(bs, b)
			}
		}
		f.buttons = bs
	}
	for len(rows) < h-len(foot) {
		rows = append(rows, "")
	}
	m.buttons = f.buttons
	if m.focus == "" && len(m.buttons) > 0 {
		m.focus = m.defaultFocus()
	}
	return append(rows, foot...)
}

// noteRows is how many rows the note under the page takes.
func (m *Model) noteRows() int {
	switch {
	case m.busy != "" && m.page == PageConnection:
		return 1
	case m.note != "" && m.noteBad:
		return 2
	case m.note != "":
		return 1
	}
	return 0
}

// defaultFocus is the button the focus goes to on a page with none.
func (m *Model) defaultFocus() string {
	for _, b := range m.buttons {
		if !strings.HasPrefix(b.id, "tab:") {
			return b.id
		}
	}
	return m.buttons[0].id
}

// tabs draws the two tabs: the page shown in the accent, underlined.
func (m *Model) tabs(f *frame) {
	var sb strings.Builder
	sb.WriteString(" ")
	x := 1
	for i, t := range []spec{{"tab:connect", i18n.T("rd.tab_connect")}, {"tab:connection", i18n.T("rd.tab_connection")}} {
		lw := sidebar.DisplayWidth(t.label) + 2
		f.buttons = append(f.buttons, button{id: t.id, y: len(f.rows), x: x, w: lw})
		style := muted
		if i == m.page {
			style = accent + bold + underline
		}
		if t.id == m.focus {
			style = filled + bold
		}
		sb.WriteString(style + " " + t.label + " " + reset + "  ")
		x += lw + 2
	}
	f.add(sb.String())
}

// connectPage is the code, its link, how it goes, the time left and the
// buttons; or what happened instead.
func (m *Model) connectPage(f *frame, h int) {
	w := f.w
	if m.connected == "" {
		m.forRow(f)
	}
	switch {
	case m.connected != "":
		f.add("")
		f.add("")
		f.add(center(green+bold+"✓ "+i18n.T("rd.connected", m.connected)+reset, 2+sidebar.DisplayWidth(i18n.T("rd.connected", m.connected)), w))
		f.add("")
		f.text(i18n.T("rd.connected_note"), muted, 3)
		f.add("")
		f.buttonRow("", 0, true, spec{"close", i18n.T("rd.close")})
		return
	case m.pairErr != "":
		f.add("")
		f.add(" " + red + "✕ " + reset + bold + sidebar.Fit(i18n.T("rd.no_code"), w-5) + reset)
		f.text(m.pairErr, muted, 3)
		f.add("")
		f.buttonRow("", 0, true, spec{"new", i18n.T("rd.try_again")}, spec{"close", i18n.T("rd.close")})
		return
	case m.pair == nil:
		f.add("")
		f.add(center(muted+"⋯ "+i18n.T("rd.making")+reset, 2+sidebar.DisplayWidth(i18n.T("rd.making")), w))
		return
	}
	if m.expired() {
		f.add("")
		f.add(center(yellow+"◷ "+i18n.T("rd.expired")+reset, 2+sidebar.DisplayWidth(i18n.T("rd.expired")), w))
		f.add("")
		f.text(i18n.T("rd.expired_note"), muted, 3)
		f.add("")
		if m.focus == "copy" {
			m.focus, f.focus = "new", "new"
		}
		f.buttonRow("", 0, true, spec{"new", i18n.T("rd.new")}, spec{"close", i18n.T("rd.close")})
		return
	}
	// The code first, the link under it (D158). When the popup is short the
	// page drops, in turn, the blank rows and the sentence about scanning,
	// the link's box, then the keys' hint; then it draws the code a third
	// smaller and tries again (D189); only then it gives up the code.
	scan := len(sidebar.WrapWords(i18n.T("rd.scan"), w-5))
	room := h - len(f.rows) - 2 - m.noteRows()
	code, qw, step := m.qr, 0, -1
	for _, c := range [][]string{m.qr, m.qrSmall} {
		if step = fitStep(c, w, room, scan); step >= 0 {
			code, qw = c, sidebar.DisplayWidth(sidebar.Plain(c[0]))
			break
		}
	}
	f.tight = step == 3
	if step == 0 {
		f.add("")
	}
	if step >= 0 {
		for _, l := range code {
			f.add(strings.Repeat(" ", max((w-qw)/2, 0)) + l)
		}
	} else {
		f.add("")
		f.text(i18n.T("rd.too_small"), yellow, 3)
	}
	if step == 0 || step < 0 {
		f.add("")
		f.text(i18n.T("rd.scan"), "", 3)
	}
	if step <= 1 {
		// The link in a box, cut in the middle; Copy takes it whole.
		bw := w - 8
		f.add("   " + sep + "╭" + strings.Repeat("─", bw+2) + "╮" + reset)
		f.add("   " + sep + "│" + reset + " " + accent + fitMiddle(m.pair.URL, bw) + reset + " " + sep + "│" + reset)
		f.add("   " + sep + "╰" + strings.Repeat("─", bw+2) + "╯" + reset)
	} else {
		f.add("   " + accent + fitMiddle(m.pair.URL, w-5) + reset)
	}
	left := m.pair.Expires.Sub(m.now())
	via := "● " + viaText(m.pair.Via)
	when := i18n.T("rd.left", clock(left))
	color := green
	if left < 30*time.Second {
		color = yellow
	}
	tail := " · " + when + " · " + i18n.T("rd.once")
	if sidebar.DisplayWidth(via+tail) > w-4 {
		tail = " · " + when
	}
	if sidebar.DisplayWidth(via+tail) > w-4 {
		via = sidebar.Fit(via, max(w-4-sidebar.DisplayWidth(tail), 4))
	}
	f.add("   " + color + via + reset + muted + tail + reset)
	if step == 0 || step < 0 {
		f.add("")
	}
	copyLabel := i18n.T("rd.copy")
	if !m.copiedAt.IsZero() && m.now().Sub(m.copiedAt) < 2*time.Second {
		copyLabel = "✓ " + i18n.T("rd.copied")
	}
	f.buttonRow("   ", 3, false, spec{"copy", copyLabel}, spec{"new", i18n.T("rd.new")}, spec{"close", i18n.T("rd.close")})
}

// fitStep is the first of D158's steps at which code fits in room rows
// under the tabs of a page w wide, scan the sentence's rows; -1 for none.
// Rows by step: code, blank, scan, box (3), way, blank, buttons; then
// without the blanks and the sentence; then the link on one line; then
// without the hint's 2 rows (Render's foot).
func fitStep(code []string, w, room, scan int) int {
	if len(code) == 0 || sidebar.DisplayWidth(sidebar.Plain(code[0])) > w-2 {
		return -1
	}
	n := len(code)
	for i, need := range []int{1 + n + 1 + scan + 3 + 1 + 1 + 1, n + 3 + 1 + 1, n + 1 + 1 + 1, n + 1 + 1 + 1 - 2} {
		if need <= room {
			return i
		}
	}
	return -1
}

// connectionPage is access, the relay, Tailscale's https and the devices.
func (m *Model) connectionPage(f *frame) {
	w, st := f.w, m.st
	f.add("")
	f.text(i18n.T("rd.settings_intro"), muted, 1)
	f.add("")
	// Access.
	state, color, note := "○ "+i18n.T("rd.off"), muted, i18n.T("rd.access_off_note")
	toggle := spec{"on", i18n.T("rd.turn_on")}
	if st.On {
		state, color, note = "● "+i18n.T("rd.on"), green, i18n.T("rd.access_on_note")
		toggle = spec{"off", i18n.T("rd.turn_off")}
	}
	head := " " + bold + i18n.T("rd.access") + reset + "  " + color + bold + state + reset
	f.buttonRow(head, 1+sidebar.DisplayWidth(i18n.T("rd.access"))+2+sidebar.DisplayWidth(state), true, toggle)
	f.text(note, muted, 3)
	f.add("")
	// The relay.
	f.add(" " + bold + i18n.T("rd.relay") + reset)
	switch {
	case m.fieldOn:
		f.text(i18n.T("rd.relay_paste"), muted, 3)
		bw := w - 8
		f.add("   " + accent + "╭" + strings.Repeat("─", bw+2) + "╮" + reset)
		f.add("   " + accent + "│" + reset + " " + field(m.field, bw) + " " + accent + "│" + reset)
		f.add("   " + accent + "╰" + strings.Repeat("─", bw+2) + "╯" + reset)
		f.buttonRow("", 0, true, spec{"relay:ok", i18n.T("rd.relay_ok")}, spec{"relay:cancel", i18n.T("rd.cancel")})
	case st.Relay != "":
		rs := i18n.T("remote.relay_connecting")
		rc := yellow
		switch {
		case !st.Running:
			rs, rc = i18n.T("rd.relay_idle"), muted
		case st.RelayState == "connected":
			rs, rc = i18n.T("remote.relay_connected"), green
		case st.RelayState == "refused":
			rs, rc = i18n.T("remote.relay_refused"), red
		}
		host := st.Relay
		if sidebar.DisplayWidth(host) > w-10-sidebar.DisplayWidth(rs) {
			host = sidebar.Fit(host, max(w-10-sidebar.DisplayWidth(rs), 4))
		}
		left := "   " + host + " " + rc + "● " + rs + reset
		f.buttonRow(left, 3+sidebar.DisplayWidth(host)+3+sidebar.DisplayWidth(rs), true, spec{"relay:off", i18n.T("rd.relay_off")})
		f.text(i18n.T("rd.relay_on_note"), muted, 3)
	default:
		f.text(i18n.T("rd.relay_none"), muted, 3)
		f.buttonRow("", 0, true, spec{"relay:connect", i18n.T("rd.relay_connect")})
	}
	f.add("")
	// Tailscale's https.
	hs, hc, hn := "○ "+i18n.T("rd.off"), muted, i18n.T("rd.https_off_note")
	hb := spec{"https:on", i18n.T("rd.turn_on")}
	if st.HTTPS {
		hs, hc, hn = "● "+i18n.T("rd.on"), green, i18n.T("rd.https_on_note")
		hb = spec{"https:off", i18n.T("rd.turn_off")}
	}
	head = " " + bold + i18n.T("rd.https") + reset + "  " + hc + bold + hs + reset
	f.buttonRow(head, 1+sidebar.DisplayWidth(i18n.T("rd.https"))+2+sidebar.DisplayWidth(hs), true, hb)
	f.text(hn, muted, 3)
	f.add("")
	// The devices.
	f.add(" " + bold + i18n.T("rd.devices") + reset + muted + "  " + strconv.Itoa(len(st.Devices)) + reset)
	if len(st.Devices) == 0 {
		f.text(i18n.T("rd.no_devices"), faint, 3)
	}
	for _, d := range st.Devices {
		icon := sidebar.DeviceIcon(d.Name, sidebar.IconsEmoji)
		seen := i18n.T("remote.never")
		if !d.Seen.IsZero() {
			seen = ago(m.now(), d.Seen)
		}
		if d.ReadOnly {
			seen += " · " + i18n.T("remote.read_only")
		}
		if d.Guest {
			seen = i18n.T("remote.guest") + " · " + seen
		}
		if m.confirm == d.ID {
			q := i18n.T("rd.remove_q", d.Name)
			f.buttonRow("   "+yellow+q+reset, 3+sidebar.DisplayWidth(q), true, spec{"rm-yes:" + d.ID, i18n.T("rd.remove")}, spec{"rm-no", i18n.T("rd.cancel")})
			continue
		}
		ro := i18n.T("rd.read_only")
		if d.ReadOnly {
			ro = i18n.T("rd.allow")
		}
		nw := max(w-4-6-2-sidebar.DisplayWidth(seen), 6)
		name := sidebar.Fit(d.Name, min(sidebar.DisplayWidth(d.Name), nw))
		left := "   " + icon + " " + name + "  " + muted + seen + reset
		f.buttonRow(left, 3+2+1+sidebar.DisplayWidth(name)+2+sidebar.DisplayWidth(seen), true, spec{"ro:" + d.ID, ro}, spec{"rm:" + d.ID, i18n.T("rd.remove")})
	}
}

// forRow is who the code is for (D160): one of the user's devices, or
// someone else, with what that one may do.
func (m *Model) forRow(f *frame) {
	mark := func(on bool) string {
		if on {
			return "● "
		}
		return "○ "
	}
	label := i18n.T("rd.for")
	f.buttonRow("   "+muted+label+reset+"  ", 3+sidebar.DisplayWidth(label)+2, false,
		spec{"for:me", mark(!m.guest) + i18n.T("rd.for_me")}, spec{"for:guest", mark(m.guest) + i18n.T("rd.for_guest")})
	if m.guest {
		f.text(i18n.T("rd.guest_note"), yellow, 3)
	}
}

// viaText says how a code reaches this computer.
func viaText(via string) string {
	switch via {
	case "relay":
		return i18n.T("rd.via_relay")
	case "https":
		return i18n.T("rd.via_https")
	case "tailscale":
		return i18n.T("rd.via_tailscale")
	}
	return i18n.T("rd.via_lan")
}

// center is s (sw columns wide) in the middle of w columns.
func center(s string, sw, w int) string { return strings.Repeat(" ", max((w-sw)/2, 0)) + s }

// fitMiddle is s in w columns: cut in the middle with "…" when longer, so
// both the address and the end show.
func fitMiddle(s string, w int) string {
	r := []rune(s)
	if len(r) <= w {
		return s + strings.Repeat(" ", w-len(r))
	}
	if w < 5 {
		return string(r[:w])
	}
	head := (w - 1) * 3 / 5
	return string(r[:head]) + "…" + string(r[len(r)-(w-1-head):])
}

// field is the link field's text, bw columns, its end shown with the cursor.
func field(r []rune, bw int) string {
	if len(r) == 0 {
		return cursorOn + " " + cursorNo + faint + sidebar.Fit(" https://…#…", bw-1) + reset
	}
	start := max(len(r)-(bw-1), 0)
	s := string(r[start:])
	return s + cursorOn + " " + cursorNo + strings.Repeat(" ", max(bw-1-len(r[start:]), 0))
}

// clock is d as m:ss.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return strconv.Itoa(s/60) + ":" + pad2(s%60)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// ago is how long ago t was, in words.
func ago(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return i18n.T("phone.just_now")
	case d < time.Hour:
		return i18n.T("phone.minutes_ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return i18n.T("phone.hours_ago", int(d/time.Hour))
	}
	return i18n.T("phone.days_ago", int(d/(24*time.Hour)))
}
