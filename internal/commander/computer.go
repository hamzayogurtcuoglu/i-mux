package commander

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// The computer (D221, D224): one window, which the user picks in a box of
// i-mux's; pictures of it and input into it, nothing else on the desktop.
// Or everything on the screen (D231): whole.go.

// MaxSteps is how many steps are done before i-mux asks the user whether to
// go on.
const MaxSteps = 50

// MaxType is the longest text one type step types.
const MaxType = 2000

// pickPage is how many windows the box lists at once: a longer one does
// not open on a small terminal.
const pickPage = 11 // and Everything

// errLocked is what the Commander is told while the screen is locked (D230).
var errLocked = errors.New("The computer's screen is locked: no window can be seen or worked in until the user unlocks it. Nothing was done. Tell them just that: unlock the computer, then ask again; no window has to be closed, moved or picked again. Your tools for the agents still work") //nolint:staticcheck // said to the model as it is

// locked is errLocked when the desktop's screen is; a system that cannot
// tell is taken for unlocked.
func locked(ctx context.Context, d desktop.Desktop) error {
	if is, err := d.Locked(ctx); err == nil && is {
		return errLocked
	}
	return nil
}

// computer runs a computer tool.
func (s *Server) computer(ctx context.Context, name string, args map[string]any) Answer {
	switch {
	case name == "choose_window":
		why, _ := args["why"].(string)
		return s.choose(ctx, clean(why, false))
	case name == "stop_watching":
		return s.endWatch()
	case name == "watch_window":
		mode := s.User.Mode(ctx)
		if mode == ModeAsk {
			if err := s.approveCall(ctx, i18n.T("commander.do_watch")); err != nil {
				return fail(err)
			}
		}
		return s.watch(ctx, args)
	case name == "do_steps":
		return s.doSteps(ctx, args)
	case name != "screenshot":
		// The mode is told for each acting call: read it even when the
		// call is refused.
		mode := s.User.Mode(ctx)
		if s.work == nil {
			break
		}
		st, err := s.work.Check(name, args)
		if err != nil {
			return fail(err)
		}
		hands := s.handsTold(ctx)
		s.work.Keep = s.keepsFront(mode, hands)
		return s.step(ctx, st, mode, hands)
	}
	if s.work == nil {
		return fail(errNoWindow)
	}
	return s.work.Do(ctx, Step{Tool: name})
}

var errNoWindow = errors.New("no window yet: call choose_window first, the user picks it")

// step has a checked step approved and does it; hands says that the system
// tells whether the user's rest.
func (s *Server) step(ctx context.Context, st Step, mode Mode, hands bool) Answer {
	if err := locked(ctx, s.work.Desk); err != nil { // not asked for nothing
		return fail(err)
	}
	if st.Tool == "open_app" {
		if err := s.work.findApp(ctx, &st); err != nil {
			return fail(err)
		}
	}
	if err := s.approve(ctx, st, mode, hands); err != nil {
		return fail(err)
	}
	if err := s.waitHands(ctx); err != nil {
		return fail(err)
	}
	return s.work.Do(ctx, st)
}

// touched notes an input that is not the user's hands at work: a step's, or
// their yes to one.
func (s *Server) touched() { now := time.Now(); s.acted.Store(&now) }

// approve asks the user what i-mux itself asks about a step. One it does
// not ask about, and nobody was asked about, waits Pause, so that they can
// stop it: always when it sends a message, else only where their hands do
// not stop it (D240).
func (s *Server) approve(ctx context.Context, st Step, mode Mode, hands bool) error {
	why := ""
	switch {
	case slices.ContainsFunc(st.On, Commands):
		why = i18n.T("commander.why_commands")
	case st.Tool == "type" && slices.ContainsFunc(st.On, starts):
		why = i18n.T("commander.why_starts")
	case st.Final(), (mode == ModeUnknown || mode == ModeAsked) && st.Message():
		why = i18n.T("commander.why_final")
	case mode != ModeAsk && s.work.steps >= MaxSteps:
		why = i18n.T("commander.why_steps", s.work.steps)
	}
	what := s.work.where(st) + "\n" + describeStep(st)
	if why != "" || mode == ModeAsk {
		if s.work.Keep && !s.User.Away() { // i-mux asks in the terminal
			s.work.home(ctx)
		}
		var err error
		if why != "" {
			err = s.confirm(ctx, what, why)
		} else {
			err = s.approveCall(ctx, what)
		}
		if err != nil {
			return err
		}
		if !s.User.Away() { // a yes on the phone says nothing of who is at the computer
			s.touched()
		}
		s.work.steps = 0
		return nil
	}
	if mode == ModeAsked || s.work.Keep && hands && !st.Message() {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(s.Pause):
		return nil
	}
}

