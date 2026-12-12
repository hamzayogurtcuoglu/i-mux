package remotedialog

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// fake is a Backend that records what it was asked.
type fake struct {
	st      Status
	calls   []string
	copied  string
	failOn  string // a call that fails
	qrLines int
}

func (f *fake) do(c string) error {
	f.calls = append(f.calls, c)
	if c == f.failOn {
		return errors.New("it failed: " + c)
	}
	return nil
}
func (f *fake) Status() Status { return f.st }
func (f *fake) Pair(guest bool) (Pairing, error) {
	c := "pair"
	if guest {
		c = "pair guest"
	}
	if err := f.do(c); err != nil {
		return Pairing{}, err
	}
	f.st.On = true
	return Pairing{URL: "https://relay.example.net/r/AAAAAAAAAAAAAAAAAAAAAA/#p=tok.key-that-is-long-enough-to-cut", Via: "relay", Expires: clockNow.Add(2 * time.Minute)}, nil
}
func (f *fake) CancelPairing() { _ = f.do("cancel") }
func (f *fake) QR(string) (lines, small []string, err error) {
	n := f.qrLines
	if n == 0 {
		n = 10
	}
	for range n {
		lines = append(lines, strings.Repeat("▀", 2*n))
	}
	// A third of the rows, half the columns (D189).
	for range (2*n + 2) / 3 {
		small = append(small, strings.Repeat("🬋", n))
	}
	return lines, small, nil
}
func (f *fake) Copy(t string) error { f.copied = t; return f.do("copy") }
func (f *fake) SetOn(on bool) error {
	f.st.On = on
	return f.do(map[bool]string{true: "on", false: "off"}[on])
}
func (f *fake) SetRelay(l string) error { return f.do("relay " + l) }
func (f *fake) RelayOff() error         { f.st.Relay = ""; return f.do("relay off") }
func (f *fake) SetHTTPS(on bool) error  { f.st.HTTPS = on; return f.do("https") }
func (f *fake) SetReadOnly(id string, ro bool) error {
	return f.do("ro " + id + map[bool]string{true: " on", false: " off"}[ro])
}
func (f *fake) Forget(id string) error { return f.do("forget " + id) }

var clockNow = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

// run does an Op at once, as Run would in the background.
func run(m *Model, op Op) {
	if op != nil {
		op()(m)
	}
}

func screen(m *Model, w, h int) string {
	var b strings.Builder
	for _, l := range m.Render(w, h) {
		b.WriteString(sidebar.Plain(l) + "\n")
	}
	return b.String()
}

// clickOn clicks the button whose label holds text.
func clickOn(t *testing.T, m *Model, w, h int, text string) Op {
	t.Helper()
	rows := m.Render(w, h)
	for _, b := range m.buttons {
		// The row by columns: a wide character takes two.
		var p []string
		for _, r := range sidebar.Plain(rows[b.y]) {
			p = append(p, string(r))
			if sidebar.DisplayWidth(string(r)) == 2 {
				p = append(p, "")
			}
		}
		if b.x+b.w <= len(p) && strings.Contains(strings.Join(p[b.x:b.x+b.w], ""), text) {
			return m.Click(b.x+1, b.y+1)
		}
	}
	t.Fatalf("no button %q in\n%s", text, screen(m, w, h))
	return nil
}

