package clipimage

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

var png = []byte("\x89PNG\r\n\x1a\nfake")

func reader(t *testing.T, goos string, env map[string]string, tools []string, answer func(name string, args []string) ([]byte, error)) *Reader {
	t.Helper()
	return &Reader{
		Dir: t.TempDir(), GOOS: goos,
		Getenv: func(k string) string { return env[k] },
		LookPath: func(n string) (string, error) {
			for _, x := range tools {
				if x == n {
					return "/usr/bin/" + n, nil
				}
			}
			return "", errors.New("no")
		},
		Output:   func(_ context.Context, name string, args ...string) ([]byte, error) { return answer(name, args) },
		ReadFile: func(string) ([]byte, error) { return []byte("Linux version 6.1 (gcc)"), nil },
		Now:      func() time.Time { return time.Date(2026, 11, 8, 15, 30, 0, 0, time.UTC) },
	}
}

func TestX11AndWayland(t *testing.T) {
	testutil.SkipOnWindows(t, "X11 and Wayland clipboard tools as sh scripts")
	ctx := context.Background()
	for _, c := range []struct {
		env  map[string]string
		tool string
	}{{map[string]string{"DISPLAY": ":0"}, "xclip"}, {map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "wl-paste"}} {
		var asked []string
		r := reader(t, "linux", c.env, []string{c.tool}, func(name string, args []string) ([]byte, error) {
			a := strings.Join(args, " ")
			asked = append(asked, name+" "+a)
			switch {
			case strings.Contains(a, "TARGETS") || strings.Contains(a, "--list-types"):
				return []byte("TARGETS\nimage/png\ntext/plain\n"), nil
			case strings.Contains(a, "image/png"):
				return png, nil
			}
			return nil, errors.New("unexpected")
		})
		if src, _ := r.Source(); src != c.tool {
			t.Fatalf("%s: source %q", c.tool, src)
		}
		got, err := r.Read(ctx)
		if err != nil || len(got) != 1 || filepath.Base(got[0]) != "20261108-153000-1.png" {
			t.Fatalf("%s: %v %v (asked %q)", c.tool, got, err, asked)
		}
		// A second paste of the same second is another file.
		got2, _ := r.Read(ctx)
		if len(got2) != 1 || filepath.Base(got2[0]) != "20261108-153000-2.png" {
			t.Fatalf("%s: second paste %v", c.tool, got2)
		}
		if b, _ := os.ReadFile(got[0]); string(b) != string(png) {
			t.Fatalf("%s: content", c.tool)
		}
		if fi, _ := os.Stat(got[0]); testutil.ModesApply && fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s: mode %v", c.tool, fi.Mode().Perm())
		}
	}
	// Copied files (text/uri-list) are used where they are; text alone is no image.
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a b.png"), filepath.Join(dir, "notes.txt")
	for _, p := range []string{a, b} {
		_ = os.WriteFile(p, png, 0o644)
	}
	r := reader(t, "linux", map[string]string{"DISPLAY": ":0"}, []string{"xclip"}, func(name string, args []string) ([]byte, error) {
		a2 := strings.Join(args, " ")
		if strings.Contains(a2, "TARGETS") {
			return []byte("TARGETS\ntext/uri-list\n"), nil
		}
		return []byte("file://" + strings.ReplaceAll(a, " ", "%20") + "\r\nfile://" + b + "\n"), nil
	})
	if got, err := r.Read(ctx); err != nil || len(got) != 1 || got[0] != a {
		t.Fatalf("uri list: %v %v", got, err)
	}
	r = reader(t, "linux", map[string]string{"DISPLAY": ":0"}, []string{"xclip"}, func(string, []string) ([]byte, error) {
		return []byte("TARGETS\nUTF8_STRING\ntext/plain\n"), nil
	})
	if _, err := r.Read(ctx); !errors.Is(err, ErrNoImage) {
		t.Fatalf("text only: %v", err)
	}
}

func TestWSL(t *testing.T) {
	ctx := context.Background()
	env := map[string]string{"WSL_DISTRO_NAME": "Ubuntu", "DISPLAY": ":0"}
	answer := "PNG:" + base64.StdEncoding.EncodeToString(png) + "\r\n"
	r := reader(t, "linux", env, []string{"powershell.exe", "xclip"}, func(name string, args []string) ([]byte, error) {
		if name == "/usr/bin/powershell.exe" && strings.Contains(strings.Join(args, " "), "-STA") {
			return []byte(answer), nil
		}
		if name == "wslpath" {
			return []byte("/mnt/c/Users/me/Pictures/shot.png\n"), nil
		}
		return nil, errors.New("unexpected " + name)
	})
	if !r.WSL() {
		t.Fatal("not WSL")
	}
	if src, _ := r.Source(); !strings.HasPrefix(src, "powershell.exe") {
		t.Fatalf("source %q", src)
	}
	got, err := r.Read(ctx)
	if err != nil || len(got) != 1 {
		t.Fatalf("image: %v %v", got, err)
	}
	if b, _ := os.ReadFile(got[0]); string(b) != string(png) {
		t.Fatal("content")
	}
	answer = "FILE:C:\\Users\\me\\Pictures\\shot.png\r\nFILE:C:\\Users\\me\\a.docx\r\n"
	if got, err := r.Read(ctx); err != nil || len(got) != 1 || got[0] != "/mnt/c/Users/me/Pictures/shot.png" {
		t.Fatalf("files: %v %v", got, err)
	}
	answer = "NONE\r\n"
	if _, err := r.Read(ctx); !errors.Is(err, ErrNoImage) {
		t.Fatalf("none: %v", err)
	}
	// /proc/version alone tells WSL 1 too.
	r2 := reader(t, "linux", nil, nil, nil)
	r2.ReadFile = func(string) ([]byte, error) { return []byte("Linux version 5.15.153.1-microsoft-standard-WSL2"), nil }
	if !r2.WSL() {
		t.Fatal("WSL from /proc/version")
	}
}

