package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// mac is macOS' desktop: CoreGraphics from JXA, System Events, and
// screencapture. The terminal needs Screen Recording (pictures, titles)
// and Accessibility (input) permission. Every value goes to osascript as an
// argument, never into a script's text.
type mac struct{}

// errMacPermission says what macOS asks first.
var errMacPermission = errors.New("macOS refused: allow your terminal in System Settings → Privacy & Security → Screen Recording and Accessibility, then try again")

func (m *mac) osa(ctx context.Context, lang, script string, args ...string) (string, error) {
	a := []string{"-l", lang, "-e", script}
	out, err := exec.CommandContext(ctx, "osascript", append(a, args...)...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "not allowed") || strings.Contains(msg, "-1743") || strings.Contains(msg, "-25211") || strings.Contains(msg, "assistive") {
			return "", errMacPermission
		}
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(string(out)), nil
}

const macWindowsJS = `ObjC.import('CoreGraphics');
function run(argv) {
	var l = ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo(1 | 16, 0))) || [];
	var out = [];
	for (var i = 0; i < l.length; i++) {
		var w = l[i];
		if (w.kCGWindowLayer !== 0) continue;
		var b = w.kCGWindowBounds || {};
		out.push({id: String(w.kCGWindowNumber), app: w.kCGWindowOwnerName || '', title: w.kCGWindowName || '', pid: w.kCGWindowOwnerPID || 0,
			x: Math.round(b.X || 0), y: Math.round(b.Y || 0), w: Math.round(b.Width || 0), h: Math.round(b.Height || 0)});
	}
	return JSON.stringify(out);
}`

type macWindow struct {
	Window
	PID int `json:"pid"`
}

func (m *mac) list(ctx context.Context) ([]macWindow, error) {
	s, err := m.osa(ctx, "JavaScript", macWindowsJS)
	if err != nil {
		return nil, err
	}
	var ws []macWindow
	if err := json.Unmarshal([]byte(s), &ws); err != nil {
		return nil, err
	}
	for i := range ws {
		ws[i].App, ws[i].Title = clean(ws[i].App), clean(ws[i].Title)
	}
	return ws, nil
}

func (m *mac) Windows(ctx context.Context) ([]Window, error) {
	ws, err := m.list(ctx)
	out := make([]Window, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.Window)
	}
	return out, err
}

func (m *mac) window(ctx context.Context, id string) (macWindow, error) {
	ws, err := m.list(ctx)
	if err != nil {
		return macWindow{}, err
	}
	for _, w := range ws {
		if w.ID == id {
			return w, nil
		}
	}
	return macWindow{}, errors.New("the window is not there any more")
}

func (m *mac) Shot(ctx context.Context, id string) (Shot, error) {
	if err := checkID(id); err != nil {
		return Shot{}, err
	}
	w, err := m.window(ctx, id)
	if err != nil {
		return Shot{}, err
	}
	dir, err := os.MkdirTemp("", "imux-shot-")
	if err != nil {
		return Shot{}, err
	}
	defer os.RemoveAll(dir)
	f := filepath.Join(dir, "w.png")
	if out, err := exec.CommandContext(ctx, "screencapture", "-x", "-o", "-t", "png", "-l"+id, f).CombinedOutput(); err != nil {
		if len(out) == 0 {
			return Shot{}, errMacPermission
		}
		return Shot{}, errors.New(strings.TrimSpace(string(out)))
	}
	// A Retina picture has two pixels a point: back to points, at most
	// MaxWidth.
	if tw := min(w.W, MaxWidth); tw > 0 {
		_ = exec.CommandContext(ctx, "sips", "--resampleWidth", strconv.Itoa(tw), f).Run()
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return Shot{}, err
	}
	return shotOf(b, w.Window)
}

const macFocusJS = `function run(argv) {
	var se = Application('System Events');
	var p = se.processes.whose({unixId: parseInt(argv[0], 10)})[0];
	p.frontmost = true;
	if (argv[1]) { try { p.windows.whose({name: argv[1]})[0].actions.byName('AXRaise').perform(); } catch (e) {} }
	return '';
}`

func (m *mac) Focus(ctx context.Context, id string) error {
	w, err := m.window(ctx, id)
	if err != nil {
		return err
	}
	_, err = m.osa(ctx, "JavaScript", macFocusJS, strconv.Itoa(w.PID), w.Title)
	return err
}

