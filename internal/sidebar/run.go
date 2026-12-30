package sidebar

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editor"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/selfexec"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
	"github.com/hamzayogurtcuoglu/i-mux/internal/webview"
)

// Options configure a sidebar process.
type Options struct {
	Source *Source
	Self   string // the imux binary, for actions
	Pane   string // this sidebar's pane id (from the environment)
	Width  int    // columns the sidebar keeps
	In     *os.File
	Out    io.Writer
	// Safety is the redraw interval without events (default 15 s).
	Safety time.Duration
	// EnsureWatch, when set, starts the limit watcher when it is gone. The
	// cli wiring sets it (the watch package imports this one, so a sidebar
	// cannot call it itself): a sidebar, alive as long as its window, is
	// what brings the watcher back when it died with the server living on
	// (a client that stayed attached never runs client-attached again,
	// D86). It runs at startup and on the WatchEvery ticker.
	EnsureWatch func()
}

// sidebar is a running sidebar's state.
type sidebar struct {
	o      Options
	t      *engine.Client
	model  Model
	win    Window
	screen Screen
	sel    Item // keyboard selection, NoItem = none
	scroll int  // first row of the explorer or changes list

	clicks     chan Action // click actions, run by the loop (see OpenAfter)
	lastClick  time.Time
	lastClickY int // row of the last click

	hx, hy     int    // the pointer (1-based; hx 0: not over the sidebar)
	noTip      Item   // the button clicked last: no label for it until the pointer leaves it
	press      *press // a file's, agent's or project's row pressed, until the button comes up (D144, D205)
	px, py     int    // the motion report before it
	moves      int    // motion reports so far (the way-out check's turn)
	idle       chan int
	selected   string // the explorer's selected path (relative)
	menuX      int    // where the last right-click was (the menu opens there)
	menuY      int
	revealKey  string // i18n key of "Reveal in Finder" & co., "" for none
	canPick    bool   // a file picker here (Upload…, D218)
	canDown    bool   // a Downloads folder here (Download, D218)
	lastReveal string // OptReveal as last seen
	revealSeen bool
	revealRow  string   // a revealed path to scroll to
	last       []string // the rows last written; nil: the next frame is written whole
	mend       bool     // the next change writes the whole frame (D246)
	asked      string   // the light or dark this sidebar last reported (D68)

	emptyAt time.Time // when this sidebar last opened a "No agents" pane

	box     CommitBox // the Git view's commit message box (D65)
	boxDir  string    // the project its message is for
	boxSeen string    // the message its file had, as last read or written

	find    SearchState // the Search view (D140)
	findRun searchRun

	plug    PluginsState // the Plugins view's box and DISCOVER (D192)
	plugRun pluginsRun

	geom  Geom          // the pane and window as last seen (a drag changes only the width)
	saveT *time.Timer   // saves a dragged width when the drag rests
	save  chan struct{} // ... by sending here
}

// A click acts at once (§9.3 "Clicks at once"). i-mux's engine.conf keeps
// the engine's late double click from selecting the sidebar again, and passes the
// second press of a double click only to the sidebar the first went to: a
// click that showed another tab or project does not act again there. In
// this sidebar a click on the same row within ClickIgnore of the previous
// one is dropped, so an action never runs twice, and a quick click on
// another row still counts. i-mux's popups ignore the clicks of their first
// moments (PopupGuard): the second press lands on them.
//
// A click that opens an engine menu where menus take no mouse (before the engine
// 3.5: the button's release closes one, and so does a second press), or the
// command prompt, waits OpenAfter, until a double click is over (waits).
var (
	OpenAfter   = 350 * time.Millisecond
	ClickIgnore = 400 * time.Millisecond
	SpinEvery   = 120 * time.Millisecond
	// FreshEvery: a sidebar a client shows gathers this often (FreshTTL).
	FreshEvery = 3 * time.Second
	// WatchEvery is how often a sidebar looks for a dead watcher to bring
	// back (Options.EnsureWatch, D86); IMUX_WATCH_CHECK shortens it for
	// tests.
	WatchEvery = 15 * time.Second
)

// Run draws the sidebar until its window has no other pane, stdin closes or
// it is told to stop. It sleeps between events: engine hooks, imux commands and
// the watcher send SIGUSR1 to redraw it.
func Run(ctx context.Context, o Options) error {
	if o.Safety <= 0 {
		o.Safety = 15 * time.Second
	}
	s := &sidebar{
		o: o, t: o.Source.T, sel: NoItem, noTip: NoItem, clicks: make(chan Action, 4), idle: make(chan int, 4), save: make(chan struct{}, 1), revealKey: (&fileops.System{}).Reveal(),
		canPick: (&fileops.System{}).CanPick(), canDown: (&fileops.System{}).CanDownload(),
	}
	restore, err := rawMode(int(o.In.Fd()))
	if err == nil {
		defer restore()
	} else {
		restore = nil
	}
	// Alternate screen, no cursor, SGR mouse reports for presses and every
	// motion (the hover, D31); the focus coming and going, and pastes in
	// one piece (the commit box, D65).
	// The terminal's light or dark (D68): reported when it changes (DEC
	// 2031, version 3.6+), and its background asked (OSC 11, version 3.4+).
	_, _ = io.WriteString(o.Out, "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1003h\x1b[?1006h\x1b[?1004h\x1b[?2004h\x1b[?2031h"+askBackground())
	defer func() {
		_, _ = io.WriteString(o.Out, "\x1b[?2031l\x1b[?2004l\x1b[?1004l\x1b[?1003l\x1b[?1000l\x1b[?1006l\x1b[?25h\x1b[?1049l")
	}()

	_, _ = s.t.Run(ctx, engine.Cmd{"set-option", "-p", "-t", o.Pane, OptRole, RoleSidebar},
		engine.Cmd{"set-option", "-p", "-t", o.Pane, OptPID, strconv.Itoa(os.Getpid())},
		engine.Cmd{"set-option", "-p", "-t", o.Pane, "remain-on-exit", "off"},
		engine.Cmd{"set-option", "-p", "-t", o.Pane, "@imux_label", "i-mux"},
		engine.Cmd{"set-option", "-pq", "-t", o.Pane, engine.OptDragDrop, "off"},
		// The panel takes the rows above it, up to the screen's first row (D147).
		engine.Cmd{"set-option", "-pq", "-t", o.Pane, engine.OptOverStatus, "on"})

	sigs := make(chan os.Signal, 4)
	sysx.Notify(sigs, sysx.SIGUSR1, sysx.SIGWINCH, sysx.SIGTERM, sysx.SIGHUP, sysx.SIGINT)
	defer sysx.Stop(sigs)

	input := make(chan []byte, 8)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := o.In.Read(buf)
			if n > 0 {
				b := make([]byte, n)
				copy(b, buf[:n])
				input <- b
			}
			if err != nil {
				close(input)
				return
			}
		}
	}()

	stamp := selfexec.Take()
	upgrade := func() {
		// A new imux binary: restart with it in this same pane.
		if stamp.Changed() {
			if restore != nil {
				restore()
			}
			_ = stamp.Exec(os.Args)
		}
	}
	tick := time.NewTicker(o.Safety)
	defer tick.Stop()
	// The watcher's health is its own concern (D86): a slow look that
	// never waits on the redraw's Safety interval.
	healEvery := WatchEvery
	if d, err := time.ParseDuration(os.Getenv("IMUX_WATCH_CHECK")); err == nil && d > 0 {
		healEvery = d // tests
	}
	heal := time.NewTicker(healEvery)
	defer heal.Stop()
	healWatch := func() {
		if o.EnsureWatch != nil {
			o.EnsureWatch()
		}
	}
	healWatch()
	// The spinner of working agents turns from the cached model: no the engine
	// exec, only while one is shown, by a sidebar that is shown itself (D246;
	// a switch to it and an attach signal a redraw, which finds it Visible).
	spin := time.NewTicker(SpinEvery)
	defer spin.Stop()
	fresh := time.NewTicker(FreshEvery)
	defer fresh.Stop()
	s.find.Focus = -1
	s.findRun.ensure()
	s.plugRun.ensure()
	if s.redraw(ctx) {
		return nil
	}
	s.keepWidth(ctx)
	var pending []byte
	for {
		timed := false // a ticker's redraw, nothing happened
		select {
		case <-ctx.Done():
			return nil
		case sig := <-sigs:
			switch sig {
			case sysx.SIGUSR1:
				upgrade()
			case sysx.SIGWINCH:
				s.last = nil // the pane was resized: draw it whole
				_, _ = io.WriteString(o.Out, askBackground())
				if s.keepWidth(ctx) {
					s.draw() // its edge dragged: the same model, wider or narrower
					continue
				}
			default:
				return nil
			}
		case <-s.save:
			s.saveWidth(ctx)
			continue
		case <-tick.C:
			timed = true
			upgrade()
			s.mend = true
			_, _ = io.WriteString(o.Out, askBackground())
		case <-heal.C:
			timed = true
			healWatch()
		case <-fresh.C:
			if !s.win.Visible {
				continue // nobody sees it; a switch to it signals a redraw
			}
			timed = true
		case <-spin.C:
			if s.win.Visible && s.model.Animated() {
				s.model.Tick++
				s.draw()
			}
			continue
		case n := <-s.idle:
			// No motion since: was the pointer on its way out?
			if n == s.moves && s.hx != 0 && Leaving(s.px, s.py, s.hx, s.hy, s.win.Width, s.win.Height) {
				s.hover(0, 0)
			}
			continue
		case g := <-s.findRun.due:
			if g == s.findRun.gen {
				s.startSearch(ctx)
				s.draw()
			}
			continue
		case res := <-s.findRun.found:
			if s.takeResults(res) {
				s.draw()
			}
			continue
		case res := <-s.findRun.done:
			s.tookReplace(ctx, res)
			s.draw()
			continue
		case g := <-s.plugRun.due:
			if g == s.plugRun.gen {
				s.startPlugins()
				s.draw()
			}
			continue
		case res := <-s.plugRun.found:
			s.takePlugins(res)
			s.draw()
			continue
		case a := <-s.clicks:
			s.do(ctx, a)
			if s.box.Focused || s.find.Focus >= 0 || s.plug.Focus {
				// The click left the cursor in a box (the commit box, Search's
				// boxes, kept by their own buttons): the sidebar takes the keys,
				// as a press on it no longer does (D186).
				s.takeKeys(ctx)
			}
			if isMenu(a.Kind) {
				continue // nothing changed yet; a redraw would only draw under the menu
			}
			if a.Kind == ActScroll {
				s.draw() // the same model, another part of the list
				continue
			}
		case b, ok := <-input:
			if !ok {
				return nil
			}
			var evs []Event
			evs, pending = Parse(append(pending, b...), true)
			gather, paint := false, false
			for _, ev := range evs {
				if ev.Kind == EvColor || ev.Kind == EvTheme {
					s.terminalTheme(ev) // the terminal's answer, no key
					continue
				}
				g, p := s.gatherFor(ev)
				gather, paint = gather || g, paint || p
				s.handle(ctx, ev)
			}
			if !gather {
				if paint {
					s.draw()
				}
				continue // drawn from the model, no engine call
			}
		}
		s.o.Source.Timed = timed
		done := s.redraw(ctx)
		s.o.Source.Timed = false
		if done {
			return nil
		}
	}
}

