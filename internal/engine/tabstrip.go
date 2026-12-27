package engine

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// The tab bar's strip (D145, §9.3 "Many tabs: the strip scrolls"): the tabs
// are the status line's list, so when they do not fit the engine cuts them,
// not + and Exit, and draws ‹ and › over the ends it cut. The wheel and a
// click on ‹ or › scroll the strip with engine formats and bindings only: no
// process per wheel notch, alike on every system.

// The strip's place: the column of the tabs it starts at (OptTabsX), while
// OptTabsFor names the current window (the strip was scrolled on it). Both
// are session options; another current window makes the strip follow the
// current tab again.
const (
	OptTabsX   = "@imux_tabs_x"
	OptTabsFor = "@imux_tabs_for"
)

// The options with the bindings' formulas (tabsFormulas), each worked out
// from where the strip starts now, put in for tabsHere.
const (
	optTabsRight = "@imux_tabs_right" // a tab on
	optTabsLeft  = "@imux_tabs_left"  // a tab back
	optTabsNext  = "@imux_tabs_pright"
	optTabsPrev  = "@imux_tabs_pleft"
	optTabsKeep  = "@imux_tabs_keep" // a click on a tab: the strip stays
	optTabsShow  = "@imux_tabs_show" // then the tab clicked comes whole
)

// tabsHere stands for where the strip starts now in the formulas: computed
// once by a binding and put in with a substitution (tabsSet).
const tabsHere = "QS"

// tabMarkW is the width of ‹ and ›: a scrolled strip starts tabMarkW-1
// columns before a tab, ‹ covering the blank between two tabs and the
// tab's own first blank, so its number follows ‹.
const tabMarkW = 2

// tabsMinRoom is the narrowest list the bindings scroll.
const tabsMinRoom = 4 * tabMarkW

// tabText is a tab: " <n> <name> <state>". The state glyph always takes its
// column (a space when idle), so the × and the next tabs do not move when an
// agent starts or stops.
const tabText = " #I #{?@imux_tab,#{@imux_tab},#{?@imux_tab_auto,#{@imux_tab_auto},#W}} #{?@imux_tab_state,#{@imux_tab_state}, }"

// The ends of a tab: another window's tab, and the current one's with its ×
// (range=user|imux:close). Every range is followed by a cell outside any
// range: version 3.4 made a range one cell longer than drawn, so a range
// right after another lost its first cell. The × takes 3 columns, like the
// +. The current tab and its × are on the panes' color (D91), so it opens
// onto its pane.
func tabTails() (other, current string) {
	open := colorRef(TabBgToken)
	return " #[norange default] ",
		"#[norange] #[range=user|imux:close]#[bg=" + open + " fg=" + colorRef("overlay1") + " nobold] × #[norange default] "
}

// tabItems are a tab of another window and the current window's: each a
// window range (a click selects it) and the cell after it.
func tabItems() (other, current string) {
	otherTail, currentTail := tabTails()
	win := "#[range=window|#{window_index}]"
	return win + "#[fg=" + colorRef("subtext0") + "]" + tabText + otherTail,
		win + "#[bg=" + colorRef(TabBgToken) + " fg=" + colorRef("text") + " bold]" + tabText + currentTail
}

// tabList is the session's tabs; with focus the current one is the list's
// focus, which the engine keeps in sight (centered) when it cuts the list.
func tabList(focus bool) string {
	other, current := tabItems()
	if focus {
		current = "#[list=focus]" + current + "#[list=on]"
	}
	return "#{W:" + other + "," + current + "}"
}

// tabPlus is the + after the tabs (range=user|imux:tab): a new tab.
func tabPlus() string {
	return "#[range=user|imux:tab]#[fg=" + colorRef("subtext0") + "] + #[norange default]"
}

// tabExit is ⏻ Exit at the right end (range=user|imux:quit, D48).
func tabExit() string {
	return "#[range=user|imux:quit]#[fg=" + colorRef("subtext0") + "] " + i18n.T("tabs.exit") + " #[norange default] "
}

