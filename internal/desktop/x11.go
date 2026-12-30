package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// x11 is an X11 desktop: xdotool, ImageMagick's import, and xwininfo and
// xprop. Values go to them as arguments, after "--" where text could look
// like an option.
type x11 struct{}

// x11Wait is how long a tool may take: it has no limit of its own when the
// X server, or a window manager that holds it, hangs (D242).
var x11Wait = 30 * time.Second

func (d *x11) run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := d.output(ctx, x11Wait, name, args...)
	return strings.TrimSpace(string(out)), err
}

func (d *x11) output(ctx context.Context, most time.Duration, name string, args ...string) ([]byte, error) {
	short, stop := context.WithTimeout(ctx, most)
	defer stop()
	c := exec.CommandContext(short, name, args...)
	c.WaitDelay = time.Second // what it started may keep its output open
	out, err := c.Output()
	if err != nil {
		var ee *exec.ExitError
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case short.Err() != nil:
			return nil, fmt.Errorf("the desktop did not answer (%s)", name)
		case errors.As(err, &ee) && len(ee.Stderr) > 0:
			return nil, errors.New(strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	return out, nil
}

// window reads a window. Where it is comes from xwininfo: xdotool adds the
// window's place in its frame twice, so every click was off by the title bar
// (D242).
func (d *x11) window(ctx context.Context, id string) (Window, error) {
	w, err := d.see(ctx, id)
	return w.Window, err
}

// x11Window is a window, and what else there is to know of it.
type x11Window struct {
	Window
	drawn bool
	// back is a panel, or the desktop behind all: no window to work in.
	back bool
}

func (d *x11) see(ctx context.Context, id string) (x11Window, error) {
	if err := checkID(id); err != nil {
		return x11Window{}, err
	}
	g, err := d.run(ctx, "xwininfo", "-id", id)
	if err != nil {
		return x11Window{}, errors.New("the window is not there any more")
	}
	w := parseInfo(g)
	w.ID = id
	if t, err := d.run(ctx, "xdotool", "getwindowname", id); err == nil {
		w.Title = clean(t)
	}
	// The program goes by its window's class: the process's name is cut
	// after 15 letters ("gnome-control-c"), and its number is another's in a
	// sandbox (Flatpak).
	p, _ := d.run(ctx, "xprop", "-id", id, "-notype", "WM_CLASS", "_NET_WM_WINDOW_TYPE")
	class, kind, _ := strings.Cut(p, "\n")
	w.App = clean(classOf(class))
	w.back = strings.Contains(kind, "_TYPE_DOCK") || strings.Contains(kind, "_TYPE_DESKTOP")
	if pid, err := d.run(ctx, "xdotool", "getwindowpid", id); err == nil {
		if b, err := os.ReadFile("/proc/" + pid + "/comm"); err == nil {
			w.Prog = clean(string(b))
		}
	}
	if w.App == "" {
		w.App, w.Prog = w.Prog, ""
	}
	return w, nil
}

// parseInfo reads xwininfo's place and size of a window, and whether it is
// drawn.
func parseInfo(s string) (w x11Window) {
	for _, l := range strings.Split(s, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), ":")
		v = strings.TrimSpace(v)
		n, _ := strconv.Atoi(v)
		switch k {
		case "Absolute upper-left X":
			w.X = n
		case "Absolute upper-left Y":
			w.Y = n
		case "Width":
			w.W = n
		case "Height":
			w.H = n
		case "Map State":
			w.drawn = v == "IsViewable"
		}
	}
	return w
}

var classRe = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"\s*$`)

