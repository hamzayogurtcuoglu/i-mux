package commander

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
)

// The steps' pace (D240): the picture after a step is taken when the window
// rests, and several steps can come in one call, i-mux looking in between in
// the model's place.

// MaxList is how many steps one do_steps does at most.
const MaxList = 8

// listTools are the steps do_steps does.
var listTools = []string{"click", "type", "key", "scroll"}

const (
	// Two pictures are alike when at most restPart of their points differ by
	// more than changedBy: a caret that blinks.
	restPart = 0.0005
	// The place a click goes to is this far around it, and has changed when
	// more than placePart of it did: more than a caret in it.
	placeX, placeY = 24, 16
	placePart      = 0.05
)

// grey is a whole picture in grey, nil when it cannot be read.
func grey(png []byte) *image.Gray {
	g, err := cut(png, [4]float64{0, 0, 1, 1})
	if err != nil {
		return nil
	}
	return g
}

// differ is how many points of two pictures of one size differ in r.
func differ(a, b *image.Gray, r image.Rectangle) int {
	n := 0
	r = r.Intersect(a.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if d := int(a.GrayAt(x, y).Y) - int(b.GrayAt(x, y).Y); d > changedBy || d < -changedBy {
				n++
			}
		}
	}
	return n
}

// alike reports whether nothing moved between two pictures.
func alike(a, b *image.Gray) bool {
	return a != nil && b != nil && a.Rect == b.Rect && float64(differ(a, b, a.Rect)) <= restPart*float64(len(a.Pix))
}

// settled is the picture take gives once the window rests after a step: two
// in a row alike, and not like the one before the step, unless Settle is
// over, as not every step shows. One that never rests ends it at three times
// Settle.
func (k *Worker) settled(ctx context.Context, take func() (desktop.Shot, error)) (desktop.Shot, error) {
	every, start := k.Settle/3, time.Now()
	sleep(ctx, every)
	at := time.Now()
	sh, err := take()
	if err != nil || k.Settle <= 0 {
		return sh, err
	}
	var before *image.Gray
	if k.last != nil {
		before = grey(k.last.PNG)
	}
	for now := grey(sh.PNG); sleep(ctx, every-time.Since(at)); {
		at = time.Now()
		if sh, err = take(); err != nil {
			return sh, err
		}
		was, over := now, at.Sub(start)
		now = grey(sh.PNG)
		if over >= 3*k.Settle || alike(was, now) && (over >= k.Settle || before != nil && !alike(before, now)) {
			break
		}
	}
	return sh, nil
}

