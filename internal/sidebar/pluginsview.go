package sidebar

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
)

// PluginStore is the plugins the Plugins view shows (D192); tests replace
// it.
var PluginStore = plugin.Default

// The size of the plugin dialog's popup (D192).
const (
	PluginDialogW = "84"
	PluginDialogH = "80%"
)

// PluginSearchAfter is how long the view waits after a change of its box
// before it searches GitHub.
var PluginSearchAfter = 600 * time.Millisecond

// PluginRow is an installed plugin in the Plugins view (D192).
type PluginRow struct {
	ID, Name, Version, Description string
	Source                         string // owner/repo[/folder]; "" when linked
	Off                            bool   // disabled
	Problem                        string // why it does not run here ("" when it does)
}

// PluginRailItem is a plugin command's icon on the rail (D201).
type PluginRailItem struct {
	Icon, Label string
	Nerd        string // its icon in the nerd theme (D203); "" for Icon
	Plugin, Cmd string // the plugin's id and the command's
}

// PluginRailMax is how many plugin icons the rail shows at most: the
// rail's own views stay on screen.
const PluginRailMax = 4

// The rail's plugin icons, read again when plugins.json changes or after
// pluginRailTTL (a linked plugin's manifest changes without it).
var (
	railMu    sync.Mutex
	railKey   string
	railAt    time.Time
	railCache []PluginRailItem
)

const pluginRailTTL = 10 * time.Second

// gatherPluginRail is the rail's plugin icons: the commands with a rail
// icon of the plugins that run here, by plugin id then command order, at
// most PluginRailMax.
func gatherPluginRail() []PluginRailItem {
	st := PluginStore()
	key := ""
	if fi, err := os.Stat(filepath.Join(st.Home, "plugins.json")); err == nil {
		key = st.Home + "/" + fi.ModTime().String() + "/" + strconv.FormatInt(fi.Size(), 10)
	}
	railMu.Lock()
	defer railMu.Unlock()
	if key == railKey && time.Since(railAt) < pluginRailTTL {
		return railCache
	}
	railKey, railAt, railCache = key, time.Now(), nil
	if key == "" {
		return nil
	}
	ps, err := st.List()
	if err != nil {
		return nil
	}
	for _, p := range ps {
		if !p.Runs() {
			continue
		}
		var cs []plugin.Command
		for _, c := range p.Manifest.Commands {
			if c.Rail != "" && c.In != plugin.InHere && plugin.RailIcon(c.Rail) {
				cs = append(cs, c)
			}
		}
		for _, c := range cs {
			// The plugin's name for its only icon, else each command's title.
			label := p.Manifest.Name
			if len(cs) > 1 {
				label = c.Title
			}
			if len(railCache) < PluginRailMax {
				it := PluginRailItem{Icon: c.Rail, Label: label, Plugin: p.ID, Cmd: c.ID}
				if plugin.NerdIcon(c.RailNerd) {
					it.Nerd = c.RailNerd
				}
				railCache = append(railCache, it)
			}
		}
	}
	return railCache
}

// pluginRailArgs is imux's arguments that run a rail icon's command for
// pane on client.
func pluginRailArgs(a Action, pane, client string) []string {
	return append([]string{"plugin", "run", a.Path, a.Section, "--pane", pane}, clientArgs(client)...)
}

// FoundRow is a repository GitHub's search found (DISCOVER).
type FoundRow struct {
	Name        string // owner/repo
	Description string
	Stars       int
}

// PluginsState is the Plugins view's search box and DISCOVER's rows: this
// sidebar's own.
type PluginsState struct {
	Box   Field
	Focus bool // the box has the cursor
	Away  bool // the pane lost the focus: no cursor drawn
	Found []FoundRow
	For   string    // the words Found is for (plugin.SearchKey)
	At    time.Time // when Found came
	Note  string    // GitHub's refusal or another error
	Busy  bool      // a search is coming
}

// Query is the box's words, as a search takes them.
func (p PluginsState) Query() string { return plugin.SearchKey(p.Box.String()) }

// gatherPlugins reads the installed plugins for the Plugins view.
func gatherPlugins() []PluginRow {
	ps, err := PluginStore().List()
	if err != nil {
		return nil
	}
	out := make([]PluginRow, 0, len(ps))
	for _, p := range ps {
		r := PluginRow{ID: p.ID, Name: p.ID, Source: p.Source, Off: p.Disabled}
		if p.Manifest != nil {
			r.Name, r.Version, r.Description = p.Manifest.Name, p.Manifest.Version, p.Manifest.Description
		}
		if p.Problem != nil {
			r.Problem = p.Problem.String()
		}
		out = append(out, r)
	}
	return out
}

