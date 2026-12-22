package fileops

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Files in and out of a project (D218): Download into the system's
// Downloads folder, Upload… through the system's file picker, and the
// paths a terminal pastes for a dropped file.

// ErrNoDesktop is a machine without a desktop: no Downloads folder, no picker.
var ErrNoDesktop = errors.New("this machine has no desktop")

// MaxDropText and maxDropped bound a drop: longer text, or more paths, is
// not one (the text goes through an engine option, one argument).
const (
	MaxDropText = 64 << 10
	maxDropped  = 1000
)

func (s *System) home() string {
	if h := s.env("HOME"); h != "" && !s.windows() {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

// CanDownload reports a Downloads folder to copy into: a desktop here.
func (s *System) CanDownload() bool {
	return s.env("IMUX_DOWNLOAD_DIR") != "" || s.Reveal() != ""
}

// Downloads is the system's Downloads folder, made when missing: macOS
// ~/Downloads; Windows' known folder on Windows and under WSL (converted
// with wslpath), %USERPROFILE%\Downloads when PowerShell cannot tell;
// Linux xdg-user-dir's, else ~/Downloads. IMUX_DOWNLOAD_DIR replaces it.
func (s *System) Downloads(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	dir := s.env("IMUX_DOWNLOAD_DIR")
	switch {
	case dir != "":
	case s.goos() == "darwin":
		dir = filepath.Join(s.home(), "Downloads")
	case s.windows() || s.wsl():
		dir = s.winDownloads(ctx)
	case s.goos() == "linux" && s.desktop():
		if s.look("xdg-user-dir") {
			if out, err := s.output(ctx, "xdg-user-dir", "DOWNLOAD"); err == nil {
				if d := strings.TrimSpace(string(out)); filepath.IsAbs(d) && filepath.Clean(d) != filepath.Clean(s.home()) {
					dir = d
				}
			}
		}
		if dir == "" {
			dir = filepath.Join(s.home(), "Downloads")
		}
	default:
		return "", ErrNoDesktop
	}
	if dir == "" {
		return "", errors.New("no Downloads folder found")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// winDownloads is Windows' Downloads folder as a path of this machine.
func (s *System) winDownloads(ctx context.Context) string {
	var win string
	if s.look("powershell.exe") {
		ps := "[Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes(" +
			"(New-Object -ComObject Shell.Application).NameSpace('shell:Downloads').Self.Path))"
		if out, err := s.output(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps); err == nil {
			if b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(out))); err == nil {
				win = strings.TrimSpace(string(b))
			}
		}
	}
	if s.windows() {
		if win == "" && s.env("USERPROFILE") != "" {
			win = filepath.Join(s.env("USERPROFILE"), "Downloads")
		}
		return win
	}
	if win != "" {
		if p := s.fromWindows(ctx, win); p != "" {
			return p
		}
	}
	if homes := s.winHomes(); len(homes) > 0 {
		return filepath.Join(homes[0], "Downloads")
	}
	return ""
}

// fromWindows is a Windows path as a path of this WSL machine ("" when
// wslpath cannot convert it).
func (s *System) fromWindows(ctx context.Context, p string) string {
	out, err := s.output(ctx, "wslpath", "-u", p)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\r\n")
}

// CopyInto copies src (a file or a folder) into folder dir under a free
// name and returns the new path: Download, Upload… and a drop. A link at the top is followed; in a
// folder a link to a file is copied as that file, a link to a folder, a
// broken link and anything not a file (a pipe, a socket) are left out.
func CopyInto(src, dir string) (string, error) {
	fi, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if fi.IsDir() {
		if rel, err := filepath.Rel(src, dir); err == nil && !up(rel) {
			return "", ErrIntoItself
		}
	}
	to := filepath.Join(dir, FreeName(dir, filepath.Base(src), fi.IsDir()))
	if err := copyOut(src, to, fi); err != nil {
		_ = os.RemoveAll(to)
		return "", err
	}
	return to, nil
}

// copyOut copies src, already Stat'ed as fi, to dst (CopyInto).
func copyOut(src, dst string, fi fs.FileInfo) error {
	if fi.IsDir() {
		if err := os.Mkdir(dst, fi.Mode().Perm()|0o700); err != nil {
			return err
		}
		ents, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range ents {
			p := filepath.Join(src, e.Name())
			efi, err := os.Lstat(p)
			if err != nil {
				return err
			}
			if efi.Mode()&fs.ModeSymlink != 0 {
				t, err := os.Stat(p)
				if err != nil || !t.Mode().IsRegular() {
					continue // broken, or a folder: no loops
				}
				efi = t
			}
			if !efi.IsDir() && !efi.Mode().IsRegular() {
				continue
			}
			if err := copyOut(p, filepath.Join(dst, e.Name()), efi); err != nil {
				return err
			}
		}
		return os.Chmod(dst, fi.Mode().Perm()|0o700)
	}
	if !fi.Mode().IsRegular() {
		return errors.New("not a file: " + filepath.Base(src))
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fi.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// CanPick reports a file picker here: osascript on macOS, PowerShell on
// Windows and under WSL, zenity or kdialog on a Linux desktop.
func (s *System) CanPick() bool {
	switch {
	case s.env("IMUX_PICK_COMMAND") != "", s.goos() == "darwin":
		return true
	case s.windows() || s.wsl():
		return s.look("powershell.exe")
	case s.goos() == "linux" && s.desktop():
		return s.look("zenity") || s.look("kdialog")
	}
	return false
}

// pickJS is osascript's choose file, several at once, their POSIX paths
// one per line; Cancel prints nothing.
const pickJS = `function run(argv) {
  var app = Application.currentApplication();
  app.includeStandardAdditions = true;
  app.activate();
  try {
    var r = app.chooseFile({withPrompt: argv[0], multipleSelectionsAllowed: true});
    return r.map(function (f) { return f.toString(); }).join("\n");
  } catch (e) {
    if (e.errorNumber === -128) { return ""; }
    throw e;
  }
}`

// pickPS is Windows Forms' OpenFileDialog over a topmost owner (so it is
// not behind the terminal), the title in base64 ({{title}}); the chosen
// paths come one per line in base64, so any character passes the
// console's code page. Cancel prints nothing.
const pickPS = "Add-Type -AssemblyName System.Windows.Forms; " +
	"$o = New-Object System.Windows.Forms.Form -Property @{TopMost = $true; ShowInTaskbar = $false}; " +
	"$d = New-Object System.Windows.Forms.OpenFileDialog; $d.Multiselect = $true; " +
	"$d.Title = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('{{title}}')); " +
	"if ($d.ShowDialog($o) -eq [System.Windows.Forms.DialogResult]::OK) { " +
	"$d.FileNames | ForEach-Object { [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($_)) } }; " +
	"$o.Dispose()"

// PickFiles asks the user for files with the system's picker and returns
// their paths on this machine; none when the user cancels. IMUX_PICK_COMMAND
// (sh printing paths one per line) replaces it.
func (s *System) PickFiles(ctx context.Context, title string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	var argv []string
	b64out, cancelCode := false, -1
	switch {
	case s.env("IMUX_PICK_COMMAND") != "":
		argv = s.hook(s.env("IMUX_PICK_COMMAND"))
	case s.goos() == "darwin":
		argv = []string{"osascript", "-l", "JavaScript", "-e", pickJS, title}
	case (s.windows() || s.wsl()) && s.look("powershell.exe"):
		argv = []string{
			"powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command",
			strings.Replace(pickPS, "{{title}}", b64(title), 1),
		}
		b64out = true
	case s.goos() == "linux" && s.desktop() && s.look("zenity"):
		argv = []string{"zenity", "--file-selection", "--multiple", "--separator=\n", "--title", title}
		cancelCode = 1
	case s.goos() == "linux" && s.desktop() && s.look("kdialog"):
		argv = []string{"kdialog", "--title", title, "--getopenfilename", s.home(), "--multiple", "--separate-output"}
		cancelCode = 1
	default:
		return nil, errors.New("no file picker on this machine")
	}
	out, err := s.output(ctx, argv[0], argv[1:]...)
	if err != nil {
		var ec interface{ ExitCode() int }
		if cancelCode >= 0 && errors.As(err, &ec) && ec.ExitCode() == cancelCode {
			return nil, nil
		}
		return nil, err
	}
	var paths []string
	for _, ln := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if b64out {
			b, err := base64.StdEncoding.DecodeString(ln)
			if err != nil {
				return nil, err
			}
			ln = string(b)
			if s.wsl() {
				if ln = s.fromWindows(ctx, ln); ln == "" {
					return nil, errors.New("cannot reach a chosen file from WSL")
				}
			}
		}
		paths = append(paths, ln)
	}
	return paths, nil
}

// DroppedPaths reads text a terminal pasted for files dropped on it: paths
// separated by spaces or lines, plain, quoted, backslash-escaped, file://
// URLs, Windows paths (converted under WSL). It reports false unless every
// one is an absolute path that exists here: then the text was not a drop.
func (s *System) DroppedPaths(ctx context.Context, text string) ([]string, bool) {
	if len(text) > MaxDropText {
		return nil, false
	}
	words, ok := splitDropped(text)
	if !ok || len(words) == 0 || len(words) > maxDropped {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	paths := make([]string, 0, len(words))
	for _, w := range words {
		if strings.HasPrefix(w, "file://") {
			u, err := url.Parse(w)
			if err != nil || (u.Host != "" && u.Host != "localhost") {
				return nil, false
			}
			w = u.Path
			if s.windows() || s.wsl() {
				if len(w) > 2 && w[0] == '/' && w[2] == ':' { // /C:/Users/…
					w = w[1:]
				}
			}
		}
		if winPath(w) && !s.windows() {
			if !s.wsl() {
				return nil, false
			}
			if w = s.fromWindows(ctx, w); w == "" {
				return nil, false
			}
		}
		if !filepath.IsAbs(w) {
			return nil, false
		}
		if _, err := os.Stat(w); err != nil {
			return nil, false
		}
		paths = append(paths, filepath.Clean(w))
	}
	return paths, true
}

// winPath reports a Windows path: C:\…, C:/…, \\server\share.
func winPath(w string) bool {
	return len(w) >= 3 && w[1] == ':' && (w[2] == '\\' || w[2] == '/') &&
		(w[0] >= 'A' && w[0] <= 'Z' || w[0] >= 'a' && w[0] <= 'z') ||
		strings.HasPrefix(w, `\\`)
}

// splitDropped splits a drop's text into words as a shell would: spaces
// and lines separate, '…' keeps everything, "…" keeps all but \" \\ \$ \`,
// and a backslash outside quotes escapes the next character, except in a
// Windows path, where it separates folders. It reports false for an
// unclosed quote.
func splitDropped(text string) ([]string, bool) {
	r := []rune(text)
	var words []string
	var b strings.Builder
	in, lit := false, false
	flush := func() {
		if in && b.Len() > 0 {
			words = append(words, b.String())
		}
		b.Reset()
		in, lit = false, false
	}
	for i := 0; i < len(r); {
		c := r[i]
		if unicode.IsSpace(c) {
			flush()
			i++
			continue
		}
		if !in {
			in = true
			rest := r[i:]
			if c == '"' || c == '\'' {
				rest = r[i+1:]
			}
			lit = winPath(string(rest[:min(len(rest), 3)]))
		}
		switch c {
		case '\'':
			j := i + 1
			for j < len(r) && r[j] != '\'' {
				j++
			}
			if j >= len(r) {
				return nil, false
			}
			b.WriteString(string(r[i+1 : j]))
			i = j + 1
		case '"':
			i++
			for i < len(r) && r[i] != '"' {
				if r[i] == '\\' && !lit && i+1 < len(r) && strings.ContainsRune("\"\\$`", r[i+1]) {
					i++
				}
				b.WriteRune(r[i])
				i++
			}
			if i >= len(r) {
				return nil, false
			}
			i++
		case '\\':
			if lit {
				b.WriteRune(c)
				i++
				continue
			}
			if i+1 >= len(r) {
				return nil, false
			}
			b.WriteRune(r[i+1])
			i += 2
		default:
			b.WriteRune(c)
			i++
		}
	}
	flush()
	return words, true
}
