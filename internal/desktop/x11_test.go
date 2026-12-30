package desktop

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestOpenX11 (T216.1): a Wayland session is told as one, though it has a
// DISPLAY for old programs; each tool that is missing is named.
func TestOpenX11(t *testing.T) {
	all := func(string) bool { return true }
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	for name, c := range map[string]struct {
		env  func(string) string
		want error
	}{
		"X11":                {env("DISPLAY", ":0"), nil},
		"X11, said":          {env("DISPLAY", ":0", "XDG_SESSION_TYPE", "x11"), nil},
		"Wayland":            {env("WAYLAND_DISPLAY", "wayland-0"), ErrWayland},
		"Wayland, XWayland":  {env("DISPLAY", ":0", "WAYLAND_DISPLAY", "wayland-0"), ErrWayland},
		"Wayland, said only": {env("DISPLAY", ":0", "XDG_SESSION_TYPE", "wayland"), ErrWayland},
		"no desktop":         {env("XDG_SESSION_TYPE", "tty"), ErrNoDesktop},
	} {
		if d, err := openX11(c.env, all); !errors.Is(err, c.want) || (err == nil) != (d != nil) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	for _, tool := range []string{"xdotool", "import", "xwininfo", "xprop"} {
		_, err := openX11(env("DISPLAY", ":0"), func(n string) bool { return n != tool })
		var miss *MissingError
		if !errors.As(err, &miss) || miss.Tool != tool {
			t.Errorf("without %s: %v", tool, err)
		}
	}
}

func TestX11Parse(t *testing.T) {
	w := parseInfo("\nxwininfo: Window id: 0x600003 \"zz\"\n\n  Absolute upper-left X:  -95\n  Absolute upper-left Y:  187\n  Relative upper-left X:  5\n  Relative upper-left Y:  29\n  Width: 520\n  Height: 360\n  Map State: IsViewable\n  Corners:  +200+187  -560+187\n")
	if want := (Window{X: -95, Y: 187, W: 520, H: 360}); w.Window != want || !w.drawn {
		t.Errorf("a window %+v", w)
	}
	if parseInfo("  Map State: IsUnMapped").drawn {
		t.Error("a minimized window is drawn")
	}
	for s, want := range map[string]string{
		`WM_CLASS = "gnome-control-center", "Gnome-control-center"`: "Gnome-control-center",
		`WM_CLASS = "a, \"b\"", "c \"d\""`:                          `c \"d\"`,
		"WM_CLASS:  not found.":                                     "",
		"":                                                          "",
	} {
		if got := classOf(s); got != want {
			t.Errorf("the class in %s: %q", s, got)
		}
	}
	for s, want := range map[string][]string{
		"":                 nil,
		"plain":            {"plain"},
		"ş":                {"ş"},
		"- çiğ “q”, ok 😀!": {"- ", "ç", "i", "ğ", " ", "“", "q", "”", ", ok ", "😀", "!"},
		"Привет мир":       {"Привет", " ", "мир"},
	} {
		if got := runs(s); !slices.Equal(got, want) || strings.Join(got, "") != s {
			t.Errorf("runs(%q) = %q", s, got)
		}
	}
	for _, c := range []struct {
		s    string
		n    int
		want []string
	}{{"açık şaş", 9, []string{"açık şaş"}}, {"açık şaş", 2, []string{"açık ", "şaş"}}, {"şşş", 1, []string{"şşş"}}, {"abc", 1, []string{"abc"}}} {
		if got := fitting(c.s, c.n); !slices.Equal(got, c.want) {
			t.Errorf("%q with %d keys: %q", c.s, c.n, got)
		}
	}
	if got := unused("keycode   8 =\nkeycode   9 = Escape NoSymbol Escape\nkeycode  97 =\nkeycode 120 = \n"); !slices.Equal(got, []string{"97", "120"}) {
		t.Errorf("keys without a letter: %q", got)
	}
	for in, on := range map[string]bool{"    00: Caps Lock:   off    01: Num Lock:    on ": false, "    00: Caps Lock:   on     01: Num Lock:    off": true} {
		if capsRe.MatchString(in) != on {
			t.Errorf("Caps Lock in %q", in)
		}
	}
	if got := outside([]string{"A=1", "TMUX=x", "TMUX_PANE=%1", "TMUX_TMPDIR=/t", "IMUX_PANE=%1", "CLAUDECODE=1", "CLAUDE_CODE_SSE_PORT=1", "CLAUDE_CONFIG_DIR=/c"}); !slices.Equal(got, []string{"A=1", "TMUX_TMPDIR=/t", "CLAUDE_CONFIG_DIR=/c"}) {
		t.Errorf("a program's environment: %q", got)
	}
}

// TestX11Outside: what Linux's desktops keep to themselves is not pressed.
func TestX11Outside(t *testing.T) {
	for k, want := range map[string]bool{
		"alt+f2": true, "alt+f1": true, "ctrl+alt+t": true, "ctrl+alt+f3": true, "cmd+alt+l": true, "ctrl+alt+backspace": true,
		"alt+f4": false, "f2": false, "ctrl+s": false, "alt+left": false, "ctrl+shift+t": false,
	} {
		c, err := ParseKey(k)
		if err != nil {
			t.Fatal(err)
		}
		if x11Outside(c) != want {
			t.Errorf("%s: not %v", k, want)
		}
	}
}

// TestPlaced: a picture of a part is put where the part is in the window.
func TestPlaced(t *testing.T) {
	pic := func(w, h int) []byte {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range img.Pix {
			img.Pix[i] = 255
		}
		var b bytes.Buffer
		_ = png.Encode(&b, img)
		return b.Bytes()
	}
	w := Window{X: -100, Y: 50, W: 400, H: 200}
	part := image.Rect(0, 50, 300, 250)
	for name, c := range map[string]struct {
		in   []byte
		w, h int
		x    int // where the picture begins
	}{
		"in full size": {pic(300, 200), 400, 200, 100},
		"in half":      {pic(150, 100), 200, 100, 50},
		"it had all":   {pic(400, 200), 400, 200, 0},
	} {
		b, err := placed(c.in, w, part)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != c.w || img.Bounds().Dy() != c.h {
			t.Errorf("%s: %v", name, img.Bounds())
		}
		white := func(x int) bool { return color.GrayModel.Convert(img.At(x, c.h/2)).(color.Gray).Y == 255 }
		if !white(c.x) || c.x > 0 && white(c.x-1) || !white(c.w-1) {
			t.Errorf("%s: it begins elsewhere", name)
		}
	}
}

// TestX11Hangs: a tool that never ends is given up, also when what it
// started keeps its output, and a stopped call says it was stopped.
func TestX11Hangs(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip(err)
	}
	was := x11Wait
	x11Wait = 200 * time.Millisecond
	defer func() { x11Wait = was }()
	d, at := &x11{}, time.Now()
	if _, err := d.run(context.Background(), "sh", "-c", "sleep 20 & sleep 20"); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Errorf("a tool that hangs: %v", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := d.run(ctx, "sh", "-c", "sleep 20"); !errors.Is(err, context.Canceled) {
		t.Errorf("a stopped call: %v", err)
	}
	if d := time.Since(at); d > 10*time.Second {
		t.Errorf("it took %v", d)
	}
	if out, err := d.run(context.Background(), "sh", "-c", "echo ' x '"); err != nil || out != "x" {
		t.Errorf("a tool that answers: %q, %v", out, err)
	}
}
