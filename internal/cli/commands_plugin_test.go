package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin/plugintest"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

const testPluginManifest = `id = "hello"
name = "Hello"
version = "1.2.0"
description = "Says hello"

[[command]]
id = "greet"
title = "Greet"
key = "H"
run = ["hello"]

[[on]]
event = "agent.done"
run = ["hello", "--done"]
`

// useTestPlugins points `imux plugin` at a store in a temp home where only
// the program "hello" is on PATH, and counts the changes told.
func useTestPlugins(t *testing.T) (*plugin.Store, *int) {
	t.Helper()
	i18n.SetLocale("en")
	h := testutil.Isolate(t)
	s := &plugin.Store{
		Home: h.Imux, Version: "v0.104.0", System: "linux",
		LookPath: func(p string) (string, error) {
			if p == "hello" {
				return "/bin/hello", nil
			}
			return "", errors.New("not found")
		},
		Now: func() time.Time { return time.Unix(1_800_000_000, 0) },
	}
	changed := 0
	oldStore, oldWS, oldChanged, oldPrefix := pluginStore, workspace.PluginStore, pluginChanged, pluginPrefix
	pluginStore = func() *plugin.Store { return s }
	workspace.PluginStore = pluginStore
	pluginChanged = func(*Env) { changed++ }
	pluginPrefix = func() string { return "C-b" }
	t.Cleanup(func() {
		pluginStore, workspace.PluginStore, pluginChanged, pluginPrefix = oldStore, oldWS, oldChanged, oldPrefix
	})
	return s, &changed
}

// TestPluginCommand (D190, D191): link, list (text and JSON), disable,
// enable and remove; each change told to the running i-mux.
func TestPluginCommand(t *testing.T) {
	_, changed := useTestPlugins(t)
	if out, _, code := runCLI(t, "plugin"); code != ExitOK || !strings.Contains(out, "No plugins installed") {
		t.Fatalf("empty list: %d %q", code, out)
	}
	dir := filepath.Join(t.TempDir(), "hello")
	testutil.WriteFile(t, filepath.Join(dir, plugin.ManifestFile), []byte(testPluginManifest+"\nhomepage = \"x\"\n"))
	out, errOut, code := runCLI(t, "plugin", "link", dir)
	if code != ExitOK || !strings.Contains(out, "Linked hello (1.2.0)") || !strings.Contains(errOut, "homepage") {
		t.Fatalf("link: %d %q %q", code, out, errOut)
	}
	if out, _, _ := runCLI(t, "plugin", "list"); !strings.Contains(out, "hello") || !strings.Contains(out, "1.2.0") || !strings.Contains(out, "linked") || !strings.Contains(out, "✓") {
		t.Errorf("list: %q", out)
	}
	out, _, code = runCLI(t, "plugin", "list", "--json")
	var rows []pluginRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil || code != ExitOK {
		t.Fatalf("json: %v %q", err, out)
	}
	if len(rows) != 1 || rows[0].ID != "hello" || !rows[0].Runs || !rows[0].Enabled || len(rows[0].Commands) != 1 ||
		rows[0].Commands[0].Key != "H" || rows[0].Commands[0].In != plugin.InPopup || len(rows[0].Events) != 1 || rows[0].Dir != dir {
		t.Errorf("json rows %+v", rows)
	}
	if _, _, code := runCLI(t, "plugin", "disable", "hello"); code != ExitOK {
		t.Fatalf("disable: %d", code)
	}
	if out, _, _ := runCLI(t, "plugin", "list"); !strings.Contains(out, "disabled") {
		t.Errorf("disabled: %q", out)
	}
	if _, _, code := runCLI(t, "plugin", "enable", "hello"); code != ExitOK {
		t.Fatalf("enable: %d", code)
	}
	if _, _, code := runCLI(t, "plugin", "remove", "hello"); code != ExitOK {
		t.Fatalf("remove: %d", code)
	}
	if *changed != 4 {
		t.Errorf("%d changes told, want 4 (link, disable, enable, remove)", *changed)
	}
	if _, errOut, code := runCLI(t, "plugin", "remove", "hello"); code == ExitOK || !strings.Contains(errOut, "no plugin") {
		t.Errorf("removed twice: %d %q", code, errOut)
	}
	if _, _, code := runCLI(t, "plugin", "frobnicate"); code == ExitOK {
		t.Error("an unknown subcommand passed")
	}
}

// TestPluginListSaysWhy: a plugin that does not run says why.
func TestPluginListSaysWhy(t *testing.T) {
	useTestPlugins(t)
	dir := filepath.Join(t.TempDir(), "needs")
	testutil.WriteFile(t, filepath.Join(dir, plugin.ManifestFile), []byte("requires = [\"python3\"]\n"+testPluginManifest))
	out, _, code := runCLI(t, "plugin", "link", dir)
	if code != ExitOK || !strings.Contains(out, "does not run here: needs python3, which is not on PATH") {
		t.Fatalf("link: %d %q", code, out)
	}
	if out, _, _ := runCLI(t, "plugin", "list"); !strings.Contains(out, "✕ needs python3") {
		t.Errorf("list: %q", out)
	}
}