// choose has the user pick the window to work in.
func (s *Server) choose(ctx context.Context, why string) Answer {
	if s.desk == nil {
		life := s.ctx // the desktop outlives this call
		if life == nil {
			life = context.Background()
		}
		d, err := s.Open(life)
		if err != nil {
			return fail(err)
		}
		s.desk = d
	}
	if err := locked(ctx, s.desk); err != nil {
		return fail(err)
	}
	all, err := s.desk.Windows(ctx)
	if err != nil {
		return fail(err)
	}
	// The terminal i-mux runs in is left out when it is seen to be in front.
	home := ""
	if id, err := s.desk.Front(ctx); err == nil {
		for _, w := range all {
			if w.ID == id && Commands(w) {
				home = id
			}
		}
	}
	wins := desktop.Choosable(all, home)
	const everything = -2
	pick := -1
	for from := 0; pick == -1; {
		page := wins[from:min(from+pickPage, len(wins))]
		q := Question{
			Title: "🖥️ " + i18n.T("commander.pick_title"), Text: wrap(why, 64, 3), No: i18n.T("commander.pick_none"),
			Choices: []string{"🖥️ " + i18n.T("commander.everything")},
		}
		for _, w := range page {
			name := []rune(clean(w.Name(), false))
			if len(name) > 60 {
				name = append(name[:59], '…')
			}
			if w.Away {
				name = append(name, []rune(" · "+i18n.T("commander.away"))...)
			}
			q.Choices = append(q.Choices, string(name))
		}
		if len(wins) > pickPage {
			q.Choices = append(q.Choices, i18n.T("commander.pick_more"))
		}
		n, err := s.User.Ask(ctx, q)
		switch {
		case err != nil:
			return fail(err)
		case ctx.Err() != nil:
			return fail(ctx.Err())
		case n < 0:
			return Answer{Text: "The user picked no window. Ask them what they want instead.", Err: true}
		case n == 0:
			pick = everything
		case n <= len(page):
			pick = from + n - 1
		default:
			if from += pickPage; from >= len(wins) {
				from = 0
			}
		}
	}
	if pick == everything {
		return s.chooseAll(ctx, all)
	}
	w := wins[pick]
	// They picked it in the terminal, which is the window in front now, and
	// comes back when they are asked there. From the phone (D229) any program may
	// be in front, the one picked too, but no terminal.
	home, _ = s.desk.Front(ctx)
	if home == w.ID && (!s.User.Away() || Commands(w)) {
		return Answer{Text: "That window is the terminal i-mux runs in: you cannot work in it.", Err: true}
	}
	s.work = &Worker{Desk: s.desk, Win: w, Home: home, Settle: s.Settle, FrontWait: s.FrontWait, Saw: s.saw, Acted: s.touched}
	over := ""
	if k := s.eye.Load(); k != nil && k.win.ID != w.ID {
		s.unwatch()
		over = fmt.Sprintf(" %s is not watched any more.", k.name)
	}
	return Answer{Text: fmt.Sprintf("The user picked the window %q. Take a screenshot of it.%s", clean(w.Name(), false), over)}
}

// close lets the desktop go.
func (s *Server) close() {
	s.unwatch()
	if s.desk != nil {
		_ = s.desk.Close()
		s.desk, s.work = nil, nil
	}
}

// describeStep is a step as the user approves it.
func describeStep(s Step) string {
	switch s.Tool {
	case "open_app":
		return "🚀 " + i18n.T("commander.step_open", s.What)
	case "click":
		k := "commander.step_click"
		switch {
		case s.Right:
			k = "commander.step_right_click"
		case s.Double:
			k = "commander.step_double_click"
		}
		return "🖱️ " + i18n.T(k, s.What, s.X, s.Y)
	case "type":
		return "⌨ " + i18n.T("commander.step_type", s.Text, s.What)
	case "key":
		return "⌨ " + i18n.T("commander.step_key", s.Combo.String(), s.What)
	case "scroll":
		k, n := "commander.step_scroll_down", s.N
		if n < 0 {
			k, n = "commander.step_scroll_up", -n
		}
		return "🖱️ " + i18n.T(k, s.What, n)
	}
	return s.Tool
}

