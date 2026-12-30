package desktop

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestParseStack(t *testing.T) {
	ws, scr, err := parseStack("0\tscreen\t-1920\t0\t1920\t1080\t0\t\n7\texplorer\t0\t1040\t1920\t40\t1\t\n5\tchrome\t0\t0\t900\t700\t0\tMail\n")
	if err != nil || scr != (Window{ID: "screen", X: -1920, W: 1920, H: 1080}) {
		t.Fatalf("the screen %+v, %v", scr, err)
	}
	if want := []Window{{ID: "7", App: "explorer", Y: 1040, W: 1920, H: 40, Over: true}, {ID: "5", App: "chrome", Title: "Mail", W: 900, H: 700}}; !reflect.DeepEqual(ws, want) {
		t.Errorf("the windows %+v", ws)
	}
	if _, _, err := parseStack(""); err == nil {
		t.Error("no screen is no error")
	}
}

func TestStacked(t *testing.T) {
	if got := stacked("_NET_CLIENT_LIST_STACKING(WINDOW): window id # 0x1400003, 0x2A"); !reflect.DeepEqual(got, []string{"42", "20971523"}) {
		t.Errorf("stacked = %v", got)
	}
}

func TestScreenOf(t *testing.T) {
	two := []Window{{ID: "a", W: 100, H: 100}, {ID: "b", X: 100, W: 100, H: 100}}
	ws := []Window{{W: 10, H: 10, Over: true}, {X: 120, W: 50, H: 50}, {W: 50, H: 50}}
	if s, err := screenOf(ws, two); err != nil || s.ID != "b" {
		t.Errorf("screenOf = %+v, %v", s, err)
	}
	if s, err := screenOf(nil, two); err != nil || s.ID != "a" {
		t.Errorf("with no window: %+v, %v", s, err)
	}
	if _, err := screenOf(ws, nil); err == nil {
		t.Error("no screens is no error")
	}
}

func TestParseDesktop(t *testing.T) {
	for in, want := range map[string]App{
		"[Desktop Entry]\nType=Application\nName=Files\nName[tr]=Dosyalar\nName[de]=Dateien\nExec=nautilus %U\n[Desktop Action x]\nName=New Window\n": {Name: "Files", Alt: "Dosyalar"},
		"[Desktop Entry]\nType=Application\nName=x\nNoDisplay=true\n":                                                                                 {},
		"[Desktop Entry]\nType=Application\nName=htop\nTerminal=true\n":                                                                               {},
		"[Desktop Entry]\nType=Link\nName=x\n":                                                                                                        {},
		"[Desktop Entry]\nType=Application\n":                                                                                                         {},
	} {
		a, ok := parseDesktop(in, "tr")
		if ok != (want.Name != "") || ok && a != want {
			t.Errorf("%q: %+v, %v", in, a, ok)
		}
	}
}

// TestScreenHere asks this system what it draws and which programs it has;
// it starts none. Nothing of what is open is logged but numbers.
func TestScreenHere(t *testing.T) {
	t.Setenv("IMUX_DESKTOP_FAKE", "")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	d, err := Open(ctx)
	if err != nil {
		t.Skip(err)
	}
	defer d.Close()
	as, err := d.Apps(ctx)
	if err != nil {
		t.Errorf("Apps: %v", err)
	}
	t.Logf("%d programs", len(as))
	if is, err := d.Locked(ctx); err == nil && is {
		t.Skip("the screen is locked: macOS tells of none while it is off")
	}
	ws, scr, err := d.Stack(ctx)
	if err != nil {
		if _, x := d.(*x11); x {
			t.Skip(err) // xprop, or a window manager
		}
		t.Fatalf("Stack: %v", err)
	}
	if scr.W < 100 || scr.H < 100 {
		t.Errorf("the screen %+v", scr)
	}
	t.Logf("%d windows on a screen of %dx%d", len(ws), scr.W, scr.H)
	sh, err := d.ShotScreen(ctx, scr)
	if err != nil {
		if locked, _ := d.Locked(ctx); locked || os.Getenv("CI") == "" {
			t.Skipf("no picture (locked %v, or not allowed): %v", locked, err)
		}
		t.Fatalf("ShotScreen: %v", err)
	}
	if w, err := pngWidth(sh.PNG); err != nil || w > MaxScreen || w < 100 || sh.Win != scr {
		t.Errorf("a picture %d wide of %+v, %v", w, sh.Win, err)
	}
}
