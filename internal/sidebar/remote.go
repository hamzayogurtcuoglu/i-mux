package sidebar

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// Folds of the Remote view's sections (@imux_fold, D155).
const (
	foldThis  = "remote:this"
	foldOther = "remote:other"
)

// AccessView is this computer's remote access (D155): what the phone
// server's files say, read when the sidebar gathers.
type AccessView struct {
	On      bool   // access is turned on (the setting)
	Running bool   // the server runs
	Via     string // "relay", "https" (Tailscale's), "lan"
	Relay   string // the relay's host
	State   string // the relay's state: "connected", "connecting", "refused"
	Devices []DeviceView
}

// DeviceView is a paired device.
type DeviceView struct {
	ID, Name string
	Seen     time.Time // zero: never
	ReadOnly bool
	Guest    bool // someone else's (D160)
}

// readAccess reads the access of st (D155): files only, no process.
func readAccess(st *phone.Store) AccessView {
	set := st.Settings()
	a := AccessView{On: set.On, Running: st.Running() != nil, Via: "lan"}
	switch r := st.Relay(); {
	case r != nil:
		a.Via, a.Relay, a.State = "relay", r.URL, st.RelayState().State
		if u, err := url.Parse(r.URL); err == nil && u.Host != "" {
			a.Relay = u.Host
		}
	case set.HTTPS:
		a.Via = "https"
	}
	ds, _ := st.Devices()
	for _, d := range ds {
		dv := DeviceView{ID: d.ID, Name: d.Name, ReadOnly: d.ReadOnly, Guest: d.Guest}
		if d.Seen > 0 {
			dv.Seen = time.Unix(d.Seen, 0)
		}
		a.Devices = append(a.Devices, dv)
	}
	return a
}

// renderRemote is the Remote view (D155): THIS COMPUTER (access on or off,
// how devices reach it, the devices, connect one) and OTHER COMPUTERS (the
// machines over SSH, D74, a tree as VS Code's Remote Explorer).
func renderRemote(m Model, w, h int) ([]Line, ListView) {
	ic := m.icons()
	more := button(ic.Add, muted, Action{Kind: ActRemoteConnect})
	more.Tip = i18n.T("remote.connect_row")
	head, style := " "+i18n.T("sidebar.remote"), title
	if m.Tip != "" {
		head, style = " "+m.Tip, tipStyle
	}
	out := []Line{buttons(w, Cell{Text: style + fit(head, w-more.W) + reset}, more)}
	rows := thisComputer(m, w, ic)
	rows = append(rows, Line{Text: strings.Repeat(" ", w)})
	rows = append(rows, otherComputers(m, w, ic)...)
	n := 0
	if h > 0 {
		n = h - len(out)
	}
	return withList(out, rows, m.Scroll, n, w)
}

// thisComputer is THIS COMPUTER: its title with the On / Off pill, then,
// unless folded, how it is reached, the devices and the two buttons.
func thisComputer(m Model, w int, ic Icons) []Line {
	a := m.Access
	folded := m.Fold[foldThis]
	pill, pc := "○ "+i18n.T("remote.off"), muted
	if a.On {
		pill, pc = "● "+i18n.T("remote.on"), green
	}
	pw := runes(pill) + 2
	toggle := Cell{X: w - pw, W: pw, Text: " " + pc + bold + pill + reset + " ", Action: Action{Kind: ActRemoteToggle}}
	toggle.Tip = i18n.T("remote.toggle_tip")
	arrow := ic.fold(folded)
	tw := w - pw
	fold := Cell{
		X: 0, W: tw, Text: " " + muted + arrow + reset + " " + title + fit(i18n.T("remote.this"), max(tw-3, 1)) + reset,
		Action: Action{Kind: ActFold, Section: foldThis},
	}
	cells := []Cell{fold, toggle}
	out := []Line{{Text: compose(cells, w), Cells: cells}}
	if folded {
		return out
	}
	settings := Action{Kind: ActRemoteSettings}
	// What reaches this computer, under its heading; then the devices under
	// theirs (D159). Headings and the reach row say, they do nothing.
	out = append(out, subhead(i18n.T("remote.connection"), "", w), reachRow(a, w), Line{Text: strings.Repeat(" ", w)})
	count := ""
	if len(a.Devices) > 0 {
		count = strconv.Itoa(len(a.Devices))
	}
	out = append(out, subhead(i18n.T("remote.devices"), count, w))
	for _, d := range a.Devices {
		out = append(out, deviceRow(d, m.Icons, w, m.Now))
	}
	if len(a.Devices) == 0 && w > 8 {
		for _, l := range wrapWords(i18n.T("remote.no_devices"), w-4) {
			out = append(out, Line{Text: faint + fit("   "+l, w) + reset})
		}
	}
	out = append(out,
		Line{Text: cyan + fit("   "+ic.Add+" "+i18n.T("remote.connect_row"), w) + reset, Action: Action{Kind: ActRemoteConnect}},
		Line{Text: muted + fit("   ⚙ "+i18n.T("remote.settings_row"), w) + reset, Action: settings})
	return out
}