// Step is a computer tool's call, checked.
type Step struct {
	Tool   string
	What   string
	X, Y   int // in the latest picture
	Right  bool
	Double bool
	Text   string
	Combo  desktop.Combo
	N      int // scroll: notches, down when positive
	// On are the windows the step goes to: the one chosen, or those it
	// hits on the whole screen (D231).
	On     []desktop.Window
	App    desktop.App // open_app: the program, unless it has a window, On
	Effect string      // what it does, as the model says: EffectNone, EffectMessage, else it cannot be undone
}

// A step's effect, as the model says it (D226); a call that does not say is
// EffectFinal.
const (
	EffectNone    = "none"
	EffectMessage = "message"
	EffectFinal   = "final"
)

// Final reports a step that cannot be undone, as the model or its words say.
func (s Step) Final() bool {
	return s.Tool != "scroll" && (s.Effect != EffectNone && s.Effect != EffectMessage || Final(s.What+" "+s.Combo.String()) ||
		s.Combo.Key == "backspace" && len(s.Combo.Mods) > 0) // macOS' "move to trash"
}

// Message reports a step that sends a message, as the model or its words
// say.
func (s Step) Message() bool {
	return s.Tool != "scroll" && (s.Effect == EffectMessage || Message(s.What))
}

// Look reports a step that only looks (runs without asking).
func (s Step) Look() bool { return s.Tool == "screenshot" }

// Worker does computer steps in the chosen window.
type Worker struct {
	Desk  desktop.Desktop
	Win   desktop.Window
	Home  string // the terminal's window, brought back after a step unless Keep; "" none
	last  *desktop.Shot
	steps int
	// Settle is how long the window gets to react before its picture, when
	// it does not show sooner that it did (settled).
	Settle time.Duration
	// FrontWait is how long the window gets to come to the front: another
	// desktop slides in first (D223).
	FrontWait time.Duration
	// Saw is told each picture the model gets; nil for nobody.
	Saw func(context.Context, desktop.Shot)
	// Acted is called after each input; nil for nobody.
	Acted func()

	// Whole is everything on the screen, not one window (D231): Win is then
	// the one in front in the latest picture, "" none, stack all that it
	// showed. HomeApp is the terminal's program.
	Whole bool
	// Keep leaves the window in front after a step (D232).
	Keep    bool
	HomeApp string
	stack   []desktop.Window
	front   string // what is in front in the latest picture, for the model
	top     string // the window in front after the latest step
}

// Check reads a call: the step, or why it is refused.
func (k *Worker) Check(tool string, args map[string]any) (Step, error) {
	s, err := k.read(tool, args)
	if err == nil {
		err = k.aim(&s)
	}
	return s, err
}

// read is the call as it is written, whatever is on the screen.
func (k *Worker) read(tool string, args map[string]any) (Step, error) {
	str := func(n string) string { v, _ := args[n].(string); return strings.TrimSpace(v) }
	num := func(n string) (int, bool) { v, ok := args[n].(float64); return int(v), ok }
	s := Step{Tool: tool, What: clean(str("what"), false), Effect: str("effect"), On: []desktop.Window{k.Win}}
	if tool == "open_app" {
		s.What, s.Effect, s.On = clean(str("name"), false), EffectNone, nil
		if !k.Whole {
			return s, errors.New("the user picked one window only: to open a program, call choose_window and ask them to pick Everything")
		}
		if s.What == "" || len([]rune(s.What)) > 100 {
			return s, errors.New("name the program")
		}
		return s, nil
	}
	if s.Look() {
		return s, nil
	}
	if len([]rune(s.What)) > 200 {
		s.What = string([]rune(s.What)[:200]) + "…"
	}
	if s.What == "" {
		return s, errors.New("say what you act on (what), for the user to approve")
	}
	if s.pointed() {
		x, okx := num("x")
		y, oky := num("y")
		if !okx || !oky || x < 0 || y < 0 {
			return s, errors.New("give the point in the latest picture (x, y)")
		}
		s.X, s.Y = x, y
	}
	switch tool {
	case "click":
		s.Right, s.Double = str("button") == "right", args["double"] == true
		return s, nil
	case "scroll":
		n, ok := num("amount")
		if !ok {
			n = 3
		}
		if n < 1 || n > 10 {
			return s, errors.New("amount is 1 to 10")
		}
		switch str("direction") {
		case "down":
			s.N = n
		case "up":
			s.N = -n
		default:
			return s, errors.New("direction is up or down")
		}
		return s, nil
	case "type":
		v, _ := args["text"].(string)
		s.Text = strings.ReplaceAll(clean(v, true), "\t", " ")
		if s.Text == "" {
			return s, errors.New("the text is empty")
		}
		if strings.HasSuffix(strings.TrimRight(v, " \t\r"), "\n") {
			s.Text += "\n" // clean trims it: the Enter that sends the text
		}
		if len([]rune(s.Text)) > MaxType {
			return s, fmt.Errorf("the text is too long (at most %d characters)", MaxType)
		}
		return s, nil
	case "key":
		c, err := desktop.ParseKey(str("key"))
		s.Combo = c
		return s, err
	}
	return s, errors.New("no tool " + tool)
}

