package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin/plugintest"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// usePlugins gives the workspace a store in a temp home with plugins
// linked from manifests (python3 on PATH).
func usePlugins(t *testing.T, manifests ...string) *plugin.Store {
	t.Helper()
	s := &plugin.Store{
		Home: filepath.Join(t.TempDir(), ".imux"), Version: "v0.104.0", System: "linux",
		LookPath: func(p string) (string, error) {
			if p == "python3" {
				return "/usr/bin/python3", nil
			}
			return "", errors.New("not found")
		},
		Now: func() time.Time { return testutil.FrozenTime },
	}
	for i, m := range manifests {
		dir := filepath.Join(t.TempDir(), "p", string(rune('a'+i)))
		testutil.WriteFile(t, filepath.Join(dir, plugin.ManifestFile), []byte(m))
		if _, err := s.Link(dir); err != nil {
			t.Fatal(err)
		}
	}
	old := PluginStore
	PluginStore = func() *plugin.Store { return s }
	t.Cleanup(func() { PluginStore = old })
	return s
}

const reviewrManifest = `id = "reviewr"
name = "Reviewr"
version = "0.1.0"

[[command]]
id = "review"
title = "Review changes"
key = "R"
run = ["python3", "${IMUX_PLUGIN_DIR}/reviewr.py", "review"]

[[command]]
id = "send"
title = "Send review"
key = "b"
in = "background"
run = ["python3", "${IMUX_PLUGIN_DIR}/reviewr.py", "send"]
`

const notesManifest = `id = "notes"
name = "Notes"
version = "1.0.0"

[[command]]
id = "open"
title = "Open notes"
in = "tab"
run = ["vim", "notes.md"]
`

// TestPluginsMenus (D190): the pane menu and the agent menu have Plugins…
// once a plugin has a command; its Quick Pick groups the commands by
// plugin with their keys (a taken key not shown) and runs `plugin run`;
// the help lists the bound keys.
func TestPluginsMenus(t *testing.T) {
	i18n.SetLocale("en")
	w, f, h := testWS(t)
	p := &Pane{ID: "%1", Agent: "claude", CWD: h.Project}
	f.replies["display-message"] = paneRow(p)
	f.replies["list-panes"] = paneRow(p)
	item := func(m *Menu) *MenuItem {
		for i := range m.Items {
			if m.Items[i].Name == "Plugins…" {
				return &m.Items[i]
			}
		}
		return nil
	}
	if item(w.PaneMenu(p, "c1")) != nil {
		t.Fatal("Plugins… without plugins")
	}
	usePlugins(t, reviewrManifest, notesManifest)
	it := item(w.PaneMenu(p, "c1"))
	if it == nil || it.Key != "i" || !strings.Contains(it.Cmd, "__menu --plugins --pane %1 --client c1") {
		t.Fatalf("pane menu: %+v", it)
	}
	am, err := w.AgentMenu(context.Background(), p, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if item(am) == nil {
		t.Fatalf("agent menu: %+v", am.Items)
	}
	got := rows(w.PluginsPick(p, "c1"))
	for _, want := range []string{
		"Notes | Open notes =  → plugin run notes open --pane %1 --client c1",
		"Reviewr | Review changes = prefix R → plugin run reviewr review --pane %1 --client c1",
		"Reviewr | Send review =  → plugin run reviewr send", // b is i-mux's sidebar key
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Quick Pick lacks %q:\n%s", want, got)
		}
	}
	keys := rows(w.KeysPick(p, "c1", "C-b"))
	if !strings.Contains(keys, "Plugins | Reviewr: Review changes = prefix R → plugin run reviewr review --pane %1 --client c1") ||
		strings.Contains(keys, "Send review") || strings.Contains(keys, "Open notes") {
		t.Errorf("help:\n%s", keys)
	}
	// A disabled plugin's commands go; with none left, so does the item.
	s := PluginStore()
	for _, id := range []string{"reviewr", "notes"} {
		if err := s.SetEnabled(id, false); err != nil {
			t.Fatal(err)
		}
	}
	if item(w.PaneMenu(p, "c1")) != nil {
		t.Error("Plugins… with every plugin disabled")
	}
}