// classOf is the program's name in xprop's WM_CLASS: the second of its two,
// "Navigator", "firefox".
func classOf(s string) string {
	if m := classRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func (d *x11) Place(ctx context.Context, id string) (Window, error) { return d.window(ctx, id) }

func (d *x11) Windows(ctx context.Context) ([]Window, error) {
	// The window manager's list has every program's windows and nothing else:
	// not the frames it draws around them.
	s, err := d.run(ctx, "xprop", "-root", "_NET_CLIENT_LIST")
	ids, listed := stacked(s), err == nil && strings.Contains(s, "window id")
	slices.Reverse(ids)
	if !listed { // None found is an error with nothing written.
		s, _ = d.run(ctx, "xdotool", "search", "--onlyvisible", "--name", ".")
		ids = strings.Fields(s)
	}
	var out []Window
	for _, id := range ids {
		w, err := d.see(ctx, id)
		if err != nil || w.Title == "" || w.W < 50 || w.H < 50 || w.back {
			continue
		}
		w.Away = !w.drawn // minimized, or on another desktop
		out = append(out, w.Window)
	}
	return out, nil
}

var hexRe = regexp.MustCompile(`0x[0-9a-fA-F]+`)

// stacked are the windows of xprop's _NET_CLIENT_LIST_STACKING, which goes
// from the bottom to the top, front first.
func stacked(s string) []string {
	var out []string
	for _, h := range hexRe.FindAllString(s, -1) {
		if n, err := strconv.ParseUint(h[2:], 16, 64); err == nil {
			out = append(out, strconv.FormatUint(n, 10))
		}
	}
	slices.Reverse(out)
	return out
}

func (d *x11) Stack(ctx context.Context) ([]Window, Window, error) {
	s, err := d.run(ctx, "xprop", "-root", "_NET_CLIENT_LIST_STACKING")
	if err != nil {
		return nil, Window{}, err
	}
	order := stacked(s)
	if !strings.Contains(s, "window id") {
		// Xfwm tells it once there are two; one is in order.
		s, _ = d.run(ctx, "xprop", "-root", "_NET_CLIENT_LIST")
		if order = stacked(s); len(order) != 1 {
			return nil, Window{}, errors.New("the window manager does not tell the order of the windows")
		}
	}
	g, err := d.run(ctx, "xdotool", "getdisplaygeometry")
	if err != nil {
		return nil, Window{}, err
	}
	scr := Window{ID: "screen"}
	if _, err := fmt.Sscan(g, &scr.W, &scr.H); err != nil {
		return nil, Window{}, err
	}
	vis, _ := d.run(ctx, "xdotool", "search", "--onlyvisible", "--name", ".")
	shown := strings.Fields(vis)
	var over, ws []Window
	for _, id := range shown { // not the window manager's: a menu, a popup
		if slices.Contains(order, id) {
			continue
		}
		if w, err := d.window(ctx, id); err == nil && w.App != "mutter-x11-frames" { // GNOME's frames
			w.Over = true
			over = append(over, w)
		}
	}
	slices.Reverse(over)
	for _, id := range order {
		if w, err := d.see(ctx, id); err == nil && w.drawn {
			ws = append(ws, w.Window)
		}
	}
	return append(over, ws...), scr, nil
}

func (d *x11) ShotScreen(ctx context.Context, w Window) (Shot, error) {
	b, err := d.output(ctx, x11Wait, "import", "-silent", "-window", "root", "-resize", strconv.Itoa(MaxScreen)+"x>", "png:-")
	if err != nil {
		return Shot{}, errors.New("no picture of the screen (ImageMagick's import)")
	}
	return shotOf(b, w)
}

// Apps are the .desktop files, the user's before the system's.
func (d *x11) Apps(context.Context) ([]App, error) {
	home := os.Getenv("XDG_DATA_HOME")
	if h, err := os.UserHomeDir(); err == nil && home == "" {
		home = filepath.Join(h, ".local/share")
	}
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	lang, _, _ := strings.Cut(os.Getenv("LANG"), "_")
	seen := map[string]bool{}
	var out []App
	for _, dir := range append([]string{home, filepath.Join(home, "flatpak/exports/share")}, append(strings.Split(dirs, ":"), "/var/lib/flatpak/exports/share", "/var/lib/snapd/desktop")...) {
		if !filepath.IsAbs(dir) {
			continue
		}
		fs, _ := filepath.Glob(filepath.Join(dir, "applications", "*.desktop"))
		for _, f := range fs {
			if seen[filepath.Base(f)] {
				continue
			}
			seen[filepath.Base(f)] = true
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if a, ok := parseDesktop(string(b), lang); ok {
				a.ID = f
				out = append(out, a)
			}
		}
	}
	return out, nil
}

// parseDesktop reads a .desktop file; ok is false for one that is not in a
// menu, or that runs in a terminal.
func parseDesktop(s, lang string) (a App, ok bool) {
	in := false
	ok = true
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = l == "[Desktop Entry]"
			continue
		}
		k, v, eq := strings.Cut(l, "=")
		if !in || !eq {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "Name":
			a.Name = clean(v)
		case "Name[" + lang + "]":
			a.Alt = clean(v)
		case "Type":
			ok = ok && v == "Application"
		case "NoDisplay", "Hidden", "Terminal":
			ok = ok && v != "true"
		}
	}
	return a, ok && a.Name != ""
}

