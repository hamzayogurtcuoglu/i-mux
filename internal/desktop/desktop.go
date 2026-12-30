// Package desktop is the desktop the Commander's Computer mode works on
// (D221): the windows there are, a picture of one, and the mouse and the
// keyboard. Each system does it its own way: PowerShell with a small C#
// helper on Windows and under WSL, JXA and screencapture on macOS, xdotool
// and ImageMagick on X11. Wayland gives no program another's window or
// input, so it has none.
package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/clipimage"
)

// Window is a window of the desktop.
type Window struct {
	ID  string `json:"id"`  // the system's id: an HWND, a CGWindowID, an X window
	App string `json:"app"` // its program
	// Prog is the program's file on macOS, where App may be in the user's
	// language: "Terminal" for "Терминал".
	Prog  string `json:"prog,omitempty"`
	Title string `json:"title"`
	// Where it is on the screen, in the units the system's input takes
	// (pixels; points on macOS).
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
	// Away is a window that is not on screen: minimized, or on another
	// desktop (D223).
	Away bool `json:"away,omitempty"`
	// Over is a window of Stack's above the ordinary ones, or one that may
	// be seen through: a menu, the Dock, a banner. What is under it may show.
	Over bool `json:"over,omitempty"`
}

// App is an installed program: the system's id of it, and its names.
type App struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Alt  string `json:"alt,omitempty"` // in the user's language, or its file's
}

// Name is how the user knows the window: "Chrome — Inbox".
func (w Window) Name() string {
	switch {
	case w.Title == "":
		return w.App
	case w.App == "":
		return w.Title
	}
	return w.App + " — " + w.Title
}

// Inside reports whether the screen point (x, y) is in the window.
func (w Window) Inside(x, y int) bool { return x >= w.X && y >= w.Y && x < w.X+w.W && y < w.Y+w.H }

// Bar is the highest a toolbar or a bubble is that is a window of its own,
// without a title.
const Bar = 150

// MaxWidth is the widest picture of a window, MaxScreen of the screen.
const (
	MaxWidth  = 1280
	MaxScreen = 1568
)

// Shot is a picture of a window.
type Shot struct {
	PNG   []byte
	Win   Window  // the window when it was taken
	Scale float64 // the picture's pixels per screen unit
}

// Screen is the screen point of the picture's point (x, y).
func (s Shot) Screen(x, y int) (int, int) {
	sc := s.Scale
	if sc <= 0 {
		sc = 1
	}
	return s.Win.X + int(float64(x)/sc), s.Win.Y + int(float64(y)/sc)
}

// Desktop is a system's desktop.
type Desktop interface {
	// Windows are the open windows, those not on screen too (Away).
	Windows(ctx context.Context) ([]Window, error)
	// Place is the window as it is now: where, how large, its title.
	Place(ctx context.Context, id string) (Window, error)
	// Shot takes a picture of the window, at most MaxWidth wide; it may
	// fail for one that is not on screen.
	Shot(ctx context.Context, id string) (Shot, error)
	// Stack is what is drawn on the screen, front to back, and the screen
	// the window in front is on (D231). It leaves out what takes no click.
	Stack(ctx context.Context) (ws []Window, screen Window, err error)
	// ShotScreen takes a picture of Stack's screen, at most MaxScreen wide.
	ShotScreen(ctx context.Context, screen Window) (Shot, error)
	// Apps are the installed programs; Launch starts one of them.
	Apps(ctx context.Context) ([]App, error)
	Launch(ctx context.Context, a App) error
	// Focus brings the window to the front: restored when minimized, on
	// its own desktop.
	Focus(ctx context.Context, id string) error
	// Front is the window in front.
	Front(ctx context.Context) (string, error)
	Click(ctx context.Context, x, y int, right, double bool) error
	Type(ctx context.Context, text string) error
	Key(ctx context.Context, c Combo) error
	// Scroll turns the wheel at (x, y): n notches, down when positive.
	Scroll(ctx context.Context, x, y, n int) error
	// Idle is how long nobody has touched the keyboard or the mouse, this
	// program's own input included; an error when the system cannot tell.
	Idle(ctx context.Context) (time.Duration, error)
	// Locked reports whether the screen is locked: no window can be seen
	// then, and input goes to the lock screen (D230). An error when the
	// system cannot tell.
	Locked(ctx context.Context) (bool, error)
	Close() error
}

// Why a desktop cannot be had.
var (
	ErrWayland   = errors.New("computer mode needs an X11 session (chosen when you log in; the newest GNOME has none, Xfce has): Wayland lets no program see another's window or press its keys")
	ErrNoDesktop = errors.New("no desktop here: Computer mode works on Windows, macOS and Linux with X11")
)

// MissingError is a tool the system needs that is not installed.
type MissingError struct{ Tool, Hint string }

func (e *MissingError) Error() string {
	return fmt.Sprintf("Computer mode needs %s here: %s", e.Tool, e.Hint)
}

// noInterop: WSL starts no program of Windows'.
var noInterop = &MissingError{Tool: "Windows' powershell.exe", Hint: "WSL cannot start Windows' programs: in /etc/wsl.conf leave [interop] enabled and [automount] enabled on, then run wsl --shutdown in Windows"}

