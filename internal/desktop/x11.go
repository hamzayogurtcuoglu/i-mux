package desktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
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