// tabMarks are the list's markers, drawn by the engine over the ends it
// cut: ‹ where tabs are hidden on the left, › on the right.
func tabMarks() string {
	mark := "#[fg=" + colorRef("text") + " bold]"
	return "#[list=left-marker]" + mark + "‹" + strings.Repeat(" ", tabMarkW-1) + "#[default]" +
		"#[list=right-marker]" + mark + strings.Repeat(" ", tabMarkW-1) + "›#[default]#[list=on]"
}

// Format helpers: arithmetic, a condition, the smaller and the larger.
func fe(op, a, b string) string     { return "#{e|" + op + ":" + a + "," + b + "}" }
func fif(c, a, b string) string     { return "#{?" + c + "," + a + "," + b + "}" }
func fmin(a, b string) string       { return fif(fe(">", a, b), b, a) }
func fmax(a, b string) string       { return fif(fe("<", a, b), b, a) }
func fnum(n int) string             { return strconv.Itoa(n) }
func fminus(a string, n int) string { return fe("-", a, fnum(n)) }

// TabPad is the tab bar's start: a blank as wide as the window's sidebar and
// its border, so that the tabs begin above the agent's pane (D52, D147), or
// in a linked computer's project tab as wide as the other window's side
// panel and border (OptPeerPad, D178); nothing when a pane is zoomed or the
// window has neither. The engine expands a modifier's argument given between
// "/"s, and redraws the bar when a pane is resized or closed or an option
// changes. An engine that lets the sidebar take the top rows draws the
// sidebar over it (D147), and the other window over its pad (D178).
const TabPad = "#{?window_zoomed_flag,,#{P:#{?#{==:#{@imux_role},sidebar},#{p/#{e|+:#{pane_width},1}/:},#{?#{" + OptPeerPad + "},#{p/#{" + OptPeerPad + "}/:},}}}}"

// StatusBusy is 1 while a client's status line shows a command prompt or a
// message (i-mux-core's engine-own formats; an engine without them gives 0):
// a linked computer then shows them over our tabs (D178).
const StatusBusy = "#{||:#{client_prompt},#{client_message}}"

// OptPeerPad is the pad of a linked computer's project tab (D178): the width
// of the other computer's side panel and its border, which it sends, set by
// __peer-attach on the tab's pane; TabPad counts it as a sidebar's width.
const OptPeerPad = "@imux_peer_pad"

// TabsPad is the width of TabPad: the column the tab list starts at, for a
// client's formats.
func TabsPad() string { return "#{w:" + TabPad + "}" }

// tabsPlace is where the scrolled strip starts.
const tabsPlace = "#{" + OptTabsX + "}"

// tabsWidth is the width of every tab.
func tabsWidth() string { return "#{w:" + tabList(false) + "}" }

// TabsRoom is the list's width: the status line less the pad, + and Exit
// (what the engine gives the list when it cuts it), for a client's formats.
func TabsRoom() string {
	return fe("-", fe("-", "#{client_width}", TabsPad()), "#{w:#{l:"+tabPlus()+tabExit()+"}}")
}

// tabsScrolled is true while the strip is scrolled: it was scrolled on the
// current window, the list has room, and the tabs reach past its end from
// the strip's start (else, a tab closed or a wider terminal, it follows the
// current tab). An empty place is none: the engine gives up on a formula after
// 100 ms, on a busy machine with many tabs (T203.1).
func tabsScrolled() string {
	return "#{&&:#{==:#{" + OptTabsFor + "},#{active_window_index}},#{n:" + tabsPlace + "}," +
		fe(">", TabsRoom(), fnum(tabsMinRoom)) + "," + fe("<=", fe("+", tabsPlace, TabsRoom()), tabsWidth()) + "}"
}

// tabsOver is true when the tabs do not fit (and the list has room to scroll).
func tabsOver() string {
	return "#{&&:" + fe(">", TabsRoom(), fnum(tabsMinRoom)) + "," + fe(">", tabsWidth(), TabsRoom()) + "}"
}

// tabsStrip is the list scrolled to OptTabsX: blanks for the tabs before it
// (never drawn), a focus exactly as wide as the list over the tabs from
// there, which the engine centers on the list, so the list starts there; and
// one blank when tabs follow, so the engine draws ›. The cut drops the end of
// the tab it falls in, its #[norange default] too: the range is closed
// after it, or the engine would drop the range at #[nolist] (that tab could
// not be clicked) and its style would go on to the +.
func tabsStrip() string {
	plain := tabList(false)
	return "#{p/" + tabsPlace + "/:}#[list=focus]" +
		"#{=/" + TabsRoom() + "/:#{=/-" + fe("-", tabsWidth(), tabsPlace) + "/:" + plain + "}}#[norange default]#[list=on]" +
		fif(fe("<", fe("+", tabsPlace, TabsRoom()), tabsWidth()), " ", "")
}

