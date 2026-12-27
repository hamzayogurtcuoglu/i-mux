//go:build e2e

package e2e

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

var (
	styleRe = regexp.MustCompile(`#\[[^\]]*\]`)
	// The tab strip's ‹ and ›, drawn only where the engine cuts the tabs.
	marksRe = regexp.MustCompile(`#\[list=left-marker\].*?#\[list=on\]`)
)

// tabBar returns the tab bar of pane's session as expanded (its markers,
// styles and ranges removed): column i of the string is column i+1 of the
// client's top line while the tabs fit.
func (h *H) tabBar(pane string) string {
	h.t.Helper()
	out := h.mustEngine("display-message", "-p", "-t", pane, "#{E:status-format[0]}")
	left, _, _ := strings.Cut(out, "#[align=right]")
	return styleRe.ReplaceAllString(marksRe.ReplaceAllString(strings.TrimSuffix(left, "\n"), ""), "")
}

// tabCol returns the client column (1-based) of text in the tab bar. The bar
// starts past the window's sidebar (D52, D147), so it is read once the sidebar
// has its width (45, or the rail's with the panel closed) and not while it
// still has the one it grew to with an attaching client: the tabs move left
// when it takes its width back.
func (h *H) tabCol(pane, text string) int {
	h.t.Helper()
	settled := func() bool {
		for _, l := range strings.Split(strings.TrimSpace(h.mustEngine("list-panes", "-t", pane, "-F", "#{@imux_role} #{pane_width} #{window_width}")), "\n") {
			f := strings.Fields(l)
			if len(f) == 3 && f[0] == "sidebar" && f[1] != "45" && f[1] != strconv.Itoa(sidebar.ClosedWidth) {
				if ww, _ := strconv.Atoi(f[2]); ww >= 56 {
					return false
				}
			}
		}
		return true
	}
	var bar string
	h.waitFor("tab bar shows "+text, 10*time.Second, func() bool {
		if !settled() {
			return false
		}
		bar = h.tabBar(pane)
		return strings.Contains(bar, text)
	})
	return utf8.RuneCountInString(bar[:strings.Index(bar, text)]) + 1
}

// TestTabs (T14.4): the tab bar at the top names the tab after its agent; a
// real click on its + asks for an agent and opens a new tab with it and a
// sidebar; a click on the first tab goes back; prefix , names a tab.
func TestTabs(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, _ := h.startWithSidebar()
	h.run("claude", 1)
	c, client := h.attach(140, 40)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	if pos := strings.TrimSpace(h.mustEngine("show-options", "-gv", "status-position")); pos != "top" {
		t.Fatalf("status-position %q", pos)
	}
	window := func() string {
		for _, l := range strings.Split(h.mustEngine("list-clients", "-F", "#{client_name} #{window_index}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[0] == client {
				return f[1]
			}
		}
		return ""
	}

	// + → "New tab with:" → x: Codex in a new tab, with its sidebar.
	x := h.tabCol(agentPane, " + ") + 1
	time.Sleep(500 * time.Millisecond)
	mark := c.Mark()
	c.Click(0, x, 1)
	c.waitScreenAfter(h, mark, "New tab with:", 5*time.Second)
	time.Sleep(200 * time.Millisecond)
	c.Write("x")
	h.run("codex", 1)
	h.waitFor("client on the new tab", 5*time.Second, func() bool { return window() == "1" })
	panes := h.mustEngine("list-panes", "-t", ":1", "-F", "#{@imux_role}:#{@imux_agent}")
	if !strings.Contains(panes, "sidebar:") || !strings.Contains(panes, ":codex") {
		t.Fatalf("new tab panes %q", panes)
	}
	h.tabCol(agentPane, "1 Codex")

	// A click on the first tab goes back. The bar starts past the sidebar
	// (D52), so the column is measured on the new tab once its sidebar is in.
	codexPane := ""
	for _, l := range strings.Split(h.mustEngine("list-panes", "-t", ":1", "-F", "#{pane_id} #{@imux_agent}"), "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "codex" {
			codexPane = f[0]
		}
	}
	if codexPane == "" {
		t.Fatal("no codex pane in the new tab")
	}
	h.waitFor("the new tab's sidebar settled", 5*time.Second, func() bool {
		return h.paneOpt(codexPane, "#{pane_left}") == h.paneOpt(agentPane, "#{pane_left}")
	})
	time.Sleep(500 * time.Millisecond)
	first := h.tabCol(codexPane, "0 Claude")
	c.Click(0, first+1, 1)
	h.waitFor("client back on the first tab", 5*time.Second, func() bool { return window() == "0" })

	// prefix , names the tab.
	mark = c.Mark()
	c.Write(keyPrefix + ",")
	c.waitScreenAfter(h, mark, "Tab name:", 5*time.Second)
	c.Write("\x15api work\r")
	h.tabCol(agentPane, "0 api work")
}

