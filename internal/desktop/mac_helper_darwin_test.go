package desktop

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The helper answers what only looks, call after call, without growing
// (T214.2): with the frameworks imported anew each time it took 4 MB a call.
func TestMacHelper(t *testing.T) {
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stop()
	m := newMac()
	defer m.Close()
	if _, err := m.ask(ctx, "windows"); err != nil {
		t.Skipf("no window server here: %v", err)
	}
	pid := m.h.cmd.Process.Pid
	size := func() int {
		out, _ := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
		n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
		return n / 1024
	}
	before := size()
	for range 60 {
		if _, _, err := m.list(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Locked(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Idle(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if m.h.cmd.Process.Pid != pid {
		t.Fatal("the helper was replaced")
	}
	if after := size(); before == 0 || after > before+100 {
		t.Errorf("the helper grew from %d to %d MB in 180 calls", before, after)
	}

	// Data stays data, whatever it holds; an error is told, and the next
	// call is answered.
	if _, err := m.ask(ctx, "apps", "/no/çiğ '\"\n\u2028 😀"); err != nil {
		t.Errorf("a folder that is not there: %v", err)
	}
	if _, err := m.ask(ctx, "nothing"); err == nil {
		t.Error("a call there is not was answered")
	}
	if as, err := m.Apps(ctx); err != nil || len(as) < 5 {
		t.Errorf("%d programs, %v", len(as), err)
	}
}

// The screens are AppKit's, which a program that stays open cannot ask.
func TestMacScreens(t *testing.T) {
	ctx := context.Background()
	m := newMac()
	defer m.Close()
	if is, err := m.Locked(ctx); err == nil && is {
		t.Skip("the screen is locked: macOS tells of none while it is off")
	}
	s, err := m.ask(ctx, "stack")
	if err != nil {
		t.Skipf("no picture allowed here: %v", err)
	}
	var got struct{ Screens []Window }
	if err := json.Unmarshal([]byte(s), &got); err != nil {
		t.Fatal(err)
	}
	s, err = m.osa(ctx, "JavaScript", `ObjC.import('AppKit');
function run() {
	var all = $.NSScreen.screens, out = [], top = 0;
	for (var i = 0; i < all.count; i++) {
		var f = all.objectAtIndex(i).frame;
		if (i === 0) top = f.size.height;
		out.push({id: 'screen', x: f.origin.x, y: top - f.origin.y - f.size.height, w: f.size.width, h: f.size.height});
	}
	return JSON.stringify(out);
}`)
	var want []Window
	if err != nil || json.Unmarshal([]byte(s), &want) != nil {
		t.Fatalf("AppKit's screens: %q, %v", s, err)
	}
	if len(got.Screens) != len(want) || len(want) == 0 || got.Screens[0] != want[0] {
		t.Errorf("screens %+v, want %+v", got.Screens, want)
	}
}