func (d *x11) Launch(ctx context.Context, a App) error {
	if !filepath.IsAbs(a.ID) {
		return errors.New("not a .desktop file")
	}
	// Run, not Output: the program keeps what it is given open.
	start := func(name, arg string) error {
		short, stop := context.WithTimeout(ctx, x11Wait)
		defer stop()
		c := exec.CommandContext(short, name, arg)
		if name == "gio" {
			c.Args = []string{name, "launch", arg}
		}
		c.Env = outside(os.Environ())
		return c.Run()
	}
	if _, err := exec.LookPath("gio"); err == nil && start("gio", a.ID) == nil {
		return nil
	}
	if _, err := exec.LookPath("gtk-launch"); err != nil {
		return &MissingError{Tool: "gio or gtk-launch", Hint: "install one to open programs (e.g. sudo apt install libglib2.0-bin libgtk-3-bin)"}
	}
	return start("gtk-launch", strings.TrimSuffix(filepath.Base(a.ID), ".desktop"))
}

// outside is an environment without what tells a program that it runs in a
// pane of i-mux's, or in Claude Code: a terminal opened with it does not.
func outside(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return k == "TMUX" || k == "TMUX_PANE" || strings.HasPrefix(k, "IMUX_") || k == "CLAUDECODE" || strings.HasPrefix(k, "CLAUDE_CODE_")
	})
}

func (d *x11) Shot(ctx context.Context, id string) (Shot, error) {
	w, err := d.window(ctx, id)
	if err != nil {
		return Shot{}, err
	}
	// import leaves out what is off the screen: what it gives is put where it
	// is in the window (D242).
	g, err := d.run(ctx, "xdotool", "getdisplaygeometry")
	if err != nil {
		return Shot{}, err
	}
	var scr Window
	if _, err := fmt.Sscan(g, &scr.W, &scr.H); err != nil {
		return Shot{}, err
	}
	part := image.Rect(w.X, w.Y, w.X+w.W, w.Y+w.H).Intersect(image.Rect(0, 0, scr.W, scr.H))
	if part.Empty() {
		return Shot{}, errors.New("the window is outside the screen")
	}
	b, err := d.output(ctx, x11Wait, "import", "-silent", "-window", id, "-resize", strconv.Itoa(max(1, MaxWidth*part.Dx()/w.W))+"x>", "png:-")
	if err != nil {
		return Shot{}, errors.New("no picture of the window (ImageMagick's import)")
	}
	if part.Dx() < w.W || part.Dy() < w.H {
		if b, err = placed(b, w, part); err != nil {
			return Shot{}, err
		}
	}
	return shotOf(b, w)
}

// placed is a picture of all of w from b, one of its part, black elsewhere.
func placed(b []byte, w Window, part image.Rectangle) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("the window's picture: %w", err)
	}
	if img.Bounds().Dx() >= w.W && img.Bounds().Dy() >= w.H { // it had all
		return b, nil
	}
	sc := float64(img.Bounds().Dx()) / float64(part.Dx())
	out := image.NewRGBA(image.Rect(0, 0, int(float64(w.W)*sc), int(float64(w.H)*sc)))
	draw.Draw(out, out.Rect, image.Black, image.Point{}, draw.Src)
	at := image.Pt(int(float64(part.Min.X-w.X)*sc), int(float64(part.Min.Y-w.Y)*sc))
	draw.Draw(out, img.Bounds().Sub(img.Bounds().Min).Add(at), img, img.Bounds().Min, draw.Src)
	var buf bytes.Buffer
	err = png.Encode(&buf, out)
	return buf.Bytes(), err
}

func (d *x11) Focus(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	// Not --sync, which waits without end for a window that does not come: its
	// own question may take the front in its place. The caller looks.
	_, err := d.run(ctx, "xdotool", "windowactivate", id)
	return err
}

func (d *x11) Front(ctx context.Context) (string, error) {
	return d.run(ctx, "xdotool", "getactivewindow")
}