// pointed reports a step at a point of the picture.
func (s Step) pointed() bool { return s.Tool == "click" || s.Tool == "scroll" }

// aim finds in the latest picture what the step goes to, or says why it may
// not.
func (k *Worker) aim(s *Step) error {
	switch {
	case s.pointed():
		if k.last == nil {
			return errors.New("take a screenshot first")
		}
		if pw, ph := size(*k.last); s.X >= pw || s.Y >= ph {
			return fmt.Errorf("the point must be inside the latest picture (0-%d, 0-%d)", pw-1, ph-1)
		}
		if k.Whole {
			x, y := k.last.Screen(s.X, s.Y)
			s.On = hits(k.stack, k.last.Win, x, y)
			return k.open(s.On)
		}
	case k.Whole && (s.Tool == "type" || s.Tool == "key"):
		if k.last == nil {
			return errors.New("take a screenshot first")
		}
		if k.Win.ID == "" {
			return errors.New("no window of the user's is in front to type into: click one, or open_app, first")
		}
		s.On = typesInto(k.stack, k.Win)
		return k.open(s.On)
	}
	return nil
}

// size is a picture's, in its pixels.
func size(sh desktop.Shot) (w, h int) {
	return int(float64(sh.Win.W) * sh.Scale), int(float64(sh.Win.H) * sh.Scale)
}