// TestConnectPage (D156): the code, the link cut in the middle, the way,
// the time left; Copy link copies it whole; a new device closes the
// dialog; an expired code offers a new one; every row fits.
func TestConnectPage(t *testing.T) {
	i18n.SetLocale("en")
	now := clockNow
	f := &fake{}
	m := New(f, PageConnect, func() time.Time { return now })
	if !m.NeedsPairing() {
		t.Fatal("no pairing asked")
	}
	run(m, m.StartPairing())
	text := screen(m, 74, 40)
	for _, want := range []string{
		"📡 Remote", "Connect a device", "Access settings", "Scan the code with a phone, or open the link", "https://relay.example.net/r/", "…", "-cut",
		"● Through your relay, from anywhere · 2:00 left · works once", "Copy link", "New code", "Close", "Tab moves",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	for _, w := range []int{40, 74, 100} {
		for i, l := range m.Render(w, 40) {
			if d := sidebar.DisplayWidth(sidebar.Plain(l)); d > w {
				t.Errorf("w=%d row %d is %d wide: %q", w, i, d, sidebar.Plain(l))
			}
		}
	}
	if m.focus != "copy" {
		t.Errorf("focus %q", m.focus)
	}
	run(m, m.Key("enter"))
	if !strings.HasSuffix(f.copied, "-cut") || !strings.Contains(screen(m, 74, 40), "✓ Copied") {
		t.Errorf("copy: %q", f.copied)
	}
	// Too short for the code: the link alone.
	if text := screen(m, 74, 12); !strings.Contains(text, "too small for the code") || strings.Contains(text, "▀▀▀") {
		t.Errorf("short:\n%s", text)
	}
	// Time passes; under 30 s the way turns yellow.
	now = now.Add(95 * time.Second)
	if !strings.Contains(screen(m, 74, 40), "0:25 left") {
		t.Errorf("countdown:\n%s", screen(m, 74, 40))
	}
	// A device pairs: it says so, and closes 1.5 s later.
	f.st.Devices = []Device{{ID: "d1", Name: "iPhone"}}
	m.Tick()
	if !strings.Contains(screen(m, 74, 40), "✓ Connected: iPhone") || m.Done() {
		t.Fatalf("paired:\n%s", screen(m, 74, 40))
	}
	now = now.Add(2 * time.Second)
	m.Tick()
	if !m.Done() || strings.Contains(strings.Join(f.calls, ","), "cancel") {
		t.Errorf("done %v, calls %v", m.Done(), f.calls)
	}

	// Expired: New code; Esc closes and drops the code.
	f2 := &fake{}
	m = New(f2, PageConnect, func() time.Time { return now })
	run(m, m.StartPairing())
	now = now.Add(3 * time.Minute)
	text = screen(m, 74, 40)
	if !strings.Contains(text, "This code has expired") || strings.Contains(text, "Copy link") || m.focus != "new" {
		t.Fatalf("expired (focus %q):\n%s", m.focus, text)
	}
	run(m, clickOn(t, m, 74, 40, "New code"))
	if strings.Count(strings.Join(f2.calls, ","), "pair") != 2 {
		t.Errorf("new code: %v", f2.calls)
	}
	run(m, m.Key("esc"))
	if !m.Done() || f2.calls[len(f2.calls)-1] != "cancel" {
		t.Errorf("esc: %v %v", m.Done(), f2.calls)
	}

	// No code: what went wrong, and Try again.
	f3 := &fake{failOn: "pair"}
	m = New(f3, PageConnect, func() time.Time { return now })
	run(m, m.StartPairing())
	if text := screen(m, 74, 40); !strings.Contains(text, "Could not make a code") || !strings.Contains(text, "it failed: pair") || !strings.Contains(text, "Try again") {
		t.Errorf("failed:\n%s", text)
	}
}

// TestConnectionPage (D156): access, the relay, Tailscale's https and the
// devices, each with its buttons; the relay's link typed in a field; a
// device's Remove asked again; an error shown; Tab moves the focus.
func TestConnectionPage(t *testing.T) {
	i18n.SetLocale("en")
	now := clockNow
	f := &fake{st: Status{
		On: true, Running: true, Via: "relay", Relay: "relay.example.net", RelayState: "connected",
		Devices: []Device{{ID: "d1", Name: "iPhone", Seen: now.Add(-5 * time.Minute)}, {ID: "d2", Name: "Windows · Edge", ReadOnly: true}},
	}}
	m := New(f, PageConnection, func() time.Time { return now })
	text := screen(m, 74, 40)
	for _, want := range []string{
		"Access  ● On", "Turn off", "Relay", "relay.example.net ● connected", "Disconnect", "Tailscale HTTPS  ○ Off", "Turn on",
		"Devices  2", "📱 iPhone  5 min ago", "Read only", "💻 Windows · Edge  never · read only", "Allow control", "Remove",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	for _, w := range []int{50, 74} {
		for i, l := range m.Render(w, 40) {
			if d := sidebar.DisplayWidth(sidebar.Plain(l)); d > w {
				t.Errorf("w=%d row %d is %d wide: %q", w, i, d, sidebar.Plain(l))
			}
		}
	}
	run(m, clickOn(t, m, 74, 40, "Turn off"))
	if f.calls[len(f.calls)-1] != "off" || !strings.Contains(screen(m, 74, 40), "✓ Access is off") {
		t.Errorf("off: %v\n%s", f.calls, screen(m, 74, 40))
	}
	run(m, clickOn(t, m, 74, 40, "Read only"))
	if f.calls[len(f.calls)-1] != "ro d1 on" {
		t.Errorf("read only: %v", f.calls)
	}
	run(m, clickOn(t, m, 74, 40, "Allow control"))
	if f.calls[len(f.calls)-1] != "ro d2 off" {
		t.Errorf("allow: %v", f.calls)
	}
	// Remove asks first; Cancel keeps it; Remove removes it.
	run(m, clickOn(t, m, 74, 40, "Remove"))
	if !strings.Contains(screen(m, 74, 40), "Remove iPhone?") || m.focus != "rm-no" {
		t.Fatalf("confirm:\n%s", screen(m, 74, 40))
	}
	run(m, m.Key("enter")) // Cancel has the focus
	if strings.Contains(screen(m, 74, 40), "Remove iPhone?") || strings.Contains(strings.Join(f.calls, ","), "forget") {
		t.Fatal("cancel removed it")
	}
	run(m, clickOn(t, m, 74, 40, "Remove"))
	run(m, clickOn(t, m, 74, 40, "Remove"))
	if f.calls[len(f.calls)-1] != "forget d1" {
		t.Errorf("remove: %v", f.calls)
	}
	// The relay: Disconnect, then Connect a relay… with its link pasted.
	run(m, clickOn(t, m, 74, 40, "Disconnect"))
	if f.calls[len(f.calls)-1] != "relay off" || !strings.Contains(screen(m, 74, 40), "Connect a relay…") {
		t.Fatalf("relay off:\n%s", screen(m, 74, 40))
	}
	run(m, clickOn(t, m, 74, 40, "Connect a relay…"))
	m.Paste(" https://relay.example.net#secret \n")
	if !strings.Contains(screen(m, 74, 40), "https://relay.example.net#secret") {
		t.Fatalf("field:\n%s", screen(m, 74, 40))
	}
	run(m, m.Key("enter"))
	if f.calls[len(f.calls)-1] != "relay https://relay.example.net#secret" {
		t.Errorf("relay: %v", f.calls)
	}
	// An error is shown in red words.
	f.failOn = "https"
	run(m, m.Press("https:on")) // the second Turn on: access is off too
	m.Render(74, 40)
	if text := screen(m, 74, 40); !strings.Contains(text, "✕ it failed: https") {
		t.Errorf("error:\n%s", text)
	}
	// Tab goes round the buttons; 1 shows the Connect page.
	m.focus = ""
	m.Render(74, 40)
	first := m.focus
	for range len(m.buttons) {
		m.Key("tab")
	}
	if m.focus != first {
		t.Errorf("tab round: %q, want %q", m.focus, first)
	}
	run(m, m.Key("1"))
	if m.Page() != PageConnect || !m.NeedsPairing() {
		t.Error("1: not the Connect page")
	}
}

// TestCodeFits (D158, D189): a relay's code (27 rows at level L with a
// 2-module border) is drawn first, right under the tabs, with the link
// under it, in a 74×40 popup, the page compacted as it gets shorter; below
// 34 rows the code is drawn a third smaller (18 rows), the link still under
// it; at 74×24 it says the window is too small and keeps the link.
func TestCodeFits(t *testing.T) {
	i18n.SetLocale("en")
	f := &fake{qrLines: 27}
	m := New(f, PageConnect, func() time.Time { return clockNow })
	run(m, m.StartPairing())
	for _, h := range []int{48, 40, 36, 34} {
		rows := m.Render(74, h)
		if len(rows) != h {
			t.Fatalf("h=%d: %d rows", h, len(rows))
		}
		first, link := -1, -1
		for i, l := range rows {
			p := sidebar.Plain(l)
			if first < 0 && strings.Contains(p, "▀▀▀") {
				first = i
			}
			if strings.Contains(p, "https://relay.example.net") {
				link = i
			}
		}
		if first < 0 || first > 5 || link < first+27 || link > first+32 {
			t.Errorf("h=%d: code at %d, link at %d:\n%s", h, first, link, screen(m, 74, h))
		}
		if !strings.Contains(screen(m, 74, h), "Copy link") {
			t.Errorf("h=%d: no buttons:\n%s", h, screen(m, 74, h))
		}
	}
	// The owner's popup (32 rows inside, D189) and shorter: the small code.
	for _, h := range []int{33, 32, 28, 25} {
		rows := m.Render(74, h)
		first, last, link := -1, -1, -1
		for i, l := range rows {
			p := sidebar.Plain(l)
			if strings.Contains(p, "🬋🬋🬋") {
				if first < 0 {
					first = i
				}
				last = i
			}
			if strings.Contains(p, "https://relay.example.net") {
				link = i
			}
		}
		text := screen(m, 74, h)
		if first < 0 || last-first+1 != 18 || link <= last || strings.Contains(text, "▀▀▀") || strings.Contains(text, "too small") {
			t.Errorf("h=%d: small code at %d–%d, link at %d:\n%s", h, first, last, link, text)
		}
		if !strings.Contains(text, "Copy link") {
			t.Errorf("h=%d: no buttons:\n%s", h, text)
		}
	}
	if text := screen(m, 74, 24); !strings.Contains(text, "too small for the code") || strings.Contains(text, "▀▀▀") || strings.Contains(text, "🬋") || !strings.Contains(text, "https://relay") {
		t.Errorf("24 rows:\n%s", text)
	}
}

// TestCodeForSomeoneElse (D160): the code is for one of the user's devices
// first; Someone else makes a guest's code instead (the old one dropped) and
// says what a guest may do; back to My device makes a device's again.
func TestCodeForSomeoneElse(t *testing.T) {
	i18n.SetLocale("en")
	f := &fake{}
	m := New(f, PageConnect, func() time.Time { return clockNow })
	run(m, m.StartPairing())
	text := screen(m, 74, 40)
	if !strings.Contains(text, "For   ● My device    ○ Someone else") || strings.Contains(text, "only watches until") {
		t.Fatalf("for:\n%s", text)
	}
	run(m, clickOn(t, m, 74, 40, "Someone else"))
	if got := strings.Join(f.calls, ","); got != "pair,cancel,pair guest" {
		t.Errorf("calls %s", got)
	}
	text = screen(m, 74, 40)
	if !strings.Contains(text, "○ My device    ● Someone else") || !strings.Contains(text, "only watches until you allow") || !strings.Contains(text, "Copy link") {
		t.Errorf("guest:\n%s", text)
	}
	run(m, clickOn(t, m, 74, 40, "Someone else")) // the same choice: nothing new
	run(m, clickOn(t, m, 74, 40, "My device"))
	if got := strings.Join(f.calls, ","); got != "pair,cancel,pair guest,cancel,pair" {
		t.Errorf("calls %s", got)
	}
	for _, w := range []int{40, 74} {
		for i, l := range m.Render(w, 40) {
			if d := sidebar.DisplayWidth(sidebar.Plain(l)); d > w {
				t.Errorf("w=%d row %d is %d wide: %q", w, i, d, sidebar.Plain(l))
			}
		}
	}
}

// TestCopiedCodeOutlivesDialog (D163): closing the dialog drops a code
// nobody copied, and keeps one whose link was copied.
func TestCopiedCodeOutlivesDialog(t *testing.T) {
	i18n.SetLocale("en")
	f := &fake{}
	m := New(f, PageConnect, func() time.Time { return clockNow })
	run(m, m.StartPairing())
	run(m, m.Key("esc"))
	if f.calls[len(f.calls)-1] != "cancel" {
		t.Errorf("not copied, closed: %v", f.calls)
	}
	f2 := &fake{}
	m = New(f2, PageConnect, func() time.Time { return clockNow })
	run(m, m.StartPairing())
	run(m, m.Press("copy"))
	run(m, m.Key("esc"))
	if strings.Contains(strings.Join(f2.calls, ","), "cancel") || !m.Done() {
		t.Errorf("copied, closed: %v", f2.calls)
	}
	// A new code is not copied yet.
	f3 := &fake{}
	m = New(f3, PageConnect, func() time.Time { return clockNow })
	run(m, m.StartPairing())
	run(m, m.Press("copy"))
	run(m, m.Press("new"))
	run(m, m.Key("esc"))
	if f3.calls[len(f3.calls)-1] != "cancel" {
		t.Errorf("new code, closed: %v", f3.calls)
	}
}
