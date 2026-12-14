package sidebar

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin/plugintest"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestPluginsView (D192): Plugins is the rail's last view, with the
// package; PLUGINS and 🔗, the search box, INSTALLED (version, off, ⚠, ⋯)
// filtered by the box, DISCOVER (★ and the stars, "installed", the
// description under) or what GitHub said instead, Install from a link…;
// every row as wide as the sidebar, each with its action.
func TestPluginsView(t *testing.T) {
	i18n.SetLocale("en")
	top, _ := railItems(IconsEmoji)
	if it := top[len(top)-1]; it.view != ViewPlugins || it.icon != "📦" || i18n.T(it.label) != "Plugins" {
		t.Fatalf("last rail item %+v", it)
	}
	if nerd, _ := railItems(IconsNerd); nerd[len(nerd)-1].icon != "\ueb29" {
		t.Fatal("the Nerd Font icon is not codicon package")
	}
	m := Model{View: ViewPlugins, Icons: IconsEmoji, PluginRows: []PluginRow{
		{ID: "notes", Name: "Notes", Version: "1.2.0", Description: "Notes beside the agent", Source: "bob/notes", Off: true},
		{ID: "reviewr", Name: "Reviewr", Version: "0.1.0", Description: "Review an agent's diff", Source: "acme/reviewr"},
		{ID: "win", Name: "Win", Version: "1.0.0", Problem: "for windows only"},
	}, Plugins: PluginsState{Found: []FoundRow{
		{Name: "acme/reviewr", Description: "Review an agent's diff", Stars: 40},
		{Name: "carol/timer", Description: "A timer in the status line", Stars: 7},
	}}}
	const w = 50
	text, lines := drawPlugins(t, m, w)
	for _, want := range []string{
		"PLUGINS", "Search plugins", "INSTALLED 3", "📦 Notes 1.2.0 · off", "📦 Reviewr 0.1.0", "⚠ Win 1.0.0",
		"DISCOVER", "acme/reviewr", "✓ installed", "carol/timer", "★ 7", "A timer in the status line", "🔗 Install from a link…",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("view lacks %q:\n%s", want, text)
		}
	}
	acts := map[string]Action{}
	for _, l := range lines {
		for x := range w {
			if a := l.ActionAt(x); a.Kind != ActNone {
				acts[a.Path+"|"+a.Section+"|"+string(rune('0'+int(a.Kind)%40))] = a
			}
		}
	}
	has := func(k ActionKind, path, section string) bool {
		for _, a := range acts {
			if a.Kind == k && a.Path == path && a.Section == section {
				return true
			}
		}
		return false
	}
	if !has(ActPluginOpen, "reviewr", "installed") || !has(ActPluginMenu, "reviewr", "") || !has(ActPluginOpen, "carol/timer", "found") || !has(ActPluginLink, "", "") {
		t.Errorf("actions: %+v", acts)
	}

	// The box's words filter INSTALLED; DISCOVER says what GitHub said.
	m.Plugins.Box.set("DIFF")
	m.Plugins.Note = "GitHub's limit for searches without a sign-in is reached until 15:04."
	text, _ = drawPlugins(t, m, w)
	if !strings.Contains(text, "INSTALLED 1") || strings.Contains(text, "Notes 1.2.0") || !strings.Contains(text, "until 15:04") || strings.Contains(text, "carol/timer") {
		t.Errorf("filtered:\n%s", text)
	}
	m.Plugins.Box.set("nothing")
	if text, _ = drawPlugins(t, m, w); !strings.Contains(text, "No installed plugin matches.") {
		t.Errorf("no match:\n%s", text)
	}
	m.PluginRows, m.Plugins = nil, PluginsState{Found: []FoundRow{}}
	if text, _ = drawPlugins(t, m, w); !strings.Contains(text, "No plugin installed yet") || !strings.Contains(text, "imux-plugin matches") {
		t.Errorf("empty:\n%s", text)
	}
}

// drawPlugins is the Plugins view at w columns: its plain text, and its
// rows (every one w wide).
func drawPlugins(t *testing.T, m Model, w int) (string, []Line) {
	t.Helper()
	sc := Render(m, w+railW, 0, NoItem)
	var b strings.Builder
	var lines []Line
	for _, l := range sc.Lines {
		if got := DisplayWidth(Plain(l.Text)); got != w+railW {
			t.Errorf("row %q is %d wide, want %d", Plain(l.Text), got, w+railW)
		}
		b.WriteString(Plain(l.Text) + "\n")
		lines = append(lines, Line{Text: l.Text, Action: l.Action, Cells: shiftCells(l.Cells, railW)})
	}
	return b.String(), lines
}

// shiftCells is cells moved left by n columns (the rail's).
func shiftCells(cells []Cell, n int) []Cell {
	out := make([]Cell, 0, len(cells))
	for _, c := range cells {
		c.X -= n
		out = append(out, c)
	}
	return out
}