func (m *mac) Front(ctx context.Context) (string, error) {
	ws, err := m.list(ctx) // front to back
	if err != nil || len(ws) == 0 {
		return "", err
	}
	return ws[0].ID, nil
}

const macClickJS = `ObjC.import('CoreGraphics');
function run(argv) {
	var p = $.CGPointMake(parseFloat(argv[0]), parseFloat(argv[1]));
	var right = argv[2] === '1', n = argv[3] === '1' ? 2 : 1;
	var down = right ? 3 : 1, up = right ? 4 : 2, btn = right ? 1 : 0;
	$.CGEventPost(0, $.CGEventCreateMouseEvent(null, 5, p, 0));
	for (var k = 1; k <= n; k++) {
		var d = $.CGEventCreateMouseEvent(null, down, p, btn);
		$.CGEventSetIntegerValueField(d, 1, k);
		$.CGEventPost(0, d);
		var u = $.CGEventCreateMouseEvent(null, up, p, btn);
		$.CGEventSetIntegerValueField(u, 1, k);
		$.CGEventPost(0, u);
	}
	return '';
}`

func flag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func (m *mac) Click(ctx context.Context, x, y int, right, double bool) error {
	_, err := m.osa(ctx, "JavaScript", macClickJS, strconv.Itoa(x), strconv.Itoa(y), flag(right), flag(double))
	return err
}

const macTypeAS = `on run argv
	tell application "System Events" to keystroke (item 1 of argv)
end run`

const macReturnAS = `tell application "System Events" to key code 36`

func (m *mac) Type(ctx context.Context, text string) error {
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if i > 0 {
			if _, err := m.osa(ctx, "AppleScript", macReturnAS); err != nil {
				return err
			}
		}
		if line == "" {
			continue
		}
		if _, err := m.osa(ctx, "AppleScript", macTypeAS, line); err != nil {
			return err
		}
	}
	return nil
}

// macKeyCodes are macOS' key codes of the named keys.
var macKeyCodes = map[string]int{
	"enter": 36, "tab": 48, "escape": 53, "backspace": 51, "delete": 117, "up": 126, "down": 125, "left": 123, "right": 124,
	"home": 115, "end": 119, "pageup": 116, "pagedown": 121, "space": 49,
	"f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97, "f7": 98, "f8": 100, "f9": 101, "f10": 109, "f11": 103, "f12": 111,
}

// macKeyScript is the AppleScript that presses c: its modifiers are words
// from a fixed list, the key an argument.
func macKeyScript(c Combo) string {
	var using []string
	for _, m := range c.Mods {
		using = append(using, map[string]string{"ctrl": "control down", "shift": "shift down", "alt": "option down", "cmd": "command down"}[m])
	}
	press := "keystroke (item 1 of argv)"
	if _, ok := macKeyCodes[c.Key]; ok {
		press = "key code ((item 1 of argv) as integer)"
	}
	if len(using) > 0 {
		press += " using {" + strings.Join(using, ", ") + "}"
	}
	return "on run argv\n\ttell application \"System Events\" to " + press + "\nend run"
}

func (m *mac) Key(ctx context.Context, c Combo) error {
	if err := c.check(); err != nil {
		return err
	}
	arg := c.Key
	if code, ok := macKeyCodes[c.Key]; ok {
		arg = strconv.Itoa(code)
	}
	_, err := m.osa(ctx, "AppleScript", macKeyScript(c), arg)
	return err
}

const macScrollJS = `ObjC.import('CoreGraphics');
function run(argv) {
	var p = $.CGPointMake(parseFloat(argv[0]), parseFloat(argv[1]));
	$.CGEventPost(0, $.CGEventCreateMouseEvent(null, 5, p, 0));
	$.CGEventPost(0, $.CGEventCreateScrollWheelEvent2(null, 1, 1, -3 * parseInt(argv[2], 10), 0, 0));
	return '';
}`

func (m *mac) Scroll(ctx context.Context, x, y, n int) error {
	_, err := m.osa(ctx, "JavaScript", macScrollJS, strconv.Itoa(x), strconv.Itoa(y), strconv.Itoa(n))
	return err
}

func (m *mac) Close() error { return nil }
