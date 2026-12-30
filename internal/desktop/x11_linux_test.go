package desktop

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// x11TestApp is a window with a text over a red strip, which writes what
// reaches it to its log and its text beside it. As "owner" it has a question
// of its own in front.
const x11TestApp = `import gi, sys
gi.require_version('Gtk', '3.0')
from gi.repository import Gtk, Gdk
kind, log = sys.argv[1:3]
def say(s):
    with open(log, 'a') as f: f.write(s + '\n')
w = Gtk.Window(title='i-mux test ' + kind)
w.set_default_size(520, 360)
box = Gtk.Box(orientation=1)
w.add(box)
text = Gtk.TextView(wrap_mode=Gtk.WrapMode.CHAR)
scroll = Gtk.ScrolledWindow()
scroll.add(text)
box.pack_start(scroll, True, True, 0)
red = Gtk.EventBox()
red.set_size_request(500, 120)
red.override_background_color(0, Gdk.RGBA(1, 0, 0, 1))
red.connect('button-press-event', lambda _, e: say('button %d at %d,%d' % (e.button, e.x, e.y)))
box.pack_start(red, False, False, 0)
def changed(b):
    with open(log + '.text', 'w') as f: f.write(b.get_text(b.get_start_iter(), b.get_end_iter(), True))
text.get_buffer().connect('changed', changed)
w.connect('key-press-event', lambda _, e: say('ctrl+' + Gdk.keyval_name(e.keyval)) if e.state & 4 else None)
w.move(200, 150)
w.show_all()
text.grab_focus()
if kind == 'owner':
    d = Gtk.Dialog(title='i-mux test question', transient_for=w, modal=True)
    d.add_button('OK', 1)
    d.show_all()
Gtk.main()
`