// pluginsSidebar is a sidebar on the Plugins view, its plugins in a temp
// home, GitHub the fake.
func pluginsSidebar(t *testing.T) (*sidebar, *plugintest.GitHub, *plugin.Store) {
	t.Helper()
	testutil.Isolate(t)
	i18n.SetLocale("en")
	g := plugintest.New(t)
	prev, prevAfter := plugin.GitHub, PluginSearchAfter
	plugin.GitHub, PluginSearchAfter = g.URL, time.Millisecond
	t.Setenv("IMUX_PLUGIN_GITHUB", "")
	st := &plugin.Store{Home: filepath.Join(t.TempDir(), ".imux"), System: plugin.System()}
	prevStore := PluginStore
	PluginStore = func() *plugin.Store { return st }
	t.Cleanup(func() { plugin.GitHub, PluginSearchAfter, PluginStore = prev, prevAfter, prevStore })
	s := &sidebar{
		t: &engine.Client{Bin: "imux-core", Runner: &cmdRunner{}}, o: Options{Source: &Source{Cfg: config.Default()}, Self: "/opt/imux", Pane: "%0", Out: &bytes.Buffer{}},
		sel: NoItem, noTip: NoItem, win: Window{Width: 50, Height: 40, Client: "/dev/pts/3"},
		model: Model{View: ViewPlugins, Target: "%1", Icons: IconsEmoji},
	}
	s.find.Focus = -1
	s.plugRun.ensure()
	return s, g, st
}

// TestPluginsSearch (D192): the view searches GitHub in the background
// when it shows; typing in the box searches again after a pause, for its
// words; an answer is kept for the other sidebars; GitHub's refusal is said
// as its limit. Keys reach the box only while it has the cursor.
func TestPluginsSearch(t *testing.T) {
	s, g, st := pluginsSidebar(t)
	files := map[string]plugintest.File{plugin.ManifestFile: {Body: "id = \"x\"\n"}}
	g.Push("acme", "reviewr", "main", files)
	g.Describe("acme", "reviewr", "Review an agent's diff", 40)
	g.Push("bob", "notes", "main", files)
	g.Describe("bob", "notes", "Notes beside the agent", 90)
	ctx := context.Background()
	s.syncPlugins()
	if !s.plug.Busy || !strings.Contains(screenOf(s), "Searching GitHub…") {
		t.Fatalf("no search started:\n%s", screenOf(s))
	}
	takeFound(t, s)
	text := screenOf(s)
	if !strings.Contains(text, "bob/notes") || !strings.Contains(text, "acme/reviewr") || strings.Index(text, "bob/notes") > strings.Index(text, "acme/reviewr") {
		t.Fatalf("found:\n%s", text)
	}
	// Keys go to the box once it has the cursor.
	typeKeys(s, "d")
	if s.plug.Box.String() != "" {
		t.Fatal("a key reached the box without the cursor")
	}
	s.do(ctx, Action{Kind: ActPluginBox})
	typeWord(s, "diff")
	if s.plug.Box.String() != "diff" || !s.plug.Busy {
		t.Fatalf("box %q busy %v", s.plug.Box.String(), s.plug.Busy)
	}
	waitDue(t, s)
	takeFound(t, s)
	if text := screenOf(s); !strings.Contains(text, "acme/reviewr") || strings.Contains(text, "bob/notes") {
		t.Fatalf("narrowed:\n%s", text)
	}
	typeKeys(s, "esc")
	if s.plug.Focus {
		t.Fatal("Esc kept the cursor in the box")
	}
	// Another sidebar takes the kept answer: GitHub is not asked again.
	asked := g.Asked("/search")
	s2, _, _ := pluginsSidebarOf(t, st)
	s2.syncPlugins()
	if s2.plugRun.busy || len(s2.plug.Found) != 2 || g.Asked("/search") != asked {
		t.Fatalf("kept: busy %v found %+v asked %d→%d", s2.plugRun.busy, s2.plug.Found, asked, g.Asked("/search"))
	}
	// GitHub's refusal, said as its limit.
	g.Limited = true
	s2.plug.Box.set("timer")
	s2.startPlugins()
	takeFound(t, s2)
	if text := screenOf(s2); !strings.Contains(text, "GitHub's limit for searches") || !strings.Contains(text, "is reached until") {
		t.Fatalf("refused:\n%s", text)
	}
}

// waitDue is the loop's side of the box's pause: each key typed has a
// timer, in no set order; the newest one's searches, the older ones are
// let go.
func waitDue(t *testing.T, s *sidebar) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case g := <-s.plugRun.due:
			if g == s.plugRun.gen {
				s.startPlugins()
				return
			}
		case <-deadline:
			t.Fatal("no search after the typing paused")
		}
	}
}

// takeFound is the loop taking a search's answer.
func takeFound(t *testing.T, s *sidebar) {
	t.Helper()
	select {
	case f := <-s.plugRun.found:
		s.takePlugins(f)
	case <-time.After(10 * time.Second):
		t.Fatal("no answer from the search")
	}
}

