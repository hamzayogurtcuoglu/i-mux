package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// mac is macOS' desktop: CoreGraphics from JXA, System Events, and
// screencapture. The terminal needs Screen Recording (pictures, titles)
// and Accessibility (input) permission. Every value goes to osascript as an
// argument, or to the helper as data, never into a script's text.
type mac struct{ helper }

// newMac is macOS' desktop, whose helper starts with the first call: an
// osascript that stays open (D240). A program started for each question took
// 65 to 120 ms of its own. JXA frees nothing while it runs, so it is
// replaced now and then.
func newMac() *mac {
	return &mac{helper{
		name: "macOS' osascript", ends: true, most: 400,
		cmd: func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, "osascript", osaArgs("JavaScript", macLoop())...)
		},
	}}
}

// macScripts are what the helper does, by name: each a script with a
// function run, as osascript has it.
var macScripts = map[string]string{
	"windows": macWindowsJS, "stack": macStackJS, "apps": macAppsJS, "focus": macFocusJS, "key": macKeyJS,
	"click": macClickJS, "type": macTypeJS, "scroll": macScrollJS, "idle": macIdleJS, "locked": macLockedJS,
}

// macLoop is the helper's script. Each call runs its script anew, so that
// nothing is remembered of the last one, but for what the scripts import:
// that takes 4 MB each time. Before a call the run loop turns, by which
// AppKit hears that another app came to the front.
func macLoop() string {
	var does strings.Builder
	head := []string{"ObjC.import('Foundation');"}
	for _, n := range slices.Sorted(maps.Keys(macScripts)) {
		does.WriteString(n + ": function () {\n")
		for l := range strings.Lines(macScripts[n]) {
			if l = strings.TrimRight(l, "\n"); strings.HasPrefix(l, "ObjC.import(") || strings.HasPrefix(l, "ObjC.bindFunction(") {
				if !slices.Contains(head, l) {
					head = append(head, l)
				}
				continue
			}
			does.WriteString(l + "\n")
		}
		does.WriteString("return run;\n},\n")
	}
	return strings.Join(head, "\n") + "\nvar does = {\n" + does.String() + macLoopJS
}

const macLoopJS = `};
var input = $.NSFileHandle.fileHandleWithStandardInput, output = $.NSFileHandle.fileHandleWithStandardOutput;
function say(s) { output.writeData($(s + '\n').dataUsingEncoding($.NSUTF8StringEncoding)); }
function b64(s) { return ObjC.unwrap($(String(s)).dataUsingEncoding($.NSUTF8StringEncoding).base64EncodedStringWithOptions(0)); }
function text(d) { return ObjC.unwrap($.NSString.alloc.initWithDataEncoding(d, $.NSUTF8StringEncoding)); }
function loop() {
	var got = '';
	say('READY');
	while (true) {
		var at;
		while ((at = got.indexOf('\n')) < 0) {
			var d = input.availableData;
			if (Number(d.length) === 0) return;
			got += text(d);
		}
		var line = got.slice(0, at), told;
		got = got.slice(at + 1);
		try {
			var call = JSON.parse(text($.NSData.alloc.initWithBase64EncodedStringOptions(line, 0)));
			$.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(0));
			told = 'OK ' + b64(does[call[0]]()(call.slice(1)));
		} catch (e) {
			told = 'ERR ' + b64(e.message + (e.errorNumber ? ' (' + e.errorNumber + ')' : ''));
		}
		say(told);
	}
}
loop();`

// ask has the helper run one of macScripts.
func (m *mac) ask(ctx context.Context, name string, args ...string) (string, error) {
	b, err := json.Marshal(append([]string{name}, args...))
	if err != nil {
		return "", err
	}
	s, err := m.call(ctx, string(b))
	if err != nil {
		if err = macError(err.Error(), err); errors.Is(err, errMacPermission) {
			m.again() // macOS tells a program once whether it may
		}
		return "", err
	}
	return strings.TrimSpace(s), nil
}

// errMacPermission says what macOS asks first.
var errMacPermission = errors.New("macOS refused: allow your terminal in System Settings → Privacy & Security → Screen Recording and Accessibility, then try again")