// Do does a checked step: a picture at once; an action (approved) in the
// chosen window only, then a new picture and, unless Keep, the terminal back
// in front.
func (k *Worker) Do(ctx context.Context, s Step) Answer {
	if err := locked(ctx, k.Desk); err != nil {
		return fail(err)
	}
	if k.Whole {
		return k.doWhole(ctx, s)
	}
	if s.Look() {
		if a := k.shot(ctx, ""); !a.Err {
			return a
		}
		// No picture where the window is (another desktop): with it in front.
	}
	if !k.Keep {
		defer k.home(context.WithoutCancel(ctx)) // a step stopped half way too
	}
	if err := k.toFront(ctx); err != nil {
		return fail(err)
	}
	if s.Look() {
		time.Sleep(k.Settle)
		return k.shot(ctx, "")
	}
	var x, y int
	if s.pointed() {
		now, err := k.Desk.Place(ctx, k.Win.ID)
		if err != nil {
			return Answer{Text: err.Error() + ". Nothing was done.", Err: true}
		}
		if moved(now, k.last.Win) {
			a := k.shot(ctx, "The window moved or changed size since your last picture: nothing was done. Here is a new one. ")
			a.Err = true
			return a
		}
		x, y = k.last.Screen(s.X, s.Y)
		if !k.last.Win.Inside(x, y) {
			return Answer{Text: "The point is outside the window: nothing was done.", Err: true}
		}
		if err := k.covered(ctx, x, y); err != nil {
			return fail(err)
		}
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
	sh, err := k.settled(ctx, func() (desktop.Shot, error) { return k.Desk.Shot(ctx, k.Win.ID) })
	k.top, _ = k.Desk.Front(ctx)
	return k.show(ctx, sh, err, "Done. ")
}

// moved reports whether a window is not where, or as large as, it was.
func moved(a, b desktop.Window) bool { return a.X != b.X || a.Y != b.Y || a.W != b.W || a.H != b.H }

// covered says why a step at the screen's point (x, y) would not go to the
// chosen window (D241): another lies over it there, which its picture does
// not show. What is above all windows and may be see-through, or is small and
// has no title, a menu or a bubble, is passed over, but never a terminal. A
// system that does not tell what lies on top (X11 without xprop) refuses
// nothing.
func (k *Worker) covered(ctx context.Context, x, y int) error {
	ws, scr, err := k.Desk.Stack(ctx)
	if err != nil || windowIn(ws, k.Win.ID).ID == "" {
		return nil //nolint:nilerr // see above
	}
	for _, w := range ws {
		own := w.App == k.Win.App
		switch {
		case !w.Inside(x, y):
		case w.ID == k.Win.ID:
			return nil
		case w.ID == k.Home, desktop.Private(w), Commands(w) && !own:
			return coveredBy(w)
		case w.Over, w.Title == "" && w.H <= desktop.Bar, w.W >= scr.W && w.H >= scr.H:
		case own:
			return errors.New("A list or another window of its own lies over that point, which your picture does not show: nothing was done. Use the keys; escape closes a list") //nolint:staticcheck // said to the model as it is
		default:
			return coveredBy(w)
		}
	}
	return nil
}

func coveredBy(w desktop.Window) error {
	return fmt.Errorf("Another window, %q, lies over that point: nothing was done. Act elsewhere in the chosen window, or by keys, or ask the user to move the other one", clean(w.Name(), false)) //nolint:staticcheck // said to the model as it is
}

// input does the step's click or keys, at the screen's point (x, y).
func (k *Worker) input(ctx context.Context, s Step, x, y int) error {
	defer k.acted()
	switch s.Tool {
	case "click":
		return k.Desk.Click(ctx, x, y, s.Right, s.Double)
	case "scroll":
		return k.Desk.Scroll(ctx, x, y, s.N)
	case "type":
		return k.Desk.Type(ctx, s.Text)
	case "key":
		return k.Desk.Key(ctx, s.Combo)
	}
	return errors.New("no tool " + s.Tool)
}

// toFront brings the chosen window to the front, or says why nothing was done.
func (k *Worker) toFront(ctx context.Context) error {
	if id, err := k.Desk.Front(ctx); err == nil && id == k.Win.ID {
		return nil // focusing it again closes its menus
	}
	if err := k.focus(ctx, k.Win.ID); err != nil {
		return fmt.Errorf("The window could not be brought to the front: %w. Nothing was done.", err) //nolint:staticcheck // said to Claude as it is
	}
	time.Sleep(k.Settle / 2)
	for end := time.Now().Add(k.FrontWait); ; time.Sleep(100 * time.Millisecond) {
		if id, err := k.Desk.Front(ctx); err == nil && id == k.Win.ID {
			return nil
		}
		if ctx.Err() != nil || !time.Now().Before(end) {
			return errors.New("Another window stayed in front of the chosen one: nothing was done.") //nolint:staticcheck // said to Claude as it is
		}
	}
}

func (k *Worker) acted() {
	if k.Acted != nil {
		k.Acted()
	}
}

// focus brings a window to the front, which on Windows takes an input.
func (k *Worker) focus(ctx context.Context, id string) error {
	defer k.acted()
	return k.Desk.Focus(ctx, id)
}

func (k *Worker) shot(ctx context.Context, lead string) Answer {
	sh, err := k.Desk.Shot(ctx, k.Win.ID)
	return k.show(ctx, sh, err, lead)
}

// show gives the model a picture of the window.
func (k *Worker) show(ctx context.Context, sh desktop.Shot, err error, lead string) Answer {
	if err != nil {
		return Answer{Err: lead == "", Text: lead + "No picture of the window: " + err.Error()}
	}
	k.last = &sh
	if k.Saw != nil {
		k.Saw(ctx, sh)
	}
	return Answer{Text: lead + k.about(), PNG: sh.PNG}
}

// about is the latest picture in words.
func (k *Worker) about() string {
	w, h := size(*k.last)
	if k.Whole {
		return fmt.Sprintf("The screen, a picture %dx%d pixels: give points in it; %s.", w, h, k.front)
	}
	return fmt.Sprintf("The window %q, a picture %dx%d pixels: give points in it.", k.Win.Name(), w, h)
}

func (k *Worker) home(ctx context.Context) {
	if k.Home != "" && k.Home != "0" && k.Home != k.Win.ID {
		_ = k.focus(ctx, k.Home)
	}
}