func TestNoTool(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		hint string
	}{
		{map[string]string{"DISPLAY": ":0"}, "xclip"},
		{map[string]string{"WAYLAND_DISPLAY": "w"}, "wl-clipboard"},
		{nil, "SSH"},
	} {
		r := reader(t, "linux", c.env, nil, nil)
		_, err := r.Read(context.Background())
		var nt *ErrNoTool
		if !errors.As(err, &nt) || !strings.Contains(nt.Hint, c.hint) {
			t.Errorf("%v: %v", c.env, err)
		}
	}
}

func TestMacAnswer(t *testing.T) {
	dir := t.TempDir()
	r := &Reader{Dir: dir}
	saved := filepath.Join(dir, "x.png")
	_ = os.WriteFile(saved, png, 0o644)
	if got, err := r.answer([]byte("IMAGE\n"), saved); err != nil || got[0] != saved {
		t.Fatalf("image: %v %v", got, err)
	}
	if got, _ := r.answer([]byte("FILE:/a/b.PNG\nFILE:/a/c.pdf\n"), saved); len(got) != 1 || got[0] != "/a/b.PNG" {
		t.Fatalf("files: %v", got)
	}
	if _, err := r.answer([]byte("NONE\n"), saved); !errors.Is(err, ErrNoImage) {
		t.Fatal("none")
	}
}

// Native Windows reads the clipboard as WSL does, through PowerShell, and keeps copied files'
// paths as they are (§7.10).
func TestWindows(t *testing.T) {
	ctx := context.Background()
	answer := "PNG:" + base64.StdEncoding.EncodeToString(png) + "\r\n"
	r := reader(t, "windows", nil, nil, func(name string, args []string) ([]byte, error) {
		if name == "powershell.exe" && strings.Contains(strings.Join(args, " "), "-STA") {
			return []byte(answer), nil
		}
		return nil, errors.New("unexpected " + name)
	})
	if src, _ := r.Source(); !strings.HasPrefix(src, "powershell.exe") {
		t.Fatalf("source %q", src)
	}
	got, err := r.Read(ctx)
	if err != nil || len(got) != 1 {
		t.Fatalf("image: %v %v", got, err)
	}
	if b, _ := os.ReadFile(got[0]); string(b) != string(png) {
		t.Fatal("content")
	}
	answer = "FILE:C:\\Users\\me\\Pictures\\shot.png\r\n"
	if got, err := r.Read(ctx); err != nil || len(got) != 1 || got[0] != `C:\Users\me\Pictures\shot.png` {
		t.Fatalf("files: %v %v", got, err)
	}
}

// TestPowerShellOffPath (T217.3): without Windows' folders on the PATH it is
// found where /proc/mounts says drive C is.
func TestPowerShellOffPath(t *testing.T) {
	c := filepath.Join(t.TempDir(), "drive c")
	exe := filepath.Join(c, "Windows/System32/WindowsPowerShell/v1.0/powershell.exe")
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	at := strings.ReplaceAll(filepath.ToSlash(c), " ", `\040`)
	for _, m := range []string{
		`C:\134 ` + at + ` 9p rw,noatime,aname=drvfs;path=C:\;uid=0,trans=fd 0 0`, // WSL 2
		"C: " + at + " drvfs rw,noatime 0 0",                                      // WSL 1
		"drvfs " + at + " 9p rw,aname=drvfs;path=c:\\;uid=0 0 0",
	} {
		r := reader(t, "linux", map[string]string{"WSL_DISTRO_NAME": "U"}, nil, nil)
		r.ReadFile = func(string) ([]byte, error) {
			return []byte("none / ext4 rw 0 0\nD:\\134 /mnt/d 9p rw,aname=drvfs;path=D:\\;uid=0 0 0\n" + m + "\n"), nil
		}
		if p, ok := r.PowerShell(); !ok || filepath.ToSlash(p) != filepath.ToSlash(exe) {
			t.Errorf("%s: %q, %v", m, p, ok)
		}
	}
	r := reader(t, "linux", nil, []string{"powershell.exe"}, nil)
	if p, ok := r.PowerShell(); !ok || p != "/usr/bin/powershell.exe" {
		t.Errorf("on the PATH: %q, %v", p, ok)
	}
}
