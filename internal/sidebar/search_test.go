package sidebar

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/search"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// searchSidebar is a sidebar on the Search view of a project with files,
// searching at once (no wait, no background), its engine calls recorded.
func searchSidebar(t *testing.T, files map[string]string) (*sidebar, *cmdRunner, string) {
	t.Helper()
	testutil.Isolate(t)
	i18n.SetLocale("en")
	dir := t.TempDir()
	for name, text := range files {
		testutil.WriteFile(t, filepath.Join(dir, name), []byte(text))
	}
	r := &cmdRunner{}
	s := &sidebar{
		t: &engine.Client{Bin: "imux-core", Runner: r}, o: Options{Source: &Source{Cfg: config.Default()}, Self: "/opt/imux", Pane: "%0", Out: &bytes.Buffer{}},
		sel: NoItem, noTip: NoItem, win: Window{Width: 43, Height: 30, Client: "/dev/pts/3"},
		model: Model{View: ViewSearch, CWD: dir, Target: "%1", Icons: IconsEmoji},
	}
	s.find.Focus = -1
	s.findRun.sync = true
	return s, r, dir
}

func typeKeys(s *sidebar, keys ...string) {
	for _, k := range keys {
		s.handle(context.Background(), Event{Kind: EvKey, Key: k})
	}
}

func typeWord(s *sidebar, word string) {
	for _, r := range word {
		typeKeys(s, string(r))
	}
}

// screenOf is the sidebar drawn, as plain text.
func screenOf(s *sidebar) string {
	s.draw()
	var b strings.Builder
	for _, l := range s.screen.Lines {
		b.WriteString(Plain(l.Text) + "\n")
	}
	return b.String()
}

// TestSearchView (D140): the title's buttons, the query box with its
// toggles (below it when the panel is narrow), the replace box, the files
// to include and exclude, the message, files with their count and matches
// with the match marked; under the pointer a row shows its buttons; Replace
// All asks; every row fits its width.
func TestSearchView(t *testing.T) {
	i18n.SetLocale("en")
	m := model()
	m.View = ViewSearch
	f := SearchState{Focus: boxQuery, Replace: true, Details: true}
	f.Box[boxQuery].set("needle")
	f.Box[boxWith].set("pin")
	f.Box[boxInclude].set("./src")
	f.Results = []search.Match{
		{Path: "src/app.go", Line: 3, Col: 8, Len: 6, Text: "\t// the needle is here, on a line long enough to be cut"},
		{Path: "src/app.go", Line: 9, Col: 1, Len: 6, Text: "\tneedle := 1"},
		{Path: "README.md", Line: 1, Col: 0, Len: 6, Text: "needle in a haystack"},
	}
	f.Folded = map[string]bool{"README.md": true}
	f.Hot = matchKey(f.Gen, 1)
	m.Search = f
	for _, w := range []int{30, 43, 69} {
		for _, confirm := range []bool{false, true} {
			m.Search.Confirm = confirm
			sc := Render(m, w, 24, NoItem)
			for i, l := range sc.Lines {
				if n := DisplayWidth(Plain(l.Text)); n != w {
					t.Errorf("%d wide, confirm %v: row %d is %d wide: %q", w, confirm, i, n, Plain(l.Text))
				}
			}
		}
	}
	m.Search.Confirm = false
	text := screenText(Render(m, 43, 24, NoItem))
	t.Logf("\n%s", text)
	for _, want := range []string{
		"SEARCH", "🔄", "🧹", "⊟", "▾  needle", "Aa ab .*", "pin", "⇉", "./src", "files to exclude", "3 results in 2 files", "⋯",
		"▾ 🐹 app.go  src", "2", "// the needlepin is here", "needlepin := 1", "↪  ×", "▸ 📖 README.md", "1",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %q", want)
		}
	}
	if strings.Contains(text, "haystack") {
		t.Error("a folded file's match shows")
	}
	narrow := screenText(Render(m, 30, 24, NoItem))
	if !strings.Contains(narrow, "▾  needle") || !strings.Contains(narrow, "Aa ab .*") || strings.Contains(narrow, "needle   Aa") {
		t.Errorf("narrow: the toggles are not on their own row:\n%s", narrow)
	}
	m.Search.Confirm = true
	if text := screenText(Render(m, 43, 24, NoItem)); !strings.Contains(text, `Replace 3 occurrences across 2`) || !strings.Contains(text, "Cancel") {
		t.Errorf("Replace All's question:\n%s", text)
	}
	// Empty: the placeholder, no message; an invalid query says so.
	m.Search = SearchState{Focus: -1}
	if text := screenText(Render(m, 43, 24, NoItem)); !strings.Contains(text, "Search ") || strings.Contains(text, "results") {
		t.Errorf("empty:\n%s", text)
	}
	m.Search.Err = i18n.T("search.bad_regex")
	if text := screenText(Render(m, 43, 24, NoItem)); !strings.Contains(text, "Invalid regular expression") {
		t.Errorf("error:\n%s", text)
	}
}