// TabFormat is the tab bar (status-format[0] with workspace.tabs): a blank as
// wide as the sidebar (TabPad, on the panes' color, D91), the session's
// windows as tabs " <n> <name> <state> ", the current one highlighted, each a
// window range (a click selects it), then a "+" (range=user|imux:tab), and on
// the right ⏻ Exit (range=user|imux:quit, D48). The tabs are the engine's
// list (D145): when they do not fit, only they are cut, ‹ and › mark the cut
// ends, and the strip starts at OptTabsX while it is scrolled, else around
// the current tab.
func TabFormat() string {
	return "#[align=left]#[bg=" + colorRef(TabBgToken) + "]" + TabPad + "#[default]" +
		"#[align=left list=on]" + tabMarks() +
		fif(tabsScrolled(), tabsStrip(), tabList(true)) +
		"#[nolist]" + tabPlus() +
		"#[align=right]" + tabExit()
}

// TabsAt is the window of the tab at column p of the tabs (or of the blank
// after it): the last window range that the tabs cut after p keep.
func TabsAt(p string) string {
	return `#{s/.*range=window.([0-9]+).*/\1/:#{=/` + fe("+", p, "1") + "/:" + tabList(false) + "}}"
}

// TabsColumn is the column of the tabs where window n's tab starts: the
// width of what comes before its range.
func TabsColumn(n string) string {
	return `#{w:#{s/(.*).\[range=window.` + n + `\].*/\1/:` + tabList(false) + "}}"
}

// The windows in order, " 0 1 2 ", and the one after and before window n.
// With none there the substitution leaves the list as it was: no tab's
// column, so TabsColumn gives the tabs' whole width (the strip's end).
const tabsWindows = "#{W: #{window_index}} "

func tabsAfter(n string) string { return "#{s/^.* " + n + " ([0-9]+) .*$/\\1/:" + tabsWindows + "}" }

func tabsBefore(n string) string { return "#{s/^.* ([0-9]+) " + n + " .*$/\\1/:" + tabsWindows + "}" }

// tabsCurrentAt is the column the current tab starts at, and tabsCurrentW
// its width.
func tabsCurrentAt() string {
	other, _ := tabItems()
	return "#{w:#{W:" + fif(fe("<", "#{window_index}", "#{active_window_index}"), other, "") + ",}}"
}

func tabsCurrentW() string {
	_, current := tabItems()
	return "#{w:#{W:," + current + "}}"
}

// tabsWhere is where the strip starts now: OptTabsX while scrolled, else
// where the engine puts the list centered on the current tab (format_draw:
// the focus's centre less half the list, within the tabs).
func tabsWhere() string {
	most := fe("-", tabsWidth(), TabsRoom())
	v := fe("-", fe("+", tabsCurrentAt(), fe("/", tabsCurrentW(), "2")), fe("/", TabsRoom(), "2"))
	return fif(tabsScrolled(), tabsPlace, fif(fe("<", v, "0"), "0", fmin(v, most)))
}

