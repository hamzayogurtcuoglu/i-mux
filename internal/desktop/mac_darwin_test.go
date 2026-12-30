package desktop

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// macTestApp is an app that writes what reaches it to its log and its text
// beside it: a text view over a red strip, or, as "bare", no window at all.
// Cmd+L shows a tall list over the text, as a browser does under its address:
// a window without a title, which takes no keys.
// As "layout" it picks the keyboard's.
const macTestApp = `#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
static NSString *lg;
static void say(NSString *s) { FILE *f = fopen(lg.UTF8String, "a"); fprintf(f, "%s\n", s.UTF8String); fclose(f); }
@interface Red : NSView @end
@implementation Red
- (void)drawRect:(NSRect)r { [[NSColor colorWithSRGBRed:1 green:0 blue:0 alpha:1] set]; NSRectFill(self.bounds); }
- (void)mouseDown:(NSEvent *)e { say(@"left"); }
- (void)rightMouseDown:(NSEvent *)e { say(@"right"); }
@end
int main(int c, const char **v) { @autoreleasepool {
	if (!strcmp(v[1], "layout")) {
		NSArray *l = CFBridgingRelease(TISCreateInputSourceList((__bridge CFDictionaryRef)@{(__bridge id)kTISPropertyInputSourceID: @(v[2])}, true));
		if (!l.count) return 1;
		TISInputSourceRef s = (__bridge TISInputSourceRef)l[0];
		return TISEnableInputSource(s) || TISSelectInputSource(s);
	}
	lg = @(v[2]);
	NSApplication *app = NSApplication.sharedApplication;
	[app setActivationPolicy:NSApplicationActivationPolicyRegular];
	NSTextView *t = nil;
	if (strcmp(v[1], "bare")) {
		NSWindow *w = [[NSWindow alloc] initWithContentRect:NSMakeRect(100, 300, 500, 360) styleMask:3 backing:NSBackingStoreBuffered defer:NO];
		w.title = @"i-mux test window";
		t = [[NSTextView alloc] initWithFrame:NSMakeRect(0, 120, 500, 240)];
		t.automaticQuoteSubstitutionEnabled = t.automaticDashSubstitutionEnabled = t.automaticSpellingCorrectionEnabled = t.automaticTextReplacementEnabled = NO;
		[w.contentView addSubview:t];
		[w.contentView addSubview:[[Red alloc] initWithFrame:NSMakeRect(0, 0, 500, 120)]];
		[w makeKeyAndOrderFront:nil];
		[w makeFirstResponder:t];
	}
	NSWindow *list = [[NSWindow alloc] initWithContentRect:NSMakeRect(130, 320, 400, 300) styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
	[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *e) {
		if (e.modifierFlags & NSEventModifierFlagCommand && [e.characters isEqual:@"l"]) [list orderFront:nil];
		if (e.modifierFlags & NSEventModifierFlagCommand) say([@"cmd+" stringByAppendingString:e.characters]);
		return e;
	}];
	[NSTimer scheduledTimerWithTimeInterval:0.1 repeats:YES block:^(NSTimer *x) {
		[(t ? t.string : @"") writeToFile:[lg stringByAppendingString:@".text"] atomically:YES encoding:NSUTF8StringEncoding error:nil];
	}];
	[app run];
} return 0; }
`