// TestSearchField: typing, moving and deleting in a box; text selected is
// replaced by what is typed; a paste goes in on one line.
func TestSearchField(t *testing.T) {
	var f Field
	text := func() string { return string(f.Text[:f.Cursor]) + "|" + string(f.Text[f.Cursor:]) }
	for _, k := range strings.Split("foo bar", "") {
		f.key(k)
	}
	for _, c := range []struct {
		keys []string
		want string
	}{
		{[]string{"left", "left"}, "foo b|ar"},
		{[]string{"backspace"}, "foo |ar"},
		{[]string{"delete", "x"}, "foo x|r"},
		{[]string{"ctrl-w"}, "foo |r"},
		{[]string{"home", "ctrl-e", "ctrl-u"}, "|"},
	} {
		for _, k := range c.keys {
			f.key(k)
		}
		if text() != c.want {
			t.Errorf("%v: %q, want %q", c.keys, text(), c.want)
		}
	}
	f.set("old")
	f.All = true
	if _, changed := f.key("n"); !changed || text() != "n|" {
		t.Errorf("typing over the selection: %q", text())
	}
	if !f.insert("a\r\nb\tc\x07") || text() != "na  b c|" {
		t.Errorf("a paste: %q", text())
	}
}

// TestSearchFlow (D140): typing finds the matches; a toggle searches
// again; Enter goes to the results and opens the match selected in the
// editor pane, at it with the match selected; Delete dismisses one; a
// file folds; the query is kept for a restart and taken back.
func TestSearchFlow(t *testing.T) {
	s, r, dir := searchSidebar(t, map[string]string{
		"src/app.go": "package app\n\n// the needle is here\nvar Needle = 1\n",
		"README.md":  "no match\n",
	})
	ctx := context.Background()
	s.do(ctx, Action{Kind: ActSearch})
	if s.find.Focus != boxQuery || !strings.Contains(strings.Join(r.calls, "\n"), "select-pane -t %0") {
		t.Fatalf("the view did not take the keys: focus %d, %v", s.find.Focus, r.calls)
	}
	typeWord(s, "needle")
	if got := len(s.find.Results); got != 2 || !strings.Contains(screenOf(s), "2 results in 1 file") {
		t.Fatalf("found %d:\n%s", got, screenOf(s))
	}
	typeKeys(s, "alt-c")
	if len(s.find.Results) != 1 || s.find.Results[0].Line != 3 {
		t.Fatalf("Match Case: %+v", s.find.Results)
	}
	typeKeys(s, "alt-c", "enter")
	if s.find.Focus != -1 || s.screen.ActionOf(s.sel).Kind != ActSearchOpen {
		t.Fatalf("Enter did not select the first match: %+v", s.screen.ActionOf(s.sel))
	}
	var kept string // kept for a restart: the window option
	for _, c := range r.calls {
		if _, v, ok := strings.Cut(c, "set-option -w -t %0 "+OptSearch+" "); ok {
			kept = v
		}
	}
	r.calls = nil
	typeKeys(s, "enter")
	got := strings.Join(r.calls, "\n")
	// The editor's command as the engine gets it (quoted as the system
	// needs: Windows' paths have backslashes).
	want := strings.Join(engine.Program("/opt/imux", "__editor", "--root", dir, "--line", "3", "--col", "8", "--len", "6", "--preview", "--", filepath.Join(dir, "src", "app.go")), " ")
	if !strings.Contains(got, want) {
		t.Errorf("open: %s\nwant %s", got, want)
	}
	typeKeys(s, "down", "delete")
	if len(s.find.Results) != 1 || s.find.Results[0].Line != 3 {
		t.Errorf("Delete dismissed %+v", s.find.Results)
	}
	s.do(ctx, Action{Kind: ActSearchFold, Path: "src/app.go"})
	if text := screenOf(s); strings.Contains(text, "the needle is here") || !strings.Contains(text, "▸ 🐹 app.go") {
		t.Errorf("folded:\n%s", text)
	}
	// Read back by a sidebar that starts.
	if kept == "" {
		t.Fatalf("not kept: %v", r.calls)
	}
	s2, _, _ := searchSidebar(t, nil)
	s2.model.CWD = dir
	s2.win.SearchSaved = kept
	s2.syncSearch(ctx)
	if s2.find.Query() != "needle" || len(s2.find.Results) != 2 {
		t.Errorf("taken back: %q, %d results", s2.find.Query(), len(s2.find.Results))
	}
}