func (d *x11) Click(ctx context.Context, x, y int, right, double bool) error {
	a := []string{"mousemove", strconv.Itoa(x), strconv.Itoa(y), "click"}
	if double {
		a = append(a, "--repeat", "2")
	}
	btn := "1"
	if right {
		btn = "3"
	}
	_, err := d.run(ctx, "xdotool", append(a, btn)...)
	return err
}

// letterWait is how long a program gets to learn of keys lent to letters.
const letterWait = 200 * time.Millisecond

// Type types text. xdotool drops a line's end, so Enter is pressed there.
// And a letter the keyboard has no key for it lends one for a moment only: a
// program that looks it up later gets another letter, or none (D242). Those
// get keys of their own first, all of a line's at once.
func (d *x11) Type(ctx context.Context, text string) error {
	if _, err := exec.LookPath("xmodmap"); err != nil && strings.IndexFunc(text, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0 {
		return &MissingError{Tool: "xmodmap", Hint: "letters like ş or é cannot be typed without it (e.g. sudo apt install x11-xserver-utils)"}
	}
	// Caps Lock would turn the text's case around.
	if s, err := d.run(ctx, "xset", "q"); err == nil && capsRe.MatchString(s) {
		if _, err := d.run(ctx, "xdotool", "key", "Caps_Lock"); err != nil {
			return err
		}
		defer func() { _, _ = d.run(context.WithoutCancel(ctx), "xdotool", "key", "Caps_Lock") }()
	}
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			if _, err := d.run(ctx, "xdotool", "key", "Return"); err != nil {
				return err
			}
		}
		if err := d.typeLine(ctx, line); err != nil {
			return err
		}
	}
	return nil
}

var capsRe = regexp.MustCompile(`Caps Lock:\s+on`)

func (d *x11) typeLine(ctx context.Context, line string) error {
	if strings.IndexFunc(line, func(r rune) bool { return r >= utf8.RuneSelf }) < 0 {
		return d.typeASCII(ctx, line)
	}
	m, err := d.run(ctx, "xmodmap", "-pke")
	if err != nil {
		return err
	}
	spare := unused(m)
	if len(spare) == 0 {
		return errors.New("no key is free to type letters the keyboard does not have")
	}
	for _, part := range fitting(line, len(spare)) {
		if err := d.typeLent(ctx, part, spare); err != nil {
			return err
		}
	}
	return nil
}

// typeTime is how long typing s may take, at 12 ms a letter.
func typeTime(s string) time.Duration {
	return x11Wait + time.Duration(len(s))*50*time.Millisecond
}

func (d *x11) typeASCII(ctx context.Context, s string) error {
	if s == "" {
		return nil
	}
	_, err := d.output(ctx, typeTime(s), "xdotool", "type", "--delay", "12", "--", s)
	return err
}

// typeLent types s with a key of spare for each letter in it that is not
// ASCII, and takes the keys back after.
func (d *x11) typeLent(ctx context.Context, s string, spare []string) error {
	keys := map[rune]string{}
	var set, unset []string
	for _, r := range s {
		if r < utf8.RuneSelf || keys[r] != "" {
			continue
		}
		k := spare[len(keys)]
		keys[r] = k
		// Twice: with and without Shift, or a capital alone would be a small one.
		set = append(set, "-e", fmt.Sprintf("keycode %s = U%04X U%04X", k, r, r))
		unset = append(unset, "-e", "keycode "+k+" =")
	}
	if len(keys) > 0 {
		defer func() {
			time.Sleep(letterWait) // the last letters are still being looked up
			_, _ = d.run(context.WithoutCancel(ctx), "xmodmap", unset...)
		}()
		if _, err := d.run(ctx, "xmodmap", set...); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(letterWait):
		}
	}
	for _, part := range runs(s) {
		if part[0] < utf8.RuneSelf {
			if err := d.typeASCII(ctx, part); err != nil {
				return err
			}
			continue
		}
		a := []string{"key", "--delay", "12"}
		for _, r := range part {
			a = append(a, keys[r])
		}
		if _, err := d.output(ctx, typeTime(part), "xdotool", a...); err != nil {
			return err
		}
	}
	return nil
}