// TestDesktopHere works in a window of its own on a real desktop (M212). It
// takes the mouse and the keyboard, so it runs in CI only.
func TestDesktopHere(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("takes the mouse and the keyboard: CI only")
	}
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Minute)
	defer stop()
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "app.m"), filepath.Join(dir, "app")
	if err := os.WriteFile(src, []byte(macTestApp), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("clang", "-fobjc-arc", "-framework", "Cocoa", "-framework", "Carbon", src, "-o", bin).CombinedOutput(); err != nil {
		t.Fatalf("the test's app: %v\n%s", err, out)
	}
	m := newMac()
	defer m.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// run starts the app, which has begun once its text is there.
	run := func(kind string) (log string, pid int) {
		log = filepath.Join(dir, kind)
		c := exec.Command(bin, kind, log)
		must(c.Start())
		t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
		for limit := time.Now().Add(time.Minute); ; time.Sleep(100 * time.Millisecond) {
			if _, err := os.Stat(log + ".text"); err == nil {
				return log, c.Process.Pid
			}
			if time.Now().After(limit) {
				t.Fatal("the test's app did not start")
			}
		}
	}
	// until polls a file for want.
	until := func(file, want string) {
		t.Helper()
		got := ""
		for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(100 * time.Millisecond) {
			b, _ := os.ReadFile(file)
			if got = strings.TrimSuffix(string(b), "\n"); got == want {
				return
			}
		}
		t.Fatalf("the app got %q, want %q", got, want)
	}
	inFront := func(want string) {
		t.Helper()
		id, err := "", error(nil)
		for limit := time.Now().Add(10 * time.Second); time.Now().Before(limit); time.Sleep(100 * time.Millisecond) {
			if id, err = m.Front(ctx); err == nil && id == want {
				return
			}
		}
		t.Fatalf("in front is %q, %v, want %q", id, err, want)
	}

	log, pid := run("window")
	var w Window
	for limit := time.Now().Add(20 * time.Second); w.Title != "i-mux test window" || w.Prog != "app"; time.Sleep(200 * time.Millisecond) {
		ws, _, err := m.list(ctx)
		must(err)
		for _, v := range ws {
			if v.PID == pid {
				w = v.Window
			}
		}
		if time.Now().After(limit) {
			t.Fatalf("the test's window is %+v", w)
		}
	}
	must(m.Focus(ctx, w.ID))
	inFront(w.ID)

	// What no keyboard has, on one without Latin letters; a dash in front.
	if out, err := exec.Command(bin, "layout", "com.apple.keylayout.Russian").CombinedOutput(); err != nil {
		t.Fatalf("the Russian layout: %v %s", err, out)
	}
	defer func() { _ = exec.Command(bin, "layout", "com.apple.keylayout.US").Run() }()
	time.Sleep(time.Second)
	text := "- çiğ “q” — é 😀 👨\u200d👩\u200d👧\nПривет"
	must(m.Type(ctx, text))
	until(log+".text", text)
	must(m.Key(ctx, Combo{Mods: []string{"cmd"}, Key: "s"}))
	until(log, "cmd+s")

	// A stopped call stops the typing (T214.2).
	short, end := context.WithTimeout(ctx, 500*time.Millisecond)
	if err := m.Type(short, strings.Repeat("x", 2000)); err == nil {
		t.Error("2000 letters in half a second")
	}
	end()
	time.Sleep(time.Second)
	got, _ := os.ReadFile(log + ".text")
	time.Sleep(time.Second)
	if later, _ := os.ReadFile(log + ".text"); len(later) != len(got) || len(got) > len(text)+1900 {
		t.Errorf("stopped, it typed on: %d characters, then %d", len(got)-len(text), len(later)-len(text))
	}

	// A click on what the picture shows.
	sh, err := m.Shot(ctx, w.ID)
	must(err)
	img, err := png.Decode(bytes.NewReader(sh.PNG))
	must(err)
	b, rx, ry := img.Bounds(), -1, -1
	for y := b.Dy() / 2; y < b.Dy() && rx < 0; y++ { // under the close button, red too
		if r, g, b, _ := img.At(100, y).RGBA(); r > 0xe000 && g < 0x4000 && b < 0x4000 {
			rx, ry = 100, y+10
		}
	}
	if rx < 0 {
		t.Fatal("no red in the picture")
	}
	x, y := sh.Screen(rx, ry)
	must(m.Click(ctx, x, y, false, false))
	until(log, "cmd+s\nleft")
	must(m.Click(ctx, x, y, true, false))
	until(log, "cmd+s\nleft\nright")
	if err := m.Click(ctx, -30, y, false, false); err != nil { // another screen's
		t.Errorf("a click left of the main screen: %v", err)
	}

	// A tall list over the window, which keeps the keys (T215.1).
	must(m.Key(ctx, Combo{Mods: []string{"cmd"}, Key: "l"}))
	until(log, "cmd+s\nleft\nright\ncmd+l")
	for limit := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		ws, _, err := m.list(ctx)
		must(err)
		if len(ws) > 0 && ws[0].PID == pid && ws[0].Title == "" && ws[0].H == 300 {
			break
		}
		if time.Now().After(limit) {
			t.Fatalf("no list in front: %+v", ws)
		}
	}
	if id, err := m.Front(ctx); err != nil || id != w.ID {
		t.Errorf("under a list, in front is %q, %v, want %q", id, err, w.ID)
	}
	must(m.Type(ctx, "!"))
	until(log+".text", string(got)+"!")

	// An app without a window takes the keys: the window is not in front.
	_, bare := run("bare")
	out, err := exec.Command("osascript", "-e", fmt.Sprintf(`tell application "System Events" to set frontmost of (first process whose unix id is %d) to true`, bare)).CombinedOutput()
	if err != nil {
		t.Fatalf("the app without a window: %v %s", err, out)
	}
	inFront("")
	must(m.Focus(ctx, w.ID))
	inFront(w.ID)
}