// scrollStep is the rows a wheel notch scrolls a list (D184; 3 before,
// nearer to VS Code's lists now).
const scrollStep = 5

// navKeys only move the selection, scrolling the list at its edge (move).
var navKeys = map[string]bool{"up": true, "k": true, "down": true, "j": true, "tab": true, "backtab": true}

// gatherFor is what an input event needs once handled: the model gathered
// again and drawn (gather), or only drawn from the model (paint); neither
// when it changes nothing or draws itself. The pointer moving and a
// right-click (its menu) change nothing to gather; a click's action
// gathers when it runs; typing into the commit box changes only the box.
// A wheel notch (its handler draws) and a move up or down change nothing
// to gather either (D184): a gather waits for the engine, the disk, git
// and the agents' lookups, and the next notch waited for it.
func (s *sidebar) gatherFor(ev Event) (gather, paint bool) {
	typing := s.box.Focused && (ev.Kind == EvKey || ev.Kind == EvPaste) || s.searchTyping(ev) || s.pluginsTyping(ev)
	switch {
	case ev.Kind == EvMove || ev.Kind == EvRightClick || ev.Kind == EvDrag || ev.Kind == EvRelease || ev.Kind == EvScroll:
	case ev.Kind == EvClick || ev.Kind == EvFocus || typing:
		paint = true // the row it selected; the box
	case ev.Kind == EvKey && navKeys[ev.Key]:
		paint = true // the selection moved, the list maybe scrolled
	case ev.Kind == EvPaste:
		// Pasted outside the box: nothing.
	default:
		gather = true
	}
	return gather, paint
}

// redraw gathers and draws; it reports whether the sidebar should exit (its
// window has no other pane).
func (s *sidebar) redraw(ctx context.Context) bool {
	// Settings changed the config: read it again (icons, width ...).
	if s.o.Source.Reload() && s.o.Source.Cfg.Workspace.SidebarWidth > 0 {
		s.o.Width = s.o.Source.Cfg.Workspace.SidebarWidth
	}
	m, w, err := s.o.Source.Gather(ctx, s.o.Pane)
	if err != nil {
		return false // keep the last frame; the engine may be busy
	}
	if w.Alone {
		// The project's last pane went (a terminal's exit, a killed pane):
		// the project stays, saying "No agents". The last pane of another
		// tab takes its tab with it, unless an editor keeps the tab (D138).
		if (w.Windows > 1 && w.Editor == "") || !s.leaveEmpty(ctx, w.Editor) {
			return true
		}
		if m, w, err = s.o.Source.Gather(ctx, s.o.Pane); err != nil || w.Alone {
			return err == nil
		}
	}
	// A resize the SIGWINCH did not see yet (the engine grows panes in
	// proportion when a bigger client attaches): take the width back, or
	// take the one the user dragged the edge to.
	s.settle(ctx, Geom{W: w.Width, H: w.Height, WinW: w.WinW, Panes: w.Panes}, m.Closed)
	if s.reveal(w.Reveal) {
		// Folders opened for a new, renamed or pasted path: list them.
		if m2, w2, err := s.o.Source.Gather(ctx, s.o.Pane); err == nil {
			m, w = m2, w2
		}
	}
	m.Tick, m.Scroll = s.model.Tick, s.scroll
	s.applyTheme(ctx, w)
	s.model, s.win = m, w
	s.syncBox(ctx)
	s.syncSearch(ctx)
	s.syncPlugins()
	s.keepVisible()
	s.draw()
	return false
}

// askBackground asks the terminal for its background (OSC 11; version 3.4+
// answers with the client's), while the panes are on the terminal's
// colors: on a theme's, the engine answers with the theme's own (D70), and the engine
// 3.6+'s hooks tell the terminal's light or dark instead.
func askBackground() string {
	if base, _, _ := theme.PaneBase(theme.Current()); base != "" {
		return ""
	}
	return "\x1b]11;?\x1b\\"
}

// terminalTheme takes the terminal's answer: its background's light or
// dark (OSC 11), or its report (DEC 2031). A change is noted for every
// sidebar (imux __theme appearance), which may change the theme (D68).
func (s *sidebar) terminalTheme(ev Event) {
	a := ""
	switch ev.Kind {
	case EvTheme:
		a = ev.Key
	case EvColor:
		c, ok := theme.ParseOSCColor(ev.Text)
		if ev.Key != "11" || !ok {
			return
		}
		a = theme.AppearanceOf(c)
	}
	if a == "" || a == s.win.Appearance || a == s.asked {
		return
	}
	s.asked = a
	s.spawn([]string{"__theme", "appearance", a})
}

// applyTheme draws with the config's theme for the terminal's light or
// dark (D68); a change draws the whole frame again.
func (s *sidebar) applyTheme(_ context.Context, w Window) {
	cfg := s.o.Source.Cfg
	if cfg == nil {
		return
	}
	a := ""
	if cfg.Theme.AutoSwitch {
		a = w.Appearance
	}
	if theme.Set(theme.Resolve(cfg.Theme, a)) {
		s.last = nil
	}
}