// TestSearchOptions: whole words, a regular expression, the files to
// include and exclude; an invalid pattern says so and shows no results.
func TestSearchOptions(t *testing.T) {
	s, _, _ := searchSidebar(t, map[string]string{
		"src/a.go":  "foo foobar\n",
		"docs/b.md": "foo\n",
	})
	ctx := context.Background()
	s.focusSearch(ctx)
	typeWord(s, "foo")
	if len(s.find.Results) != 3 {
		t.Fatalf("found %+v", s.find.Results)
	}
	s.searchDo(ctx, Action{Kind: ActSearchDo, Section: "word"})
	if len(s.find.Results) != 2 {
		t.Errorf("whole words: %+v", s.find.Results)
	}
	s.searchDo(ctx, Action{Kind: ActSearchDo, Section: "details"})
	if s.find.Focus != boxInclude {
		t.Fatalf("details: focus %d", s.find.Focus)
	}
	typeWord(s, "*.go")
	if len(s.find.Results) != 1 || s.find.Results[0].Path != "src/a.go" {
		t.Errorf("include *.go: %+v", s.find.Results)
	}
	typeKeys(s, "tab")
	typeWord(s, "src")
	if len(s.find.Results) != 0 || !strings.Contains(screenOf(s), "No results found.") {
		t.Errorf("exclude src: %+v", s.find.Results)
	}
	typeKeys(s, "backtab", "backtab")
	if s.find.Focus != boxQuery {
		t.Fatalf("Shift+Tab: focus %d", s.find.Focus)
	}
	typeKeys(s, "alt-r", "end", "(")
	if s.find.Err == "" || len(s.find.Results) != 0 || !strings.Contains(screenOf(s), "Invalid regular expression") {
		t.Errorf("a bad pattern: %q", s.find.Err)
	}
}

// TestSearchReplace (D140): one match, a file's, all of them after the
// question; the files written; the search runs again and says what was
// done.
func TestSearchReplace(t *testing.T) {
	s, _, dir := searchSidebar(t, map[string]string{
		"a.txt": "cat cat\ncat\n",
		"b.txt": "cat\n",
		"c.txt": "cat\n",
	})
	ctx := context.Background()
	s.focusSearch(ctx)
	typeWord(s, "cat")
	s.searchDo(ctx, Action{Kind: ActSearchDo, Section: "replace"})
	typeWord(s, "dog")
	if s.find.Focus != boxWith || len(s.find.Results) != 5 {
		t.Fatalf("replace box: focus %d, %d results", s.find.Focus, len(s.find.Results))
	}
	if text := screenOf(s); !strings.Contains(text, "catdog cat") {
		t.Errorf("no preview:\n%s", text)
	}
	read := func(n string) string {
		b, _ := os.ReadFile(filepath.Join(dir, n))
		return string(b)
	}
	s.searchDo(ctx, Action{Kind: ActSearchDo, Section: "replace-one", Status: matchKey(s.find.Gen, 1)})
	if read("a.txt") != "cat dog\ncat\n" || len(s.find.Results) != 4 || s.find.Msg != "Replaced 1 occurrence across 1 file." {
		t.Fatalf("one: %q, %d left\n%s", read("a.txt"), len(s.find.Results), screenOf(s))
	}
	s.searchDo(ctx, Action{Kind: ActSearchDo, Section: "replace-file", Path: "c.txt"})
	if read("c.txt") != "dog\n" || len(s.find.Results) != 3 {
		t.Fatalf("a file's: %q, %d left", read("c.txt"), len(s.find.Results))
	}
	typeKeys(s, "enter") // in the replace box: Replace All, which asks
	if !s.find.Confirm || read("b.txt") != "cat\n" {
		t.Fatal("Replace All did not ask first")
	}
	typeKeys(s, "esc")
	if s.find.Confirm {
		t.Fatal("Esc did not cancel")
	}
	s.searchDo(ctx, Action{Kind: ActSearchDo, Section: "replace-all"})
	s.searchDo(ctx, Action{Kind: ActSearchDo, Section: "confirm"})
	if read("a.txt") != "dog dog\ndog\n" || read("b.txt") != "dog\n" || len(s.find.Results) != 0 {
		t.Errorf("all: %q %q, %d left", read("a.txt"), read("b.txt"), len(s.find.Results))
	}
	if s.find.Msg != "Replaced 3 occurrences across 2 files." || !strings.Contains(screenOf(s), "Replaced 3 occurrences") {
		t.Errorf("message %q:\n%s", s.find.Msg, screenOf(s))
	}
}

