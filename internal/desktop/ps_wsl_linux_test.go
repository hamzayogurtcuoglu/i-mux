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
	"strings"
	"testing"
	"time"
)

// TestWSLHere works in a window of Linux's own on Windows' desktop, under
// WSL 2 (M217). It takes the mouse and the keyboard, and turns interop off at
// its end: CI only. IMUX_TEST_WSL=tr says that the keyboard is Turkish.
func TestWSLHere(t *testing.T) {
	if os.Getenv("CI") == "" || os.Getenv("IMUX_TEST_WSL") == "" {
		t.Skip("takes the mouse and the keyboard: CI's WSL only")
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	defer stop()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	d, err := Open(ctx)
	must(err)
	defer d.Close()
	p, ok := d.(*ps)
	if !ok {
		t.Fatalf("the desktop is %T, not Windows'", d)
	}

	dir := t.TempDir()
	app, log := filepath.Join(dir, "app.py"), filepath.Join(dir, "log")
	must(os.WriteFile(app, []byte(x11TestApp), 0o600))
	c := exec.Command("python3", app, "window", log)
	must(c.Start())
	defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	until := func(what string, f func() (bool, string)) {
		t.Helper()
		ok, is := false, ""
		for limit := time.Now().Add(40 * time.Second); time.Now().Before(limit); time.Sleep(200 * time.Millisecond) {
			if ok, is = f(); ok {
				return
			}
		}
		t.Fatalf("%s: %s", what, is)
	}
	read := func(f string) string { b, _ := os.ReadFile(f); return string(b) }
	var w Window
	until("the window", func() (bool, string) {
		ws, err := d.Windows(ctx)
		for _, v := range ws {
			if strings.HasPrefix(v.Title, "i-mux test window") {
				was := w
				w = v
				return was == v, "" // twice at the same place
			}
		}
		return false, fmt.Sprintf("%v %+v", err, ws)
	})
	if w.App != "msrdc" {
		t.Errorf("a Linux window is told as %+v", w)
	}
	must(d.Focus(ctx, w.ID))
	until("in front", func() (bool, string) { f, err := d.Front(ctx); return f == w.ID, fmt.Sprint(f, err) })
	time.Sleep(time.Second)

	caps := func() {
		t.Helper()
		_, err := p.call(ctx, "[ImuxDesk]::Press('', 20, $false)")
		must(err)
	}
	for _, on := range []bool{false, true} {
		if on {
			caps()
		}
		texts := []string{"abc XYZ 12-3/? @#~{}[]<>|\\$\n\nThe second line, \"quoted\".", strings.Repeat("Long text. ", 180)} // MaxType's 2,000
		if os.Getenv("IMUX_TEST_WSL") == "tr" {                                                                               // a Turkish keyboard has its letters, i on a key of its own and with AltGr
			texts = append(texts, "ışığın çöğü, İi Iı ÜÖÇŞĞ")
		}
		for _, text := range texts {
			before := read(log + ".text")
			must(d.Type(ctx, text))
			until("the text", func() (bool, string) {
				got := strings.TrimPrefix(read(log+".text"), before)
				return got == text, fmt.Sprintf("Caps Lock %v: %q", on, got)
			})
		}
		if on {
			caps()
		}
	}
	before := read(log + ".text")
	if err := d.Type(ctx, "abc 😀"); err == nil || !strings.Contains(err.Error(), "😀") {
		t.Errorf("a letter without a key: %v", err)
	}
	time.Sleep(time.Second)
	if got := read(log + ".text"); got != before {
		t.Errorf("a refused text typed %q", strings.TrimPrefix(got, before))
	}

	sh, err := d.Shot(ctx, w.ID)
	must(err)
	img, err := png.Decode(bytes.NewReader(sh.PNG))
	must(err)
	rx, ry := -1, -1
	for y := 0; y < img.Bounds().Dy() && rx < 0; y++ {
		for x := range img.Bounds().Dx() {
			if r, g, b, _ := img.At(x, y).RGBA(); r > 0xe000 && g < 0x3000 && b < 0x3000 {
				rx, ry = x, y
				break
			}
		}
	}
	if rx < 0 {
		t.Fatal("no red in the picture")
	}
	n := len(read(log))
	x, y := sh.Screen(rx+150, ry+40)
	must(d.Click(ctx, x, y, false, false))
	until("the click", func() (bool, string) { got := read(log)[n:]; return got != "", "did not arrive" })
	var btn, gx, gy int
	if _, err := fmt.Sscanf(read(log)[n:], "button %d at %d,%d", &btn, &gx, &gy); err != nil || btn != 1 || gx < 148 || gx > 152 || gy < 38 || gy > 42 {
		t.Errorf("a click at 150,40 of the red came as %q", read(log)[n:])
	}

	// Without Windows' folders on the PATH, and from a folder that is gone.
	t.Setenv("PATH", "/usr/local/bin:/usr/bin:/bin")
	gone := filepath.Join(dir, "gone")
	must(os.Mkdir(gone, 0o700))
	t.Chdir(gone)
	must(os.Remove(gone))
	d2, err := Open(ctx)
	if err != nil {
		t.Errorf("off the PATH, from a deleted folder: %v", err)
	} else {
		_ = d2.Close()
	}
	for _, f := range []string{"WSLInterop", "WSLInterop-late"} {
		_ = os.WriteFile(filepath.Join("/proc/sys/fs/binfmt_misc", f), []byte("0"), 0)
	}
	var miss *MissingError
	if _, err := Open(ctx); !errors.As(err, &miss) || !strings.Contains(miss.Hint, "interop") {
		t.Errorf("with interop off: %v", err)
	}
}
