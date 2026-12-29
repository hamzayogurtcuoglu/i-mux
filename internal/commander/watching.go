package commander

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
)

// Watching a window (D227): the server, not the model, looks at a part of
// it now and then, and wakes the Commander when that part is no longer what
// the model last saw.

const (
	defWatch = 8 * time.Hour
	maxWatch = 24 * time.Hour
	// maxWakes is how many wakes an hour a watch may cause: two programs
	// can answer each other for ever.
	maxWakes = 30
	// minPart is the smallest side of the part watched, in the picture's
	// pixels.
	minPart = 40
	// A part changed when more than changedPart of its points differ by
	// more than changedBy (of 255).
	changedPart = 0.006
	changedBy   = 24
	// handsRest is how long the user's keyboard and mouse must have rested
	// before a step while a watch is on.
	handsRest = 3 * time.Second
)

// errHands is a step not done, for the user's hands were on the computer.
var errHands = errors.New("the user is using the computer: nothing was done. End your turn now; i-mux wakes you again when they pause")

// errBusy is the same without a watch.
var errBusy = errors.New("the user is using the computer: nothing was done. Stop here, say what is left to do, and go on when they tell you to")

// Waker is what a watch needs of the Commander's own pane.
type Waker interface {
	// Ready reports whether a line can be typed into the pane now: the
	// Commander rests, asks nothing, and the user has typed nothing there.
	Ready(ctx context.Context) bool
	// Wake types text into the pane and presses Enter.
	Wake(ctx context.Context, text string) error
	// SetWatch marks the pane as watching the program name, "" not any
	// more; Watching reads it back: the user may have ended it.
	SetWatch(ctx context.Context, name string) error
	Watching(ctx context.Context) bool
}

// watcher is one watch.
type watcher struct {
	win   desktop.Window
	name  string
	whole bool // chosen on the whole screen: open_app brings it to the front
	until time.Time
	stop  context.CancelFunc
	done  chan struct{}

	mu    sync.Mutex
	part  [4]float64  // x, y, w, h of the picture's size
	seen  *image.Gray // the part as the model last saw it
	again bool        // wake whatever changed: a step had to wait
	wakes []time.Time
}

// cut is the watched part of a picture, in grey.
func cut(b []byte, part [4]float64) (*image.Gray, error) {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := img.Bounds()
	at := func(f float64, n int) int { return int(f*float64(n) + 0.5) }
	c := image.Rect(at(part[0], r.Dx()), at(part[1], r.Dy()), at(part[0]+part[2], r.Dx()), at(part[1]+part[3], r.Dy())).Add(r.Min).Intersect(r)
	if c.Empty() {
		return nil, errors.New("an empty part")
	}
	g := image.NewGray(image.Rect(0, 0, c.Dx(), c.Dy()))
	draw.Draw(g, g.Rect, img, c.Min, draw.Src)
	return g, nil
}

// changed reports whether a and b differ as a message makes them; pictures
// of two sizes do.
func changed(a, b *image.Gray) bool {
	if a == nil || b == nil || a.Rect != b.Rect {
		return true
	}
	n := 0
	for i := range a.Pix {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d > changedBy || d < -changedBy {
			n++
		}
	}
	return float64(n) > changedPart*float64(len(a.Pix))
}

// blank reports a picture of one color: a locked screen, a window that
// does not draw.
func blank(g *image.Gray) bool {
	for _, p := range g.Pix {
		if d := int(p) - int(g.Pix[0]); d > 4 || d < -4 {
			return false
		}
	}
	return true
}

// saw takes the picture the model was just given.
func (w *watcher) saw(sh desktop.Shot) {
	if sh.Win.ID != w.win.ID {
		return
	}
	g, err := cut(sh.PNG, w.part)
	if err != nil {
		return
	}
	w.mu.Lock()
	w.seen = g
	w.mu.Unlock()
}

// saw tells the watch of a picture the model was given: on the whole screen
// one of the window watched is taken for it.
func (s *Server) saw(ctx context.Context, sh desktop.Shot) {
	k := s.eye.Load()
	if k == nil {
		return
	}
	if k.whole {
		var err error
		if sh, err = s.desk.Shot(ctx, k.win.ID); err != nil {
			return
		}
	}
	k.saw(sh)
}

