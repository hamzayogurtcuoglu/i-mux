// Package editor picks the editor a file opens in and builds its command
// (ARCHITECTURE D27, D45): i-mux's own unless another is chosen (D138);
// for a chosen one, it, else micro (the PATH's, or the one i-mux got),
// $VISUAL, $EDITOR, nano, vim (with the mouse on), vi.
package editor

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// LookPath is exec.LookPath; tests replace it.
var LookPath = defaultLookPath

var defaultLookPath = exec.LookPath

// Builtin reports whether configured (the config's editor) is i-mux's own
// editor (D138): none chosen, or "imux".
func Builtin(configured string) bool {
	switch strings.ToLower(strings.TrimSpace(configured)) {
	case "", "imux", "i-mux":
		return true
	}
	return false
}

// Choose returns the editor command (program and its own arguments) of a
// terminal editor: the configured one, then micro (the PATH's, then
// i-mux's), $VISUAL, $EDITOR, nano, vim, vi.
func Choose(configured string) []string {
	if Builtin(configured) {
		configured = ""
	}
	try := func(cmd string) []string {
		f := strings.Fields(cmd)
		if len(f) == 0 {
			return nil
		}
		if p, err := LookPath(f[0]); err == nil {
			return append([]string{p}, f[1:]...)
		}
		return nil
	}
	for i, c := range []string{configured, "micro", os.Getenv("VISUAL"), os.Getenv("EDITOR"), "nano", "vim", "vi"} {
		if e := try(c); e != nil {
			return e
		}
		if i == 1 {
			if m := OurMicro(); m != "" {
				return []string{m}
			}
		}
	}
	return nil
}

// Chosen reports whether the user chose a terminal editor: the config's,
// $VISUAL or $EDITOR.
func Chosen(configured string) bool {
	if Builtin(configured) {
		configured = ""
	}
	return strings.TrimSpace(configured+os.Getenv("VISUAL")+os.Getenv("EDITOR")) != ""
}

// Command is the argv that opens path at line (0: the top) in editor.
func Command(editor []string, path string, line int) []string {
	if len(editor) == 0 {
		return nil
	}
	name := filepath.Base(editor[0])
	argv := append([]string{}, editor...)
	switch name {
	case "code", "code-insiders", "cursor":
		target := path
		if line > 0 {
			target += ":" + strconv.Itoa(line)
		}
		return append(argv, "-g", target)
	case "vim", "vi", "nvim":
		argv = append(argv, "+set mouse=a")
	case "micro":
		// A scroll bar (D45): a block in reverse video, as nano's.
		argv = append(argv, "-scrollbar", "true")
		if editor[0] == OurMicro() {
			argv = append(argv, "-scrollbarchar", " ")
		}
	case "nano":
		// GNU nano only: macOS's nano may be pico, which has neither.
		if v := NanoVersion(editor[0]); v > 0 {
			argv = append(argv, "--mouse")
			if v >= 5 {
				argv = append(argv, "--indicator") // where you are, at the right edge
			}
		}
	}
	if line > 0 {
		argv = append(argv, "+"+strconv.Itoa(line))
	}
	return append(argv, path)
}

// VSCode returns the VS Code command line tool when VS Code is installed
// ("" otherwise): `code` on the PATH, else the one inside the macOS app.
func VSCode() string {
	if p, err := LookPath("code"); err == nil {
		return p
	}
	dirs := []string{
		"/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code",
		filepath.Join(os.Getenv("HOME"), "Applications/Visual Studio Code.app/Contents/Resources/app/bin/code"),
	}
	// Windows: the user's install, then the machine's (§7.10).
	for _, v := range []string{"LOCALAPPDATA", "ProgramFiles"} {
		if d := os.Getenv(v); d != "" {
			sub := "Microsoft VS Code"
			if v == "LOCALAPPDATA" {
				sub = filepath.Join("Programs", sub)
			}
			dirs = append(dirs, filepath.Join(d, sub, "bin", "code.cmd"))
		}
	}
	for _, p := range dirs {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

var (
	nanoMu   sync.Mutex
	nanoSeen = map[string]int{}
	nanoRe   = regexp.MustCompile(`GNU nano,? version (\d+)\.`)
)

// NanoVersion is the major version of the GNU nano at path (0 when it is
// not GNU nano, or unknown), asked once.
var NanoVersion = func(path string) int {
	nanoMu.Lock()
	defer nanoMu.Unlock()
	if v, ok := nanoSeen[path]; ok {
		return v
	}
	out, _ := exec.Command(path, "--version").Output()
	v := 0
	if m := nanoRe.FindSubmatch(out); m != nil {
		v, _ = strconv.Atoi(string(m[1]))
	}
	nanoSeen[path] = v
	return v
}