// TestTabQuickClicks (T161.1, D181): tabs clicked one after the other
// within 300 ms switch to each: the second and third press are SecondClick
// and TripleClick to the engine, which did nothing before. A double click on
// the end of a tab after the current one switches to it once: the first press
// moves that tab 3 columns left and brings its ×, under the pointer now, and
// the second press there asks to close nothing. Without a sidebar every tab
// has the same pad, so the bar keeps its columns from one tab to the next.
func TestTabQuickClicks(t *testing.T) {
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\n")
	pane := h.startSession("claude")
	c, client := h.attach(140, 30)
	session := h.paneOpt(pane, "#{session_name}")
	for _, name := range []string{"one", "two", "three"} {
		h.mustEngine("new-window", "-d", "-t", session+":", "-n", name)
	}
	window := func() string {
		for _, l := range strings.Split(h.mustEngine("list-clients", "-F", "#{client_name} #{window_index}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[0] == client {
				return f[1]
			}
		}
		return ""
	}
	// Each tab's number, where the tab is with the first tab current: the
	// switches below take 3 columns from the tab losing its × and give them
	// to the next current tab, so the tabs after both stay where they were.
	one, two, three := h.tabCol(pane, "1 one"), h.tabCol(pane, "2 two"), h.tabCol(pane, "3 three")
	time.Sleep(400 * time.Millisecond)
	c.Click(0, one, 1)
	c.Click(0, two, 1)
	c.Click(0, three, 1)
	h.waitFor("the third tab clicked current", 5*time.Second, func() bool { return window() == "3" })

	// Back to the first tab; then a double click on the state column of
	// tab 1, which its × takes once it is current.
	h.mustEngine("select-window", "-t", session+":0")
	h.waitFor("the first tab current", 5*time.Second, func() bool { return window() == "0" })
	if again := h.tabCol(pane, "1 one"); again != one {
		t.Fatalf("tab 1 at %d, then %d", one, again)
	}
	x := one + 6 // past "1 one " and its state glyph's column
	time.Sleep(400 * time.Millisecond)
	mark := c.Mark()
	c.Click(0, x, 1)
	c.Click(0, x, 1)
	h.waitFor("tab 1 current", 5*time.Second, func() bool { return window() == "1" })
	time.Sleep(700 * time.Millisecond)
	if strings.Contains(stripANSI(c.Output()[mark:]), "Close this tab") {
		t.Fatal("a double click on a tab asked to close it")
	}
	if bar := []rune(h.tabBar(pane)); x > len(bar) || bar[x-1] != '×' {
		t.Fatalf("the second press was not on the new tab's ×: column %d of %q", x, string(bar))
	}
	if n := len(strings.Fields(h.mustEngine("list-windows", "-t", session, "-F", "#{window_index}"))); n != 4 || window() != "1" {
		t.Fatalf("%d tabs, tab %s current", n, window())
	}
}