// watch is the watch_window tool.
func (s *Server) watch(ctx context.Context, args map[string]any) Answer {
	bad := func(format string, a ...any) Answer { return Answer{Text: fmt.Sprintf(format, a...), Err: true} }
	num := func(n string) float64 { v, _ := args[n].(float64); return v }
	if s.Waker == nil {
		return bad("watching is not possible here")
	}
	if s.work == nil {
		return bad("no window yet: call choose_window first, the user picks it")
	}
	last := s.work.last
	if last == nil {
		return bad("take a screenshot first")
	}
	win := s.work.Win
	pw, ph := float64(last.Win.W)*last.Scale, float64(last.Win.H)*last.Scale
	x, y, w, h := num("x"), num("y"), num("width"), num("height")
	if x < 0 || y < 0 || w < minPart || h < minPart || x+w > pw+1 || y+h > ph+1 {
		return bad("the part must be inside the latest picture (%dx%d) and at least %dx%d", int(pw), int(ph), minPart, minPart)
	}
	d := defWatch
	if v, ok := args["hours"].(float64); ok {
		d = time.Duration(v * float64(time.Hour))
	}
	if d < time.Minute || d > maxWatch {
		return bad("hours is at most %d", int(maxWatch.Hours()))
	}
	part := [4]float64{x / pw, y / ph, w / pw, h / ph}
	if s.work.Whole {
		var err error
		if win, last, part, err = s.work.partOf(ctx, part); err != nil {
			return fail(err)
		}
	}
	if last.Win.Away {
		return bad("the window is not on screen: it can be watched only while it is open on the user's desktop")
	}
	s.unwatch()
	name := win.App
	if name == "" {
		name = win.Title
	}
	k := &watcher{win: win, whole: s.work.Whole, name: clean(name, false), until: time.Now().Add(d), part: part, done: make(chan struct{})}
	k.saw(*last)
	if k.seen == nil {
		return bad("the latest picture could not be read: take a screenshot again")
	}
	if err := s.Waker.SetWatch(ctx, k.name); err != nil {
		return fail(err)
	}
	life := s.ctx // the watch outlives this call
	if life == nil {
		life = context.Background()
	}
	life, k.stop = context.WithCancel(life)
	s.eye.Store(k)
	go s.keepWatch(life, k)
	return Answer{Text: fmt.Sprintf("i-mux watches that part of %q until %s and wakes you when it changes. End your turn now: do not wait or look again by yourself.", k.name, k.until.Format("15:04"))}
}

// unwatch ends the watch, if any, and reports whether there was one.
func (s *Server) unwatch() bool {
	k := s.eye.Swap(nil)
	if k == nil {
		return false
	}
	k.stop()
	<-k.done
	return true
}

// endWatch is the stop_watching tool.
func (s *Server) endWatch() Answer {
	if s.unwatch() {
		return Answer{Text: "The window is not watched any more."}
	}
	return Answer{Text: "No window was watched."}
}

// keepWatch looks every Look until the watch ends; one that ends by itself
// tells the Commander.
func (s *Server) keepWatch(ctx context.Context, k *watcher) {
	defer close(k.done)
	why := s.lookOn(ctx, k)
	off, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = s.Waker.SetWatch(off, "")
	s.eye.CompareAndSwap(k, nil) // after the mark: a new watch sets its own
	if why == "" {
		return
	}
	for !s.Waker.Ready(ctx) {
		if !sleep(ctx, s.Look) || s.eye.Load() != nil { // another watch took over
			return
		}
	}
	_ = s.Waker.Wake(ctx, fmt.Sprintf("[i-mux] %s is not watched any more: %s. Tell the user in one line; do nothing else.", k.name, why))
}