// draw renders the cached model.
func (s *sidebar) draw() {
	if p := s.press; p != nil && p.moving != nil {
		// The list as the drag gives it (D205), for this frame.
		projects := s.model.Projects
		s.model = p.moving.apply(s.model)
		defer func() { s.model.Projects, s.model.Moving = projects, Move{} }()
	}
	s.model.Selected, s.model.Tip, s.model.Commit = s.selected, "", s.box
	s.find.Hot = s.hotRow()
	s.model.Search = s.find
	s.model.Plugins = s.plug
	s.model.HotFile = s.hotFile()
	s.screen = Render(s.model, s.win.Width, s.win.Height, s.sel)
	if hot, file := s.hotRow(), s.hotFile(); hot != s.find.Hot || file != s.model.HotFile {
		// Another result or open file under the pointer now (one dismissed
		// or closed, the rows new): its buttons, at once.
		s.find.Hot, s.model.HotFile = hot, file
		s.model.Search = s.find
		s.screen = Render(s.model, s.win.Width, s.win.Height, s.sel)
	}
	it := s.screen.HoverAt(s.hx, s.hy, s.win.Width)
	tip := ""
	if it != s.noTip {
		tip = s.screen.TipOf(it)
	}
	if tip == "" {
		tip = s.screen.TipOf(s.sel)
	}
	if tip != "" {
		// A title button's label in the title, as the editor's tooltip
		// (D63); the buttons stay where they are.
		s.model.Tip = tip
		s.screen = Render(s.model, s.win.Width, s.win.Height, s.sel)
	}
	if k := s.screen.ActionOf(it).Kind; it != NoItem && it != s.sel && k != ActCommitBox && k != ActSearchBox && k != ActPluginBox {
		Paint(s.screen, it, hoverBg, s.win.Width) // a box keeps its field's look
	}
	rows := frameRows(s.screen, s.win.Width, s.win.Height)
	out := ""
	if s.last != nil && len(rows) == len(s.last) {
		if out = changedRows(s.last, rows); out == "" {
			// The same frame again (a refresh after a hook): writing it would
			// make the engine draw the pane again, over an open menu too.
			return
		}
	}
	if out == "" || s.mend {
		// Now and then the whole, for a pane something else wrote into.
		out, s.mend = wholeFrame(rows), false
	}
	s.last = rows
	_, _ = io.WriteString(s.o.Out, out)
}

// isMenu reports actions that open a menu.
func isMenu(k ActionKind) bool {
	switch k {
	case ActFileMenu, ActSkillMenu, ActProjectMenu, ActAgentMenu, ActSettings, ActSCMMenuAt, ActAutoMenu, ActMachineMenu, ActEnvMenu, ActMCPMenu,
		ActEditorMenu, ActEditorMore, ActDeviceMenu, ActMachineAdd, ActPluginMenu:
		return true
	}
	return false
}

// waits reports whether a click's action waits OpenAfter (see there).
func (s *sidebar) waits(ctx context.Context, a Action) bool {
	switch a.Kind {
	case ActRename, ActFileOp:
		return true // the command prompt
	case ActSCM:
		return a.Section == "ask"
	}
	// Menus take the mouse and ignore the button's release (-O): they open
	// at once.
	return false
}

// here reports whether pane id is in this sidebar's window.
func (s *sidebar) here(id string) bool {
	for _, p := range s.model.Panes {
		if p.ID == id {
			return true
		}
	}
	return false
}

// LeaveAfter is how long the pointer may rest before the way-out check.
var LeaveAfter = 150 * time.Millisecond

// Leaving reports whether a pointer that moved from (px, py) to (x, y) and
// stopped was on its way out of a w×h sidebar: the same step again lands
// outside. The engine reports no motion outside the pane, so a fast exit ends on
// a report inside it.
func Leaving(px, py, x, y, w, h int) bool {
	if px == 0 {
		return false
	}
	nx, ny := x+(x-px), y+(y-py)
	return nx < 1 || nx > w || ny < 1 || ny > h
}

// moved records a motion report and schedules the way-out check.
func (s *sidebar) moved(x, y int) {
	s.px, s.py = s.hx, s.hy
	s.moves++
	n := s.moves
	time.AfterFunc(LeaveAfter, func() {
		select {
		case s.idle <- n:
		default:
		}
	})
	s.hover(x, y)
}

// hover follows the pointer; it redraws only when the item under it changes.
func (s *sidebar) hover(x, y int) {
	before := s.screen.HoverAt(s.hx, s.hy, s.win.Width)
	s.hx, s.hy = x, y
	now := s.screen.HoverAt(x, y, s.win.Width)
	if now != before {
		if now != s.noTip {
			s.noTip = NoItem // the pointer left the clicked button: its label again next time
		}
		s.draw()
		return
	}
	if s.hotFile() != s.model.HotFile {
		s.draw() // onto an open file's row where its × goes, from a blank (D142)
	}
}

// width is the sidebar's width: the configured one, or the rail's while the
// panel is closed.
func (s *sidebar) width(closed bool) int {
	if closed {
		return ClosedWidth
	}
	return s.o.Width
}

// keepWidth looks at the sidebar's pane after it was resized: a dragged edge
// gives it a new width (it reports true, with s.win at the new size), any
// other resize is undone (settle).
func (s *sidebar) keepWidth(ctx context.Context) bool {
	out, err := s.t.Run(ctx, engine.Cmd{"display-message", "-p", "-t", s.o.Pane, "#{pane_width}\t#{pane_height}\t#{window_width}\t" + PanesFormat})
	if err != nil {
		return false
	}
	rows := engine.Rows(out, 4)
	if len(rows) == 0 {
		return false
	}
	var g Geom
	g.W, _ = strconv.Atoi(rows[0][0])
	g.H, _ = strconv.Atoi(rows[0][1])
	g.WinW, _ = strconv.Atoi(rows[0][2])
	g.Panes = rows[0][3]
	if !s.settle(ctx, g, s.model.Closed) {
		return false
	}
	s.win.Width, s.win.Height, s.win.WinW = g.W, g.H, g.WinW
	return true
}