// matches reports whether an installed plugin shows for the box's words:
// every word in its id, name or description.
func (r PluginRow) matches(q string) bool {
	text := strings.ToLower(r.ID + " " + r.Name + " " + r.Description)
	for _, w := range strings.Fields(q) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// foundFrom is DISCOVER's rows of a kept search, and what to say instead
// of them (GitHub's refusal, another error).
func foundFrom(r plugin.Searched) ([]FoundRow, string) {
	if err := r.Error(); err != nil {
		var le *plugin.LimitError
		if errors.As(err, &le) {
			if le.Until.IsZero() {
				return nil, i18n.T("plugins.limit")
			}
			return nil, i18n.T("plugins.limit_until", le.Until.Local().Format("15:04"))
		}
		return nil, i18n.T("plugins.search_failed", err)
	}
	out := make([]FoundRow, 0, len(r.Found))
	for _, f := range r.Found {
		out = append(out, FoundRow{Name: f.Name(), Description: f.Description, Stars: f.Stars})
	}
	return out, ""
}

// renderPlugins is the Plugins view (D192): PLUGINS and 🔗 (Install from
// a link…), the search box, INSTALLED (the box's words filter it) and
// DISCOVER (GitHub's search for the topic and the box's words).
func renderPlugins(m Model, w, h int) ([]Line, ListView) {
	ic := m.icons()
	p := m.Plugins
	link := button(ic.Link, muted, Action{Kind: ActPluginLink})
	link.Tip = i18n.T("plugins.link")
	head, style := " "+i18n.T("sidebar.plugins"), title
	if m.Tip != "" {
		head, style = " "+m.Tip, tipStyle
	}
	out := []Line{buttons(w, Cell{Text: style + fit(head, w-link.W) + reset}, link)}
	bw := max(w-2, 4)
	box := fieldCell(p.Box, p.Focus, p.Focus && !p.Away, 1, bw, i18n.T("plugins.search_placeholder"), func(start int) Action {
		return Action{Kind: ActPluginBox, Section: strconv.Itoa(start) + ":" + strconv.Itoa(railW+1+1)}
	})
	out = append(out, Line{Text: compose([]Cell{{X: 0, W: 1, Text: " "}, box}, w), Cells: []Cell{{X: 0, W: 1, Text: " "}, box}})
	q := p.Query()
	var rows []Line
	section := func(name string, n int) {
		label := " " + name
		if n >= 0 {
			label += " " + strconv.Itoa(n)
		}
		rows = append(rows, Line{Text: strings.Repeat(" ", w)}, Line{Text: bold + fit(label, w) + reset})
	}
	installed := map[string]bool{}
	var shown []PluginRow
	for _, r := range m.PluginRows {
		installed[strings.ToLower(r.Source)] = true
		if r.matches(q) {
			shown = append(shown, r)
		}
	}
	section(i18n.T("plugins.installed"), len(shown))
	if len(shown) == 0 {
		text := i18n.T("plugins.none_installed")
		if len(m.PluginRows) > 0 {
			text = i18n.T("plugins.none_match")
		}
		for _, l := range wrapWords(text, w-3) {
			rows = append(rows, Line{Text: muted + fit("  "+l, w) + reset})
		}
	}
	for _, r := range shown {
		rows = append(rows, installedRow(r, ic, w))
	}
	section(i18n.T("plugins.discover"), -1)
	switch {
	case p.Note != "":
		for _, l := range wrapWords(p.Note, w-3) {
			rows = append(rows, Line{Text: yellow + fit("  "+l, w) + reset})
		}
	case p.Busy && (p.For != q || len(p.Found) == 0):
		rows = append(rows, Line{Text: muted + fit("  "+i18n.T("plugins.searching"), w) + reset})
	case len(p.Found) == 0:
		for _, l := range wrapWords(i18n.T("plugins.none_found", plugin.Topic), w-3) {
			rows = append(rows, Line{Text: muted + fit("  "+l, w) + reset})
		}
	}
	if p.Note == "" {
		for _, f := range p.Found {
			rows = append(rows, foundRows(f, installed[strings.ToLower(f.Name)], w)...)
		}
	}
	rows = append(rows, Line{Text: strings.Repeat(" ", w)},
		Line{Text: cyan + fit("  "+ic.Link+" "+i18n.T("plugins.link"), w) + reset, Action: Action{Kind: ActPluginLink}})
	n := 0
	if h > 0 {
		n = h - len(out)
	}
	return withList(out, rows, m.Scroll, n, w)
}

// installedRow is an installed plugin's row: 📦, its name and version,
// "off" when disabled, ⚠ when it does not run here, and ⋯ (its menu). A
// click shows its details.
func installedRow(r PluginRow, ic Icons, w int) Line {
	more := button(ic.More, muted, Action{Kind: ActPluginMenu, Path: r.ID})
	more.Tip = i18n.T("plugins.more")
	var tail []string
	if r.Version != "" {
		tail = append(tail, r.Version)
	}
	if r.Off {
		tail = append(tail, i18n.T("plugins.off"))
	}
	name := r.Name
	color := ""
	switch {
	case r.Problem != "":
		name, color = "⚠ "+name, yellow
	case r.Off:
		color = muted
	}
	text := " 📦 " + color + name + reset
	if len(tail) > 0 {
		text += muted + " " + strings.Join(tail, " · ") + reset
	}
	main := Cell{Text: Cut(text, 0, w-more.W), Action: Action{Kind: ActPluginOpen, Path: r.ID, Section: "installed"}}
	return buttons(w, main, more)
}

// foundRows is a repository DISCOVER found: owner/repo with ★ and its
// stars (or "installed"), its description under it, dimmed. A click opens
// its details, which install it.
func foundRows(f FoundRow, installed bool, w int) []Line {
	a := Action{Kind: ActPluginOpen, Path: f.Name, Section: "found"}
	right := "★ " + strconv.Itoa(f.Stars)
	rc := yellow
	if installed {
		right, rc = "✓ "+i18n.T("plugins.is_installed"), green
	}
	rw := runes(right)
	nw := max(w-rw-3, 4)
	name := fit(f.Name, min(runes(f.Name), nw))
	out := []Line{{Text: spread(" "+bold+name+reset, 1+runes(name), rc+right+reset+" ", rw+1, w), Action: a}}
	if d := strings.TrimSpace(f.Description); d != "" {
		out = append(out, Line{Text: muted + fit("   "+d, w) + reset, Action: a})
	}
	return out
}

// pluginsRun is the Plugins view's searches: one at a time, after a
// pause in the typing, in the background.
type pluginsRun struct {
	gen   int
	due   chan int
	found chan pluginsFound
	busy  bool // a search runs
}

// pluginsFound is a search's answer for the words it was for.
type pluginsFound struct {
	key string
	r   plugin.Searched
}

func (r *pluginsRun) ensure() {
	if r.due == nil {
		r.due, r.found = make(chan int, 4), make(chan pluginsFound, 1)
	}
}

// pluginsTyping reports whether ev goes to the Plugins view's box.
func (s *sidebar) pluginsTyping(ev Event) bool {
	return s.model.View == ViewPlugins && s.plug.Focus && (ev.Kind == EvKey || ev.Kind == EvPaste)
}

// pluginsKey is a key typed into the Plugins view's box: its words
// change, INSTALLED follows at once and DISCOVER after a pause.
func (s *sidebar) pluginsKey(ev Event) {
	p := &s.plug
	if ev.Kind == EvPaste {
		if p.Box.insert(ev.Text) {
			s.pluginsChanged()
		}
		return
	}
	switch ev.Key {
	case "esc", "ctrl-c", "enter", "down", "tab":
		p.Focus = false
		return
	}
	if _, changed := p.Box.key(ev.Key); changed {
		s.pluginsChanged()
	}
}

// pluginsChanged searches again once the typing pauses.
func (s *sidebar) pluginsChanged() {
	r := &s.plugRun
	r.ensure()
	r.gen++
	s.plug.Busy = true
	gen, due := r.gen, r.due
	time.AfterFunc(PluginSearchAfter, func() { due <- gen })
}

// syncPlugins follows a gather: the view shown, DISCOVER is searched for
// the box's words unless it shows them or a search for them runs.
func (s *sidebar) syncPlugins() {
	if s.model.View != ViewPlugins {
		return
	}
	p := &s.plug
	q := p.Query()
	stale := p.For != q || p.Found == nil && p.Note == "" || time.Since(p.At) > plugin.SearchFresh
	if stale && !s.plugRun.busy {
		s.startPlugins()
	}
}

// startPlugins shows DISCOVER's kept answer for the box's words when it is
// fresh, else asks GitHub in the background; the answer comes to the loop
// (takePlugins).
func (s *sidebar) startPlugins() {
	r := &s.plugRun
	r.ensure()
	st := PluginStore()
	q := s.plug.Query()
	if c := st.Cached(q); c.Fresh(time.Now()) {
		s.takePlugins(pluginsFound{key: q, r: c})
		return
	}
	if r.busy {
		return
	}
	r.busy, s.plug.Busy = true, true
	found := r.found
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		found <- pluginsFound{key: q, r: st.SearchNow(ctx, q)}
	}()
}

// takePlugins shows a search's answer; a search for the words typed since
// starts.
func (s *sidebar) takePlugins(f pluginsFound) {
	r, p := &s.plugRun, &s.plug
	r.busy = false
	p.Found, p.Note = foundFrom(f.r)
	p.For, p.At, p.Busy = f.key, time.Now(), false
	if q := p.Query(); q != f.key {
		p.Busy = true
		s.startPlugins()
	}
}

// pluginsBoxClick puts the cursor in the box where it was clicked (x, the
// sidebar's column from 1): a's Section is its first rune shown and the
// column its text starts at.
func (s *sidebar) pluginsBoxClick(a Action, x int) {
	start, x0, ok := strings.Cut(a.Section, ":")
	if !ok {
		return
	}
	st, _ := strconv.Atoi(start)
	c, _ := strconv.Atoi(x0)
	s.plug.Focus, s.plug.Away = true, false
	s.plug.Box.clickAt(st, c, x)
}