// lookOn is the watch itself; why it ended, "" when somebody ended it.
func (s *Server) lookOn(ctx context.Context, k *watcher) string {
	var woke time.Time
	was := "" // in front as the Commander was woken, until its turn is over
	for sleep(ctx, s.Look) {
		if !s.Waker.Watching(ctx) {
			return "" // the user ended it, from the menu
		}
		if time.Now().After(k.until) {
			return "its time is over"
		}
		if !s.Waker.Ready(ctx) {
			continue
		}
		if was != "" {
			s.giveBack(ctx, k, was, woke)
			was = ""
		}
		now, gone := s.lookAt(ctx, k)
		if gone {
			return "its window was closed"
		}
		k.mu.Lock()
		again := k.again
		k.mu.Unlock()
		if now == nil || !k.differs(now) {
			continue
		}
		if !again {
			// Something still moving is not a message yet.
			if !sleep(ctx, s.Look/5) {
				return ""
			}
			next, _ := s.lookAt(ctx, k)
			if next == nil || changed(now, next) || !k.differs(next) {
				continue
			}
			now = next
		} else if d, ok := s.rested(ctx); ok && d < handsRest {
			continue // the user's hands are still on it
		}
		if !k.mayWake(time.Now()) {
			return fmt.Sprintf("it changed more than %d times in an hour", maxWakes)
		}
		if !s.Waker.Ready(ctx) {
			continue // since: what changed is still to be told
		}
		find := ""
		if k.whole {
			find = " (open_app brings it to the front)"
		}
		front, _ := s.desk.Front(ctx)
		at := time.Now()
		if err := s.Waker.Wake(ctx, fmt.Sprintf("[i-mux] The part of %s you watch changed. Take a screenshot%s and look. Something new from the person or the chat the user named: do what the user asked for. Nothing new for you: end your turn with one short line.", k.name, find)); err != nil {
			continue
		}
		was, woke = front, at
		k.mu.Lock()
		k.seen, k.again = now, false
		k.mu.Unlock()
	}
	return ""
}

// giveBack brings the window was, in front as the Commander was woken, back
// once it has answered (D232), unless the user is at work or something else
// came to the front since.
func (s *Server) giveBack(ctx context.Context, k *watcher, was string, woke time.Time) {
	if at := s.acted.Load(); was == k.win.ID || at == nil || at.Before(woke) {
		return
	}
	if d, ok := s.rested(ctx); ok && d < handsRest {
		return
	}
	if id, err := s.desk.Front(ctx); err == nil && id == k.win.ID {
		_ = s.desk.Focus(ctx, was)
	}
}

// lookAt is the watched part now, nil when there is no picture of it; gone
// says that the window is not there any more.
func (s *Server) lookAt(ctx context.Context, k *watcher) (now *image.Gray, gone bool) {
	desk := s.desk
	all, err := desk.Windows(ctx)
	if err != nil || len(all) == 0 {
		return nil, false
	}
	gone = true
	for _, w := range all {
		if w.ID == k.win.ID {
			if w.Away { // a picture of it could bring it back
				return nil, false
			}
			gone = false
		}
	}
	if gone {
		return nil, true
	}
	sh, err := desk.Shot(ctx, k.win.ID)
	if err != nil {
		return nil, false
	}
	g, err := cut(sh.PNG, k.part)
	if err != nil || blank(g) {
		return nil, false
	}
	return g, false
}

func (k *watcher) differs(now *image.Gray) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.again || changed(k.seen, now)
}

// mayWake counts a wake, unless the last hour had maxWakes.
func (k *watcher) mayWake(now time.Time) bool {
	var last []time.Time
	for _, t := range k.wakes {
		if now.Sub(t) < time.Hour {
			last = append(last, t)
		}
	}
	if len(last) >= maxWakes {
		return false
	}
	k.wakes = append(last, now)
	return true
}

// rested is how long the user has not touched the keyboard or the mouse;
// ok is false when the system cannot tell. The Commander's own input is not
// the user's, nor is their yes to a step (touched).
func (s *Server) rested(ctx context.Context) (d time.Duration, ok bool) {
	d, err := s.desk.Idle(ctx)
	if err != nil {
		return 0, false
	}
	if at := s.acted.Load(); at != nil && d >= time.Since(*at)-300*time.Millisecond {
		return handsRest, true
	}
	return d, true
}

// handsTold reports whether the system tells how long the user's hands rest.
func (s *Server) handsTold(ctx context.Context) bool {
	_, ok := s.rested(ctx)
	return ok
}

// waitHands waits, while a watch is on or the program stays in front of the
// terminal (D232: the user's hands stop it then, not Esc), until the user's
// hands rest: they may not be looking, and what they type would go to the
// window a step brings to the front.
func (s *Server) waitHands(ctx context.Context) error {
	k := s.eye.Load()
	if k == nil && !s.work.Keep {
		return nil
	}
	for end := time.Now().Add(s.HandsWait); ; {
		d, ok := s.rested(ctx)
		if !ok || d >= handsRest {
			return nil
		}
		if time.Now().After(end) {
			if k == nil {
				return errBusy
			}
			k.mu.Lock()
			k.again = true
			k.mu.Unlock()
			return errHands
		}
		if !sleep(ctx, min(handsRest-d, s.HandsWait/4+time.Millisecond)) {
			return ctx.Err()
		}
	}
}

// sleep waits d; false when ctx ended.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