func (m *mac) osa(ctx context.Context, lang, script string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, "osascript", osaArgs(lang, script, args...)...)
	var warned bytes.Buffer // apart: a warning is no part of the answer
	c.Stderr = &warned
	out, err := c.Output()
	if err != nil {
		return "", macError(strings.TrimSpace(warned.String()), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// macError is what a script said went wrong, or else err.
func macError(msg string, err error) error {
	// By their numbers too: the words are in the user's language.
	for _, no := range []string{"not allowed", "assistive", "(-1743)", "(-25211)", "(1002)"} {
		if strings.Contains(msg, no) {
			return errMacPermission
		}
	}
	if msg == "" || msg == err.Error() {
		return err
	}
	return errors.New(msg)
}

// osaArgs are osascript's: after "--" a value that starts with a dash ("- milk",
// a point left of the main screen) is no option.
func osaArgs(lang, script string, args ...string) []string {
	return append([]string{"-l", lang, "-e", script, "--"}, args...)
}

// macProgJS is a function: the file name of a process's program, which macOS
// does not translate as it does the name it gives a window's owner.
const macProgJS = `
var progs = {};
function prog(pid) {
	if (!(pid in progs)) {
		var a = $.NSRunningApplication.runningApplicationWithProcessIdentifier(pid), u = a.isNil() ? a : a.bundleURL;
		if (!a.isNil() && u.isNil()) u = a.executableURL;
		progs[pid] = u.isNil() ? '' : (ObjC.unwrap(u.lastPathComponent) || '').replace(/\.app$/, '');
	}
	return progs[pid];
}`

// macWindowsJS lists the windows on screen, front to back, then the others
// (D223): in the Dock, hidden, or on another Space. An app keeps hidden
// helper windows too: one off the screen counts when it has a title, a
// window's size and a regular app (one with a Dock icon). active is the
// process that takes the keys.
const macWindowsJS = `ObjC.import('CoreGraphics');
ObjC.import('AppKit');` + macProgJS + `
function run(argv) {
	function list(opt) { return ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo(opt, 0))) || []; }
	var out = [], seen = {}, regular = {};
	function add(w, away) {
		var b = w.kCGWindowBounds || {};
		seen[w.kCGWindowNumber] = true;
		out.push({id: String(w.kCGWindowNumber), app: w.kCGWindowOwnerName || '', prog: prog(w.kCGWindowOwnerPID || 0), title: w.kCGWindowName || '', pid: w.kCGWindowOwnerPID || 0, away: away,
			x: Math.round(b.X || 0), y: Math.round(b.Y || 0), w: Math.round(b.Width || 0), h: Math.round(b.Height || 0)});
	}
	function isRegular(pid) {
		if (!(pid in regular)) {
			var a = $.NSRunningApplication.runningApplicationWithProcessIdentifier(pid);
			regular[pid] = !a.isNil() && Number(a.activationPolicy) === 0;
		}
		return regular[pid];
	}
	list(1 | 16).forEach(function (w) { if (w.kCGWindowLayer === 0) add(w, false); });
	list(16).forEach(function (w) {
		var b = w.kCGWindowBounds || {};
		if (w.kCGWindowLayer !== 0 || seen[w.kCGWindowNumber] || !w.kCGWindowName || !(w.kCGWindowAlpha > 0)) return;
		if (!(b.Width >= 100 && b.Height >= 100) || !isRegular(w.kCGWindowOwnerPID)) return;
		add(w, true);
	});
	var f = $.NSWorkspace.sharedWorkspace.frontmostApplication;
	return JSON.stringify({active: f.isNil() ? 0 : Number(f.processIdentifier), windows: out});
}`

type macWindow struct {
	Window
	PID int `json:"pid"`
}

// list is the windows, and the process that takes the keys, 0 unknown.
func (m *mac) list(ctx context.Context) (ws []macWindow, active int, err error) {
	s, err := m.ask(ctx, "windows")
	if err != nil {
		return nil, 0, err
	}
	var r struct {
		Active  int
		Windows []macWindow
	}
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		return nil, 0, err
	}
	for i, w := range r.Windows {
		r.Windows[i].App, r.Windows[i].Title = clean(w.App), clean(w.Title)
	}
	return r.Windows, r.Active, nil
}

func (m *mac) Windows(ctx context.Context) ([]Window, error) {
	ws, _, err := m.list(ctx)
	out := make([]Window, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.Window)
	}
	return out, err
}

