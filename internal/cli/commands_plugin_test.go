package cli

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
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
	oldStore, oldChanged := pluginStore, pluginChanged
	pluginStore = func() *plugin.Store { return s }
	pluginChanged = func(*Env) { changed++ }
	t.Cleanup(func() { pluginStore, pluginChanged = oldStore, oldChanged })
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
	if code != ExitOK || !strings.Contains(out, "linked hello (1.2.0)") || !strings.Contains(errOut, "homepage") {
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
