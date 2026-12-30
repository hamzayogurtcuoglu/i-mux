package desktop

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// formScript is a window with a File menu whose x is Exit, a text box, and a
// red strip. It writes to its log what reaches them, and the text beside it.
const formScript = `param($log)
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
function say($s) { [IO.File]::AppendAllText($log, $s + [char]10) }
$f = New-Object Windows.Forms.Form
$f.Text = 'i-mux test window'; $f.StartPosition = 'Manual'; $f.Location = New-Object Drawing.Point(60,60); $f.Size = New-Object Drawing.Size(520,400)
$t = New-Object Windows.Forms.TextBox; $t.Multiline = $true; $t.Dock = 'Fill'
$p = New-Object Windows.Forms.Panel; $p.Dock = 'Bottom'; $p.Height = 120; $p.BackColor = [Drawing.Color]::Red
$p.add_MouseDown({ say ('mouse ' + $_.Button) })
$m = New-Object Windows.Forms.MainMenu; $i = $m.MenuItems.Add('&File'); $i.add_Popup({ say 'menu' }); [void]$i.MenuItems.Add('E&xit')
$f.Controls.Add($t); $f.Controls.Add($p); $f.Menu = $m
$k = New-Object Windows.Forms.Timer; $k.Interval = 100; $k.add_Tick({ [IO.File]::WriteAllText($log + '.text', $t.Text) }); $k.Start()
$f.add_Shown({ $t.Focus() })
[Windows.Forms.Application]::Run($f)
`