func (m *mac) window(ctx context.Context, id string) (macWindow, error) {
	ws, _, err := m.list(ctx)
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

func (m *mac) Place(ctx context.Context, id string) (Window, error) {
	w, err := m.window(ctx, id)
	return w.Window, err
}

func (m *mac) Shot(ctx context.Context, id string) (Shot, error) {
	if err := checkID(id); err != nil {
		return Shot{}, err
	}
	w, err := m.window(ctx, id)
	if err != nil {
		return Shot{}, err
	}
	return m.capture(ctx, w.Window, MaxWidth, "-o", "-l"+id)
}

// capture is a picture of w, as screencapture's args say.
func (m *mac) capture(ctx context.Context, w Window, most int, args ...string) (Shot, error) {
	dir, err := os.MkdirTemp("", "imux-shot-")
	if err != nil {
		return Shot{}, err
	}
	defer os.RemoveAll(dir)
	// Through TIFF: screencapture takes 150 ms longer to write a PNG.
	raw, f := filepath.Join(dir, "w.tiff"), filepath.Join(dir, "w.png")
	if out, err := exec.CommandContext(ctx, "screencapture", append(append([]string{"-x", "-t", "tiff"}, args...), raw)...).CombinedOutput(); err != nil {
		if len(out) == 0 {
			return Shot{}, errMacPermission
		}
		return Shot{}, errors.New(strings.TrimSpace(string(out)))
	}
	// A Retina picture has two pixels a point: back to points, at most
	// most.
	if out, err := exec.CommandContext(ctx, "sips", "-s", "format", "png", "--resampleWidth", strconv.Itoa(max(min(w.W, most), 1)), raw, "--out", f).CombinedOutput(); err != nil {
		return Shot{}, fmt.Errorf("the picture: %w %s", err, clean(string(out)))
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return Shot{}, err
	}
	return shotOf(b, w)
}

// macStackJS lists what is drawn on the screen, front to back, and the
// screens, the main one first. What the window server draws itself (the menu
// bar's back, the pointer) and what is under the ordinary windows (the
// desktop) are left out. Not AppKit's list of screens: a program that stays
// open is not told there of one plugged in.
const macStackJS = `ObjC.import('CoreGraphics');
ObjC.import('AppKit');
ObjC.bindFunction('CGPreflightScreenCaptureAccess', ['bool', []]);
ObjC.bindFunction('CGGetActiveDisplayList', ['int', ['unsigned int', 'void *', 'void *']]);` + macProgJS + `
function ints(data) {
	var out = [], bits = 0, n = 0;
	ObjC.unwrap(data.base64EncodedStringWithOptions(0)).replace(/=/g, '').split('').forEach(function (c) {
		bits = (bits << 6 | 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/'.indexOf(c)) & 0xffff;
		if ((n += 6) >= 8) out.push(bits >> (n -= 8) & 255);
	});
	return out.map(function (b, i) { return i % 4 ? 0 : (b | out[i + 1] << 8 | out[i + 2] << 16 | out[i + 3] << 24) >>> 0; })
		.filter(function (b, i) { return i % 4 === 0; });
}
function run() {
	// Else there are no titles, and a picture of the wallpaper only.
	if (!$.CGPreflightScreenCaptureAccess()) throw new Error('not allowed to see the screen');
	var ws = [], ids = $.NSMutableData.dataWithLength(4 * 32), count = $.NSMutableData.dataWithLength(4);
	(ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo(1 | 16, 0))) || []).forEach(function (w) {
		var b = w.kCGWindowBounds || {};
		if (w.kCGWindowLayer < 0 || w.kCGWindowOwnerName === 'Window Server' || !(w.kCGWindowAlpha > 0)) return;
		ws.push({id: String(w.kCGWindowNumber), app: w.kCGWindowOwnerName || '', prog: prog(w.kCGWindowOwnerPID || 0), title: w.kCGWindowName || '', over: w.kCGWindowLayer > 0 || w.kCGWindowAlpha < 1,
			x: Math.round(b.X || 0), y: Math.round(b.Y || 0), w: Math.round(b.Width || 0), h: Math.round(b.Height || 0)});
	});
	if ($.CGGetActiveDisplayList(32, ids.mutableBytes, count.mutableBytes) !== 0) throw new Error('the screens are not told');
	var screens = ints(ids).slice(0, ints(count)[0]).map(function (id) {
		var b = $.CGDisplayBounds(id);
		return {id: 'screen', x: Math.round(b.origin.x), y: Math.round(b.origin.y), w: Math.round(b.size.width), h: Math.round(b.size.height)};
	});
	return JSON.stringify({windows: ws, screens: screens});
}`

func (m *mac) Stack(ctx context.Context) ([]Window, Window, error) {
	s, err := m.ask(ctx, "stack")
	if err != nil {
		return nil, Window{}, err
	}
	var r struct{ Windows, Screens []Window }
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		return nil, Window{}, err
	}
	for i, w := range r.Windows {
		r.Windows[i].App, r.Windows[i].Title = clean(w.App), clean(w.Title)
	}
	scr, err := screenOf(r.Windows, r.Screens)
	return r.Windows, scr, err
}