// subhead is a part's heading under THIS COMPUTER (D159): small, in
// capitals as the catalog writes them, the count beside it.
func subhead(text, count string, w int) Line {
	t := "   " + muted + bold + text + reset
	tw := 3 + runes(text)
	if count != "" {
		t += "  " + faint + count + reset
		tw += 2 + runes(count)
	}
	if tw > w {
		return Line{Text: muted + bold + fit("   "+text, w) + reset}
	}
	return Line{Text: t + strings.Repeat(" ", w-tw)}
}

// reachRow says what reaches this computer, its state on the right; or
// that nothing can (D159).
func reachRow(a AccessView, w int) Line {
	var left, right, rc string
	switch {
	case !a.On:
		return Line{Text: muted + fit("   ○ "+i18n.T("remote.reach_off"), w) + reset}
	case !a.Running:
		return Line{Text: muted + fit("   "+i18n.T("remote.reach_starting"), w) + reset}
	case a.Via == "relay":
		left = i18n.T("remote.via_relay", a.Relay)
		right, rc = i18n.T("remote.relay_connecting"), yellow
		switch a.State {
		case "connected":
			right, rc = i18n.T("remote.relay_connected"), green
		case "refused":
			right, rc = i18n.T("remote.relay_refused"), red
		}
	case a.Via == "https":
		left, right, rc = i18n.T("remote.reach_https"), i18n.T("remote.ready"), green
	default:
		left, right, rc = i18n.T("remote.reach_lan"), i18n.T("remote.ready"), green
	}
	right = "● " + right
	rw := runes(right) + 1
	if rw > w/2 {
		right, rw = "●", 2
	}
	lw := max(w-rw-3-1, 1) // a space at least before the state
	l := fit(left, min(runes(left), lw))
	return Line{Text: spread("   "+l, 3+runes(l), rc+right+reset+" ", rw, w)}
}

// DeviceIcon is a device's icon by its name: a phone or a tablet, else a
// computer.
func DeviceIcon(name, theme string) string {
	l := strings.ToLower(name)
	mobile := false
	for _, k := range []string{"iphone", "ipad", "android", "phone", "pixel", "galaxy", "mobile", "tablet"} {
		mobile = mobile || strings.Contains(l, k)
	}
	if theme == IconsNerd {
		if mobile {
			return "" // Font Awesome's mobile
		}
		return "" // and laptop
	}
	if mobile {
		return "📱"
	}
	return "💻"
}

// deviceRow is a paired device: its icon and name, "read only" and when it
// was last seen on the right; a click opens its menu.
func deviceRow(d DeviceView, theme string, w int, now time.Time) Line {
	right := i18n.T("remote.never")
	if !d.Seen.IsZero() {
		right = age(now, d.Seen)
	}
	if d.ReadOnly {
		right = i18n.T("remote.read_only") + " · " + right
	}
	if d.Guest {
		right = i18n.T("remote.guest") + " · " + right
	}
	rw := runes(right)
	if rw > w/2 {
		right, rw = "", 0
	}
	icon := DeviceIcon(d.Name, theme)
	lead := 3 + DisplayWidth(icon) + 1
	nw := max(w-lead-rw-1, 1)
	left := "   " + icon + " " + fit(d.Name, min(runes(d.Name), nw))
	r := ""
	if rw > 0 {
		r = muted + right + reset + " "
		rw++
	}
	return Line{Text: spread(left, lead+min(runes(d.Name), nw), r, rw, w), Action: Action{Kind: ActDeviceMenu, Path: d.ID}}
}

// otherComputers is OTHER COMPUTERS: the machines (D74) with + to add one.
func otherComputers(m Model, w int, ic Icons) []Line {
	folded := m.Fold[foldOther]
	out := []Line{header(foldOther, i18n.T("remote.other"), folded, "", w, Action{Kind: ActMachineAdd}, ic)}
	if folded {
		return out
	}
	if len(m.Machines) == 0 {
		for _, l := range wrapWords(i18n.T("machine.empty"), w-4) {
			out = append(out, Line{Text: faint + fit("   "+l, w) + reset})
		}
		out = append(out, Line{Text: cyan + fit("   "+ic.Add+" "+i18n.T("machine.add_row"), w) + reset, Action: Action{Kind: ActMachineAdd}})
	}
	for _, mv := range m.Machines {
		if mv.Peer {
			out = append(out, peerRow(mv, w)) // its projects are in Agents (D165)
			continue
		}
		out = append(out, machineTree(mv, m.Fold[foldMachine+mv.Name], w, m.Now, m.Tick, ic)...)
	}
	return out
}