// fitting are the parts of s with at most n different letters that are not
// ASCII in each.
func fitting(s string, n int) []string {
	var out []string
	odd := map[rune]bool{}
	from := 0
	for i, r := range s {
		if r < utf8.RuneSelf || odd[r] {
			continue
		}
		if len(odd) == n {
			out = append(out, s[from:i])
			from, odd = i, map[rune]bool{}
		}
		odd[r] = true
	}
	return append(out, s[from:])
}

// unused are the keys of xmodmap -pke that have no letter.
func unused(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), "keycode"), "=")
		if k = strings.TrimSpace(k); ok && strings.TrimSpace(v) == "" && len(k) > 1 { // xdotool reads "9" as the digit
			out = append(out, k)
		}
	}
	return out
}

// runs are the parts of s in ASCII and those that are not, in turn.
func runs(s string) []string {
	var out []string
	from := 0
	for i, r := range s {
		if i > 0 && (r >= utf8.RuneSelf) != (s[from] >= utf8.RuneSelf) {
			out = append(out, s[from:i])
			from = i
		}
	}
	if from < len(s) {
		out = append(out, s[from:])
	}
	return out
}

// x11Key is xdotool's name of a combination.
func x11Key(c Combo) string {
	k := map[string]string{
		"enter": "Return", "tab": "Tab", "escape": "Escape", "backspace": "BackSpace", "delete": "Delete",
		"up": "Up", "down": "Down", "left": "Left", "right": "Right", "home": "Home", "end": "End",
		"pageup": "Prior", "pagedown": "Next", "space": "space",
	}[c.Key]
	if k == "" {
		k = c.Key
		if strings.HasPrefix(k, "f") && len(k) > 1 {
			k = "F" + k[1:]
		}
	}
	var parts []string
	for _, m := range c.Mods {
		parts = append(parts, map[string]string{"ctrl": "ctrl", "shift": "shift", "alt": "alt", "cmd": "ctrl"}[m])
	}
	return strings.Join(append(parts, k), "+")
}

// x11Outside reports a combination that Linux's desktops keep to themselves:
// Alt+F1 and Alt+F2 (menu, "run a command"), and Ctrl+Alt with any key (a
// terminal, the lock, another console, the end of the session).
func x11Outside(c Combo) bool {
	has := func(m string) bool { return slices.Contains(c.Mods, m) }
	return has("alt") && (c.Key == "f1" || c.Key == "f2" || has("ctrl") || has("cmd"))
}

func (d *x11) Key(ctx context.Context, c Combo) error {
	if err := c.check(); err != nil {
		return err
	}
	if x11Outside(c) {
		return fmt.Errorf("%s is not allowed: it reaches outside the window", c)
	}
	_, err := d.run(ctx, "xdotool", "key", "--", x11Key(c))
	return err
}

func (d *x11) Scroll(ctx context.Context, x, y, n int) error {
	btn := "5"
	if n < 0 {
		btn, n = "4", -n
	}
	_, err := d.run(ctx, "xdotool", "mousemove", strconv.Itoa(x), strconv.Itoa(y), "click", "--repeat", strconv.Itoa(max(n, 1)), btn)
	return err
}

// Idle asks xprintidle, which not every system has.
func (d *x11) Idle(ctx context.Context) (time.Duration, error) {
	s, err := d.run(ctx, "xprintidle")
	if err != nil {
		return 0, err
	}
	return idleOf(s, time.Millisecond)
}

// lockers lock the screen as long as they run, and tell systemd nothing.
var lockers = []string{"i3lock", "slock", "xsecurelock", "xtrlock"}

// Locked asks systemd's session, where there is one: the user's on the
// screen, which need not be the one this program was started from.
func (d *x11) Locked(ctx context.Context) (bool, error) {
	ps, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, p := range ps {
		if b, err := os.ReadFile(p); err == nil && slices.Contains(lockers, strings.TrimSpace(string(b))) {
			if l, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "cmdline")); len(l) > 0 { // else it has ended
				return true, nil
			}
		}
	}
	id, err := d.run(ctx, "loginctl", "show-user", strconv.Itoa(os.Getuid()), "--property=Display", "--value")
	if err != nil || id == "" {
		id = os.Getenv("XDG_SESSION_ID")
	}
	if id == "" {
		return false, errors.New("the session is not known")
	}
	s, err := d.run(ctx, "loginctl", "show-session", id, "--property=LockedHint", "--value")
	return s == "yes", err
}

func (d *x11) Close() error { return nil }