func (m *mac) ShotScreen(ctx context.Context, w Window) (Shot, error) {
	return m.capture(ctx, w, MaxScreen, fmt.Sprintf("-R%d,%d,%d,%d", w.X, w.Y, w.W, w.H))
}

// macAppsJS lists the programs in the folders argv.
const macAppsJS = `ObjC.import('Foundation');
function run(argv) {
	var fm = $.NSFileManager.defaultManager, out = [];
	argv.forEach(function (d) {
		(ObjC.deepUnwrap(fm.contentsOfDirectoryAtPathError(d, null)) || []).forEach(function (n) {
			if (!/\.app$/.test(n)) return;
			out.push({id: d + '/' + n, name: n.slice(0, -4), alt: (ObjC.unwrap(fm.displayNameAtPath(d + '/' + n)) || '').replace(/\.app$/, '')});
		});
	});
	return JSON.stringify(out);
}`

func (m *mac) Apps(ctx context.Context) ([]App, error) {
	dirs := []string{
		"/Applications", "/Applications/Utilities", "/System/Applications", "/System/Applications/Utilities",
		"/System/Cryptexes/App/System/Applications", "/System/Library/CoreServices", // Safari; Finder
	}
	if h, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(h, "Applications"))
	}
	s, err := m.ask(ctx, "apps", dirs...)
	if err != nil {
		return nil, err
	}
	var as []App
	return as, json.Unmarshal([]byte(s), &as)
}

func (m *mac) Launch(ctx context.Context, a App) error {
	if !filepath.IsAbs(a.ID) {
		return errors.New("not a program's folder")
	}
	if out, err := exec.CommandContext(ctx, "open", a.ID).CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return nil
}

// macFocusJS brings a window to the front: argv is its process, title and
// place. System Events knows only this Space's windows and the minimized
// ones, so one on another Space is looked for again after its app came to
// the front, which goes there. An app may add to the title there
// ("Inbox - Google Chrome"), so a title that starts so, or the same place,
// will do; the caller checks which window is in front.
const macFocusJS = `function run(argv) {
	var p = Application('System Events').processes.whose({unixId: parseInt(argv[0], 10)})[0];
	var title = argv[1], at = argv.slice(2).map(Number);
	function name(w) { try { return w.name() || ''; } catch (e) { return ''; } }
	function there(w) {
		try {
			var a = w.position().concat(w.size());
			return a.every(function (v, i) { return Math.abs(v - at[i]) < 2; });
		} catch (e) { return false; }
	}
	function find() {
		var ws = [];
		try { ws = p.windows(); } catch (e) {}
		return ws.find(function (w) { return name(w) === title && there(w); }) ||
			ws.find(function (w) { return title && name(w) === title; }) ||
			ws.find(function (w) { return title && name(w).indexOf(title) === 0; }) ||
			ws.find(there);
	}
	var w = find();
	if (w) { try { var m = w.attributes.byName('AXMinimized'); if (m.value()) m.value = false; } catch (e) {} }
	p.frontmost = true;
	for (var i = 0; !w && i < 10; i++) { delay(0.1); w = find(); }
	if (w) { try { w.actions.byName('AXRaise').perform(); } catch (e) {} }
	return '';
}`

func (m *mac) Focus(ctx context.Context, id string) error {
	w, err := m.window(ctx, id)
	if err != nil {
		return err
	}
	_, err = m.ask(ctx, "focus", strconv.Itoa(w.PID), w.Title,
		strconv.Itoa(w.X), strconv.Itoa(w.Y), strconv.Itoa(w.W), strconv.Itoa(w.H))
	return err
}

func (m *mac) Front(ctx context.Context) (string, error) {
	ws, active, err := m.list(ctx)
	if err != nil {
		return "", err
	}
	front, under := macFront(ws, active)
	if under == nil {
		return front, nil
	}
	b, err := m.ask(ctx, "key", strconv.Itoa(under.PID))
	if err == nil && macKeyIn(b, under.Window) {
		return under.ID, nil
	}
	return front, nil
}