// handle reacts to one key or click.
func (s *sidebar) handle(ctx context.Context, ev Event) {
	if ev.Kind == EvFocus {
		s.box.Away = ev.Key == "out" // no cursor in the box while the pane has no focus
		s.find.Away = s.box.Away
		s.plug.Away = s.box.Away
		return
	}
	if s.box.Focused && (ev.Kind == EvKey || ev.Kind == EvPaste) {
		s.boxKey(ctx, ev)
		return
	}
	if s.searchTyping(ev) {
		s.searchKey(ctx, ev)
		return
	}
	if s.pluginsTyping(ev) {
		s.pluginsKey(ev)
		return
	}
	if ev.Kind == EvPaste {
		// Files dropped on the explorer come as their paths (D218).
		if s.model.View == ViewExplorer {
			s.dropped(ctx, ev.Text)
		}
		return
	}
	if s.model.View == ViewSearch && ev.Kind == EvKey && s.searchListKey(ev.Key) {
		return
	}
	if ev.Kind == EvDrag {
		s.dragFrom(ctx, ev.X, ev.Y)
		return
	}
	if ev.Kind == EvRelease {
		s.released(ctx)
		return
	}
	if ev.Kind == EvMove {
		s.moved(ev.X, ev.Y)
		return
	}
	if ev.Kind == EvScroll {
		// From the top the list was drawn with (the model's may be past
		// it), between its first row and its last page.
		l := s.screen.List
		if ev.Key == "up" {
			s.scroll = max(l.Top-scrollStep, 0)
		} else {
			s.scroll = min(l.Top+scrollStep, l.MaxTop())
		}
		s.model.Scroll = s.scroll
		s.draw()
		return
	}
	if ev.Kind == EvRightClick {
		// A right-click on a project opens its menu (go to it, close it).
		row := ev.Y - 1
		if row < 0 || row >= len(s.screen.Lines) {
			return
		}
		var menu Action
		switch a := s.screen.Lines[row].ActionAt(ev.X - 1); a.Kind {
		case ActOpenFile:
			menu = Action{Kind: ActFileMenu, Path: a.Path, Section: MenuFile}
			s.selected = a.Path
		case ActSkillMenu:
			menu = a
			s.selected = a.Path
		case ActAuto, ActAutoMenu:
			menu = Action{Kind: ActAutoMenu, Path: a.Path}
		case ActFold:
			// A machine's row (D74): its menu.
			name, ok := strings.CutPrefix(a.Section, foldMachine)
			if !ok {
				return
			}
			menu = Action{Kind: ActMachineMenu, Path: name, Status: a.Status}
		case ActMachineOpen:
			menu = Action{Kind: ActMachineMenu, Path: a.Path, Status: a.Status}
			if a.Status == peerMark {
				// A linked computer's agent or terminal, or project (D165).
				menu.Pane, menu.Session = a.Pane, a.Session
			}
		case ActMachineMenu:
			menu = a
		case ActEnvApply, ActEnvMenu:
			menu = Action{Kind: ActEnvMenu, Path: a.Path}
		case ActMCPMenu, ActDeviceMenu, ActPluginMenu:
			menu = a
		case ActPluginOpen:
			if a.Section != "installed" {
				return
			}
			menu = Action{Kind: ActPluginMenu, Path: a.Path}
		case ActToggleDir:
			menu = Action{Kind: ActFileMenu, Path: a.Path, Section: MenuFolder}
			s.selected = a.Path
		case ActSearchOpen, ActSearchFold:
			// A result: its file's menu, as the explorer's (D140).
			menu = Action{Kind: ActFileMenu, Path: a.Path, Section: MenuFile}
			s.selected = a.Path
		case ActNone, ActSearch, ActRefresh, ActSkillNew, ActGoto, ActFileOp, ActCollapse, ActFileMenu:
			// The explorer's or Jobs' empty space and title, its buttons
			// included: the explorer's menu, or New skill… (D66).
			if s.model.Closed || ev.X <= railW {
				return
			}
			switch s.model.View {
			case ViewExplorer:
				menu = Action{Kind: ActFileMenu, Section: MenuRoot}
			case ViewAuto:
				menu = Action{Kind: ActSkillMenu}
			default:
				return
			}
		case ActDiff:
			// Source Control: a changed file's menu (D58).
			menu = Action{Kind: ActSCMMenuAt, Path: a.Path, Status: a.Status, Section: a.Section}
		case ActGitPopup:
			if a.Section != "show" {
				return
			}
			menu = Action{Kind: ActSCMMenuAt, Path: a.Path, Section: "commit"}
		case ActProject, ActProjectMenu:
			menu = Action{Kind: ActProjectMenu, Session: a.Session}
		case ActFocus, ActAgentMenu:
			menu = Action{Kind: ActAgentMenu, Pane: a.Pane}
		case ActEditorShow, ActEditorClose:
			// An open file: its menu (D142).
			menu = Action{Kind: ActEditorMenu, Pane: a.Pane, Path: a.Path}
		default:
			return
		}
		s.menuX, s.menuY = ev.X, ev.Y
		s.noTip = s.screen.HoverAt(ev.X, ev.Y, s.win.Width)
		if menu.Kind == ActFileMenu || menu.Kind == ActSkillMenu {
			s.draw() // the row the menu is about, selected
		}
		// The menu ignores the button's release (-O): open it now.
		s.do(ctx, menu)
		return
	}
	if ev.Kind == EvClick {
		row := ev.Y - 1
		if row < 0 || row >= len(s.screen.Lines) {
			return
		}
		now := time.Now()
		if ev.Y == s.lastClickY && now.Sub(s.lastClick) < ClickIgnore {
			// A double click on a file keeps its preview tab (D138).
			switch a := s.screen.Lines[row].ActionAt(ev.X - 1); {
			case a.Kind == ActOpenFile && s.builtinEditor() && !s.htmlAsk(a):
				s.edit(ctx, s.win.Client, a.Path, editpane.Request{Pin: true})
			case a.Kind == ActSearchOpen:
				s.openMatch(ctx, s.win.Client, a, true)
			case a.Kind == ActEditorShow:
				s.showOpen(ctx, s.win.Client, a, true) // keeps a preview (D142)
			}
			return
		}
		s.lastClick, s.lastClickY = now, ev.Y
		s.sel = NoItem
		s.noTip = s.screen.HoverAt(ev.X, ev.Y, s.win.Width) // a click hides a button's label, as the editor's tooltip
		a := s.screen.Lines[row].ActionAt(ev.X - 1)
		if a.Kind == ActCommitBox {
			s.boxClick(a, ev.X)
			s.takeKeys(ctx)
			return
		}
		if a.Kind == ActSearchBox {
			s.searchBoxClick(a, ev.X)
			s.takeKeys(ctx)
			return
		}
		if a.Kind == ActPluginBox {
			s.pluginsBoxClick(a, ev.X)
			s.takeKeys(ctx)
			return
		}
		s.box.Focused = false // a click elsewhere: the cursor leaves the box
		s.plug.Focus = false
		if !keepsSearchFocus(a) {
			s.find.Focus = -1
		}
		switch a.Kind {
		case ActOpenFile, ActToggleDir:
			s.selected = a.Path
			if s.htmlAsk(a) {
				s.menuX, s.menuY = ev.X, ev.Y // the menu opens at the click
			}
		case ActSkillMenu:
			s.selected = a.Path
			s.menuX, s.menuY = ev.X, ev.Y
		case ActAuto, ActAutoMenu:
			s.menuX, s.menuY = ev.X, ev.Y // its menus open at the click
		case ActSCM, ActFileMenu:
			s.menuX, s.menuY = ev.X, ev.Y // ⋯ and ▾ drop down from the button
		case ActEditorMore:
			s.menuX, s.menuY = ev.X, ev.Y
		}
		if a.Kind == ActOpenFile || a.Kind == ActEditorShow {
			// A file opens when the button comes up: a drag carries it
			// out of the sidebar instead (D144).
			s.press = &press{a: a, x: ev.X, y: ev.Y}
			return
		}
		if mv := s.screen.Lines[row].Move; ev.X > railW && movable(mv, a) {
			// An agent or a project acts when the button comes up: a drag
			// up or down moves it instead (D205).
			s.press = &press{a: a, x: ev.X, y: ev.Y, move: mv}
			return
		}
		s.press = nil
		wait := time.Duration(0)
		if s.waits(ctx, a) {
			wait = OpenAfter
		}
		// The loop runs it (and gathers then), even at once.
		time.AfterFunc(wait, func() { s.clicks <- a })
		return
	}
	switch ev.Key {
	case "up", "k":
		s.move(-1)
	case "down", "j", "tab":
		s.move(1)
	case "backtab":
		s.move(-1)
	case "enter":
		a := s.screen.ActionOf(s.sel)
		if s.htmlAsk(a) {
			s.menuX, s.menuY = 4, s.sel.Row+1
		}
		if a.Kind == ActFileMenu && s.sel.Cell >= 0 {
			s.menuX, s.menuY = s.screen.Lines[s.sel.Row].Cells[s.sel.Cell].X+1, s.sel.Row+1 // ⋯ drops from it
		}
		s.do(ctx, a)
	case "esc", "q":
		s.sel = NoItem
		s.focusTarget(ctx)
	case "delete":
		// The selected open file closes (D142).
		if a := s.screen.ActionOf(s.sel); a.Kind == ActEditorShow || a.Kind == ActEditorClose {
			s.do(ctx, Action{Kind: ActEditorClose, Pane: a.Pane, Path: a.Path})
		}
	case "v":
		s.do(ctx, Action{Kind: ActSplitH})
	case "-":
		s.do(ctx, Action{Kind: ActSplitV})
	case "s":
		s.do(ctx, Action{Kind: ActSessions})
	case "l":
		s.do(ctx, Action{Kind: ActLimits})
	case "?":
		s.do(ctx, Action{Kind: ActKeys})
	case ",":
		s.do(ctx, Action{Kind: ActSettings})
	case "n":
		s.do(ctx, Action{Kind: ActRename})
	case "o":
		s.do(ctx, Action{Kind: ActOpen})
	case "f":
		s.do(ctx, Action{Kind: ActChanges})
	case "1":
		s.do(ctx, Action{Kind: ActView, Section: ViewAgents})
	case "2":
		s.do(ctx, Action{Kind: ActView, Section: ViewExplorer})
	case "3", "/":
		s.do(ctx, Action{Kind: ActSearch})
	case "4":
		s.do(ctx, Action{Kind: ActView, Section: ViewChanges})
	case "5":
		s.do(ctx, Action{Kind: ActView, Section: ViewRemote})
	case "6":
		s.do(ctx, Action{Kind: ActView, Section: ViewAuto})
	case "7":
		s.do(ctx, Action{Kind: ActView, Section: ViewEnv})
	default:
		for _, a := range s.model.Agents {
			if a.Key == ev.Key {
				s.do(ctx, Action{Kind: ActSwitch, Agent: a.ID})
				return
			}
		}
	}
}

