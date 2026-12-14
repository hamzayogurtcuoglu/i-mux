package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// pluginVars are the variables a plugin runs with (D190).
var pluginVars = []string{"IMUX_BIN", "IMUX_PANE", "IMUX_PROJECT", "IMUX_SESSION", "IMUX_PLUGIN_ID", "IMUX_PLUGIN_DIR", "IMUX_PLUGIN_DATA"}

// pluginHelper is the program of the tests' plugins (IMUX_TEST_PLUGIN=1,
// TestMain): it writes its folder, its arguments and D190's variables to
// $IMUX_TEST_PLUGIN_OUT, prints a line on each output and exits with
// $IMUX_TEST_PLUGIN_EXIT.
func pluginHelper() int {
	wd, _ := os.Getwd()
	var b strings.Builder
	fmt.Fprintf(&b, "dir=%s\nargs=%s\n", wd, strings.Join(os.Args[1:], "|"))
	for _, k := range pluginVars {
		fmt.Fprintf(&b, "%s=%s\n", k, os.Getenv(k))
	}
	if f := os.Getenv("IMUX_TEST_PLUGIN_OUT"); f != "" {
		_ = os.WriteFile(f, []byte(b.String()), 0o600)
	}
	fmt.Println("plugin says out")
	fmt.Fprintln(os.Stderr, "plugin says err")
	code, _ := strconv.Atoi(os.Getenv("IMUX_TEST_PLUGIN_EXIT"))
	return code
}

// helperPlugin links a plugin whose command (in where, on key) runs the
// test binary as pluginHelper, and returns where the helper writes.
func helperPlugin(t *testing.T, where, key string) (dir, out string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out = filepath.Join(t.TempDir(), "out.txt")
	t.Setenv("IMUX_TEST_PLUGIN", "1")
	t.Setenv("IMUX_TEST_PLUGIN_OUT", out)
	t.Setenv("TMUX_PANE", "") // never the pane the tests run in
	dir = filepath.Join(t.TempDir(), "helper")
	manifest := fmt.Sprintf(`id = "helper"
name = "Helper"
version = "1.0.0"

[[command]]
id = "go"
title = "Go"
key = %q
in = %q
run = [%q, "two words", "${IMUX_PLUGIN_DIR}/x", "${IMUX_PLUGIN_DATA}"]
`, key, where, exe)
	if key == "" {
		manifest = strings.Replace(manifest, "key = \"\"\n", "", 1)
	}
	testutil.WriteFile(t, filepath.Join(dir, plugin.ManifestFile), []byte(manifest))
	if _, _, code := runCLI(t, "plugin", "link", dir); code != ExitOK {
		t.Fatalf("link: %d", code)
	}
	return dir, out
}

