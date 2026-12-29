package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// x11 is an X11 desktop: xdotool and ImageMagick's import. Values go to
// them as arguments, after "--" where text could look like an option.
type x11 struct{}

func (d *x11) run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", errors.New(strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (d *x11) window(ctx context.Context, id string) (Window, error) {
	if err := checkID(id); err != nil {
		return Window{}, err
	}
	g, err := d.run(ctx, "xdotool", "getwindowgeometry", "--shell", id)
	if err != nil {
		return Window{}, errors.New("the window is not there any more")
	}
	w := Window{ID: id}
	for _, l := range strings.Split(g, "\n") {
		k, v, _ := strings.Cut(l, "=")
		n, _ := strconv.Atoi(v)
		switch k {
		case "X":
			w.X = n
		case "Y":
			w.Y = n
		case "WIDTH":
			w.W = n
		case "HEIGHT":
			w.H = n
		}
	}
	if t, err := d.run(ctx, "xdotool", "getwindowname", id); err == nil {
		w.Title = clean(t)
	}
	if pid, err := d.run(ctx, "xdotool", "getwindowpid", id); err == nil {
		if b, err := os.ReadFile("/proc/" + pid + "/comm"); err == nil {
			w.App = clean(string(b))
		}
	}
	return w, nil
}

func (d *x11) Place(ctx context.Context, id string) (Window, error) { return d.window(ctx, id) }

func (d *x11) Windows(ctx context.Context) ([]Window, error) {
	// None found is an error with nothing written.
	s, _ := d.run(ctx, "xdotool", "search", "--onlyvisible", "--name", ".")
	var out []Window
	seen := map[string]bool{}
	add := func(id string, away bool) {
		seen[id] = true
		if w, err := d.window(ctx, id); err == nil && w.Title != "" && w.W >= 50 && w.H >= 50 {
			w.Away = away
			out = append(out, w)
		}
	}
	for _, id := range strings.Fields(s) {
		add(id, false)
	}
	// The others: minimized, or on another desktop. Programs keep unmapped
	// helper windows too; the window manager gives a desktop only to those
	// it manages.
	s, _ = d.run(ctx, "xdotool", "search", "--name", ".")
	for _, id := range strings.Fields(s) {
		if seen[id] {
			continue
		}
		if _, err := d.run(ctx, "xdotool", "get_desktop_for_window", id); err == nil {
			add(id, true)
		}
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
	if _, err := exec.LookPath("xprop"); err != nil {
		return nil, Window{}, &MissingError{Tool: "xprop", Hint: "install it to work on the whole screen (e.g. sudo apt install x11-utils)"}
	}
	s, err := d.run(ctx, "xprop", "-root", "_NET_CLIENT_LIST_STACKING")
	if err != nil {
		return nil, Window{}, err
	}
	order := stacked(s)
	if len(order) == 0 && !strings.Contains(s, "window id") {
		return nil, Window{}, errors.New("the window manager does not tell the order of the windows")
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
		if w, err := d.window(ctx, id); err == nil {
			w.Over = true
			over = append(over, w)
		}
	}
	slices.Reverse(over)
	for _, id := range order {
		if !slices.Contains(shown, id) {
			continue
		}
		if w, err := d.window(ctx, id); err == nil {
			ws = append(ws, w)
		}
	}
	return append(over, ws...), scr, nil
}

func (d *x11) ShotScreen(ctx context.Context, w Window) (Shot, error) {
	b, err := exec.CommandContext(ctx, "import", "-silent", "-window", "root", "-resize", strconv.Itoa(MaxScreen)+"x>", "png:-").Output()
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
	for _, dir := range append([]string{home}, append(strings.Split(dirs, ":"), "/var/lib/flatpak/exports/share", "/var/lib/snapd/desktop")...) {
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
	if _, err := exec.LookPath("gio"); err == nil && exec.CommandContext(ctx, "gio", "launch", a.ID).Run() == nil {
		return nil
	}
	if _, err := exec.LookPath("gtk-launch"); err != nil {
		return &MissingError{Tool: "gio or gtk-launch", Hint: "install one to open programs (e.g. sudo apt install libglib2.0-bin libgtk-3-bin)"}
	}
	return exec.CommandContext(ctx, "gtk-launch", strings.TrimSuffix(filepath.Base(a.ID), ".desktop")).Run()
}

func (d *x11) Shot(ctx context.Context, id string) (Shot, error) {
	w, err := d.window(ctx, id)
	if err != nil {
		return Shot{}, err
	}
	b, err := exec.CommandContext(ctx, "import", "-silent", "-window", id, "-resize", strconv.Itoa(MaxWidth)+"x>", "png:-").Output()
	if err != nil {
		return Shot{}, errors.New("no picture of the window (ImageMagick's import)")
	}
	return shotOf(b, w)
}

func (d *x11) Focus(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	_, err := d.run(ctx, "xdotool", "windowactivate", "--sync", id)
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

func (d *x11) Type(ctx context.Context, text string) error {
	_, err := d.run(ctx, "xdotool", "type", "--delay", "12", "--", text)
	return err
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

func (d *x11) Key(ctx context.Context, c Combo) error {
	if err := c.check(); err != nil {
		return err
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

// Locked asks systemd's session, where there is one.
func (d *x11) Locked(ctx context.Context) (bool, error) {
	id := os.Getenv("XDG_SESSION_ID")
	if id == "" {
		return false, errors.New("the session is not known")
	}
	s, err := d.run(ctx, "loginctl", "show-session", id, "--property=LockedHint", "--value")
	return s == "yes", err
}

func (d *x11) Close() error { return nil }
