package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin/plugintest"
)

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
		"Hello 1.2.0 (hello)", "Says hello", "From acme/hello, the default branch, commit " + v1[:7],
		"  Greet · key H · in a popup", "    runs: hello", "agent.done", "runs as you",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("details lack %q:\n%s", want, text)
		}
	}
	if err := be.Refused(st); err != nil {
		t.Errorf("refused: %v", err)
	}
	msg, err := be.Install(st)
	if err != nil || msg != "Installed Hello 1.2.0." || *changed != 1 {
		t.Fatalf("install: %q %v (changed %d)", msg, err, *changed)
	}
	// Another source with the same id is refused before Install.
	other, err := be.Fetch(ctx, "bob/hello")
	if err != nil {
		t.Fatal(err)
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
