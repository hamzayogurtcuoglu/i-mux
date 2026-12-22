package fileops

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

func TestSplitDropped(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
		ok   bool
	}{
		{"/a/b.txt", []string{"/a/b.txt"}, true},
		{"/a/b.txt /c/d.txt ", []string{"/a/b.txt", "/c/d.txt"}, true},               // macOS Terminal: a space after each
		{`/Users/x/my\ file\ \(1\).txt`, []string{"/Users/x/my file (1).txt"}, true}, // backslash-escaped
		{`'/mnt/c/Users/x/a b.txt' '/mnt/c/it'\''s.txt'`, []string{"/mnt/c/Users/x/a b.txt", "/mnt/c/it's.txt"}, true},
		{`"/home/x/a b.txt"`, []string{"/home/x/a b.txt"}, true},
		{`"C:\Users\x\a b.txt" C:\Users\x\c.txt`, []string{`C:\Users\x\a b.txt`, `C:\Users\x\c.txt`}, true},
		{`\\server\share\f.txt`, []string{`\\server\share\f.txt`}, true},
		{"/a\n/b\r\n", []string{"/a", "/b"}, true},
		{"file:///home/x/a%20b.txt", []string{"file:///home/x/a%20b.txt"}, true},
		{"'/a", nil, false},
		{`"/a`, nil, false},
		{`/a\`, nil, false},
		{"   ", nil, true},
	} {
		got, ok := splitDropped(c.in)
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %q %v, want %q %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestDroppedPaths(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX paths and escapes")
	d := t.TempDir()
	a, b := filepath.Join(d, "a b.txt"), filepath.Join(d, "c.txt")
	write(t, a, "a")
	write(t, b, "c")
	ctx := context.Background()
	linux := &System{GOOS: "linux", Getenv: func(string) string { return "" }, ReadFile: func(string) ([]byte, error) { return nil, os.ErrNotExist }}
	for _, text := range []string{
		"'" + a + "' " + b,
		strings.ReplaceAll(a, " ", `\ `) + " " + b + " ",
		`"` + a + `"` + "\n" + b + "\n",
		"file://" + strings.ReplaceAll(a, " ", "%20") + " file://localhost" + b,
	} {
		got, ok := linux.DroppedPaths(ctx, text)
		if !ok || !reflect.DeepEqual(got, []string{a, b}) {
			t.Errorf("%q: %q %v", text, got, ok)
		}
	}
	// Not a drop: a path that is not there, a relative one, words, a URL
	// of another host, a Windows path outside WSL and Windows.
	for _, text := range []string{
		a + " " + filepath.Join(d, "missing"),
		"c.txt",
		"please read " + a,
		"file://example.com" + b,
		`C:\Users\x\c.txt`,
		"",
		strings.Repeat("/", MaxDropText+1),
	} {
		if got, ok := linux.DroppedPaths(ctx, text); ok {
			t.Errorf("%q taken for a drop: %q", text, got)
		}
	}
	// Under WSL a Windows path is converted with wslpath.
	var asked []string
	wsl := &System{GOOS: "linux", Getenv: func(k string) string {
		if k == "WSL_DISTRO_NAME" {
			return "Ubuntu"
		}
		return ""
	}, Output: func(_ context.Context, name string, args ...string) ([]byte, error) {
		asked = append(asked, name+" "+strings.Join(args, " "))
		if name == "wslpath" && args[1] == `C:\Users\x\c.txt` {
			return []byte(b + "\n"), nil
		}
		return nil, errors.New("no")
	}}
	got, ok := wsl.DroppedPaths(ctx, `"C:\Users\x\c.txt" '`+a+`'`)
	if !ok || !reflect.DeepEqual(got, []string{b, a}) || len(asked) != 1 || asked[0] != `wslpath -u C:\Users\x\c.txt` {
		t.Errorf("WSL: %q %v, asked %q", got, ok, asked)
	}
	if _, ok := wsl.DroppedPaths(ctx, `C:\Users\x\gone.txt`); ok {
		t.Error("WSL: a path wslpath cannot convert taken")
	}
}

func TestDroppedPathsWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths are checked on Windows")
	}
	d := t.TempDir()
	a := filepath.Join(d, "a b.txt")
	write(t, a, "a")
	s := &System{}
	for _, text := range []string{`"` + a + `"`, "file:///" + filepath.ToSlash(strings.ReplaceAll(a, " ", "%20"))} {
		got, ok := s.DroppedPaths(context.Background(), text)
		if !ok || len(got) != 1 || !strings.EqualFold(got[0], a) {
			t.Errorf("%q: %q %v", text, got, ok)
		}
	}
}

func TestCopyInto(t *testing.T) {
	d := t.TempDir()
	src, to := filepath.Join(d, "src"), filepath.Join(d, "Downloads")
	write(t, filepath.Join(src, "a.txt"), "a")
	write(t, filepath.Join(src, "sub", "b.txt"), "b")
	if err := os.Mkdir(to, 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := CopyInto(filepath.Join(src, "a.txt"), to)
	if err != nil || p != filepath.Join(to, "a.txt") {
		t.Fatalf("file: %q %v", p, err)
	}
	if p, err := CopyInto(filepath.Join(src, "a.txt"), to); err != nil || p != filepath.Join(to, "a copy.txt") {
		t.Fatalf("a name taken: %q %v", p, err)
	}
	if _, err := CopyInto(src, filepath.Join(src, "sub")); !errors.Is(err, ErrIntoItself) {
		t.Fatalf("into itself: %v", err)
	}
	links := runtime.GOOS != "windows"
	if links {
		if err := os.Symlink(filepath.Join(src, "a.txt"), filepath.Join(src, "to-file")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(src, filepath.Join(src, "sub", "loop")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(d, "gone"), filepath.Join(src, "broken")); err != nil {
			t.Fatal(err)
		}
	}
	p, err = CopyInto(src, to)
	if err != nil || p != filepath.Join(to, "src") {
		t.Fatalf("folder: %q %v", p, err)
	}
	if b, err := os.ReadFile(filepath.Join(p, "sub", "b.txt")); err != nil || string(b) != "b" {
		t.Fatalf("tree: %q %v", b, err)
	}
	if links {
		fi, err := os.Lstat(filepath.Join(p, "to-file"))
		if err != nil || !fi.Mode().IsRegular() {
			t.Errorf("a link to a file is not its file: %v %v", fi, err)
		}
		for _, n := range []string{filepath.Join("sub", "loop"), "broken"} {
			if _, err := os.Lstat(filepath.Join(p, n)); err == nil {
				t.Errorf("%s copied", n)
			}
		}
	}
}

func TestDownloads(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX home fixtures")
	ctx := context.Background()
	home := t.TempDir()
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	noProc := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	has := func(names ...string) func(string) (string, error) {
		return func(n string) (string, error) {
			for _, h := range names {
				if h == n {
					return "/bin/" + n, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	mac := &System{GOOS: "darwin", Getenv: env("HOME", home)}
	if d, err := mac.Downloads(ctx); err != nil || d != filepath.Join(home, "Downloads") {
		t.Errorf("macOS: %q %v", d, err)
	}
	xdg := filepath.Join(home, "Téléchargements")
	linux := &System{
		GOOS: "linux", Getenv: env("HOME", home, "DISPLAY", ":0"), ReadFile: noProc, LookPath: has("xdg-user-dir"),
		Output: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "xdg-user-dir" && args[0] == "DOWNLOAD" {
				return []byte(xdg + "\n"), nil
			}
			return nil, errors.New("no")
		},
	}
	if d, err := linux.Downloads(ctx); err != nil || d != xdg {
		t.Errorf("Linux desktop: %q %v", d, err)
	}
	if fi, err := os.Stat(xdg); err != nil || !fi.IsDir() {
		t.Errorf("the folder is not made: %v", err)
	}
	headless := &System{GOOS: "linux", Getenv: env("HOME", home), ReadFile: noProc}
	if _, err := headless.Downloads(ctx); !errors.Is(err, ErrNoDesktop) {
		t.Errorf("no desktop: %v", err)
	}
	if headless.CanDownload() || headless.CanPick() {
		t.Error("a machine without a desktop downloads or picks")
	}
	// WSL: Windows' known folder through PowerShell, converted; without
	// PowerShell the Windows home's Downloads.
	win := filepath.Join(home, "mnt", "Downloads")
	wsl := &System{
		GOOS: "linux", Getenv: env("HOME", home, "WSL_DISTRO_NAME", "Ubuntu"), LookPath: has("powershell.exe"),
		Output: func(_ context.Context, name string, args ...string) ([]byte, error) {
			switch name {
			case "powershell.exe":
				return []byte(base64.StdEncoding.EncodeToString([]byte(`D:\İndirilenler`)) + "\r\n"), nil
			case "wslpath":
				if args[1] == `D:\İndirilenler` {
					return []byte(win + "\n"), nil
				}
			}
			return nil, errors.New("no")
		},
	}
	if d, err := wsl.Downloads(ctx); err != nil || d != win {
		t.Errorf("WSL: %q %v", d, err)
	}
	if !wsl.CanDownload() || !wsl.CanPick() {
		t.Error("WSL can neither download nor pick")
	}
	wsl.LookPath = has()
	wsl.WinHomes = func() []string { return []string{filepath.Join(home, "winhome")} }
	if d, err := wsl.Downloads(ctx); err != nil || d != filepath.Join(home, "winhome", "Downloads") {
		t.Errorf("WSL without PowerShell: %q %v", d, err)
	}
	over := &System{GOOS: "linux", Getenv: env("IMUX_DOWNLOAD_DIR", filepath.Join(home, "dl")), ReadFile: noProc}
	if d, err := over.Downloads(ctx); err != nil || d != filepath.Join(home, "dl") || !over.CanDownload() {
		t.Errorf("IMUX_DOWNLOAD_DIR: %q %v", d, err)
	}
}

type exitErr int

func (e exitErr) Error() string { return "exit" }
func (e exitErr) ExitCode() int { return int(e) }

func TestPickFiles(t *testing.T) {
	ctx := context.Background()
	var argv []string
	out := func(b []byte, err error) func(context.Context, string, ...string) ([]byte, error) {
		return func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "wslpath" {
				return []byte("/mnt/c/" + strings.TrimPrefix(strings.ReplaceAll(args[1], `\`, "/"), "C:/") + "\n"), nil
			}
			argv = append([]string{name}, args...)
			return b, err
		}
	}
	mac := &System{GOOS: "darwin", Getenv: func(string) string { return "" }, Output: out([]byte("/Users/x/a b.txt\n/Users/x/c.txt\n"), nil)}
	got, err := mac.PickFiles(ctx, "Upload into src")
	if err != nil || !reflect.DeepEqual(got, []string{"/Users/x/a b.txt", "/Users/x/c.txt"}) {
		t.Errorf("macOS: %q %v", got, err)
	}
	if argv[0] != "osascript" || argv[len(argv)-1] != "Upload into src" {
		t.Errorf("macOS argv %q", argv)
	}
	if got, err := (&System{GOOS: "darwin", Getenv: func(string) string { return "" }, Output: out(nil, nil)}).PickFiles(ctx, "t"); err != nil || len(got) != 0 {
		t.Errorf("macOS cancel: %q %v", got, err)
	}
	enc := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	wsl := &System{
		GOOS: "linux", Getenv: func(k string) string {
			if k == "WSL_DISTRO_NAME" {
				return "Ubuntu"
			}
			return ""
		}, LookPath: func(n string) (string, error) { return n, nil },
		Output: out([]byte(enc(`C:\Users\x\ç d.txt`)+"\r\n"+enc(`C:\Users\x\e.txt`)+"\r\n"), nil),
	}
	got, err = wsl.PickFiles(ctx, "Upload into 'src'")
	if err != nil || !reflect.DeepEqual(got, []string{"/mnt/c/Users/x/ç d.txt", "/mnt/c/Users/x/e.txt"}) {
		t.Errorf("WSL: %q %v", got, err)
	}
	if argv[0] != "powershell.exe" || !strings.Contains(argv[len(argv)-1], enc("Upload into 'src'")) || strings.Contains(argv[len(argv)-1], "'src'") {
		t.Errorf("WSL argv: the title not in base64: %q", argv)
	}
	look := func(names ...string) func(string) (string, error) {
		return func(n string) (string, error) {
			for _, h := range names {
				if n == h {
					return n, nil
				}
			}
			return "", errors.New("no")
		}
	}
	desk := func(k string) string {
		if k == "DISPLAY" {
			return ":0"
		}
		return ""
	}
	noProc := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	zen := &System{GOOS: "linux", Getenv: desk, ReadFile: noProc, LookPath: look("zenity"), Output: out(nil, exitErr(1))}
	if got, err := zen.PickFiles(ctx, "t"); err != nil || got != nil {
		t.Errorf("zenity cancel: %q %v", got, err)
	}
	if argv[0] != "zenity" {
		t.Errorf("zenity argv %q", argv)
	}
	zen.Output = out(nil, exitErr(5))
	if _, err := zen.PickFiles(ctx, "t"); err == nil {
		t.Error("zenity failing is a cancel")
	}
	kd := &System{GOOS: "linux", Getenv: desk, ReadFile: noProc, LookPath: look("kdialog"), Output: out([]byte("/home/x/a\n"), nil)}
	if got, err := kd.PickFiles(ctx, "t"); err != nil || !reflect.DeepEqual(got, []string{"/home/x/a"}) || argv[0] != "kdialog" {
		t.Errorf("kdialog: %q %v %q", got, err, argv)
	}
	if (&System{GOOS: "linux", Getenv: desk, ReadFile: noProc, LookPath: look()}).CanPick() {
		t.Error("a desktop without zenity or kdialog picks")
	}
}