// TestTabDoubleClickMoved (T161.1, D181): a double click on a tab whose
// switch moves the whole bar (the first tab has a side panel, the others
// none) switches to it once: its second press, in place, is on another
// tab's name by then, and a press within a column of the last one acts no
// more.
func TestTabDoubleClickMoved(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, _ := h.startWithSidebar()
	c, client := h.attach(160, 30)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	session := h.paneOpt(agentPane, "#{session_name}")
	for _, name := range []string{"one", "two", "three", "four", "five", "six"} {
		h.mustEngine("new-window", "-d", "-t", session+":", "-n", name)
	}
	window := func() string {
		for _, l := range strings.Split(h.mustEngine("list-clients", "-F", "#{client_name} #{window_index}"), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[0] == client {
				return f[1]
			}
		}
		return ""
	}
	x := h.tabCol(agentPane, "1 one") + 2 // the "o" of its name
	time.Sleep(400 * time.Millisecond)
	c.Click(0, x, 1)
	c.Click(0, x, 1)
	h.waitFor("tab 1 current", 5*time.Second, func() bool { return window() == "1" })
	time.Sleep(700 * time.Millisecond)
	// Tab 1's window has no side panel: its bar starts at the edge, and
	// another tab's name is where the presses were.
	one := strings.TrimSpace(h.mustEngine("list-panes", "-t", session+":1", "-F", "#{pane_id}"))
	bar := []rune(h.tabBar(one))
	if under := h.paneOpt(one, engine.TabsAt(strconv.Itoa(x-1))); under == "1" || x > len(bar) || bar[x-1] == ' ' {
		t.Fatalf("no other tab's name under column %d once tab 1 was current (tab %s there): %q", x, under, string(bar))
	}
	if w := window(); w != "1" {
		t.Fatalf("the double click on tab 1 ended on tab %s", w)
	}
}

