package commander

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// Everything (D231): the whole screen and every program, in place of one
// window. What a click hits is read from the system's list of windows, and
// two places stay closed: the terminal i-mux runs in, whose box a click
// could answer, and password managers.

// barHeight is the highest a menu bar's icon is: it takes no keys.
const barHeight = 40

// openWait is how long a program gets to show a window.
var openWait = 10 * time.Second

var (
	errHome    = errors.New("that is the terminal i-mux runs in, which takes no click or key of yours: use your tools for the agents, or open_app for another program. Nothing was done")
	errPrivate = errors.New("a password manager is there: it is closed to you. Nothing was done; leave that part to the user")
)

// chooseAll is choose's end when the user picked everything.
func (s *Server) chooseAll(ctx context.Context, all []desktop.Window) Answer {
	// What cannot be told apart cannot be kept closed.
	if _, _, err := s.desk.Stack(ctx); err != nil {
		return fail(err)
	}
	k := &Worker{Desk: s.desk, Whole: true, Settle: s.Settle, FrontWait: s.FrontWait, Saw: s.saw, Acted: s.touched}
	// Picked in the terminal, that is in front now; on the phone it may be
	// any program, and is the terminal only if it is one.
	if id, err := s.desk.Front(ctx); err == nil {
		for _, w := range all {
			if w.ID == id && (!s.User.Away() || Commands(w)) {
				k.Home, k.HomeApp = id, w.App
			}
		}
	}
	s.work = k
	over := ""
	if e := s.eye.Load(); e != nil {
		s.unwatch()
		over = fmt.Sprintf(" %s is not watched any more.", e.name)
	}
	return Answer{Text: "The user picked Everything: the whole screen and every program. Open what you need with open_app, or take a screenshot." + over}
}

// keepsFront reports whether the program stays in front after a step (D231,
// D232): nobody is asked in the terminal, and the user's hands can stop it.
func (s *Server) keepsFront(mode Mode, hands bool) bool {
	return s.User.Away() || mode == ModeAuto && hands
}

// hits are the windows a click at the screen's point (x, y) can reach: what
// is above the ordinary ones there, which may be see-through, and the
// topmost ordinary one. Something above as large as the screen is the
// Dock's or an overlay's, and is passed over.
func hits(ws []desktop.Window, scr desktop.Window, x, y int) []desktop.Window {
	var out []desktop.Window
	for _, w := range ws {
		switch {
		case !w.Inside(x, y):
		case !w.Over:
			return append(out, w)
		case Commands(w) || desktop.Private(w) || len(out) == 0 && (w.W < scr.W || w.H < scr.H):
			out = append(out, w)
		}
	}
	return out
}

// typesInto are the windows keys can reach: front, and what above it may
// have taken them.
func typesInto(ws []desktop.Window, front desktop.Window) []desktop.Window {
	var out []desktop.Window
	for _, w := range ws {
		if w.Over && w.H > barHeight && w.ID != front.ID && (Commands(w) || desktop.Private(w) || starts(w) && nameKey(w.App) != "explorer") { // the taskbar is always there
			out = append(out, w)
		}
	}
	return append(out, front)
}

// open says why a step on the windows on is not done.
func (k *Worker) open(on []desktop.Window) error {
	for _, w := range on {
		switch {
		case desktop.Private(w):
			return errPrivate
		case k.isHome(w):
			return errHome
		}
	}
	return nil
}

func (k *Worker) isHome(w desktop.Window) bool {
	return k.Home != "" && (w.ID == k.Home || w.Over && k.HomeApp != "" && w.App == k.HomeApp)
}

// where is what a step works in, as the user approves it.
func (k *Worker) where(st Step) string {
	if !k.Whole {
		return clean(k.Win.Name(), false)
	}
	if len(st.On) == 0 {
		return "🖥️ " + i18n.T("commander.everything")
	}
	return clean(st.On[len(st.On)-1].Name(), false)
}