// TestFindInFolder (D140): the request a menu leaves (OptSearchIn) shows
// the view with the folder to include and the cursor in the query box; the
// request a sidebar finds when it starts is an old one, left alone.
func TestFindInFolder(t *testing.T) {
	s, r, dir := searchSidebar(t, map[string]string{"src/sub/x.go": "x\n"})
	ctx := context.Background()
	s.win.SearchIn = "1 " + filepath.Join(dir, "old")
	s.syncSearch(ctx)
	if s.find.Details || s.find.Focus != -1 {
		t.Fatal("a request found at the start was taken")
	}
	s.win.SearchIn = "2 " + filepath.Join(dir, "src", "sub")
	s.syncSearch(ctx)
	if !s.find.Details || s.find.Box[boxInclude].String() != "./src/sub" || s.find.Focus != boxQuery {
		t.Errorf("in folder: details %v, include %q, focus %d", s.find.Details, s.find.Box[boxInclude].String(), s.find.Focus)
	}
	if !strings.Contains(strings.Join(r.calls, "\n"), "select-pane -t %0") {
		t.Error("the sidebar did not take the keys")
	}
	// A folder whose name a glob would read otherwise.
	s.win.SearchIn = "3 " + filepath.Join(dir, "app", "[slug]")
	s.syncSearch(ctx)
	if got := s.find.Box[boxInclude].String(); got != "./app/[[]slug]" {
		t.Errorf("include %q", got)
	}
}

// TestSearchRowButtons: the row under the pointer shows its buttons; after
// one is dismissed, the row that comes under the pointer shows its own at
// once, so a second click there dismisses again rather than opening it.
func TestSearchRowButtons(t *testing.T) {
	s, _, _ := searchSidebar(t, map[string]string{"a.txt": "cat one\ncat two\ncat three\n"})
	ctx := context.Background()
	s.focusSearch(ctx)
	typeWord(s, "cat")
	s.draw()
	x, y := -1, -1
	for row, l := range s.screen.Lines {
		for _, c := range l.Cells {
			if c.Action.Kind == ActSearchOpen && strings.HasSuffix(c.Action.Status, ":0") {
				x, y = c.X+3, row
			}
		}
	}
	if y < 0 {
		t.Fatal("no row of the first match")
	}
	s.hover(x+1, y+1)
	dismiss := func() Action {
		for _, c := range s.screen.Lines[y].Cells {
			if c.Action.Kind == ActSearchDo && c.Action.Section == "dismiss" {
				return c.Action
			}
		}
		return Action{}
	}
	a := dismiss()
	if a.Kind != ActSearchDo {
		t.Fatalf("no × under the pointer: %q", Plain(s.screen.Lines[y].Text))
	}
	s.do(ctx, a)
	s.draw()
	if b := dismiss(); b.Kind != ActSearchDo || b.Status == a.Status {
		t.Fatalf("the next row shows no buttons: %q", Plain(s.screen.Lines[y].Text))
	}
	s.do(ctx, dismiss())
	if len(s.find.Results) != 1 || s.find.Results[0].Text != "cat three" {
		t.Errorf("left %+v", s.find.Results)
	}
}

// TestSearchPreviewControls: a replacement that takes characters of the
// file shows its control characters as blanks, never as they are.
func TestSearchPreviewControls(t *testing.T) {
	i18n.SetLocale("en")
	m := model()
	m.View = ViewSearch
	f := SearchState{Focus: -1, Replace: true, Regex: true}
	f.Box[boxQuery].set("a(.*)b")
	f.Box[boxWith].set("<$1>")
	f.Results = []search.Match{{Path: "x.log", Line: 1, Col: 0, Len: 13, Text: "a\x1b[?1000l\rzb"}}
	m.Search = f
	for _, l := range Render(m, 43, 20, NoItem).Lines {
		if strings.Contains(l.Text, "\x1b[?1000l") || strings.ContainsRune(l.Text, '\r') {
			t.Fatalf("a control character drawn: %q", l.Text)
		}
	}
}