// doSteps is the do_steps tool. The model does not look between the steps,
// so i-mux does: it stops as soon as things are not as the model saw them.
func (s *Server) doSteps(ctx context.Context, args map[string]any) Answer {
	mode := s.User.Mode(ctx)
	k := s.work
	if k == nil {
		return fail(errNoWindow)
	}
	raw, _ := args["steps"].([]any)
	if len(raw) == 0 || len(raw) > MaxList {
		return fail(fmt.Errorf("give 1 to %d steps", MaxList))
	}
	// All are read before the first is done.
	all := make([]Step, len(raw))
	for i, r := range raw {
		m, _ := r.(map[string]any)
		tool, _ := m["tool"].(string)
		if !slices.Contains(listTools, tool) {
			return fail(fmt.Errorf("step %d: its tool is one of %s", i+1, strings.Join(listTools, ", ")))
		}
		var err error
		if all[i], err = k.read(tool, m); err != nil {
			return fail(fmt.Errorf("step %d: %w; nothing was done", i+1, err))
		}
	}
	if all[0].Final() {
		return fail(errors.New("step 1 cannot be undone, or does not say its effect: call it by itself. Nothing was done"))
	}
	if k.last == nil {
		return fail(errors.New("take a screenshot first"))
	}

	hands := s.handsTold(ctx)
	if mode == ModeAsked {
		s.touched() // their yes to this call
	}
	saw := k.Saw // the model sees the last picture only
	k.Saw = nil
	defer func() { k.Saw = saw }()
	seen := grey(k.last.PNG)
	var a Answer
	done, why := 0, ""
	for i, st := range all {
		if mode == ModeAsk && i > 0 {
			mode = s.User.Mode(ctx) // Auto, since their yes to the last one
		}
		// One question for each step comes in the terminal.
		k.Keep = s.User.Away() || hands && mode != ModeAsk
		if i > 0 {
			if why = s.notNow(ctx, st, seen); why != "" {
				break
			}
		}
		if err := k.aim(&st); err != nil {
			why = err.Error()
			break
		}
		was, err := k.target(ctx, st)
		if err != nil {
			why = err.Error()
			break
		}
		before := k.last
		if a = s.step(ctx, st, mode, hands); a.Err {
			why = a.Text
			break
		}
		if done++; done == len(all) {
			break
		}
		if len(a.PNG) == 0 { // none could be taken: how things are is not known
			a.Text = fmt.Sprintf("Steps done: %d of %d. %s", done, len(all), strings.TrimPrefix(a.Text, "Done. "))
			why = a.Text
			break
		}
		if why = k.strayed(ctx, st, was, before); why != "" {
			break
		}
	}
	if keep := s.keepsFront(mode, hands); k.Keep && !keep {
		k.home(context.WithoutCancel(ctx))
		k.Keep = keep // for a picture after the list, too
	}
	switch {
	case done == 0 && a.Text != "", done > 0 && done < len(all) && !a.Err && len(a.PNG) == 0:
		return a
	case done == 0:
		return fail(errors.New(why + ". Nothing was done"))
	case done == len(all):
		a.Text = fmt.Sprintf("All %d steps were done. %s", done, strings.TrimPrefix(a.Text, "Done. "))
	default:
		a = Answer{
			Text: fmt.Sprintf("Steps done: %d of %d. Not step %d or later: %s. %s", done, len(all), done+1, strings.TrimRight(why, ". "), k.about()),
			PNG:  k.last.PNG, Err: true,
		}
	}
	if saw != nil && len(a.PNG) > 0 {
		saw(ctx, *k.last)
	}
	return a
}

// notNow says why a list ends before its step st, "" when it goes on; seen
// is the picture the model gave the list by.
func (s *Server) notNow(ctx context.Context, st Step, seen *image.Gray) string {
	if st.Final() {
		return "it cannot be undone, or does not say its effect: look at this picture, then call it by itself"
	}
	if d, ok := s.rested(ctx); s.work.Keep && ok && d < handsRest {
		return "the user is using the computer"
	}
	if !st.pointed() {
		return ""
	}
	now := grey(s.work.last.PNG)
	r := image.Rect(st.X-placeX, st.Y-placeY, st.X+placeX, st.Y+placeY)
	if seen == nil || now == nil || seen.Rect != now.Rect {
		return "the picture has another size now"
	}
	if r = r.Intersect(now.Rect); float64(differ(seen, now, r)) > placePart*float64(r.Dx()*r.Dy()) {
		return "the place it goes to does not look as in your picture any more"
	}
	return ""
}

// target is the window that should be in front after the step.
func (k *Worker) target(ctx context.Context, st Step) (desktop.Window, error) {
	switch {
	case !k.Whole:
		return k.Desk.Place(ctx, k.Win.ID)
	case st.Tool == "click" && len(st.On) > 0:
		return st.On[len(st.On)-1], nil
	case st.Tool == "click":
		return desktop.Window{}, nil // the desktop
	}
	return k.Win, nil
}

// strayed says what is not as expected after a step of a list, "" nothing:
// was is target's window, before the picture before the step.
func (k *Worker) strayed(ctx context.Context, st Step, was desktop.Window, before *desktop.Shot) string {
	now := k.Win
	if !k.Whole {
		var err error
		if now, err = k.Desk.Place(ctx, k.Win.ID); err != nil {
			return err.Error()
		}
	}
	switch {
	case k.top == "" || k.top != was.ID || now.ID != was.ID:
		return "another window came to the front"
	case moved(now, was):
		return "the window moved or changed its size"
	case now.Title != was.Title:
		return "the window's title changed"
	case st.Tool == "type":
		// A letter changes some points, a caret that blinks some tens.
		a, b := grey(before.PNG), grey(k.last.PNG)
		if a != nil && b != nil && a.Rect == b.Rect && differ(a, b, a.Rect) < min(3*len([]rune(st.Text)), 60) {
			return "the text typed in the step before shows nowhere"
		}
	}
	return ""
}