// macKeyJS is the place and size of the window that takes the keys, of the
// process argv.
const macKeyJS = `function run(argv) {
	var p = Application('System Events').processes.whose({unixId: parseInt(argv[0], 10)})[0];
	var w = p.attributes.byName('AXFocusedWindow').value();
	return JSON.stringify(w.position().concat(w.size()));
}`

// macKeyIn reports whether macKeyJS's answer is w.
func macKeyIn(answer string, w Window) bool {
	var at []float64
	if json.Unmarshal([]byte(answer), &at) != nil || len(at) != 4 {
		return false
	}
	for i, v := range []int{w.X, w.Y, w.W, w.H} {
		if math.Abs(at[i]-float64(v)) >= 2 {
			return false
		}
	}
	return true
}

// macFront is the window in front, of a list front to back: the first of the
// process active's, none when it shows none. An app stays active after its
// last window closed, and the keys go to it, not to the window seen on top.
// A full-screen
// app's toolbar is a window of its own, without a title, along the top of
// the app's window: the window under it is the one in front. Another one
// without a title may be a bubble (a word suggested while typing, D232) or
// the list under a browser's address (D241), which take no keys, or a
// question, which does: under is then the app's window it lies on, in front
// if that has the keys.
func macFront(ws []macWindow, active int) (front string, under *macWindow) {
	if active != 0 {
		ws = slices.DeleteFunc(slices.Clone(ws), func(w macWindow) bool { return w.PID != active || w.Away })
	}
	if len(ws) == 0 || ws[0].Away {
		return "", nil
	}
	f := ws[0]
	if f.Title != "" {
		return f.ID, nil
	}
	for i, w := range ws[1:] {
		if w.Away || w.PID != f.PID {
			break
		}
		if w.Title != "" {
			if f.H <= Bar && w.X == f.X && w.Y == f.Y && w.W == f.W && w.H > f.H {
				return w.ID, nil
			}
			if f.X < w.X+w.W && w.X < f.X+f.W && f.Y < w.Y+w.H && w.Y < f.Y+f.H {
				return f.ID, &ws[i+1]
			}
			break
		}
	}
	return f.ID, nil
}

// macPostJS is a function that fails when macOS would drop the events
// posted, which it does without a word.
const macPostJS = `ObjC.import('CoreGraphics');
ObjC.bindFunction('CGPreflightPostEventAccess', ['bool', []]);
function may() { if (!$.CGPreflightPostEventAccess()) throw new Error('not allowed to post events'); }
function post(e) { $.CGEventPost(0, e); }
`