// move steps the keyboard selection over the rows that have an action. On
// the view's list it goes along the list and scrolls it at the edge of what
// shows; at the list's end, or off it, it goes around the screen.
func (s *sidebar) move(d int) {
	for range s.screen.List.Len + 1 {
		moved, scrolled := s.listMove(d)
		if moved {
			return
		}
		if !scrolled {
			break
		}
	}
	rows := s.screen.Items()
	if len(rows) == 0 {
		return
	}
	at := -1
	for i, r := range rows {
		if r == s.sel {
			at = i
		}
	}
	switch {
	case at < 0 && d > 0:
		at = 0
	case at < 0:
		at = len(rows) - 1
	default:
		at = (at + d + len(rows)) % len(rows)
	}
	s.sel = rows[at]
}

// listMove moves the selection, when it is on the list, to the list's next
// row on screen in direction d (moved), else scrolls the list one row
// (scrolled) with the selection on the same row of the list.
func (s *sidebar) listMove(d int) (moved, scrolled bool) {
	l := s.screen.List
	rows := s.screen.Items()
	on := func(it Item) bool { return it.Cell != 0 && l.Holds(it.Row) } // cell 0: the rail
	at := slices.Index(rows, s.sel)
	if at < 0 || l.N < 2 || !on(rows[at]) {
		return false, false
	}
	for i := at + d; i >= 0 && i < len(rows); i += d {
		if on(rows[i]) {
			s.sel = rows[i]
			return true, false
		}
	}
	top := l.Top + d
	if top < 0 || top > l.MaxTop() {
		return false, false
	}
	s.scroll, s.model.Scroll = top, top
	s.sel.Row -= d
	s.screen = Render(s.model, s.win.Width, s.win.Height, s.sel)
	return false, true
}

// takeKeys selects the sidebar, to be typed in: a press on it no longer
// does (D186), so a click in its search or commit box does it.
func (s *sidebar) takeKeys(ctx context.Context) {
	if s.t != nil && s.o.Pane != "" {
		_, _ = s.t.Run(ctx, engine.Cmd{"select-pane", "-t", s.o.Pane})
	}
}

func (s *sidebar) focusTarget(ctx context.Context) {
	if s.model.Target != "" {
		_, _ = s.t.Run(ctx, engine.Cmd{"select-pane", "-t", s.model.Target})
	}
}