// TestDesktopHere works in a window of its own on a real desktop (M211). It
// takes the mouse and the keyboard, so it runs in CI only.
func TestDesktopHere(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("takes the mouse and the keyboard: CI only")
	}
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Minute)
	defer stop()
	p, err := startPS(ctx, "powershell.exe", "")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	short, end := context.WithTimeout(ctx, 200*time.Millisecond)
	if _, err := p.call(short, "Start-Sleep 1; 'late'"); err == nil {
		t.Error("a stopped call was answered")
	}
	end()
	if s, err := p.call(ctx, "'next'"); err != nil || s != "next" {
		t.Fatalf("after a stopped call: %q, %v", s, err)
	}

	dir := t.TempDir()
	script, log := filepath.Join(dir, "form.ps1"), filepath.Join(dir, "log")
	if err := os.WriteFile(script, []byte(formScript), 0o600); err != nil {
		t.Fatal(err)
	}
	form := exec.Command("powershell.exe", "-NoProfile", "-STA", "-ExecutionPolicy", "Bypass", "-File", script, log)
	if err := form.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = form.Process.Kill(); _ = form.Wait() }()
	// until polls what is read of file for want.
	until := func(file, want string) string {
		got := ""
		for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(100 * time.Millisecond) {
			b, _ := os.ReadFile(file)
			if got = strings.TrimSpace(string(b)); got == want {
				break
			}
		}
		return got
	}
	var w Window
	for limit := time.Now().Add(time.Minute); w.ID == ""; time.Sleep(200 * time.Millisecond) {
		ws, err := p.Windows(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range ws {
			if v.Title == "i-mux test window" {
				w = v
			}
		}
		if time.Now().After(limit) {
			t.Fatal("the test's window did not open")
		}
	}
	// Brought to the front twice: what is typed goes to the text, not to its menu.
	for range 2 {
		if err := p.Focus(ctx, w.ID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	if id, err := p.Front(ctx); err != nil || id != w.ID {
		t.Fatalf("in front is %s, %v, want %s", id, err, w.ID)
	}
	if err := p.Type(ctx, "fx çiğ 😀"); err != nil {
		t.Fatal(err)
	}
	if got := until(log+".text", "fx çiğ 😀"); got != "fx çiğ 😀" {
		t.Errorf("the text is %q", got)
	}

	// A click on what the picture shows, its buttons swapped too.
	sh, err := p.Shot(ctx, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(sh.PNG))
	if err != nil {
		t.Fatal(err)
	}
	rx, ry := -1, -1
	for y := 0; y < img.Bounds().Dy() && rx < 0; y++ {
		for x := range img.Bounds().Dx() {
			if r, g, b, _ := img.At(x, y).RGBA(); r > 0xf000 && g < 0x1000 && b < 0x1000 {
				rx, ry = x+10, y+10
				break
			}
		}
	}
	if rx < 0 {
		t.Fatal("no red in the picture")
	}
	x, y := sh.Screen(rx, ry)
	swap := windows.NewLazySystemDLL("user32.dll").NewProc("SwapMouseButton")
	defer func() { _, _, _ = swap.Call(0) }()
	want := ""
	for _, swapped := range []uintptr{0, 1} {
		_, _, _ = swap.Call(swapped)
		for _, right := range []bool{false, true} {
			if err := p.Click(ctx, x, y, right, false); err != nil {
				t.Fatal(err)
			}
			b := "Left"
			if right {
				b = "Right"
			}
			want = strings.TrimSpace(want + "\nmouse " + b)
			if got := until(log, want); got != want {
				t.Fatalf("swapped %s: the window got %q, want %q", strconv.Itoa(int(swapped)), got, want)
			}
		}
	}
}

// Windows' own Settings is told by its app's id, not by a title in the
// user's language, minimized too (T213.1). It opens Settings: CI only.
func TestSettingsHere(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("opens Settings: CI only")
	}
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stop()
	p, err := startPS(ctx, "powershell.exe", "")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := exec.Command("cmd.exe", "/c", "start", "ms-settings:").Run(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = exec.Command("taskkill.exe", "/f", "/im", "SystemSettings.exe").Run() }()
	// settings waits for its window, on screen or away.
	settings := func(away bool) Window {
		var ws []Window
		for limit := time.Now().Add(40 * time.Second); time.Now().Before(limit); time.Sleep(200 * time.Millisecond) {
			if ws, err = p.Windows(ctx); err != nil {
				t.Fatal(err)
			}
			for _, w := range ws {
				if w.App == "ApplicationFrameHost (SystemSettings)" && w.Away == away {
					return w
				}
			}
		}
		t.Fatalf("no window of Settings, away %v, in %+v", away, ws)
		return Window{}
	}
	id, err := strconv.ParseUint(settings(false).ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("ShowWindow").Call(uintptr(id), 6) // minimize
	settings(true)
}

// Control Panel is a folder of File Explorer's, told by the folder's id, not
// by a title in the user's language (T215.4). It opens windows: CI only.
func TestControlPanelHere(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("opens Control Panel: CI only")
	}
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Minute)
	defer stop()
	p, err := startPS(ctx, "powershell.exe", "")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	defer func() {
		_, _ = p.call(ctx, "(New-Object -ComObject Shell.Application).Windows() | ForEach-Object { $_.Quit() }")
	}()
	seen := map[string]bool{}
	ws, err := p.Windows(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range ws {
		seen[w.ID] = true
	}
	for _, c := range []struct{ open, app string }{
		{t.TempDir(), "explorer"},
		{"shell:ControlPanelFolder", "explorer (Control Panel)"},
		{"shell:ConnectionsFolder", "explorer (Control Panel)"},
	} {
		if err := exec.Command("cmd.exe", "/c", "start", "explorer.exe", c.open).Run(); err != nil {
			t.Fatal(err)
		}
		// A window is told as File Explorer's until its folder is there.
		id, got := "", ""
		for limit := time.Now().Add(30 * time.Second); time.Now().Before(limit) && got != c.app; time.Sleep(200 * time.Millisecond) {
			if ws, err = p.Windows(ctx); err != nil {
				t.Fatal(err)
			}
			for _, w := range ws {
				if !seen[w.ID] && strings.HasPrefix(w.App, "explorer") {
					id, got = w.ID, w.App
				}
			}
		}
		if got != c.app {
			t.Fatalf("%s is told as %q, want %q, in %+v", c.open, got, c.app, ws)
		}
		seen[id] = true
		on, _, err := p.Stack(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range on {
			if w.ID == id && w.App != c.app {
				t.Errorf("%s is told as %q in the stack", c.open, w.App)
			}
		}
	}
}