func sameWindows(a, b []desktop.Window) bool {
	return slices.EqualFunc(a, b, func(v, w desktop.Window) bool {
		return v.ID == w.ID && v.X == w.X && v.Y == w.Y && v.W == w.W && v.H == w.H
	})
}

// doWhole does a checked step on the whole screen.
func (k *Worker) doWhole(ctx context.Context, s Step) Answer {
	if !k.Keep {
		defer k.home(context.WithoutCancel(ctx))
	}
	if s.Tool == "open_app" {
		return k.openApp(ctx, s)
	}
	k.fromHome(ctx)
	if s.Look() {
		return k.picture(ctx, "")
	}
	ws, scr, err := k.Desk.Stack(ctx)
	if err != nil {
		return Answer{Text: err.Error() + ". Nothing was done.", Err: true}
	}
	x, y := k.last.Screen(s.X, s.Y)
	var now []desktop.Window
	if s.Tool == "click" || s.Tool == "scroll" {
		now = hits(ws, scr, x, y)
	} else {
		id, _ := k.Desk.Front(ctx)
		now = typesInto(ws, windowIn(ws, id))
	}
	if scr != k.last.Win || !sameWindows(now, s.On) {
		a := k.picture(ctx, "The screen changed since your last picture: nothing was done. Here is a new one. ")
		a.Err = true
		return a
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	// Right before the input: it would go to the lock screen (D230).
	if err := locked(ctx, k.Desk); err != nil {
		return fail(err)
	}
	if err := k.input(ctx, s, x, y); err != nil {
		return fail(err)
	}
	k.steps++
	return k.settledPicture(ctx)
}

// settledPicture is the screen after a step, once it rests.
func (k *Worker) settledPicture(ctx context.Context) Answer {
	var c scene
	_, err := k.settled(ctx, func() (desktop.Shot, error) {
		var err error
		c, err = k.scene(ctx)
		return c.sh, err
	})
	return k.showScene(ctx, c, err, "Done. ")
}

func windowIn(ws []desktop.Window, id string) desktop.Window {
	if i := slices.IndexFunc(ws, func(w desktop.Window) bool { return w.ID == id }); i >= 0 {
		return ws[i]
	}
	return desktop.Window{}
}

// fromHome brings the window worked in back over the terminal. Any other
// window in front is left there: focusing one closes its menus.
func (k *Worker) fromHome(ctx context.Context) {
	if id, err := k.Desk.Front(ctx); err != nil || id != k.Home || k.Home == "" || k.Win.ID == "" {
		return
	}
	if k.focus(ctx, k.Win.ID) != nil {
		return // closed: the picture tells
	}
	k.waitFront(ctx, k.FrontWait, func(id string) bool { return id == k.Win.ID })
	time.Sleep(k.Settle)
}

func (k *Worker) waitFront(ctx context.Context, most time.Duration, is func(id string) bool) bool {
	for end := time.Now().Add(most); ; {
		if id, err := k.Desk.Front(ctx); err == nil && is(id) {
			return true
		}
		if !time.Now().Before(end) || !sleep(ctx, 100*time.Millisecond) {
			return false
		}
	}
}

// scene is the screen at one moment, as the model may see it: password
// managers black. ws is all that it showed, front the window in front.
type scene struct {
	sh    desktop.Shot
	ws    []desktop.Window
	front string
}

func (k *Worker) scene(ctx context.Context) (scene, error) {
	before, scr, err := k.Desk.Stack(ctx)
	if err != nil {
		return scene{}, err
	}
	sh, err := k.Desk.ShotScreen(ctx, scr)
	if err != nil {
		return scene{}, err
	}
	// Again: one may have opened meanwhile.
	ws, now, err := k.Desk.Stack(ctx)
	if err == nil && now != scr {
		err = errors.New("another screen came to the front: take a screenshot again")
	}
	if err == nil {
		sh.PNG, err = hide(sh, before, ws)
	}
	if err != nil {
		return scene{}, err
	}
	front, _ := k.Desk.Front(ctx)
	return scene{sh, ws, front}, nil
}

func (k *Worker) picture(ctx context.Context, lead string) Answer {
	c, err := k.scene(ctx)
	return k.showScene(ctx, c, err, lead)
}

// showScene gives the model a picture of the screen.
func (k *Worker) showScene(ctx context.Context, c scene, err error, lead string) Answer {
	if err != nil {
		return Answer{Err: lead == "", Text: lead + "No picture of the screen: " + err.Error()}
	}
	k.last, k.stack, k.top = &c.sh, c.ws, c.front
	home := c.front == k.Home && k.Home != ""
	if home {
		k.Win = windowIn(c.ws, k.Win.ID)
	} else {
		k.Win = windowIn(c.ws, c.front)
	}
	if k.Saw != nil {
		k.Saw(ctx, c.sh)
	}
	switch k.front = "no window is in front"; {
	case home:
		k.front = "in front is the terminal i-mux runs in, closed to you: click another window or call open_app"
	case desktop.Private(k.Win):
		k.front = "in front is a password manager, closed to you"
	case k.Win.ID != "":
		k.front = fmt.Sprintf("in front is %q", clean(k.Win.Name(), false))
	}
	return Answer{Text: lead + k.about(), PNG: c.sh.PNG}
}

// hide is the picture with each password manager's window black, where no
// ordinary window covers it in the stack it is in.
func hide(sh desktop.Shot, stacks ...[]desktop.Window) ([]byte, error) {
	if !slices.ContainsFunc(stacks, func(ws []desktop.Window) bool { return slices.ContainsFunc(ws, desktop.Private) }) {
		return sh.PNG, nil
	}
	img, err := png.Decode(bytes.NewReader(sh.PNG))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	out := image.NewRGBA(b)
	draw.Draw(out, b, img, b.Min, draw.Src)
	// Pixels are looked at with the ones around them: scaling mixes them.
	at := func(w desktop.Window, grow int) image.Rectangle {
		px := func(v int) float64 { return float64(v) * sh.Scale }
		return image.Rect(int(px(w.X-sh.Win.X)), int(px(w.Y-sh.Win.Y)), int(px(w.X+w.W-sh.Win.X)+0.999), int(px(w.Y+w.H-sh.Win.Y)+0.999)).Inset(-grow).Add(b.Min)
	}
	for _, ws := range stacks {
		var covers []image.Rectangle
		for _, w := range ws {
			if !desktop.Private(w) {
				if !w.Over {
					covers = append(covers, at(w, -8)) // round corners, a border not drawn
				}
				continue
			}
			r := at(w, 2).Intersect(b)
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					p := image.Pt(x, y)
					if !slices.ContainsFunc(covers, p.In) {
						out.SetRGBA(x, y, color.RGBA{A: 255})
					}
				}
			}
		}
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, out)
	return buf.Bytes(), err
}