// do runs an action. Commands that need the target pane run as imux
// subcommands (the same code paths as menus and clicks); focus goes back to
// the target pane so typing continues there.
func (s *sidebar) do(ctx context.Context, a Action) {
	target, client := s.model.Target, s.win.Client
	tgt := []string{"--pane", target}
	if client != "" {
		tgt = append(tgt, "--client", client)
	}
	switch a.Kind {
	case ActNone:
		return
	case ActScroll:
		s.scroll, _ = strconv.Atoi(a.Section)
		s.model.Scroll = s.scroll
		return
	case ActFocus:
		s.focus(ctx, a.Pane, client)
		return
	case ActProject:
		if client != "" {
			// The rest of a double click stays in that project (D53).
			_, _ = s.t.Run(ctx, append(engine.MovedCmds(client), engine.Cmd{"switch-client", "-c", client, "-t", "=" + a.Session})...)
		}
		return
	case ActOpen:
		// The folder picker in a popup (D22).
		c := engine.Cmd{"display-popup"}
		if client != "" {
			c = append(c, "-c", client)
		}
		args := []string{s.o.Self, "__open-picker"}
		if client != "" {
			args = append(args, "--client", client)
		}
		_ = s.t.Spawn(append(append(c, "-E", "-w", "80%", "-h", "70%"), engine.Program(args...)...))
		return
	case ActView:
		// Show another view in this sidebar (@imux_view, per window). The
		// active view's icon closes the panel; any view's icon opens it.
		s.scroll = 0
		if s.win.ID == "" {
			return
		}
		cur := s.model.View
		if cur == "" {
			cur = ViewAgents
		}
		setView := engine.Cmd{"set-option", "-w", "-t", s.win.ID, OptView, a.Section}
		switch {
		case s.model.Closed:
			s.model.Closed = false
			cmds := []engine.Cmd{setView, {"set-option", "-w", "-u", "-t", s.win.ID, OptClosed}}
			if w := s.width(false); w > 0 {
				cmds = append(cmds, engine.Cmd{"resize-pane", "-t", s.o.Pane, "-x", strconv.Itoa(w)})
			}
			_, _ = s.t.Run(ctx, cmds...)
		case a.Section == cur:
			s.model.Closed = true
			s.find.Focus = -1
			_, _ = s.t.Run(ctx,
				engine.Cmd{"set-option", "-w", "-t", s.win.ID, OptClosed, "1"},
				engine.Cmd{"resize-pane", "-t", s.o.Pane, "-x", strconv.Itoa(ClosedWidth)})
			return
		default:
			_, _ = s.t.Run(ctx, setView)
		}
		if a.Section == ViewSearch {
			// The Search view takes the keys, as VS Code's (D140).
			s.focusSearch(ctx)
		} else {
			s.find.Focus = -1
		}
		return
	case ActSCMDir:
		if s.o.Source.SCMClosed == nil {
			s.o.Source.SCMClosed = map[string]bool{}
		}
		if s.o.Source.SCMClosed[a.Path] {
			delete(s.o.Source.SCMClosed, a.Path)
		} else {
			s.o.Source.SCMClosed[a.Path] = true
		}
		return
	case ActSCM:
		var at []string
		if a.Section == "menu" && s.menuX > 0 && s.menuY > 0 {
			at = []string{"--x", strconv.Itoa(s.menuX), "--y", strconv.Itoa(s.menuY)}
		}
		s.spawn(s.scmArgs(client, a.Section, a.Path, at...))
		return
	case ActSCMMenuAt:
		if a.Section == "commit" {
			s.scmMenu(ctx, client, Action{Kind: ActGitPopup, Path: a.Path}, s.menuX, s.menuY)
		} else {
			s.scmMenu(ctx, client, Action{Kind: ActDiff, Path: a.Path, Status: a.Status, Section: a.Section}, s.menuX, s.menuY)
		}
		return
	case ActFileOp:
		// The title's New File… / New Folder…: the root menu's operation in
		// the selected folder, else the project's (@imux_file, D63).
		if slot, ok := s.setFileOption(ctx, s.newIn()); ok {
			args := append([]string{"__file", a.Section}, slot.Flag()...)
			if client != "" {
				args = append(args, "--client", client)
			}
			if target != "" {
				args = append(args, "--pane", target)
			}
			s.spawn(args)
		}
		return
	case ActCollapse:
		if s.o.Source != nil {
			s.o.Source.Expanded = map[string]bool{}
		}
		s.scroll, s.model.Scroll = 0, 0
		return
	case ActToggleDir:
		if s.o.Source.Expanded == nil {
			s.o.Source.Expanded = map[string]bool{}
		}
		if s.o.Source.Expanded[a.Path] {
			delete(s.o.Source.Expanded, a.Path)
		} else {
			s.o.Source.Expanded[a.Path] = true
		}
		return
	case ActOpenFile:
		if s.htmlAsk(a) {
			// A web page: ask how to open it (D51).
			s.htmlMenu(ctx, client, a, s.menuX, s.menuY)
			return
		}
		if s.builtinEditor() {
			// In the editor pane beside the agent, as a preview tab (D138).
			s.edit(ctx, client, a.Path, editpane.Request{Preview: true})
			return
		}
		s.popup(client, "90%", "90%", "__edit", a.Path)
		return
	case ActFileMenu:
		s.fileMenu(ctx, client, a, s.menuX, s.menuY)
		return
	case ActEditorShow:
		s.showOpen(ctx, client, a, false)
		return
	case ActEditorClose:
		// The editor asks when the file has edits, and shows itself then.
		_ = editpane.Send(ctx, s.t, a.Pane, editpane.Request{Op: editpane.OpClose, Path: a.Path}, false)
		return
	case ActEditorAll:
		for _, g := range s.model.OpenFiles {
			_ = editpane.Send(ctx, s.t, g.Pane, editpane.Request{Op: a.Section}, false)
		}
		return
	case ActEditorFocus:
		_, _ = s.t.Run(ctx, append(movedFor(a, client), engine.Cmd{"select-window", "-t", a.Pane}, engine.Cmd{"select-pane", "-t", a.Pane})...)
		return
	case ActEditorMenu:
		s.openFileMenu(ctx, client, a, s.menuX, s.menuY)
		return
	case ActEditorMore:
		s.openMoreMenu(ctx, client, s.menuX, s.menuY)
		return
	case ActSkillNew:
		s.skillStart(ctx, client, "dialog")
		return
	case ActSkillMenu:
		s.skillMenu(ctx, client, a, s.menuX, s.menuY)
		return
	case ActAuto, ActAutoMenu:
		s.autoDo(client, a)
		return
	case ActGit:
		switch a.Section {
		case "stage-merge": // MERGE CHANGES' +: every conflicted file, resolved
			var paths []string
			if s.model.SCM != nil {
				for _, c := range s.model.SCM.Conflicts {
					paths = append(paths, c.Path)
				}
			}
			if len(paths) > 0 {
				s.spawn(s.gitArgs("stage", client, false, paths...))
			}
		default:
			s.spawn(s.gitArgs(a.Section, client, a.Status == "?", a.Path))
		}
		return
	case ActGitConfirm:
		s.confirmDiscard(ctx, client, a)
		return
	case ActCommit:
		s.commitBox()
		return
	case ActCommitBox:
		s.focusBox(false) // Enter on it (the keyboard selection)
		return
	case ActSettings:
		args := []string{"__settings", "menu"}
		if client != "" {
			args = append(args, "--client", client)
		}
		if s.model.Target != "" {
			args = append(args, "--pane", s.model.Target)
		}
		s.spawn(args)
		return
	case ActGitPopup:
		args := []string{"__git", a.Section, "--cwd", s.model.CWD}
		if a.Path != "" {
			args = append(args, "--", a.Path)
		}
		s.popup(client, "80%", "70%", args...)
		return
	case ActRefresh:
		// The view is gathered again after a click; the explorer's git
		// status is read anew too.
		if s.o.Source != nil {
			s.o.Source.Forget(s.model.CWD)
		}
		return
	case ActSearch:
		// The Search view (D140): opened like the rail's, or the cursor
		// back in its query box.
		if s.model.View != ViewSearch || s.model.Closed {
			s.do(ctx, Action{Kind: ActView, Section: ViewSearch})
			return
		}
		s.focusSearch(ctx)
		return
	case ActSearchOpen:
		s.openMatch(ctx, client, a, false)
		return
	case ActSearchFold:
		if s.find.Folded == nil {
			s.find.Folded = map[string]bool{}
		}
		s.find.Folded[a.Path] = !s.find.Folded[a.Path]
		return
	case ActSearchDo:
		s.searchDo(ctx, a)
		return
	case ActPluginBox:
		s.plug.Focus, s.plug.Away = true, false // Enter on it (the keyboard selection)
		return
	case ActPluginOpen:
		// A plugin's details (D192): an installed one's, or one GitHub's
		// search found, downloaded to show it, with Install.
		args := []string{"plugin", "dialog", a.Path}
		if a.Section == "installed" {
			args = []string{"plugin", "dialog", "--id", a.Path}
		}
		s.popup(client, PluginDialogW, PluginDialogH, args...)
		return
	case ActPluginLink:
		s.popup(client, PluginDialogW, PluginDialogH, "plugin", "dialog", "--link")
		return
	case ActPluginMenu:
		s.spawn(append([]string{"plugin", "menu", a.Path}, clientArgs(client)...))
		return
	case ActSearchBox:
		s.find.Focus, s.find.Away = boxQuery, false // Enter on it (the keyboard selection)
		if b, err := strconv.Atoi(strings.SplitN(a.Section, ":", 2)[0]); err == nil && b >= 0 && b < boxCount {
			s.find.Focus = b
		}
		return
	case ActGoto:
		s.popup(client, "80%", "70%", withPane([]string{"__goto", "--run"}, target)...)
		return
	case ActFold:
		// Fold or unfold a section, or a machine (D74), in every sidebar
		// (@imux_fold, global).
		var names []string
		for n, f := range s.model.Fold {
			if f && n != a.Section {
				names = append(names, n)
			}
		}
		if !s.model.Fold[a.Section] {
			names = append(names, a.Section)
		}
		sort.Strings(names)
		_, _ = s.t.Run(ctx, engine.Cmd{"set-option", "-g", "@imux_fold", strings.Join(names, ",")})
		RefreshAll(ctx, s.t)
		return
	case ActDiff:
		if a.Section == sideMerge {
			// A conflict: resolve it in the editor.
			if s.builtinEditor() {
				s.edit(ctx, client, a.Path, editpane.Request{})
				return
			}
			s.popup(client, "90%", "90%", "__edit", a.Path)
			return
		}
		s.diff(a, client)
		return
	case ActAgentMenu:
		args := []string{"__menu", "--agent", "--pane", a.Pane}
		if client != "" {
			args = append(args, "--client", client)
		}
		s.spawn(args)
		return
	case ActMachineAdd:
		// Over SSH, or with a link from another i-mux (D161).
		s.spawn(append([]string{"peer", "add-menu", "--pane", target}, clientArgs(client)...))
		return
	case ActMCPAdd:
		// Add an MCP server: its dialog in a popup (D123).
		s.popup(client, "76", "70%", "mcp", "dialog")
		return
	case ActMCPMenu:
		// An MCP server's menu: copy it to a CLI, remove it, i-mux's own on
		// or off (D123).
		s.spawn(append([]string{"mcp", "menu", a.Path, "--scope", a.Section}, clientArgs(client)...))
		return
	case ActEnvNew:
		// The New environment dialog, in a popup (T89.7).
		s.spawn(append([]string{"env", "dialog"}, clientArgs(client)...))
		return
	case ActEnvApply, ActEnvMenu:
		// Environments (D84): apply one to the target pane (an agent asks
		// first), or its menu.
		args := []string{"env", "apply", a.Path}
		if a.Kind == ActEnvMenu {
			args = []string{"env", "menu", a.Path}
		}
		if target != "" {
			args = append(args, "--pane", target)
		}
		if client != "" {
			args = append(args, "--client", client)
		}
		s.spawn(args)
		return
	case ActMachineMenu, ActMachineOpen:
		if a.Status == peerMark {
			// A linked computer's menu, its agent's or terminal's, its
			// project's (D165), or one of them in a tab (D162).
			args := []string{"peer", "menu", a.Path, "--pane", target}
			switch {
			case a.Kind == ActMachineOpen && a.Pane == "" && a.Session != "":
				// Its project, whole (D168).
				args = []string{"peer", "project", a.Path, a.Session, "--pane", target}
			case a.Kind == ActMachineOpen:
				args = []string{"peer", "open", a.Path, a.Pane, "--pane", target}
			case a.Section == peerNewAgent && a.Session != "":
				// Its project's + (D171): New agent… there or here (D170).
				args = []string{"peer", "agent-menu", a.Path, a.Session, "--pane", target}
			case a.Pane != "":
				args = []string{"peer", "item-menu", a.Path, a.Pane, "--pane", target}
			case a.Session != "":
				args = []string{"peer", "project-menu", a.Path, a.Session, "--pane", target}
			}
			s.spawn(append(args, clientArgs(client)...))
			return
		}
		// Another computer's machine menu, or one of its projects (D73).
		args := []string{"machine", "menu", a.Path, "--pane", target}
		if a.Kind == ActMachineOpen {
			args = []string{"machine", "open", a.Path, "--session", a.Session}
			if a.Pane != "" {
				args = append(args, "--remote-pane", a.Pane)
			}
		}
		if client != "" {
			args = append(args, "--client", client)
		}
		s.spawn(args)
		return
	case ActProjectMenu:
		args := []string{"__menu", "--project", a.Session}
		if target != "" {
			args = append(args, "--pane", target)
		}
		if client != "" {
			args = append(args, "--client", client)
		}
		s.spawn(args)
		return
	}
	if target == "" {
		return
	}
	s.focusTarget(ctx)
	switch a.Kind {
	case ActSwitch:
		s.spawn(append([]string{"__click", "imux:" + string(a.Agent)}, tgt...))
	case ActPluginRail:
		// A plugin's rail icon (D201): its command, as Plugins… runs it.
		s.spawn(pluginRailArgs(a, target, client))
	case ActSplitH:
		s.spawn(append([]string{"__menu", "--split", "h"}, tgt...))
	case ActSplitV:
		s.spawn(append([]string{"__menu", "--split", "v"}, tgt...))
	case ActNewAgent:
		// Which agent, then where (beside, below, above, a new tab).
		s.spawn(append([]string{"__menu", "--new"}, tgt...))
	case ActSessions:
		s.spawn(append([]string{"__menu", "--sessions"}, tgt...))
	case ActLimits:
		s.spawn(append([]string{"__menu", "--limits"}, tgt...))
	case ActRemoteConnect:
		// Pair a device: the Connect dialog (D156).
		s.popup(client, "74", "95%", "remote", "connect", "--popup")
	case ActRemoteSettings:
		s.popup(client, "74", "95%", "remote", "settings", "--popup")
	case ActRemoteToggle:
		s.spawn([]string{"remote", "toggle"})
	case ActDeviceMenu:
		s.spawn(append([]string{"remote", "device-menu", a.Path, "--pane", target}, clientArgs(client)...))
	case ActKeys:
		s.spawn(append([]string{"__menu", "--keys"}, tgt...))
	case ActRename:
		cur := ""
		for _, p := range s.model.Panes {
			if p.ID == target {
				cur = p.Name
			}
		}
		_, _ = s.t.Run(ctx, RenameCmds(s.o.Self, target, client, cur, i18n.T("prompt.rename"))...)
	case ActChanges:
		s.spawn(append([]string{"__menu", "--changes"}, tgt...))
	}
}