// TestTabStrip (T136.1, D145): the first tab starts past the sidebar (D52,
// D147); with more tabs than fit, the wheel over the tab bar scrolls a tab a notch
// (the next tab's number right after ‹) without switching tabs; a click on
// › brings the tab it cut to the start; a click on a tab in sight switches
// to it and leaves the strip where it is (less the ×'s three columns, which
// the first tab gave up); a click on the tab › cuts switches to it and
// brings it whole; another tab by keys makes the strip forget its place;
// ⏻ Exit stays and opens its menu.
func TestTabStrip(t *testing.T) {
	h := newH(t, sidebarConfig)
	agentPane, _ := h.startWithSidebar()
	h.run("claude", 1)
	const width = 100
	c, client := h.attach(width, 30)
	c.waitScreen(h, "AGENTS", 10*time.Second)
	first := h.tabCol(agentPane, "0 Claude") // once the sidebar has its width
	num := func(format string) int {
		t.Helper()
		n, err := strconv.Atoi(h.paneOpt(agentPane, format))
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		return n
	}
	// The pad and the list's room are the client's current window's: the
	// windows made here have no sidebar, so no pad.
	geom := func() (pad, room int) {
		t.Helper()
		f := strings.Fields(h.mustEngine("display-message", "-p", "-c", client, engine.TabsPad()+" "+engine.TabsRoom()))
		if len(f) != 2 {
			t.Fatalf("pad and room %q", f)
		}
		pad, _ = strconv.Atoi(f[0])
		room, _ = strconv.Atoi(f[1])
		return pad, room
	}
	if pad, _ := geom(); first != num("#{pane_left}")+2 || pad != num("#{pane_left}") {
		t.Fatalf("the first tab's number in column %d, the pad %d, the agent at %d", first, pad, num("#{pane_left}"))
	}
	session := h.paneOpt(agentPane, "#{session_name}")
	for i := 1; i <= 24; i++ {
		h.mustEngine("new-window", "-d", "-t", session+":", "-n", "tab"+strconv.Itoa(i))
	}
	pad, room := geom()
	if room < 40 || num("#{w:#{E:status-format[0]}}") <= width {
		t.Fatalf("the list's room %d; the tabs fit", room)
	}
	column := func(window int) int { return num(engine.TabsColumn(strconv.Itoa(window))) }
	place := func() string {
		return h.paneOpt(agentPane, "#{"+engine.OptTabsX+"} #{"+engine.OptTabsFor+"} #{active_window_index}")
	}
	want := func(what string, x, window int) {
		t.Helper()
		w := strconv.Itoa(x) + " " + strconv.Itoa(window) + " " + strconv.Itoa(window)
		h.waitFor(what+": "+w, 5*time.Second, func() bool { return place() == w })
	}

	wheel := func(button int) { c.Write(sgrMouse(button, pad+room/2, 1, 'M')) }
	wheel(65)
	want("a notch on", column(1)-1, 0)
	wheel(65)
	want("another", column(2)-1, 0)
	wheel(64)
	x := column(1) - 1
	want("a notch back", x, 0)

	last := num(engine.TabsAt(strconv.Itoa(x + room - 3)))
	c.Click(0, pad+room, 1)
	x = column(last) - 1
	want("a page on", x, 0)

	shown := num(engine.TabsAt(strconv.Itoa(x + 2)))
	c.Click(0, pad+4, 1)
	x -= 3
	// The engine gives up on a formula after 100 ms: on a loaded machine (CI)
	// the strip then follows the tab clicked, which is in sight, but not where
	// it was (T203.1). Exactly there it has to be on a machine at rest.
	exact := waitScale == 1
	kept, forgotten := fmt.Sprintf("%d %d %d", x, shown, shown), fmt.Sprintf("  %d", shown)
	var got string
	h.waitFor("a tab in sight clicked: "+kept, 5*time.Second, func() bool { got = place(); return got == kept || !exact && got == forgotten })
	if got == forgotten { // as the click leaves it, for what follows
		h.mustEngine("set-option", "-t", session, engine.OptTabsFor, strconv.Itoa(shown))
		h.mustEngine("set-option", "-t", session, engine.OptTabsX, strconv.Itoa(x))
	}

	// The tab › cuts: a click switches to it and brings it whole, the strip
	// starting at a tab as after a notch. The press scrolls the strip, so
	// the release lands where that tab's × now is: it closes nothing (a
	// release acts only on the range pressed). After 300 ms: a second press
	// sooner is a double click's.
	time.Sleep(400 * time.Millisecond)
	pad, room = geom()
	cut := num(engine.TabsAt(strconv.Itoa(x + room - 3)))
	mark := c.Mark()
	c.Click(0, pad+column(cut)-x+1, 1) // its first column on screen
	h.waitFor("the tab cut by › current", 5*time.Second, func() bool { return h.paneOpt(agentPane, "#{active_window_index}") == strconv.Itoa(cut) })
	time.Sleep(700 * time.Millisecond)
	if strings.Contains(stripANSI(c.Output()[mark:]), "Close this tab") {
		t.Fatal("the release closed the tab clicked")
	}
	// The strip as it is once the click is done, waited for rather than read
	// once (T159.2); on a miss, its whole state.
	var ok bool
	var state string
	for deadline := time.Now().Add(5 * time.Second); !ok && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		_, room = geom()
		state = place()
		if ok = !exact && state == "  "+strconv.Itoa(cut); ok {
			break
		}
		n, err := strconv.Atoi(strings.Split(state, " ")[0])
		if err != nil {
			continue
		}
		first := num(engine.TabsAt(strconv.Itoa(n + 2)))
		ok = column(first) == n+1 && column(cut) >= n+1 && column(cut+1)-1 <= n+room-2 ||
			!exact && column(cut) >= n && column(cut+1)-1 <= n+room
	}
	if !ok {
		t.Fatalf("strip %q (x, scrolled on, current) with room %d: tab %d at %d–%d", state, room, cut, column(cut), column(cut+1)-1)
	}

	// Another tab by keys: the strip forgets its place (pane-focus-in) and
	// follows the current tab, going back too.
	c.Write(keyPrefix + "n")
	h.waitFor("the place forgotten", 5*time.Second, func() bool { return place() == "  "+strconv.Itoa(cut+1) })

	// An empty place is none: the current tab stays in sight (T203.1).
	h.mustEngine("set-option", "-t", session, engine.OptTabsFor, strconv.Itoa(cut+1))
	h.mustEngine("set-option", "-t", session, engine.OptTabsX, "")
	mark = c.Mark()
	h.mustEngine("refresh-client", "-t", client)
	c.waitScreenAfter(h, mark, "tab"+strconv.Itoa(cut+1), 5*time.Second)

	mark = c.Mark()
	c.Click(0, width-4, 1)
	c.waitScreenAfter(h, mark, "Back to the terminal", 5*time.Second)
}