// Open is this system's desktop: IMUX_DESKTOP_FAKE's recording fake (the
// tests'), Windows' through PowerShell (native, or under WSL), macOS', or
// X11's.
func Open(ctx context.Context) (Desktop, error) {
	if dir := os.Getenv("IMUX_DESKTOP_FAKE"); dir != "" {
		return &Fake{Dir: dir}, nil
	}
	look := func(name string) bool { _, err := exec.LookPath(name); return err == nil }
	win := &clipimage.Reader{}
	switch {
	case runtime.GOOS == "windows":
		if !look("powershell.exe") {
			return nil, &MissingError{Tool: "powershell.exe", Hint: "Windows PowerShell, which every Windows has, was not found on the PATH"}
		}
		return startPS(ctx, "powershell.exe", "")
	case win.WSL():
		bin, ok := win.PowerShell()
		if !ok {
			return nil, noInterop
		}
		// In its own folder: it does not start in a Linux one that is gone.
		p, err := startPS(ctx, bin, filepath.Dir(bin))
		switch {
		case errors.Is(err, syscall.ENOEXEC):
			return nil, noInterop
		case err != nil:
			return nil, err
		}
		return p, nil
	case runtime.GOOS == "darwin":
		return newMac(), nil
	case runtime.GOOS == "linux":
		return openX11(os.Getenv, look)
	}
	return nil, ErrNoDesktop
}

// x11Tools are the programs an X11 desktop needs, and their packages.
var x11Tools = []struct{ tool, hint string }{
	{"xdotool", "install xdotool and ImageMagick (e.g. sudo apt install xdotool imagemagick)"},
	{"import", "install xdotool and ImageMagick (e.g. sudo apt install xdotool imagemagick)"},
	{"xwininfo", "it tells where a window is; install it and xprop (e.g. sudo apt install x11-utils)"},
	{"xprop", "it tells a window's program; install it and xwininfo (e.g. sudo apt install x11-utils)"},
}

// openX11 is Linux's desktop. A Wayland session has a DISPLAY too, for old
// programs: only their windows would be seen, and clicks go nowhere.
func openX11(getenv func(string) string, look func(string) bool) (Desktop, error) {
	if getenv("WAYLAND_DISPLAY") != "" || getenv("XDG_SESSION_TYPE") == "wayland" {
		return nil, ErrWayland
	}
	if getenv("DISPLAY") == "" {
		return nil, ErrNoDesktop
	}
	for _, t := range x11Tools {
		if !look(t.tool) {
			return nil, &MissingError{Tool: t.tool, Hint: t.hint}
		}
	}
	return &x11{}, nil
}

// Private reports a window not to offer: a password manager's.
func Private(w Window) bool {
	if strings.EqualFold(w.App, "passwords") || w.Prog == "Passwords" { // Apple's
		return true
	}
	app := strings.ToLower(w.App + " " + w.Prog)
	for _, p := range []string{"seahorse", "kwalletmanager", "gnome.world.secrets"} { // Linux's
		if strings.Contains(app, p) {
			return true
		}
	}
	title := strings.ToLower(w.Title)
	if strings.Contains(app, "msrdc") { // Linux's under WSL: only its title tells it (D243)
		for _, p := range []string{"passwords and keys", "parolalar ve anahtarlar", "kwalletmanager", "kwallet manager"} {
			if strings.Contains(title, p) {
				return true
			}
		}
	}
	s := app + " " + title
	for _, p := range []string{"1password", "bitwarden", "keepass", "keychain access", "lastpass", "dashlane", "enpass", "nordpass", "proton pass"} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// Choosable is the windows to offer: named, not tiny, not private, not
// home (the terminal i-mux runs in); those on screen first.
func Choosable(ws []Window, home string) []Window {
	var out []Window
	for _, w := range ws {
		if w.ID == home || strings.TrimSpace(w.Name()) == "" || w.W < 50 || w.H < 50 || Private(w) {
			continue
		}
		out = append(out, w)
	}
	slices.SortStableFunc(out, func(a, b Window) int {
		switch {
		case a.Away == b.Away:
			return 0
		case b.Away:
			return -1
		}
		return 1
	})
	return out
}

// screenOf is the one of screens the first ordinary window of ws is on, the
// first when none is.
func screenOf(ws, screens []Window) (Window, error) {
	if len(screens) == 0 {
		return Window{}, errors.New("the system tells of no screen")
	}
	for _, w := range ws {
		if w.Over {
			continue
		}
		for _, s := range screens {
			if s.Inside(w.X+w.W/2, w.Y+w.H/2) {
				return s, nil
			}
		}
		break
	}
	return screens[0], nil
}

// pngWidth is a PNG's width.
func pngWidth(b []byte) (int, error) {
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return 0, fmt.Errorf("the window's picture: %w", err)
	}
	return c.Width, nil
}

// shotOf is a picture of w with its scale from its width.
func shotOf(b []byte, w Window) (Shot, error) {
	pw, err := pngWidth(b)
	if err != nil {
		return Shot{}, err
	}
	sc := 1.0
	if w.W > 0 {
		sc = float64(pw) / float64(w.W)
	}
	return Shot{PNG: b, Win: w, Scale: sc}, nil
}

// idleOf reads a system's idle time, a number of units.
func idleOf(s string, unit time.Duration) (time.Duration, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("the idle time %q", s)
	}
	return time.Duration(f * float64(unit)), nil
}

// find is the window with id in ws.
func find(ws []Window, id string) (Window, error) {
	if i := slices.IndexFunc(ws, func(w Window) bool { return w.ID == id }); i >= 0 {
		return ws[i], nil
	}
	return Window{}, errors.New("the window is not there any more")
}

// clean is a title without control characters.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s))
}
