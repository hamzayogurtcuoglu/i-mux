package editview

import (
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// Options are what Run needs.
type Options struct {
	In, Out *os.File
	Root    string             // the project
	Open    []editpane.Request // the files to open first
	Active  int                // the one of them shown (from 0)
	Host    Host               // the engine around the pane; nil in a popup
	Clip    Clipboard          // the system's clipboard; nil: SystemClipboard
	Icons   string             // the tabs' icons ("nerd", "emoji")
	// Refresh reads the config again (its theme) when the pane gets the
	// focus; nil: never.
	Refresh func()
}

// The terminal's modes while the editor runs: the alternate screen, no
// wrapping at the right edge, every mouse report (SGR), bracketed paste,
// focus reports, extended keys (modifyOtherKeys 1: Ctrl+Shift+Z and the
// like where the terminal tells them apart), and a bar cursor.
const (
	enterModes = "\x1b[?1049h\x1b[?7l\x1b[?1003h\x1b[?1006h\x1b[?2004h\x1b[?1004h\x1b[>4;1m\x1b[6 q\x1b[2J"
	leaveModes = "\x1b[>4;0m\x1b[?1004l\x1b[?2004l\x1b[?1006l\x1b[?1003l\x1b[0 q\x1b[?7h\x1b[?25h\x1b[?1049l"
)

// Run is the editor on the terminal until its last tab closes, the pane
// goes or the editor is told to stop. Edits left unsaved then are kept
// (hot exit).
func Run(o Options) error {
	fd := int(o.In.Fd())
	restore, err := sidebar.RawMode(fd)
	if err != nil {
		return err
	}
	defer restore()
	clip := o.Clip
	if clip == nil {
		clip = SystemClipboard{}
	}
	e := New(o.Root, o.Host, clip)
	e.Icons = o.Icons
	e.staged = stagedInGit
	out := o.Out
	_, _ = io.WriteString(out, enterModes)
	defer func() { _, _ = io.WriteString(out, leaveModes) }()
	scr := &screen{out: out}
	w, h := sidebar.Size(int(out.Fd()))
	e.Resize(w, h)
	for _, r := range o.Open {
		e.Open(r)
	}
	if len(o.Open) > 1 {
		e.Show(min(max(o.Active, 0), len(e.docs)-1)) // the first file asked for, or the one shown before
	}
	e.handOver()
	if o.Host != nil {
		defer o.Host.Close()
	}
	defer func() {
		if r := recover(); r != nil {
			e.Keep()
			panic(r)
		}
	}()

	winch := make(chan os.Signal, 1)
	sysx.Notify(winch, sysx.SIGWINCH)
	defer sysx.Stop(winch)
	wake := make(chan os.Signal, 1)
	sysx.Notify(wake, sysx.SIGUSR1)
	defer sysx.Stop(wake)
	quit := make(chan os.Signal, 1)
	sysx.Notify(quit, sysx.Std()...)
	defer sysx.Stop(quit)

	var pending []byte
	lastCheck, lastKeep := time.Now(), time.Now()
	dirty := true
	for !e.Done() {
		if dirty {
			e.publish()
			e.syncLabel()
			scr.draw(e)
			dirty = false
		}
		wait := 100 * time.Millisecond
		if len(pending) > 0 {
			wait = 30 * time.Millisecond
		}
		b, err := sidebar.ReadInput(fd, wait)
		if err != nil {
			e.Keep() // the pane went
			return nil
		}
		select {
		case <-winch:
			w, h = sidebar.Size(int(out.Fd()))
			e.Resize(w, h)
			scr.reset()
			dirty = true
		case <-wake:
			dirty = e.handOver() || dirty
		case <-quit:
			e.Keep()
			return nil
		default:
		}
		if b == nil {
			if len(pending) > 0 {
				var evs []event
				evs, pending = parse(pending, true)
				dirty = e.handle(evs, o.Refresh, scr) || dirty
			}
			now := time.Now()
			if now.Sub(lastCheck) >= time.Second {
				lastCheck = now
				dirty = e.Check() || dirty
				dirty = e.handOver() || dirty
				e.recordTabs()
			}
			dirty = e.Tick() || dirty
			if now.Sub(lastKeep) >= 5*time.Second {
				lastKeep = now
				e.Keep()
			}
			dirty = e.Expire() || dirty
			continue
		}
		var evs []event
		evs, pending = parse(append(pending, b...), false)
		dirty = e.handle(evs, o.Refresh, scr) || dirty
	}
	return nil
}

// handOver opens the files handed over to the pane; it reports whether
// there were any.
func (e *Editor) handOver() bool {
	if e.host == nil {
		return false
	}
	rs := e.host.Requests()
	for _, r := range rs {
		e.Do(r)
	}
	return len(rs) > 0
}

// handle applies input events; it reports whether the screen may have
// changed.
func (e *Editor) handle(evs []event, refresh func(), scr *screen) bool {
	for _, ev := range evs {
		switch ev.kind {
		case evKey:
			e.Key(ev)
		case evPaste:
			e.Paste(ev.text)
		case evMouse:
			if !ev.mouse.release && !ev.mouse.motion && ev.mouse.wheel == 0 && sidebar.EarlyClick() {
				continue // the click that opened a popup
			}
			e.Mouse(ev.mouse)
		case evFocus:
			e.Focus(ev.in)
			if ev.in {
				if refresh != nil {
					refresh()
					scr.reset()
				}
				e.Check()
			}
		}
	}
	return len(evs) > 0
}

// screen writes frames to the terminal: only the rows that changed, in one
// synchronized update.
type screen struct {
	out  io.Writer
	last []string
}

// reset makes the next frame write every row (after a resize).
func (s *screen) reset() { s.last = nil }

func (s *screen) draw(e *Editor) {
	rows, cx, cy, show := e.Frame()
	var b strings.Builder
	b.WriteString("\x1b[?2026h\x1b[?25l")
	for y, r := range rows {
		if y < len(s.last) && s.last[y] == r {
			continue
		}
		b.WriteString("\x1b[" + strconv.Itoa(y+1) + ";1H" + r + reset)
	}
	if show {
		b.WriteString("\x1b[" + strconv.Itoa(cy+1) + ";" + strconv.Itoa(cx+1) + "H\x1b[?25h")
	}
	b.WriteString("\x1b[?2026l")
	_, _ = io.WriteString(s.out, b.String())
	s.last = rows
}

// SystemClipboard is the computer's clipboard (fileops): written in the
// background, read when Ctrl+V reaches the editor.
type SystemClipboard struct{}

// Copy puts text on the clipboard without waiting.
func (SystemClipboard) Copy(text string) {
	go func() { _ = (&fileops.System{}).CopyText(context.Background(), text) }()
}

// Paste is the clipboard's text.
func (SystemClipboard) Paste() (string, error) {
	return (&fileops.System{}).PasteText(context.Background())
}