// TestDesktopHere works in windows of its own on a real X11 desktop with a
// window manager (M216). It takes the mouse and the keyboard: CI only.
func TestDesktopHere(t *testing.T) {
	if os.Getenv("CI") == "" || os.Getenv("IMUX_TEST_X11") == "" {
		t.Skip("takes the mouse and the keyboard: CI's X11 desktop only")
	}
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Minute)
	defer stop()
	d, err := Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	app := filepath.Join(dir, "app.py")
	must(os.WriteFile(app, []byte(x11TestApp), 0o600))
	// until polls for what is to become true, and says what it was at the end.
	until := func(what string, f func() (bool, string)) {
		t.Helper()
		ok, is := false, ""
		for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(100 * time.Millisecond) {
			if ok, is = f(); ok {
				return
			}
		}
		t.Fatalf("%s: %s", what, is)
	}
	// open starts a program and waits for its window, the only one so named:
	// a window manager's frame is not listed.
	open := func(title string, args ...string) Window {
		t.Helper()
		c := exec.Command(args[0], args[1:]...)
		must(c.Start())
		t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
		var w Window
		until("the window "+title, func() (bool, string) {
			ws, err := d.Windows(ctx)
			n := 0
			for _, v := range ws {
				if v.Title == title && !v.Away {
					w, n = v, n+1
				}
			}
			return n == 1, fmt.Sprintf("%v in %+v", err, ws)
		})
		// It is still being put in its place.
		until("the window rests", func() (bool, string) {
			was := w
			time.Sleep(time.Second)
			w, err = d.Place(ctx, w.ID)
			return err == nil && w == was, fmt.Sprintf("%v %+v, %+v", err, was, w)
		})
		return w
	}
	front := func(id string) {
		t.Helper()
		until("in front is not "+id, func() (bool, string) {
			f, err := d.Front(ctx)
			return err == nil && f == id, fmt.Sprintf("%q %v", f, err)
		})
	}
	read := func(f string) string { b, _ := os.ReadFile(f); return string(b) }

	log := filepath.Join(dir, "log")
	term := open("i-mux test shell", "xterm", "-T", "i-mux test shell", "-geometry", "60x15+700+100", "-e", "sleep 600")
	if term.App != "XTerm" {
		t.Errorf("a terminal is told as %+v", term)
	}
	if ws, _, err := d.Stack(ctx); err != nil || !slices.ContainsFunc(ws, func(v Window) bool { return v.ID == term.ID }) {
		t.Errorf("the order of one window: %v, %+v", err, ws)
	}
	w := open("i-mux test window", "python3", app, "window", log)
	must(d.Focus(ctx, w.ID))
	front(w.ID)

	// The place a click goes to is the one the picture shows it at.
	click := func(how string) {
		t.Helper()
		sh, err := d.Shot(ctx, w.ID)
		must(err)
		img, err := png.Decode(bytes.NewReader(sh.PNG))
		must(err)
		b, rx, ry := img.Bounds(), -1, -1
		red := func(x, y int) bool {
			r, g, b, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			return r > 0xe000 && g < 0x3000 && b < 0x3000
		}
		for y := 0; y < b.Dy() && ry < 0; y++ {
			for x := b.Dx() - 1; x >= 0 && red(b.Dx()-60, y); x-- {
				if red(x, y) {
					rx, ry = x, y // the strip's left end, at its top
				}
			}
		}
		if ry < 0 {
			for y := 0; y < b.Dy() && ry < 0; y++ {
				for x := 0; x < b.Dx() && ry < 0; x++ {
					if red(x, y) {
						rx, ry = x, y
					}
				}
			}
		}
		if ry < 0 {
			t.Fatalf("%s: no red in the picture", how)
		}
		n := len(read(log))
		x, y := sh.Screen(rx+150, ry+40)
		must(d.Click(ctx, x, y, false, false))
		until(how+": the click", func() (bool, string) { got := read(log)[n:]; return got != "", "did not arrive" })
		var btn, gx, gy int
		if _, err := fmt.Sscanf(read(log)[n:], "button %d at %d,%d", &btn, &gx, &gy); err != nil || btn != 1 || gy < 38 || gy > 42 || how == "in sight" && (gx < 148 || gx > 152) {
			t.Errorf("%s: a click at 150,40 of the red came as %q (%v), the window %+v", how, read(log)[n:], err, sh.Win)
		}
	}
	click("in sight")
	for how, at := range map[string][]string{"over the left edge": {"-90", "200"}, "over the right edge": {"900", "300"}} {
		_, err := exec.CommandContext(ctx, "xdotool", "windowmove", w.ID, at[0], at[1]).Output() // a window manager may not let it
		must(err)
		time.Sleep(time.Second)
		click(how)
	}

	// Every letter arrives, whatever keys the keyboard has.
	for _, caps := range []bool{false, true} {
		if caps {
			must(exec.CommandContext(ctx, "xdotool", "key", "Caps_Lock").Run())
		}
		for _, text := range []string{"- Hello, World\n\nğüşiöç ĞÜŞİÖÇ “q” — é\n", "Привет, мир 😀 日本 -a b", "абвгдежзийклмнопрстуфхцчшщъыьэюя АБВГДЕЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯ"} {
			before := read(log + ".text")
			must(d.Type(ctx, text))
			until("the text", func() (bool, string) {
				got := strings.TrimPrefix(read(log+".text"), before)
				return got == text, fmt.Sprintf("Caps Lock %v: %q, want %q", caps, got, text)
			})
		}
		if caps {
			must(exec.CommandContext(ctx, "xdotool", "key", "Caps_Lock").Run())
		}
	}
	n := len(read(log))
	must(d.Key(ctx, Combo{Mods: []string{"ctrl"}, Key: "s"}))
	until("Ctrl+S", func() (bool, string) { got := read(log)[n:]; return got == "ctrl+s\n", got })

	// The terminal over it, then a window whose own question has the front:
	// Focus does not wait for it.
	must(d.Focus(ctx, term.ID))
	front(term.ID)
	ws, _, err := d.Stack(ctx)
	must(err)
	order := ""
	for _, v := range ws {
		if v.ID == term.ID || v.ID == w.ID {
			order += v.ID + " "
		}
	}
	if order != term.ID+" "+w.ID+" " {
		t.Errorf("front to back %q in %+v", order, ws)
	}
	owner := open("i-mux test owner", "python3", app, "owner", log+"2")
	short, end := context.WithTimeout(ctx, 5*time.Second)
	defer end()
	if err := d.Focus(short, owner.ID); err != nil || short.Err() != nil {
		t.Errorf("a window with a question of its own: %v, %v", err, short.Err())
	}
}