// pluginsSidebarOf is another sidebar on the Plugins view with store st.
func pluginsSidebarOf(t *testing.T, st *plugin.Store) (*sidebar, *plugintest.GitHub, *plugin.Store) {
	t.Helper()
	s := &sidebar{
		t: &engine.Client{Bin: "imux-core", Runner: &cmdRunner{}}, o: Options{Source: &Source{Cfg: config.Default()}, Self: "/opt/imux", Pane: "%9", Out: &bytes.Buffer{}},
		sel: NoItem, noTip: NoItem, win: Window{Width: 50, Height: 40},
		model: Model{View: ViewPlugins, Icons: IconsEmoji},
	}
	s.find.Focus = -1
	s.plugRun.ensure()
	return s, nil, st
}

// TestPluginRail (D201): a plugin command's rail icon shows below Plugins
// with its title as label and runs the command for the target pane; a
// disabled plugin shows none; four at most.
func TestPluginRail(t *testing.T) {
	_, _, st := pluginsSidebar(t)
	dir := t.TempDir()
	manifest := "id = \"web\"\nname = \"Web\"\nversion = \"1\"\n"
	for i, title := range []string{"Open a page", "Two", "Three", "Four", "Five"} {
		manifest += fmt.Sprintf("[[command]]\nid = \"c%d\"\ntitle = %q\nrun = [\"w\"]\nrail = \"🌐\"\n", i, title)
	}
	if err := os.WriteFile(filepath.Join(dir, plugin.ManifestFile), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Link(dir); err != nil {
		t.Fatal(err)
	}
	items := gatherPluginRail()
	if len(items) != PluginRailMax || items[0] != (PluginRailItem{Icon: "🌐", Label: "Open a page", Plugin: "web", Cmd: "c0"}) {
		t.Fatalf("rail items %+v", items)
	}
	m := Model{View: ViewAgents, Icons: IconsEmoji, PluginRail: items[:1]}
	lines := withRail(nil, m, 40, 60)
	top, _ := railItems(IconsEmoji)
	row := len(top) * 3 // below Plugins, labels shown
	if got := Plain(lines[row].Text); !strings.Contains(got, "🌐") {
		t.Errorf("icon row %q", got)
	}
	if got := Plain(lines[row+1].Text); !strings.Contains(got, "Open a pa") {
		t.Errorf("label row %q", got)
	}
	a := lines[row].ActionAt(2)
	if a.Kind != ActPluginRail || a.Path != "web" || a.Section != "c0" {
		t.Errorf("action %+v", a)
	}
	want := []string{"plugin", "run", "web", "c0", "--pane", "%1", "--client", "/dev/pts/3"}
	if got := pluginRailArgs(a, "%1", "/dev/pts/3"); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("args %v", got)
	}
	// Its only icon is labeled with the plugin's name.
	one := t.TempDir()
	if err := os.WriteFile(filepath.Join(one, plugin.ManifestFile), []byte("id = \"aaa\"\nname = \"Browse\"\nversion = \"1\"\n[[command]]\nid = \"open\"\ntitle = \"Open the browser\"\nrun = [\"w\"]\nrail = \"🌐\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Link(one); err != nil {
		t.Fatal(err)
	}
	if items := gatherPluginRail(); items[0] != (PluginRailItem{Icon: "🌐", Label: "Browse", Plugin: "aaa", Cmd: "open"}) {
		t.Errorf("one icon: %+v", items)
	}
	if err := st.Remove("aaa"); err != nil {
		t.Fatal(err)
	}
	// A Nerd Font glyph in the nerd theme, the emoji in the emoji theme (D203).
	nerd := t.TempDir()
	if err := os.WriteFile(filepath.Join(nerd, plugin.ManifestFile), []byte("id = \"aab\"\nname = \"Browse\"\nversion = \"1\"\n[[command]]\nid = \"open\"\ntitle = \"Open the browser\"\nrun = [\"w\"]\nrail = \"🌐\"\nrail_nerd = \"\\ueb01\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Link(nerd); err != nil {
		t.Fatal(err)
	}
	railMu.Lock()
	railKey = "" // plugins.json may keep its size and time across the change
	railMu.Unlock()
	items = gatherPluginRail()
	if items[0] != (PluginRailItem{Icon: "🌐", Nerd: "\ueb01", Label: "Browse", Plugin: "aab", Cmd: "open"}) {
		t.Fatalf("nerd icon: %+v", items)
	}
	for theme, want := range map[string]string{IconsNerd: "\ueb01", IconsEmoji: "🌐"} {
		m := Model{View: ViewAgents, Icons: theme, PluginRail: items[:1]}
		top, _ := railItems(theme)
		got := Plain(withRail(nil, m, 40, 60)[len(top)*3].Text)
		if !strings.Contains(got, want) || strings.Contains(got, map[string]string{IconsNerd: "🌐", IconsEmoji: "\ueb01"}[theme]) {
			t.Errorf("%s theme: icon row %q, want %q", theme, got, want)
		}
	}
	if err := st.Remove("aab"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetEnabled("web", false); err != nil {
		t.Fatal(err)
	}
	if items := gatherPluginRail(); len(items) != 0 {
		t.Errorf("a disabled plugin's icons: %+v", items)
	}
}