// tabsFormulas are the bindings' formulas, each the column the strip should
// start at, from where it starts now (tabsHere): a tab on or back (the next
// tab's number, or the previous one's, right after ‹; a tab cut by ‹ first
// comes whole), a page on or back (the tab cut by › first; the tabs a
// list's width before the first in sight), and a click on another tab (the
// strip stays: less the ×'s columns when the tab losing it is before; then,
// as in VS Code, the least move that shows the new current tab whole, to a
// tab's start as a notch, the tab's own start first when it is wider than
// the list).
func tabsFormulas() [][2]string {
	most := fe("-", tabsWidth(), TabsRoom())
	snap := func(n string) string { return fminus(TabsColumn(n), tabMarkW-1) }
	first := TabsAt(fe("+", tabsHere, fnum(tabMarkW)))
	firstAt := TabsColumn(first)
	last := TabsAt(fe("+", tabsHere, fminus(TabsRoom(), tabMarkW+1)))
	back := TabsAt(fmax(fe("-", fe("+", tabsHere, fnum(tabMarkW)), fminus(TabsRoom(), 2*tabMarkW)), "0"))
	half := fe("/", TabsRoom(), "2")
	otherTail, currentTail := tabTails()
	cross := strconv.Itoa(styledWidth(currentTail) - styledWidth(otherTail))
	// The places that show the current tab's number right after ‹, and its
	// last column (before the blank after it) right before ›.
	startAt := fminus(tabsCurrentAt(), tabMarkW-1)
	endAt := fe("-", fe("+", tabsCurrentAt(), tabsCurrentW()), fminus(TabsRoom(), tabMarkW-1))
	// The first place from endAt on that starts at a tab, as a notch does.
	endTab := TabsAt(fe("+", endAt, fnum(tabMarkW)))
	endSnap := fif(fe(">=", snap(endTab), endAt), snap(endTab), snap(tabsAfter(endTab)))
	return [][2]string{
		{optTabsRight, fmin(snap(tabsAfter(first)), most)},
		{optTabsLeft, fmax(fif(fe(">=", firstAt, fe("+", tabsHere, fnum(tabMarkW-1))), snap(tabsBefore(first)), fminus(firstAt, tabMarkW-1)), "0")},
		{optTabsNext, fmin(fif(fe(">", snap(last), tabsHere), snap(last), fe("+", tabsHere, half)), most)},
		{optTabsPrev, fmax(fif(fe("<", snap(back), tabsHere), snap(back), fe("-", tabsHere, half)), "0")},
		{optTabsKeep, fif(fe("<", tabsCurrentAt(), tabsHere), fe("-", tabsHere, cross), tabsHere)},
		{optTabsShow, fmin(fmax(fif(fe("<", startAt, tabsHere), startAt, fif(fe(">", endAt, tabsHere), fmin(endSnap, startAt), tabsHere)), "0"), most)},
	}
}

// styledWidth is the width of s without its #[…] styles, for text of
// single-width characters.
func styledWidth(s string) int {
	n := 0
	for s != "" {
		if strings.HasPrefix(s, "#[") {
			if i := strings.IndexByte(s, ']'); i >= 0 {
				s = s[i+1:]
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(s)
		s = s[size:]
		n++
	}
	return n
}

// tabsSetX sets the strip's place from formula opt (tabsFormulas), and
// tabsSetFor marks it as scrolled on the current window: engine commands for
// a binding; tabsSet does both.
func tabsSetX(opt string) string {
	return "set -F " + OptTabsX + " " + Quote("#{E:#{s/"+tabsHere+"/"+tabsWhere()+"/:"+opt+"}}")
}

const tabsSetFor = "set -F " + OptTabsFor + " '#{active_window_index}'"

func tabsSet(opt string) string { return tabsSetX(opt) + " ; " + tabsSetFor }

// tabsCheck forgets the place after a click when it does not show the new
// current tab whole (a tab wider than the list: its start): the engine gives
// up on a formula after 100 ms, with what it has so far, on a busy machine
// with many tabs. Given up on itself, the check forgets too, and the strip
// follows the current tab (T203.1).
func tabsCheck() string {
	least := fmin(tabsCurrentW(), fminus(TabsRoom(), tabMarkW-1))
	ok := "#{&&:#{n:" + tabsPlace + "}," + fe(">=", tabsCurrentAt(), tabsPlace) + "," +
		fe("<=", fe("+", tabsCurrentAt(), least), fe("+", tabsPlace, TabsRoom())) + "}"
	return "if -F " + Quote(ok) + " {} { set -u " + OptTabsX + " ; set -u " + OptTabsFor + " }"
}

// tabsForget clears the strip's place once another window is current, so
// going back to the window it was scrolled on does not bring it back: a
// pane-focus-in hook (another tab's pane gets the focus).
const tabsForget = "if -F '#{&&:#{n:#{" + OptTabsFor + "}},#{!=:#{" + OptTabsFor + "},#{active_window_index}}}' { set -u " + OptTabsX + " ; set -u " + OptTabsFor + " }"