// focus selects pane id, switching the client to its project and window
// when it is elsewhere.
func (s *sidebar) focus(ctx context.Context, id, client string) {
	if s.here(id) {
		_, _ = s.t.Run(ctx, engine.Cmd{"select-pane", "-t", id})
		return
	}
	cmds := []engine.Cmd{{"select-window", "-t", id}, {"select-pane", "-t", id}}
	if client != "" {
		// Another tab or project: the rest of a double click stays there (D53).
		cmds = append(append(engine.MovedCmds(client), engine.Cmd{"switch-client", "-c", client, "-t", id}), cmds...)
	}
	_, _ = s.t.Run(ctx, cmds...)
}

// diff opens a popup with a changed file's diff.
func (s *sidebar) diff(a Action, client string) {
	c := engine.Cmd{"display-popup"}
	if client != "" {
		c = append(c, "-c", client)
	}
	c = append(c, "-E", "-w", "95%", "-h", "90%")
	if s.model.CWD != "" {
		c = append(c, "-d", engine.EscapeFormat(s.model.CWD)) // -d is a format
	}
	argv := DiffArgv(s.o.Self, a.Status, a.Path)
	if a.Section == "staged" || a.Section == "worktree" {
		argv = []string{s.o.Self, "__diff", "--" + a.Section, a.Status, a.Path}
	}
	_ = s.t.Spawn(append(c, engine.Program(argv...)...))
}

// gitArgs is `imux __git op` for the project folder (and paths).
func (s *sidebar) gitArgs(op, client string, untracked bool, paths ...string) []string {
	args := []string{"__git", op, "--cwd", s.model.CWD}
	if client != "" {
		args = append(args, "--client", client)
	}
	if untracked {
		args = append(args, "--untracked")
	}
	if len(paths) > 0 {
		args = append(append(args, "--"), paths...)
	}
	return args
}

// scmArgs is `imux __scm verb name` for the project folder, the client,
// the pane the sidebar follows and the sidebar itself (D58).
func (s *sidebar) scmArgs(client, verb, name string, extra ...string) []string {
	args := []string{"__scm", verb, name, "--cwd", s.model.CWD, "--sidebar", s.o.Pane}
	if client != "" {
		args = append(args, "--client", client)
	}
	if s.model.Target != "" {
		args = append(args, "--pane", s.model.Target)
	}
	return append(args, extra...)
}

// confirmDiscard asks before throwing changes away (they cannot be had
// back). What it discards reaches the confirmation as an option (the
// file) or an argument, never in a command line: a file named "$(…)"
// stays a name.
func (s *sidebar) confirmDiscard(ctx context.Context, client string, a Action) {
	switch a.Section {
	case "discard-all":
		s.spawn(s.scmArgs(client, "confirm", "discard-all"))
	case "discard-dir":
		s.spawn(s.scmArgs(client, "confirm", "discard-dir", "--", a.Path))
	default:
		slot, ok := s.setFileOption(ctx, a.Path)
		if !ok {
			return
		}
		extra := slot.Flag()
		if a.Status == "?" {
			extra = append(extra, "--untracked")
		}
		s.spawn(s.scmArgs(client, "confirm", "discard-file", extra...))
	}
}

// setFileOption sets the file a Source Control menu acts on (@imux_file,
// relative path p in the project folder), as the explorer's menus do, in a
// slot of its own (D124) its commands name.
func (s *sidebar) setFileOption(ctx context.Context, p string) (engine.Slot, bool) {
	if s.model.CWD == "" {
		return "", false
	}
	slot := engine.NewSlot()
	engine.PruneSlots(ctx, s.t, time.Now())
	_, err := s.t.Run(ctx,
		slot.Stamp(time.Now()),
		engine.Cmd{"set-option", "-g", slot.Name(OptFile), filepath.Join(s.model.CWD, p)},
		engine.Cmd{"set-option", "-g", slot.Name(OptFileRoot), s.model.CWD})
	return slot, err == nil
}

// scmMenu opens Source Control's menu for a (a changed file or a commit) at
// the pointer (x, y in the sidebar).
func (s *sidebar) scmMenu(ctx context.Context, client string, a Action, x, y int) {
	at := []string{"--x", strconv.Itoa(x), "--y", strconv.Itoa(y)}
	switch a.Kind {
	case ActDiff:
		slot, ok := s.setFileOption(ctx, a.Path)
		if !ok {
			return
		}
		extra := append(append(at, "--side", a.Section, "--status", a.Status), slot.Flag()...)
		if a.Status == "?" {
			extra = append(extra, "--untracked")
		}
		s.spawn(s.scmArgs(client, "menu", "file", extra...))
	case ActGitPopup:
		s.spawn(s.scmArgs(client, "menu", "commit-row", append(at, "--hash", a.Path)...))
	}
}

// popup runs an imux command in a popup in the project folder.
func (s *sidebar) popup(client, w, h string, args ...string) {
	c := engine.Cmd{"display-popup"}
	if client != "" {
		c = append(c, "-c", client)
	}
	c = append(c, "-E", "-w", w, "-h", h)
	if s.model.CWD != "" {
		c = append(c, "-d", engine.EscapeFormat(s.model.CWD)) // -d is a format
	}
	_ = s.t.Spawn(append(c, engine.Program(append([]string{s.o.Self}, args...)...)...))
}

// withPane is args with --pane pane: a popup whose file opens in the
// editor pane of pane's tab (D138).
func withPane(args []string, pane string) []string {
	if pane != "" {
		args = append(args, "--pane", pane)
	}
	return args
}

// builtinEditor reports whether files open in i-mux's editor pane (D138):
// no other editor is chosen, and AI completion is off.
func (s *sidebar) builtinEditor() bool {
	if s.o.Source == nil || s.o.Source.Cfg == nil {
		return false
	}
	cfg := s.o.Source.Cfg
	return !cfg.Completion.Enabled && editor.Builtin(cfg.Editor)
}

