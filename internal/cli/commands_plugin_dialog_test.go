package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin/plugintest"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugindialog"
)

// TestPluginHow (D201): how to use a plugin, in plain words: a key after
// the prefix, the Plugins… menu without one, a taken key, what an agent
// runs, a rail icon, an event.
func TestPluginHow(t *testing.T) {
	i18n.SetLocale("en")
	m := &plugin.Manifest{ID: "web", Commands: []plugin.Command{
		{ID: "open", Title: "Open a page", Key: "u", In: plugin.InTab, Rail: "🌐"},
		{ID: "side", Title: "Open beside", In: plugin.InPane},
		{ID: "find", Title: "Find", Key: "f"},
		{ID: "agent", Title: "Drive it", In: plugin.InHere},
	}, On: []plugin.Handler{{Event: plugin.EventProjectOpen}}}
	got := pluginHow(m, "C-a", map[string]string{"web/find": "other"})
	want := []string{
		"Press Ctrl+A, then u: Open a page, in a new tab",
		"🌐 on the left panel: Open a page",
		"Open beside, in a pane beside: from the Plugins… menu",
		"key f is plugin other's: Find runs from the Plugins… menu only",
		"Drive it: your agent runs imux plugin run web agent -- …",
		"It runs by itself when a project opens",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("how:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPluginDialogBackend (D192): the Plugins view's dialog downloads and
// shows what `imux plugin install` shows, refuses what it refuses (and one
// whose id another source has), installs and tells i-mux; an installed
// plugin's details say where it comes from, whether it is on and its
// folder.
func TestPluginDialogBackend(t *testing.T) {
	s, changed := useTestPlugins(t)
	g := useFakeGitHub(t)
	v1 := g.Push("acme", "hello", "main", map[string]plugintest.File{plugin.ManifestFile: {Body: testPluginManifest}})
	g.Push("bob", "hello", "main", map[string]plugintest.File{plugin.ManifestFile: {Body: testPluginManifest}})
	g.Push("acme", "mac", "main", map[string]plugintest.File{plugin.ManifestFile: {Body: "platforms = [\"macos\"]\n" + strings.Replace(testPluginManifest, `"hello"`, `"mac"`, 1)}})
	e := &Env{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	be := pluginBackend(e, s)
	ctx := context.Background()
	if _, err := be.Fetch(ctx, "not a repo"); err == nil || !strings.Contains(err.Error(), "owner/repo") {
		t.Errorf("a bad source: %v", err)
	}
	st, err := be.Fetch(ctx, "acme/hello")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(be.Describe(st), "\n")
	for _, want := range []string{
		"Hello 1.2.0 (hello)", "Says hello", "How to use it:", "  key H is i-mux's: Greet runs from the Plugins… menu only",
		"  It runs by itself when an agent finishes", plugindialog.Dim + "Details:",
		plugindialog.Dim + "  From acme/hello, the default branch, commit " + v1[:7], plugindialog.Dim + "  Greet · runs: hello",
		plugindialog.Dim + "  agent.done · runs: hello --done", "runs as you",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("details lack %q:\n%s", want, text)
		}
	}
	if err := be.Refused(st); err != nil {
		t.Errorf("refused: %v", err)
	}
	if got := be.State(st); got != plugindialog.StateNew {
		t.Errorf("not installed: state %q", got)
	}
	msg, err := be.Install(st)
	if err != nil || msg != "Installed Hello 1.2.0." || *changed != 1 {
		t.Fatalf("install: %q %v (changed %d)", msg, err, *changed)
	}
	// Found again (DISCOVER, D201): installed and up to date.
	again, err := be.Fetch(ctx, "acme/hello")
	if err != nil {
		t.Fatal(err)
	}
	if got := be.State(again); got != plugindialog.StateCurrent {
		t.Errorf("installed at this commit: state %q", got)
	}
	again.Discard()
	// Another source with the same id is refused before Install.
	other, err := be.Fetch(ctx, "bob/hello")
	if err != nil {
		t.Fatal(err)
	}
	if got := be.State(other); got != plugindialog.StateNew {
		t.Errorf("another source: state %q", got)
	}
	if err := be.Refused(other); err == nil || !strings.Contains(err.Error(), "remove it first") {
		t.Errorf("another source: %v", err)
	}
	other.Discard()
	mac, err := be.Fetch(ctx, "acme/mac")
	if err != nil {
		t.Fatal(err)
	}
	if err := be.Refused(mac); err == nil || !strings.Contains(err.Error(), "not made for linux") {
		t.Errorf("another system: %v", err)
	}
	mac.Discard()
	// An update: nothing newer, then a newer commit, said as an update.
	if st, err := be.FetchUpdate(ctx, "hello"); st != nil || err != nil {
		t.Errorf("up to date: %v %v", st, err)
	}
	v2 := g.Push("acme", "hello", "main", map[string]plugintest.File{plugin.ManifestFile: {Body: strings.Replace(testPluginManifest, "1.2.0", "1.3.0", 1)}})
	st, err = be.FetchUpdate(ctx, "hello")
	if err != nil || st == nil {
		t.Fatalf("newer: %v %v", st, err)
	}
	if got := be.State(st); got != plugindialog.StateNewer {
		t.Errorf("a newer commit: state %q", got)
	}
	if text := strings.Join(be.Describe(st), "\n"); !strings.Contains(text, "It replaces the installed 1.2.0 (commit "+v1[:7]+")") {
		t.Errorf("update details:\n%s", text)
	}
	if msg, err := be.Install(st); err != nil || msg != "Updated hello to 1.3.0 (commit "+v2[:7]+")." {
		t.Errorf("update: %q %v", msg, err)
	}
	// An installed plugin's details.
	if err := s.SetEnabled("hello", false); err != nil {
		t.Fatal(err)
	}
	lines, err := be.Installed("hello")
	text = strings.Join(lines, "\n")
	if err != nil || !strings.Contains(text, "Hello 1.3.0 (hello)") || !strings.Contains(text, "From acme/hello") ||
		!strings.Contains(text, "Disabled") || !strings.Contains(text, "Its folder: ") {
		t.Errorf("installed: %v\n%s", err, text)
	}
	if _, err := be.Installed("gone"); err == nil {
		t.Error("details of one not installed")
	}
}

// TestPluginDialogCommand: the dialog needs a terminal and one of a
// source, --id, --update and --link.
func TestPluginDialogCommand(t *testing.T) {
	useTestPlugins(t)
	for _, args := range [][]string{
		{"plugin", "dialog"},
		{"plugin", "dialog", "acme/hello", "--link"},
		{"plugin", "dialog", "--id", "hello", "--update", "hello"},
		{"plugin", "dialog", "a/b", "c/d"},
		{"plugin", "dialog", "acme/hello"}, // no terminal
		{"plugin", "menu"},
	} {
		if _, errOut, code := runCLI(t, args...); code != ExitUsage || !strings.Contains(errOut, "plugin") {
			t.Errorf("%v: %d %q", args, code, errOut)
		}
	}
}