// TestPluginRunBackground (D190): a background command runs with D190's
// variables and ${IMUX_PLUGIN_DIR} / ${IMUX_PLUGIN_DATA} replaced, its
// output in the plugin's log; a failure says where the log is.
func TestPluginRunBackground(t *testing.T) {
	s, _ := useTestPlugins(t)
	dir, out := helperPlugin(t, plugin.InBackground, "")
	work := t.TempDir()
	t.Chdir(work)
	if _, errOut, code := runCLI(t, "plugin", "run", "helper", "go"); code != ExitOK {
		t.Fatalf("run: %d %q", code, errOut)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	data := s.DataDir("helper")
	for _, want := range []string{
		"args=two words|" + dir + "/x|" + data + "\n",
		"IMUX_PLUGIN_ID=helper\n", "IMUX_PLUGIN_DIR=" + dir + "\n", "IMUX_PLUGIN_DATA=" + data + "\n",
		"IMUX_PANE=\n", "IMUX_PROJECT=" + work + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the plugin saw no %q:\n%s", want, got)
		}
	}
	if wd := strings.TrimPrefix(strings.SplitN(got, "\n", 2)[0], "dir="); !sameDir(t, wd, work) {
		t.Errorf("ran in %s, want %s", wd, work)
	}
	log, err := os.ReadFile(s.LogFile("helper"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"command go: ", "plugin says out\n", "plugin says err\n", "--- exit 0 ("} {
		if !strings.Contains(string(log), want) {
			t.Errorf("the log lacks %q:\n%s", want, log)
		}
	}
	t.Setenv("IMUX_TEST_PLUGIN_EXIT", "3")
	if _, errOut, code := runCLI(t, "plugin", "run", "helper", "go"); code == ExitOK || !strings.Contains(errOut, "Helper: Go ended with exit 3; its log: ") {
		t.Errorf("a failure: %d %q", code, errOut)
	}
	// A disabled plugin, an unknown command.
	runCLI(t, "plugin", "disable", "helper")
	if _, errOut, code := runCLI(t, "plugin", "run", "helper", "go"); code == ExitOK || !strings.Contains(errOut, "disabled") {
		t.Errorf("disabled: %d %q", code, errOut)
	}
	runCLI(t, "plugin", "enable", "helper")
	if _, errOut, code := runCLI(t, "plugin", "run", "helper", "nope"); code == ExitOK || !strings.Contains(errOut, `no command "nope"`) {
		t.Errorf("unknown command: %d %q", code, errOut)
	}
}

// TestPluginRunHere (D200): a command in here runs in the caller's terminal
// with the arguments after its own, the caller's input and output and exit
// status, IMUX_PANE the caller's pane; another command takes no arguments.
func TestPluginRunHere(t *testing.T) {
	useTestPlugins(t)
	dir, out := helperPlugin(t, plugin.InHere, "")
	work := t.TempDir()
	t.Chdir(work)
	stdout, stderr, code := runCLI(t, "plugin", "run", "helper", "go", "--", "click", "-x", "12")
	if code != ExitOK || stdout != "plugin says out\n" || stderr != "plugin says err\n" {
		t.Fatalf("run: %d %q %q", code, stdout, stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := "args=two words|" + dir + "/x|"; !strings.Contains(string(b), want) || !strings.Contains(string(b), "|click|-x|12\n") {
		t.Errorf("the plugin saw:\n%s", b)
	}
	t.Setenv("IMUX_TEST_PLUGIN_EXIT", "3")
	if _, stderr, code := runCLI(t, "plugin", "run", "helper", "go"); code != 3 || strings.Contains(stderr, "imux:") {
		t.Errorf("exit 3: %d %q", code, stderr)
	}
}

// TestPluginRunArgs (D200): only a command in here takes arguments.
func TestPluginRunArgs(t *testing.T) {
	useTestPlugins(t)
	helperPlugin(t, plugin.InBackground, "")
	if _, stderr, code := runCLI(t, "plugin", "run", "helper", "go", "--", "x"); code != ExitUsage || !strings.Contains(stderr, "takes no arguments") {
		t.Errorf("args to a background command: %d %q", code, stderr)
	}
}

// sameDir reports whether a and b are one folder (macOS's /var is
// /private/var).
func sameDir(t *testing.T, a, b string) bool {
	t.Helper()
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

// TestPluginRunNeedsPane: a command that opens a popup, a pane or a tab
// says it runs from i-mux when no pane is given.
func TestPluginRunNeedsPane(t *testing.T) {
	useTestPlugins(t)
	helperPlugin(t, plugin.InPopup, "")
	if _, errOut, code := runCLI(t, "plugin", "run", "helper", "go"); code == ExitOK || !strings.Contains(errOut, "opens in i-mux (in a popup)") {
		t.Errorf("no pane: %d %q", code, errOut)
	}
}

// TestPluginExec (D190): __plugin-exec starts the program in place of
// itself, in the folder given, with the variables given and no shell.
func TestPluginExec(t *testing.T) {
	var gotPath string
	var gotArgv, gotEnv []string
	old := pluginExec
	pluginExec = func(path string, argv, env []string) error {
		gotPath, gotArgv, gotEnv = path, argv, env
		return nil
	}
	t.Cleanup(func() { pluginExec = old })
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(t.TempDir())
	t.Setenv("IMUX_PLUGIN_ID", "stale")
	_, errOut, code := runCLI(t, "__plugin-exec", "--dir", dir, "--env", "IMUX_PLUGIN_ID=x", "--env", "IMUX_PANE=%3", "--", exe, "a b", "$HOME")
	if code != ExitOK {
		t.Fatalf("exec: %d %q", code, errOut)
	}
	if gotPath != exe || !slices.Equal(gotArgv, []string{exe, "a b", "$HOME"}) {
		t.Errorf("exec %q %q", gotPath, gotArgv)
	}
	if !slices.Contains(gotEnv, "IMUX_PLUGIN_ID=x") || slices.Contains(gotEnv, "IMUX_PLUGIN_ID=stale") || !slices.Contains(gotEnv, "IMUX_PANE=%3") || !slices.Contains(gotEnv, "PWD="+dir) {
		t.Errorf("env %q", gotEnv)
	}
	if wd, _ := os.Getwd(); !sameDir(t, wd, dir) {
		t.Errorf("in %s, want %s", wd, dir)
	}
	for _, bad := range [][]string{{"__plugin-exec"}, {"__plugin-exec", "--"}, {"__plugin-exec", "--dir"}, {"__plugin-exec", "--what", "x", "--", "a"}} {
		if _, _, code := runCLI(t, bad...); code == ExitOK {
			t.Errorf("%q passed", bad)
		}
	}
	if _, errOut, code := runCLI(t, "__plugin-exec", "--", "no-such-program-imux-test"); code == ExitOK || errOut == "" {
		t.Errorf("a missing program: %d %q", code, errOut)
	}
}

// TestPluginKeyTaken (D190): a command whose key i-mux or the engine has
// runs from the menu only, and `plugin list` says so.
func TestPluginKeyTaken(t *testing.T) {
	useTestPlugins(t)
	helperPlugin(t, plugin.InBackground, "b") // i-mux's sidebar key
	out, _, code := runCLI(t, "plugin", "list")
	if code != ExitOK || !strings.Contains(out, "helper: key b is i-mux's: Go runs from the Plugins… menu only") {
		t.Errorf("list: %d %q", code, out)
	}
	out, _, _ = runCLI(t, "plugin", "list", "--json")
	if !strings.Contains(out, `"key_taken_by": "i-mux"`) {
		t.Errorf("json: %s", out)
	}
}