// edit opens path (from the project) in the editor pane of this tab, made
// beside the agent the first time (D138); where that fails, in a popup.
func (s *sidebar) edit(ctx context.Context, client, path string, req editpane.Request) {
	req.Path = path
	if !filepath.IsAbs(path) {
		req.Path = filepath.Join(s.model.CWD, path)
	}
	pane := s.model.Target
	if pane == "" {
		pane = s.o.Pane
	}
	t := s.editorTarget(pane, client)
	if err := editpane.Open(ctx, s.t, s.o.Self, t, req); err != nil && !req.Pin {
		s.popup(client, "90%", "90%", "__edit", path)
	}
}

// editorTarget is where this sidebar opens a file from pane: beside the
// agent, or in the project's Editor tab with a sidebar as wide as this one
// (D143).
func (s *sidebar) editorTarget(pane, client string) editpane.Target {
	t := editpane.Target{Pane: pane, Root: s.model.CWD, Client: client}
	if s.o.Source != nil && s.o.Source.Cfg != nil && s.o.Source.Cfg.EditorInTab() {
		t.Tab, t.Sidebar = true, s.width(false)
		if t.Sidebar <= 0 {
			t.Sidebar = 30 // as workspace.AddSidebar
		}
	}
	return t
}

// DiffArgv is the command that shows a changed file's diff: the whole file
// with the changes highlighted (imux __diff, D26).
func DiffArgv(self, status, path string) []string {
	return []string{self, "__diff", status, path}
}

// htmlAsk reports whether a click on a opens the menu that asks how to
// open a web page (D51): an HTML file of the explorer, while [web]
// enabled.
func (s *sidebar) htmlAsk(a Action) bool {
	return a.Kind == ActOpenFile && webview.IsHTML(a.Path) && a.Status == "" && s.model.CWD != "" &&
		s.o.Source != nil && s.o.Source.Cfg != nil && s.o.Source.Cfg.Web.Enabled
}

// spawn starts imux with args without waiting for it.
func (s *sidebar) spawn(args []string) {
	cmd := exec.Command(s.o.Self, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }()
	}
}

// EmptyAgain is how soon a sidebar may open a "No agents" pane again: one
// that ends at once (it cannot run) must not make a loop of new panes; the
// project then closes as before.
var EmptyAgain = 5 * time.Second

// leaveEmpty opens the "No agents" pane beside the sidebar, alone in the
// project's only window, in the project's folder (§9.3 "A project without
// agents"). It reports whether it did.
func (s *sidebar) leaveEmpty(ctx context.Context, ed string) bool {
	if !s.emptyAt.IsZero() && time.Since(s.emptyAt) < EmptyAgain {
		return false
	}
	s.emptyAt = time.Now()
	cwd := s.model.CWD
	if cwd == "" {
		out, err := s.t.Run(ctx, engine.Cmd{"display-message", "-p", "-t", s.o.Pane, "#{session_path}"})
		if err != nil {
			return false
		}
		cwd = strings.TrimSpace(out)
	}
	// No -d: the options that follow go to the new pane, the current one.
	// Beside the editor when one is open (D138), else beside the sidebar.
	from := s.o.Pane
	if ed != "" {
		from = ed
	}
	cmds := append([]engine.Cmd{{"split-window", "-h", "-t", from, "-c", cwd, s.o.Self, "__empty"}}, EmptyOpts("", cwd)...)
	if w := s.width(s.model.Closed); w > 0 {
		cmds = append(cmds, engine.Cmd{"resize-pane", "-t", s.o.Pane, "-x", strconv.Itoa(w)})
	}
	_, err := s.t.Run(ctx, cmds...)
	return err == nil
}

// EmptyOpts are the options of a "No agents" pane (target "" = the current
// pane): its role, folder and border label, and no agent's.
func EmptyOpts(target, cwd string) []engine.Cmd {
	opt := func(c ...string) engine.Cmd {
		cmd := engine.Cmd{"set-option", "-p"}
		if target != "" {
			cmd = append(cmd, "-t", target)
		}
		return append(cmd, c...)
	}
	return []engine.Cmd{
		opt(OptRole, RoleEmpty),
		opt("remain-on-exit", "off"),
		opt("@imux_cwd", cwd),
		opt("@imux_label", i18n.T("sidebar.no_agents")),
		opt("-u", "@imux_agent"), opt("-u", "@imux_start"), opt("-u", "@imux_trail"),
		opt("-u", "@imux_flag"), opt("-u", "@imux_fallback"), opt("-u", "@imux_name"),
		opt("-u", OptState), opt("-u", OptStateAt), opt("-u", OptDoneAt),
	}
}

// focusBox puts the cursor at the end of the commit box (warn: the hint
// asks for a message).
func (s *sidebar) focusBox(warn bool) {
	s.box.Focused, s.box.Away, s.box.Warn = true, false, warn
	s.box.Cursor = len(s.box.Text)
	s.sel = NoItem
}

// boxClick puts the cursor in the commit box where it was clicked (x, the
// sidebar's column): a's Section is the row's "from:to" of the text.
func (s *sidebar) boxClick(a Action, x int) {
	f, t, _ := strings.Cut(a.Section, ":")
	from, _ := strconv.Atoi(f)
	to, _ := strconv.Atoi(t)
	s.box.Focused, s.box.Away = true, false
	s.box.place(from, to, x-1-railW-2) // after the margin and the field's padding
}

// boxKey types a key into the commit box (D65); Enter does what Commit
// does, Esc and Tab leave the box.
func (s *sidebar) boxKey(ctx context.Context, ev Event) {
	res, changed := s.box.Key(ev)
	if changed {
		s.saveBox()
	}
	switch res {
	case boxSubmit:
		m := s.model
		m.Commit = s.box
		if _, a := commitButton(m); s.box.Ask == "" && a.Kind != ActCommit {
			s.box.Focused = false
			s.do(ctx, a) // Continue a rebase, cherry-pick or revert; a merge with git's message
			return
		}
		s.commitBox()
	case boxLeave:
		s.box.Focused, s.box.Ask, s.box.Warn = false, "", false
	}
}

// commitBox commits with the commit box's message (`imux __scm ask`: the
// commit a menu asked for, else Commit's); with none, the cursor goes in
// and the hint asks for it.
func (s *sidebar) commitBox() {
	if s.box.Empty() {
		s.focusBox(true)
		return
	}
	ask := s.box.Ask
	if _, ok := CommitAsks[ask]; !ok {
		ask = "commit"
	}
	s.box.Focused, s.box.Ask, s.box.Warn = false, "", false
	s.saveBox() // the file holds the message the commit reads
	s.spawn(s.scmArgs(s.win.Client, "ask", ask))
}

// saveBox writes the commit box's message to its project's file, for the
// project's other sidebars and the commit.
func (s *sidebar) saveBox() {
	if s.boxDir == "" {
		s.boxDir = s.model.CWD
	}
	msg := s.box.Message()
	if SetCommitDraft(s.boxDir, msg) == nil {
		s.boxSeen = msg
	}
}

// syncBox reads the commit box's message again, as the Git view redraws:
// another sidebar typed it, or a commit used it and it is gone. A menu's
// commit with no message (OptCommitAsk) puts the cursor in the box, its
// hint naming the commit (D65).
func (s *sidebar) syncBox(ctx context.Context) {
	ask := s.win.CommitAsk
	if ask != "" {
		_, _ = s.t.Run(ctx, engine.Cmd{"set-option", "-p", "-u", "-t", s.o.Pane, OptCommitAsk})
	}
	if s.model.View != ViewChanges || s.model.SCM == nil || s.model.CWD == "" {
		return
	}
	dir := s.model.CWD
	msg := CommitDraft(dir)
	switch {
	case dir != s.boxDir:
		s.box, s.boxDir, s.boxSeen = CommitBox{Text: []rune(msg)}, dir, msg
		s.box.Cursor = len(s.box.Text)
	case msg != s.boxSeen:
		s.box.Text, s.boxSeen = []rune(msg), msg
		s.box.clamp()
		if msg == "" {
			s.box.Ask, s.box.Warn = "", false // committed
		}
	}
	if _, ok := CommitAsks[ask]; ok {
		s.focusBox(true)
		s.box.Ask = ask
		_, _ = s.t.Run(ctx, engine.Cmd{"select-pane", "-t", s.o.Pane})
	}
}