// TestOpenPlugin (D190): a popup of 80% closed when it ends well, a pane
// beside, a tab named after the command with its program.
func TestOpenPlugin(t *testing.T) {
	w, f, _ := testWS(t)
	w.Cfg.Workspace.Sidebar = false
	ctx := context.Background()
	prog := []string{"/opt/imux/bin/imux", "__plugin-exec", "--dir", "/w", "--", "python3", "x.py"}
	if err := w.OpenPlugin(ctx, plugin.InPopup, "%1", "c1", "/w", "Reviewr · Review", prog); err != nil {
		t.Fatal(err)
	}
	last := strings.Join(f.calls[len(f.calls)-1], " ")
	for _, want := range []string{"display-popup -c c1 -t %1 -EE -w 80% -h 80% -d /w -T  Reviewr · Review ", "__plugin-exec --dir /w -- python3 x.py"} {
		if !strings.Contains(last, want) {
			t.Errorf("popup lacks %q: %s", want, last)
		}
	}
	f.replies["split-window"] = "%7\n"
	if err := w.OpenPlugin(ctx, plugin.InPane, "%1", "c1", "/w", "Review", prog); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(callsWith(f, "split-window"), "split-window -h -t %1 -c /w -P -F #{pane_id}") {
		t.Errorf("pane: %s", callsWith(f, "split-window"))
	}
	f.replies["display-message"] = "@2\n"
	f.replies["new-window"] = "%8\n"
	if err := w.OpenPlugin(ctx, plugin.InTab, "%1", "c1", "/w", "Review", prog); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(callsWith(f, "new-window"), "new-window -a -t @2 -c /w -P -F #{pane_id}") ||
		!strings.Contains(callsWith(f, "set-option"), "set-option -w -t %8 @imux_tab Review") {
		t.Errorf("tab: %s / %s", callsWith(f, "new-window"), callsWith(f, "set-option"))
	}
	if err := w.OpenPlugin(ctx, "elsewhere", "%1", "c1", "/w", "x", prog); err == nil {
		t.Error("an unknown place opened")
	}
}

// callsWith is the engine invocations that hold word, joined.
func callsWith(f *fakeEngine, word string) string {
	var out []string
	for _, c := range f.calls {
		if j := strings.Join(c, " "); strings.Contains(j, " "+word+" ") {
			out = append(out, j)
		}
	}
	return strings.Join(out, "\n")
}

// TestPluginRowMenu (D192): an installed plugin's ⋯ has Details…, Disable
// or Enable, Update for one from GitHub (not a linked one) and Remove…,
// which asks first.
func TestPluginRowMenu(t *testing.T) {
	i18n.SetLocale("en")
	w, _, _ := testWS(t)
	s := usePlugins(t, notesManifest)
	g := plugintest.New(t)
	prev := plugin.GitHub
	plugin.GitHub = g.URL
	t.Cleanup(func() { plugin.GitHub = prev })
	t.Setenv("IMUX_PLUGIN_GITHUB", "")
	g.Push("acme", "reviewr", "main", map[string]plugintest.File{plugin.ManifestFile: {Body: reviewrManifest}})
	src, _ := plugin.ParseSource("acme/reviewr")
	st, err := s.Fetch(context.Background(), src, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Install(st); err != nil {
		t.Fatal(err)
	}
	items := func(m *Menu) string {
		var b strings.Builder
		for _, it := range m.Items {
			b.WriteString(it.Name + " [" + it.Key + "] " + it.Cmd + "\n")
		}
		return b.String()
	}
	m := w.PluginRowMenu("reviewr", "/dev/pts/3")
	got := items(m)
	for _, want := range []string{
		"Details… [d] display-popup -E -w 84 -h 80% ",
		"plugin dialog --id reviewr",
		"Disable [e] ",
		"plugin disable reviewr",
		"Update… [u] display-popup -E -w 84 -h 80% ",
		"plugin dialog --update reviewr",
		"Remove… [x] ",
		"plugin confirm-rm reviewr --client /dev/pts/3",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("menu lacks %q:\n%s", want, got)
		}
	}
	if m.Title != "📦 Reviewr 0.1.0" {
		t.Errorf("title %q", m.Title)
	}
	// A linked plugin is not updated; a disabled one is enabled.
	if err := s.SetEnabled("notes", false); err != nil {
		t.Fatal(err)
	}
	got = items(w.PluginRowMenu("notes", ""))
	if strings.Contains(got, "Update") || !strings.Contains(got, "Enable [e] ") || !strings.Contains(got, "plugin enable notes") ||
		strings.Contains(got, "--client") {
		t.Errorf("linked, disabled:\n%s", got)
	}
	rm := w.PluginRemoveMenu("notes", "/dev/pts/3")
	if got := items(rm); !strings.Contains(rm.Title, "Remove plugin notes?") || !strings.Contains(got, "Yes, remove [y] ") ||
		!strings.Contains(got, "plugin remove notes") || !strings.Contains(got, "Cancel [n] \n") {
		t.Errorf("remove: %s\n%s", rm.Title, got)
	}
}

// TestPluginCommandsLeaveHere (D200): a command in here runs from a
// terminal only, so the menus, the Plugins… Quick Pick and the keys do not
// list it.
func TestPluginCommandsLeaveHere(t *testing.T) {
	usePlugins(t, notesManifest+`
[[command]]
id = "agent"
title = "For an agent"
in = "here"
run = ["vim", "--version"]
`)
	es := pluginCommands()
	if len(es) != 1 || es[0].Command.ID != "open" {
		t.Errorf("commands: %+v", es)
	}
}