// findApp fills the open_app step: the program's open window, or the
// program.
func (k *Worker) findApp(ctx context.Context, s *Step) error {
	name := nameKey(s.What)
	if desktop.Private(desktop.Window{App: name}) {
		return errPrivate
	}
	if k.HomeApp != "" && name == nameKey(k.HomeApp) {
		return errHome
	}
	if w, ok := k.windowOf(ctx, s.What); ok {
		s.On = []desktop.Window{w}
		return nil
	}
	as, err := k.Desk.Apps(ctx)
	if err != nil {
		return err
	}
	a, near := matchApp(as, name)
	if a.ID == "" {
		if len(near) > 0 {
			return fmt.Errorf("which one? There are: %s", strings.Join(near, ", "))
		}
		return fmt.Errorf("no program %q is installed here: ask the user, or look for a website instead", s.What)
	}
	if desktop.Private(desktop.Window{App: a.Name + " " + a.Alt, Prog: a.Name}) {
		return errPrivate
	}
	if k.HomeApp != "" && (nameKey(a.Name) == nameKey(k.HomeApp) || nameKey(a.Alt) == nameKey(k.HomeApp)) {
		return errHome
	}
	s.What, s.App = a.Name, a
	return nil
}

// matchApp is the program called name, or else the only one with the name
// in its own; near are those when there are more.
func matchApp(as []desktop.App, name string) (one desktop.App, near []string) {
	var found []desktop.App
	for _, a := range as {
		n, alt := nameKey(a.Name), nameKey(a.Alt)
		if n == name || alt == name {
			return a, nil
		}
		if strings.Contains(n, name) || strings.Contains(alt, name) {
			found = append(found, a)
			if len(near) < 8 {
				near = append(near, clean(a.Name, false))
			}
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return one, near
}

// windowOf is an open window of the program name: by its program, or, on
// Windows, whose programs go by their file's name, by the name its title
// ends with.
func (k *Worker) windowOf(ctx context.Context, name string) (desktop.Window, bool) {
	all, err := k.Desk.Windows(ctx)
	if err != nil {
		return desktop.Window{}, false
	}
	n := nameKey(name)
	ws := desktop.Choosable(all, k.Home)
	for _, is := range []func(w desktop.Window) bool{
		func(w desktop.Window) bool { return nameKey(w.App) == n || nameKey(w.Prog) == n },
		func(w desktop.Window) bool {
			t := nameKey(w.Title)
			return strings.HasSuffix(t, " - "+n) || t == n && strings.Contains(nameKey(w.App), "applicationframehost")
		},
	} {
		if i := slices.IndexFunc(ws, is); i >= 0 {
			return ws[i], true
		}
	}
	return desktop.Window{}, false
}

// openApp opens the step's program, or brings its window to the front.
func (k *Worker) openApp(ctx context.Context, s Step) Answer {
	before, _ := k.Desk.Front(ctx)
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if len(s.On) > 0 {
		id := s.On[0].ID
		if err := k.focus(ctx, id); err != nil {
			return fail(err)
		}
		if !k.waitFront(ctx, k.FrontWait, func(f string) bool { return f == id }) {
			a := k.picture(ctx, "Its window did not come to the front. ")
			a.Err = true
			return a
		}
	} else {
		err := k.Desk.Launch(ctx, s.App)
		k.acted()
		if err != nil {
			return fail(err)
		}
		asked := ""
		if !k.waitFront(ctx, max(openWait, k.FrontWait), func(f string) bool {
			w, ok := k.windowOf(ctx, s.App.Name)
			if ok && w.ID != f && w.ID != asked { // opened behind the others
				asked = w.ID
				_ = k.focus(ctx, w.ID)
				return false
			}
			return ok && w.ID == f || !ok && f != "" && f != before && f != k.Home
		}) {
			return k.picture(ctx, "It was started, but no window of it is in front yet: take a screenshot again in a moment. ")
		}
	}
	k.steps++
	return k.settledPicture(ctx)
}

// partOf is the window under the middle of a part of the latest picture,
// and the same part of a picture of that window, for a watch.
func (k *Worker) partOf(ctx context.Context, part [4]float64) (desktop.Window, *desktop.Shot, [4]float64, error) {
	scr := k.last.Win
	x, y := float64(scr.X)+part[0]*float64(scr.W), float64(scr.Y)+part[1]*float64(scr.H)
	w, h := part[2]*float64(scr.W), part[3]*float64(scr.H)
	on := hits(k.stack, scr, int(x+w/2), int(y+h/2))
	if len(on) == 0 || on[len(on)-1].Over {
		return desktop.Window{}, nil, part, errors.New("no window is there: give a part of one window")
	}
	if err := k.open(on); err != nil {
		return desktop.Window{}, nil, part, err
	}
	win := on[len(on)-1]
	sh, err := k.Desk.Shot(ctx, win.ID)
	if err != nil {
		return win, nil, part, err
	}
	p := [4]float64{(x - float64(win.X)) / float64(win.W), (y - float64(win.Y)) / float64(win.H), w / float64(win.W), h / float64(win.H)}
	if p[0] < -0.01 || p[1] < -0.01 || p[0]+p[2] > 1.01 || p[1]+p[3] > 1.01 {
		return win, nil, part, errors.New("the part goes over the window's edge: give a part inside one window")
	}
	return win, &sh, p, nil
}
