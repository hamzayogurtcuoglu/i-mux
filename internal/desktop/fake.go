package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Fake is a desktop in a folder, for the tests (IMUX_DESKTOP_FAKE): its
// windows are windows.json, the one in front the file front (else the
// first), a picture is a plain image of the window's size, and every
// action is a line of actions.log. What is typed blackens a picture's last
// rows, unless there is a file blind. A window that is away has no picture
// until it is in front.
type Fake struct {
	Dir string
	mu  sync.Mutex

	typed int // characters
}

func (f *Fake) log(format string, a ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	fh, err := os.OpenFile(filepath.Join(f.Dir, "actions.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer fh.Close()
	_, err = fmt.Fprintf(fh, format+"\n", a...)
	return err
}

func (f *Fake) Windows(context.Context) ([]Window, error) {
	b, err := os.ReadFile(filepath.Join(f.Dir, "windows.json"))
	if err != nil {
		return nil, err
	}
	var ws []Window
	return ws, json.Unmarshal(b, &ws)
}

// Place is the window in windows.json.
func (f *Fake) Place(ctx context.Context, id string) (Window, error) {
	ws, err := f.Windows(ctx)
	if err != nil {
		return Window{}, err
	}
	return find(ws, id)
}

func (f *Fake) Shot(ctx context.Context, id string) (Shot, error) {
	w, err := f.Place(ctx, id)
	if err != nil {
		return Shot{}, err
	}
	if front, err := f.Front(ctx); w.Away && (err != nil || front != id) {
		return Shot{}, errors.New("the window is not on screen")
	}
	pw, ph := min(w.W, MaxWidth), w.H*min(w.W, MaxWidth)/max(w.W, 1)
	img := image.NewGray(image.Rect(0, 0, max(pw, 1), max(ph, 1)))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(0, 0, color.Black)
	// The file lines says how many lines of text the window shows, each a
	// band of black (a message comes: one more).
	if b, err := os.ReadFile(filepath.Join(f.Dir, "lines")); err == nil {
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		for l := range n {
			for y := 10 + 20*l; y < min(20+20*l, max(ph, 1)); y++ {
				for x := range max(pw, 1) / 2 {
					img.SetGray(x, y, color.Gray{})
				}
			}
		}
	}
	f.ink(img)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return Shot{}, err
	}
	_ = f.log("shot %s", id)
	return shotOf(b.Bytes(), w)
}

// Stack is windows.json without those away, the one in front first, on a
// screen of 1200x800.
func (f *Fake) Stack(ctx context.Context) ([]Window, Window, error) {
	all, err := f.Windows(ctx)
	if err != nil {
		return nil, Window{}, err
	}
	front, _ := f.Front(ctx)
	var over, first, rest []Window
	for _, w := range all {
		switch {
		case w.ID == front:
			w.Away = false
			first = append(first, w)
		case w.Away:
		case w.Over:
			over = append(over, w)
		default:
			rest = append(rest, w)
		}
	}
	return append(append(over, first...), rest...), Window{ID: "screen", W: 1200, H: 800}, nil
}

func (f *Fake) ShotScreen(_ context.Context, screen Window) (Shot, error) {
	img := image.NewGray(image.Rect(0, 0, screen.W, screen.H))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	f.ink(img)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return Shot{}, err
	}
	_ = f.log("shot screen")
	return shotOf(b.Bytes(), screen)
}

// Apps is apps.json.
func (f *Fake) Apps(context.Context) ([]App, error) {
	b, err := os.ReadFile(filepath.Join(f.Dir, "apps.json"))
	if err != nil {
		return nil, err
	}
	var as []App
	return as, json.Unmarshal(b, &as)
}

// Launch opens a window of the program in front, unless there is a file
// slow.
func (f *Fake) Launch(ctx context.Context, a App) error {
	if err := f.log("launch %s", a.ID); err != nil {
		return err
	}
	ws, err := f.Windows(ctx)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(f.Dir, "slow")); err == nil {
		return nil
	}
	id := strconv.Itoa(100 + len(ws))
	b, err := json.Marshal(append(ws, Window{ID: id, App: a.Name, X: 300, Y: 200, W: 600, H: 400}))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(f.Dir, "windows.json"), b, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(f.Dir, "front"), []byte(id), 0o600)
}

func (f *Fake) Focus(_ context.Context, id string) error {
	if err := f.log("focus %s", id); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(f.Dir, "front.locked")); err == nil {
		return nil // another window keeps the front
	}
	return os.WriteFile(filepath.Join(f.Dir, "front"), []byte(id), 0o600)
}

func (f *Fake) Front(ctx context.Context) (string, error) {
	if b, err := os.ReadFile(filepath.Join(f.Dir, "front")); err == nil {
		return strings.TrimSpace(string(b)), nil
	}
	ws, err := f.Windows(ctx)
	if err != nil || len(ws) == 0 {
		return "", err
	}
	return ws[0].ID, nil
}

func (f *Fake) Click(_ context.Context, x, y int, right, double bool) error {
	return f.log("click %d %d right=%v double=%v", x, y, right, double)
}

func (f *Fake) Type(_ context.Context, text string) error {
	f.mu.Lock()
	f.typed += len([]rune(text))
	f.mu.Unlock()
	return f.log("type %q", text)
}

// ink draws what was typed: a few points for each letter.
func (f *Fake) ink(img *image.Gray) {
	if _, err := os.Stat(filepath.Join(f.Dir, "blind")); err == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range min(20*f.typed, len(img.Pix)/4) {
		img.Pix[len(img.Pix)-1-i] = 0
	}
}

func (f *Fake) Key(_ context.Context, c Combo) error { return f.log("key %s", c) }

func (f *Fake) Scroll(_ context.Context, x, y, n int) error {
	return f.log("scroll %d %d %d", x, y, n)
}

// Idle is the file idle's seconds; without it an hour.
func (f *Fake) Idle(context.Context) (time.Duration, error) {
	b, err := os.ReadFile(filepath.Join(f.Dir, "idle"))
	if err != nil {
		return time.Hour, nil
	}
	return time.ParseDuration(strings.TrimSpace(string(b)) + "s")
}

// Locked is whether there is a file locked.
func (f *Fake) Locked(context.Context) (bool, error) {
	_, err := os.Stat(filepath.Join(f.Dir, "locked"))
	return err == nil, nil
}

func (f *Fake) Close() error { return nil }