// runCLIIn is runCLI with stdin.
func runCLIIn(t *testing.T, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var o, e bytes.Buffer
	code = Run(&Env{Stdin: strings.NewReader(stdin), Stdout: &o, Stderr: &e}, args)
	return o.String(), e.String(), code
}

// useFakeGitHub points plugin installs at a fake GitHub.
func useFakeGitHub(t *testing.T) *plugintest.GitHub {
	t.Helper()
	g := plugintest.New(t)
	prev := plugin.GitHub
	plugin.GitHub = g.URL
	t.Cleanup(func() { plugin.GitHub = prev })
	t.Setenv("IMUX_PLUGIN_GITHUB", "")
	return g
}

// TestPluginInstall (D191): install shows what the plugin runs and asks;
// no answer installs nothing and says --yes; yes installs; update says up
// to date, then installs a newer commit with --yes.
func TestPluginInstall(t *testing.T) {
	s, changed := useTestPlugins(t)
	g := useFakeGitHub(t)
	v1 := g.Push("acme", "hello", "main", map[string]plugintest.File{
		plugin.ManifestFile: {Body: "requires = [\"hello\"]\n" + testPluginManifest},
	})
	out, errOut, code := runCLIIn(t, "", "plugin", "install", "acme/hello")
	for _, want := range []string{
		"Getting acme/hello from GitHub", "Hello 1.2.0 (hello)", "Says hello",
		"How to use it:", "key H is i-mux's: Greet runs from the Plugins… menu only", "It runs by itself when an agent finishes",
		"Details:", "From acme/hello, the default branch, commit " + v1[:7], "Greet · runs: hello",
		"agent.done · runs: hello --done", "Needs on PATH: hello", "runs as you", "Install Hello? [y/N]",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("preview lacks %q:\n%s", want, out)
		}
	}
	if code == ExitOK || !strings.Contains(errOut, "--yes") {
		t.Errorf("no answer: %d %q", code, errOut)
	}
	if ps, _ := s.List(); len(ps) != 0 || *changed != 0 {
		t.Fatalf("installed without a yes: %+v", ps)
	}
	if out, _, code := runCLIIn(t, "n\n", "plugin", "install", "acme/hello"); code != ExitOK || !strings.Contains(out, "Left as it was") {
		t.Errorf("a no: %d %q", code, out)
	}
	out, errOut, code = runCLIIn(t, "y\n", "plugin", "install", "acme/hello")
	if code != ExitOK || !strings.Contains(out, "Installed Hello 1.2.0") || *changed != 1 {
		t.Fatalf("a yes: %d %q %q", code, out, errOut)
	}
	if out, _, _ := runCLI(t, "plugin", "list"); !strings.Contains(out, "acme/hello@"+v1[:7]) {
		t.Errorf("list: %q", out)
	}
	if out, _, code := runCLI(t, "plugin", "update"); code != ExitOK || !strings.Contains(out, "hello is up to date: 1.2.0, commit "+v1[:7]) {
		t.Errorf("up to date: %d %q", code, out)
	}
	v2 := g.Push("acme", "hello", "main", map[string]plugintest.File{
		plugin.ManifestFile: {Body: strings.Replace(testPluginManifest, "1.2.0", "1.3.0", 1)},
	})
	out, errOut, code = runCLI(t, "plugin", "update", "hello", "--yes")
	if code != ExitOK || !strings.Contains(out, "Updated hello to 1.3.0 (commit "+v2[:7]+")") || *changed != 2 {
		t.Fatalf("update: %d %q %q", code, out, errOut)
	}
}

// TestPluginInstallRefused: a plugin for another system is not installed;
// a bad source says how to write one.
func TestPluginInstallRefused(t *testing.T) {
	s, _ := useTestPlugins(t)
	g := useFakeGitHub(t)
	g.Push("acme", "mac", "main", map[string]plugintest.File{
		plugin.ManifestFile: {Body: "platforms = [\"macos\"]\n" + testPluginManifest},
	})
	_, errOut, code := runCLI(t, "plugin", "install", "acme/mac", "--yes")
	if code == ExitOK || !strings.Contains(errOut, "cannot run here (not made for linux)") {
		t.Errorf("another system: %d %q", code, errOut)
	}
	if ps, _ := s.List(); len(ps) != 0 {
		t.Errorf("installed: %+v", ps)
	}
	if _, errOut, code := runCLI(t, "plugin", "install", "not a repo"); code == ExitOK || !strings.Contains(errOut, "owner/repo") {
		t.Errorf("a bad source: %d %q", code, errOut)
	}
	if _, errOut, code := runCLI(t, "plugin", "install", "acme/hello", "--ref", "nope"); code == ExitOK || !strings.Contains(errOut, "no GitHub repository") {
		t.Errorf("a missing repository: %d %q", code, errOut)
	}
}