const macClickJS = macPostJS + `function run(argv) {
	may();
	var p = $.CGPointMake(parseFloat(argv[0]), parseFloat(argv[1]));
	var right = argv[2] === '1', n = argv[3] === '1' ? 2 : 1;
	var down = right ? 3 : 1, up = right ? 4 : 2, btn = right ? 1 : 0;
	post($.CGEventCreateMouseEvent(null, 5, p, 0));
	for (var k = 1; k <= n; k++) {
		var d = $.CGEventCreateMouseEvent(null, down, p, btn);
		$.CGEventSetIntegerValueField(d, 1, k);
		post(d);
		var u = $.CGEventCreateMouseEvent(null, up, p, btn);
		$.CGEventSetIntegerValueField(u, 1, k);
		post(u);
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
	_, err := m.ask(ctx, "click", strconv.Itoa(x), strconv.Itoa(y), flag(right), flag(double))
	return err
}

// macTypeJS types argv's text, each character by itself and not by a key:
// System Events' keystroke types an "a" for what the keyboard's layout does
// not have (an emoji, é).
const macTypeJS = macPostJS + `ObjC.import('Foundation');
ObjC.bindFunction('CGEventKeyboardSetUnicodeString', ['void', ['void *', 'unsigned long', 'void *']]);
function key(code, s) {
	[true, false].forEach(function (down) {
		var e = $.CGEventCreateKeyboardEvent(null, code, down);
		if (s) $.CGEventKeyboardSetUnicodeString(e, s.length, s.dataUsingEncoding($.NSUTF16LittleEndianStringEncoding).bytes);
		post(e);
	});
}
function run(argv) {
	may();
	var s = $(argv[0]);
	for (var i = 0, n = 1; i < Number(s.length); n++) {
		var r = s.rangeOfComposedCharacterSequenceAtIndex(i), c = s.substringWithRange(r);
		if (ObjC.unwrap(c) === '\n') key(36); else key(0, c);
		i = Number(r.location) + Number(r.length);
		if (n % 10 === 0) delay(0.01); // the window reads them meanwhile
	}
	delay(0.05);
	return '';
}`

func (m *mac) Type(ctx context.Context, text string) error {
	_, err := m.ask(ctx, "type", strings.ReplaceAll(text, "\r", ""))
	return err
}

// macKeyCodes are macOS' key codes of the named keys.
var macKeyCodes = map[string]int{
	"enter": 36, "tab": 48, "escape": 53, "backspace": 51, "delete": 117, "up": 126, "down": 125, "left": 123, "right": 124,
	"home": 115, "end": 119, "pageup": 116, "pagedown": 121, "space": 49,
	"f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97, "f7": 98, "f8": 100, "f9": 101, "f10": 109, "f11": 103, "f12": 111,
}

// macLetterCodes are the key codes of a to z where a Latin keyboard has them.
var macLetterCodes = [26]int{0, 11, 8, 2, 14, 3, 5, 4, 34, 38, 40, 37, 46, 45, 31, 35, 12, 15, 1, 17, 32, 9, 13, 7, 16, 6}

// macLatinJS is 1 when the keyboard's layout has Latin letters.
const macLatinJS = `ObjC.import('Carbon');
function run() {
	var l = $.TISCopyCurrentKeyboardLayoutInputSource();
	return ObjC.unwrap(ObjC.castRefToObject($.TISGetInputSourceProperty(l, $.kTISPropertyInputSourceIsASCIICapable))) ? '1' : '0';
}`

// macKeyScript is the AppleScript that presses c: its modifiers are words
// from a fixed list, the key an argument, a key code when code.
func macKeyScript(c Combo, code bool) string {
	var using []string
	for _, m := range c.Mods {
		using = append(using, map[string]string{"ctrl": "control down", "shift": "shift down", "alt": "option down", "cmd": "command down"}[m])
	}
	press := "keystroke (item 1 of argv)"
	if code {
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
	no, code := macKeyCodes[c.Key]
	if !code && len(c.Key) == 1 && c.Key[0] >= 'a' && c.Key[0] <= 'z' {
		// keystroke presses A for a letter the layout does not have (Russian):
		// there macOS reads a shortcut by the Latin keyboard's place.
		if latin, err := m.osa(ctx, "JavaScript", macLatinJS); err == nil && latin == "0" {
			no, code = macLetterCodes[c.Key[0]-'a'], true
		}
	}
	if code {
		arg = strconv.Itoa(no)
	}
	_, err := m.osa(ctx, "AppleScript", macKeyScript(c, code), arg)
	return err
}

const macScrollJS = macPostJS + `function run(argv) {
	may();
	var p = $.CGPointMake(parseFloat(argv[0]), parseFloat(argv[1]));
	post($.CGEventCreateMouseEvent(null, 5, p, 0));
	post($.CGEventCreateScrollWheelEvent2(null, 1, 1, -3 * parseInt(argv[2], 10), 0, 0));
	return '';
}`

func (m *mac) Scroll(ctx context.Context, x, y, n int) error {
	_, err := m.ask(ctx, "scroll", strconv.Itoa(x), strconv.Itoa(y), strconv.Itoa(n))
	return err
}

// macIdleJS is the seconds since the last event of a keyboard or a mouse
// (1: the hardware's state; ~0: any event).
const macIdleJS = `ObjC.import('CoreGraphics');
function run() { return String($.CGEventSourceSecondsSinceLastEventType(1, 0xFFFFFFFF)); }`

func (m *mac) Idle(ctx context.Context) (time.Duration, error) {
	s, err := m.ask(ctx, "idle")
	if err != nil {
		return 0, err
	}
	return idleOf(s, time.Second)
}

// macLockedJS is 1 when the user's session is locked; it has the key only
// then.
const macLockedJS = `ObjC.import('CoreGraphics');
function run() {
	var d = ObjC.deepUnwrap(ObjC.castRefToObject($.CGSessionCopyCurrentDictionary()));
	return d && d.CGSSessionScreenIsLocked ? '1' : '0';
}`

func (m *mac) Locked(ctx context.Context) (bool, error) {
	s, err := m.ask(ctx, "locked")
	return s == "1", err
}
