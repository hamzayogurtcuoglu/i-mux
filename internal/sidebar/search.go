package sidebar

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/search"
)

// The Search view (§9.3 "Search in the side panel", D140): VS Code's, in
// the panel. Its state is this sidebar's; the query and its options are
// kept in the window option OptSearch for a sidebar that restarts.

// Window options of the Search view.
const (
	// OptSearch keeps the query, the replacement, the toggles and the
	// files to include and exclude (JSON), for a sidebar that restarts.
	OptSearch = "@imux_search"
	// OptSearchIn asks the window's sidebar to search in a folder (the
	// explorer's Find in Folder…): a sequence number, a space, the folder.
	OptSearchIn = "@imux_search_in"
)

// The Search view's boxes, in their order.
const (
	boxQuery = iota
	boxWith
	boxInclude
	boxExclude
	boxCount
)

// SearchAfter is how long the view waits after a change before it
// searches; filesFresh how long a listing of the project's files is used
// again.
var (
	SearchAfter = 200 * time.Millisecond
	filesFresh  = 10 * time.Second
)

// collapseAt is how many matches make a file start folded (VS Code's
// search.collapseResults "auto").
const collapseAt = 10

// Field is a box of one line: its text, the cursor, and whether all of it
// is selected (typing replaces it).
type Field struct {
	Text   []rune
	Cursor int
	All    bool
}

func (f Field) String() string { return string(f.Text) }

func (f *Field) set(s string) {
	f.Text = []rune(s)
	f.Cursor, f.All = len(f.Text), false
}

// insert types s at the cursor (over all the text when it is selected):
// a line's end or a tab a space, other control characters left out. It
// reports whether the text changed.
func (f *Field) insert(s string) bool {
	var add []rune
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			r = ' '
		case r < ' ' || r == 0x7f || r >= 0x80 && r < 0xa0 || r == utf8.RuneError:
			continue
		}
		add = append(add, r)
	}
	if len(add) == 0 {
		return false
	}
	if f.All {
		f.Text, f.Cursor, f.All = nil, 0, false
	}
	c := min(max(f.Cursor, 0), len(f.Text))
	t := make([]rune, 0, len(f.Text)+len(add))
	t = append(append(append(t, f.Text[:c]...), add...), f.Text[c:]...)
	f.Text, f.Cursor = t, c+len(add)
	return true
}

// cut deletes Text[from:to]; the cursor goes to from.
func (f *Field) cut(from, to int) bool {
	from, to = max(from, 0), min(to, len(f.Text))
	if from >= to {
		return false
	}
	f.Text = append(append([]rune{}, f.Text[:from]...), f.Text[to:]...)
	f.Cursor = from
	return true
}

// key applies an editing key (the sidebar's names); it reports whether it
// was one and whether the text changed.
func (f *Field) key(k string) (handled, changed bool) {
	c := min(max(f.Cursor, 0), len(f.Text))
	if f.All {
		switch k {
		case "backspace", "delete", "ctrl-u", "ctrl-w":
			changed = len(f.Text) > 0
			f.Text, f.Cursor, f.All = nil, 0, false
			return true, changed
		case "left", "home", "ctrl-a":
			f.Cursor, f.All = 0, false
			return true, false
		case "right", "end", "ctrl-e":
			f.Cursor, f.All = len(f.Text), false
			return true, false
		}
	}
	switch k {
	case "backspace":
		return true, f.cut(c-1, c)
	case "delete":
		return true, f.cut(c, c+1)
	case "ctrl-u":
		return true, f.cut(0, c)
	case "ctrl-w":
		i := c
		for i > 0 && f.Text[i-1] == ' ' {
			i--
		}
		for i > 0 && f.Text[i-1] != ' ' {
			i--
		}
		return true, f.cut(i, c)
	case "left":
		f.Cursor = max(c-1, 0)
	case "right":
		f.Cursor = min(c+1, len(f.Text))
	case "home", "ctrl-a":
		f.Cursor = 0
	case "end", "ctrl-e":
		f.Cursor = len(f.Text)
	default:
		if r, size := utf8.DecodeRuneInString(k); size > 0 && size == len(k) && r >= ' ' && r != utf8.RuneError {
			return true, f.insert(k)
		}
		return false, false
	}
	f.All = false
	return true, false
}

// SearchState is a sidebar's Search view; Model.Search draws it.
type SearchState struct {
	Box     [boxCount]Field
	Focus   int  // the box with the cursor (-1: none)
	Away    bool // the pane lost the focus: no cursor drawn
	Replace bool // the replace box shows
	Details bool // the files to include and exclude show
	Case    bool // Match Case
	Word    bool // Match Whole Word
	Regex   bool // Use Regular Expression

	Results   []search.Match
	Gen       int             // the results' generation: a row's actions name it
	Folded    map[string]bool // files whose matches are hidden
	Dir       string          // the folder the results are in
	Busy      bool            // a search is coming
	Cut       bool            // the results stopped at search.MaxMatches
	Err       string          // the query or a glob is invalid
	Msg       string          // what a replace did
	Warn      bool            // ... and it went wrong
	Confirm   bool            // Replace All asks first
	Replacing bool
	Hot       string // the row under the pointer, whose buttons show (a row's key)
}

// Query is the query box's text.
func (f *SearchState) Query() string { return f.Box[boxQuery].String() }

func (f *SearchState) options() search.Options {
	return search.Options{
		Case: f.Case, Word: f.Word, Regex: f.Regex,
		Include: f.Box[boxInclude].String(), Exclude: f.Box[boxExclude].String(),
	}
}

// key is what the results depend on, in folder dir.
func (f *SearchState) key(dir string) string {
	b, _ := json.Marshal([]any{f.Query(), f.options(), dir})
	return string(b)
}

// boxes are the boxes that show, in their order.
func (f *SearchState) boxes() []int {
	b := []int{boxQuery}
	if f.Replace {
		b = append(b, boxWith)
	}
	if f.Details {
		b = append(b, boxInclude, boxExclude)
	}
	return b
}

// files counts the files with results.
func (f *SearchState) files() int {
	n := 0
	for i, m := range f.Results {
		if i == 0 || f.Results[i-1].Path != m.Path {
			n++
		}
	}
	return n
}

// allFolded reports whether every file's matches are hidden.
func (f *SearchState) allFolded() bool {
	for _, m := range f.Results {
		if !f.Folded[m.Path] {
			return false
		}
	}
	return len(f.Results) > 0
}

// keep keeps the results keep says, as a new generation.
func (f *SearchState) keep(keep func(i int, m search.Match) bool) {
	var out []search.Match
	for i, m := range f.Results {
		if keep(i, m) {
			out = append(out, m)
		}
	}
	f.Results = out
	f.Gen++
	f.Hot = ""
}

// A row's key names it in its actions: "m:<gen>:<index>" for a match,
// "f:<gen>:<path>" for a file.
func matchKey(gen, i int) string       { return "m:" + strconv.Itoa(gen) + ":" + strconv.Itoa(i) }
func fileKey(gen int, p string) string { return "f:" + strconv.Itoa(gen) + ":" + p }

// match is the result a match row's key names (false: none, or an older
// generation's).
func (f *SearchState) match(key string) (int, bool) {
	k, rest, ok := strings.Cut(key, ":")
	g, i, ok2 := strings.Cut(rest, ":")
	if !ok || !ok2 || k != "m" || g != strconv.Itoa(f.Gen) {
		return 0, false
	}
	n, err := strconv.Atoi(i)
	return n, err == nil && n >= 0 && n < len(f.Results)
}

// plural is n with its noun: one's key for 1, many's (with %d) else.
func plural(n int, one, many string) string {
	if n == 1 {
		return i18n.T(one)
	}
	return i18n.T(many, n)
}

// searchError says what is wrong with the query or a glob.
func searchError(err error) string {
	var ge *search.GlobError
	if errors.As(err, &ge) {
		return i18n.T("search.bad_glob", ge.Pattern)
	}
	return i18n.T("search.bad_regex")
}

// searchRun is what runs the view's searches and replaces.
type searchRun struct {
	gen     int // every change counts: only the last search's results are taken
	stop    context.CancelFunc
	due     chan int
	found   chan searchFound
	done    chan searchReplaced
	sync    bool // tests: search and replace at once
	files   []string
	filesIn string
	filesAt time.Time
	last    string // the key of the results shown
	saved   string // OptSearch as last written
	in      string // OptSearchIn as last seen
	inSeen  bool
	loaded  bool // OptSearch was read
}

// searchFound is a search's results.
type searchFound struct {
	gen      int
	key, dir string
	matches  []search.Match
	cut      bool // stopped at search.MaxMatches
	files    []string
	listed   bool // files were listed for it
}

// searchReplaced is what a replace did.
type searchReplaced struct {
	done, skipped, files int
	err                  string
}

func (r *searchRun) ensure() {
	if r.due == nil {
		r.due, r.found, r.done = make(chan int, 4), make(chan searchFound, 4), make(chan searchReplaced, 1)
	}
}

// showHidden is the explorer's Show Hidden Files, which the files listed
// follow (D63).
func (s *sidebar) showHidden() bool { return s.o.Source != nil && s.o.Source.ShowHidden() }

// searchChanged follows a change to the query, a toggle or the files to
// include or exclude: the results go when the query is empty or wrong,
// else a search starts SearchAfter later, unless another change comes.
func (s *sidebar) searchChanged() {
	r, f := &s.findRun, &s.find
	r.ensure()
	r.gen++
	if r.stop != nil {
		r.stop()
		r.stop = nil
	}
	f.Msg, f.Warn, f.Confirm, f.Err = "", false, false, ""
	clear := func() {
		f.Results, f.Busy, f.Cut = nil, false, false
		f.Gen++
		r.last = ""
	}
	if f.Query() == "" {
		clear()
		return
	}
	if _, err := search.Compile(f.Query(), f.options()); err != nil {
		f.Err = searchError(err)
		clear()
		return
	}
	f.Busy = true
	if r.sync {
		s.startSearch(context.Background())
		return
	}
	gen, due := r.gen, r.due
	time.AfterFunc(SearchAfter, func() { due <- gen })
}

// searchAgain searches again at once (Refresh, after a replace), keeping
// what the message says.
func (s *sidebar) searchAgain(ctx context.Context) {
	r, f := &s.findRun, &s.find
	r.ensure()
	r.gen++
	if r.stop != nil {
		r.stop()
		r.stop = nil
	}
	f.Busy = f.Query() != ""
	s.startSearch(ctx)
}

// startSearch searches the project for the query in the background; its
// results come to the loop (takeResults).
func (s *sidebar) startSearch(ctx context.Context) {
	r, f := &s.findRun, &s.find
	dir := s.model.CWD
	if dir == "" || f.Query() == "" {
		f.Busy = false
		return
	}
	m, err := search.Compile(f.Query(), f.options())
	if err != nil {
		f.Err, f.Busy = searchError(err), false
		return
	}
	s.saveSearch(ctx)
	var files []string
	if r.filesIn == dir && time.Since(r.filesAt) < filesFresh {
		files = r.files
	}
	c, stop := context.WithCancel(context.Background())
	r.stop = stop
	gen, key, hidden, found := r.gen, f.key(dir), s.showHidden(), r.found
	run := func() {
		listed := files == nil
		if listed {
			files = search.Files(c, dir, hidden)
		}
		ms, cut := m.Find(c, dir, files, search.MaxMatches)
		if c.Err() != nil {
			return
		}
		found <- searchFound{gen: gen, key: key, dir: dir, matches: ms, cut: cut, files: files, listed: listed}
	}
	if r.sync {
		run()
		s.takeResults(<-found)
		return
	}
	go run()
}

// takeResults shows a search's results, unless another search started
// since; it reports whether it did.
func (s *sidebar) takeResults(res searchFound) bool {
	r, f := &s.findRun, &s.find
	if res.listed {
		r.files, r.filesIn, r.filesAt = res.files, res.dir, time.Now()
	}
	if res.gen != r.gen {
		return false
	}
	r.stop = nil
	same := res.key == r.last
	r.last = res.key
	f.Results, f.Cut, f.Busy, f.Dir = res.matches, res.cut, false, res.dir
	f.Gen++
	f.Hot = ""
	if !same || f.Folded == nil {
		// A new search: big files fold (VS Code's "auto"), the list's top.
		f.Folded = map[string]bool{}
		n := map[string]int{}
		for _, m := range f.Results {
			n[m.Path]++
		}
		for p, c := range n {
			if c >= collapseAt {
				f.Folded[p] = true
			}
		}
		s.scroll, s.model.Scroll = 0, 0
		if s.sel.Row >= s.screen.List.Start {
			s.sel = NoItem // it was on the old results
		}
	}
	return true
}

// saved is OptSearch's value: what a restarted sidebar takes back.
type saved struct {
	Query   string `json:"q,omitempty"`
	With    string `json:"r,omitempty"`
	Include string `json:"i,omitempty"`
	Exclude string `json:"x,omitempty"`
	Case    bool   `json:"c,omitempty"`
	Word    bool   `json:"w,omitempty"`
	Regex   bool   `json:"e,omitempty"`
	Replace bool   `json:"rp,omitempty"`
	Details bool   `json:"d,omitempty"`
}

// saveSearch keeps the query and its options in OptSearch.
func (s *sidebar) saveSearch(ctx context.Context) {
	f := &s.find
	b, err := json.Marshal(saved{
		Query: f.Query(), With: f.Box[boxWith].String(), Include: f.Box[boxInclude].String(), Exclude: f.Box[boxExclude].String(),
		Case: f.Case, Word: f.Word, Regex: f.Regex, Replace: f.Replace, Details: f.Details,
	})
	if err != nil || string(b) == s.findRun.saved || s.t == nil || s.o.Pane == "" {
		return
	}
	s.findRun.saved = string(b)
	_, _ = s.t.Run(ctx, engine.Cmd{"set-option", "-w", "-t", s.o.Pane, OptSearch, string(b)})
}

// loadSearch takes back what OptSearch kept (v), into an empty view.
func (s *sidebar) loadSearch(v string) {
	var sv saved
	f := &s.find
	if v == "" || json.Unmarshal([]byte(v), &sv) != nil || f.Query() != "" {
		return
	}
	f.Box[boxQuery].set(sv.Query)
	f.Box[boxWith].set(sv.With)
	f.Box[boxInclude].set(sv.Include)
	f.Box[boxExclude].set(sv.Exclude)
	f.Case, f.Word, f.Regex, f.Replace, f.Details = sv.Case, sv.Word, sv.Regex, sv.Replace, sv.Details
	s.findRun.saved = v
}

// syncSearch follows a gather: OptSearch read once, Find in Folder's
// request, and a search again when the results are not the query's in
// the project shown (a restart, another project).
func (s *sidebar) syncSearch(ctx context.Context) {
	r, f := &s.findRun, &s.find
	if !r.loaded {
		r.loaded = true
		s.loadSearch(s.win.SearchSaved)
	}
	if v := s.win.SearchIn; v != r.in || !r.inSeen {
		first := !r.inSeen
		r.in, r.inSeen = v, true
		if !first && v != "" {
			s.searchIn(ctx, v)
		}
	}
	if s.model.View == ViewSearch && f.Query() != "" && !f.Busy && f.Err == "" && s.model.CWD != "" && f.key(s.model.CWD) != r.last {
		s.searchChanged()
	}
}

// searchIn shows the view for Find in Folder…: OptSearchIn's folder to
// include ("./" and its path in the project), the details open, the
// cursor in the query box.
func (s *sidebar) searchIn(ctx context.Context, v string) {
	_, dir, ok := strings.Cut(v, " ")
	if !ok || s.model.CWD == "" {
		return
	}
	rel, err := filepath.Rel(s.model.CWD, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return
	}
	f := &s.find
	in := ""
	if rel != "." {
		in = "./" + search.EscapeGlob(filepath.ToSlash(rel)) // "[slug]" and "a,b" as they are
	}
	f.Details = true
	f.Box[boxInclude].set(in)
	s.focusSearch(ctx)
	s.searchChanged()
}

// focusSearch puts the cursor in the query box, its text selected (typing
// replaces it, as VS Code's), and gives the sidebar the keys.
func (s *sidebar) focusSearch(ctx context.Context) {
	f := &s.find
	f.Focus, f.Away, f.Confirm = boxQuery, false, false
	q := &f.Box[boxQuery]
	q.Cursor, q.All = len(q.Text), len(q.Text) > 0
	s.sel = NoItem
	if s.t != nil && s.o.Pane != "" {
		_, _ = s.t.Run(ctx, engine.Cmd{"select-pane", "-t", s.o.Pane})
	}
}

// keepsSearchFocus reports whether a click on a keeps the cursor in the
// box it is in: the boxes' own buttons (the toggles, ›, ⋯).
func keepsSearchFocus(a Action) bool {
	if a.Kind != ActSearchDo {
		return false
	}
	switch a.Section {
	case "case", "word", "regex", "replace", "details":
		return true
	}
	return false
}

// hotRow is the key of the result row under the pointer, whose buttons
// show ("" for none).
func (s *sidebar) hotRow() string {
	if s.model.View != ViewSearch || s.hx <= 0 || s.hy <= 0 || s.hy > len(s.screen.Lines) {
		return ""
	}
	a := s.screen.Lines[s.hy-1].ActionAt(s.hx - 1)
	if strings.HasPrefix(a.Status, "m:") || strings.HasPrefix(a.Status, "f:") {
		return a.Status
	}
	return ""
}

// searchTyping reports whether ev goes to the view's boxes (or to its
// question).
func (s *sidebar) searchTyping(ev Event) bool {
	return s.model.View == ViewSearch && (s.find.Focus >= 0 || s.find.Confirm) && (ev.Kind == EvKey || ev.Kind == EvPaste)
}

// searchKey is a key typed into a box of the view, or while it asks.
func (s *sidebar) searchKey(ctx context.Context, ev Event) {
	f := &s.find
	if f.Confirm {
		switch ev.Key {
		case "enter":
			s.replaceMatches(f.Results)
			return
		case "esc", "ctrl-c":
			f.Confirm = false
			return
		}
		f.Confirm = false
	}
	if f.Focus < 0 || f.Focus >= boxCount {
		return
	}
	if ev.Kind == EvPaste {
		if f.Box[f.Focus].insert(ev.Text) && f.Focus != boxWith {
			s.searchChanged()
		}
		return
	}
	boxes := f.boxes()
	at := 0
	for i, b := range boxes {
		if b == f.Focus {
			at = i
		}
	}
	switch ev.Key {
	case "esc", "ctrl-c":
		f.Focus = -1
		return
	case "tab", "backtab":
		d := 1
		if ev.Key == "backtab" {
			d = -1
		}
		f.Focus = boxes[(at+d+len(boxes))%len(boxes)]
		fl := &f.Box[f.Focus]
		fl.Cursor, fl.All = len(fl.Text), len(fl.Text) > 0
		return
	case "alt-c", "alt-w", "alt-r":
		s.searchToggle(ev.Key[4:])
		return
	case "enter":
		if f.Focus == boxWith {
			s.askReplaceAll()
			return
		}
		s.toResults()
		return
	case "down":
		s.toResults()
		return
	case "up":
		return
	}
	if _, changed := f.Box[f.Focus].key(ev.Key); changed && f.Focus != boxWith {
		s.searchChanged()
	}
}

// searchToggle turns Match Case ("c"), Match Whole Word ("w") or Use
// Regular Expression ("r") on or off.
func (s *sidebar) searchToggle(which string) {
	f := &s.find
	switch which {
	case "c":
		f.Case = !f.Case
	case "w":
		f.Word = !f.Word
	case "r":
		f.Regex = !f.Regex
	default:
		return
	}
	s.searchChanged()
}

// toResults leaves the boxes for the results: the first match is
// selected.
func (s *sidebar) toResults() {
	s.find.Focus = -1
	s.draw()
	first := NoItem
	for _, it := range s.screen.Items() {
		if it.Row < s.screen.List.Start || it.Row >= len(s.screen.Lines) {
			continue
		}
		k := s.screen.ActionOf(it).Kind
		if k == ActSearchOpen {
			first = it
			break
		}
		if k == ActSearchFold && first == NoItem {
			first = it
		}
	}
	s.sel = first
}

// searchListKey is a key on the results while no box has the cursor:
// Delete dismisses the selected result; it reports whether it was one.
func (s *sidebar) searchListKey(key string) bool {
	if key != "delete" && key != "backspace" {
		return false
	}
	a := s.screen.ActionOf(s.sel)
	switch a.Kind {
	case ActSearchOpen:
		s.searchDo(context.Background(), Action{Kind: ActSearchDo, Section: "dismiss", Status: a.Status})
	case ActSearchFold:
		s.searchDo(context.Background(), Action{Kind: ActSearchDo, Section: "dismiss-file", Path: a.Path, Status: a.Status})
	default:
		return false
	}
	return true
}

// searchBoxClick puts the cursor in the box clicked, where it was clicked
// (x, the sidebar's column from 1): a's Section is the box, its first
// rune shown and the column its text starts at.
func (s *sidebar) searchBoxClick(a Action, x int) {
	p := strings.Split(a.Section, ":")
	if len(p) != 3 {
		return
	}
	b, _ := strconv.Atoi(p[0])
	start, _ := strconv.Atoi(p[1])
	x0, _ := strconv.Atoi(p[2])
	f := &s.find
	if b < 0 || b >= boxCount {
		return
	}
	f.Focus, f.Away, f.Confirm = b, false, false
	f.Box[b].clickAt(start, x0, x)
}

// clickAt puts the cursor where column x was clicked (the sidebar's, from
// 1): start is the first rune shown, x0 the column the text starts at.
func (f *Field) clickAt(start, x0, x int) {
	f.All = false
	c, used := min(max(start, 0), len(f.Text)), 0
	for c < len(f.Text) {
		w := runeWidth(f.Text[c])
		if used+w > x-1-x0 {
			break
		}
		used += w
		c++
	}
	f.Cursor = c
}

// openMatch opens a match where it is (a's Section "line:col:len"): in the
// editor pane, the match selected (D138); with another editor, its popup
// at the line. pin keeps the tab (a double click).
func (s *sidebar) openMatch(ctx context.Context, client string, a Action, pin bool) {
	p := strings.Split(a.Section, ":")
	if len(p) != 3 {
		return
	}
	line, _ := strconv.Atoi(p[0])
	col, _ := strconv.Atoi(p[1])
	n, _ := strconv.Atoi(p[2])
	dir := s.find.Dir
	if dir == "" {
		dir = s.model.CWD
	}
	path := filepath.Join(dir, filepath.FromSlash(a.Path))
	if !s.builtinEditor() {
		if !pin {
			s.popup(client, "90%", "90%", "__edit", "--line", strconv.Itoa(line), path)
		}
		return
	}
	req := editpane.Request{Line: line, Col: col + 1, Len: n, Preview: true}
	if pin {
		req = editpane.Request{Pin: true}
	}
	s.edit(ctx, client, path, req)
}

// searchDo runs a button of the view (a's Section).
func (s *sidebar) searchDo(ctx context.Context, a Action) {
	f := &s.find
	switch a.Section {
	case "refresh":
		f.Msg, f.Warn = "", false
		s.searchAgain(ctx)
	case "clear":
		f.Box[boxQuery].set("")
		s.searchChanged()
		s.focusSearch(ctx)
	case "collapse":
		f.Folded = map[string]bool{}
		for _, m := range f.Results {
			f.Folded[m.Path] = true
		}
		s.scroll, s.model.Scroll = 0, 0
	case "expand":
		f.Folded = map[string]bool{}
	case "case", "word", "regex":
		s.searchToggle(a.Section[:1]) // "c", "w", "r": Alt+C, Alt+W, Alt+R
	case "replace":
		f.Replace = !f.Replace
		if f.Replace {
			f.Focus = boxWith
		} else if f.Focus == boxWith {
			f.Focus = boxQuery
		}
		f.Confirm = false
	case "details":
		f.Details = !f.Details
		if f.Details {
			f.Focus = boxInclude
		} else if f.Focus == boxInclude || f.Focus == boxExclude {
			f.Focus = boxQuery
		}
	case "replace-all":
		s.askReplaceAll()
	case "confirm":
		s.replaceMatches(f.Results)
	case "cancel":
		f.Confirm = false
	case "replace-one":
		if i, ok := f.match(a.Status); ok {
			s.replaceMatches(f.Results[i : i+1])
		}
	case "replace-file":
		var ms []search.Match
		for _, m := range f.Results {
			if m.Path == a.Path {
				ms = append(ms, m)
			}
		}
		s.replaceMatches(ms)
	case "dismiss":
		if i, ok := f.match(a.Status); ok {
			f.keep(func(k int, _ search.Match) bool { return k != i })
		}
	case "dismiss-file":
		f.keep(func(_ int, m search.Match) bool { return m.Path != a.Path })
	}
}

// askReplaceAll asks before Replace All, in the panel.
func (s *sidebar) askReplaceAll() {
	f := &s.find
	if len(f.Results) > 0 && !f.Replacing {
		f.Confirm = true
	}
}

// replaceMatches replaces ms with the replace box's text, in the
// background; what it did comes to the loop (tookReplace).
func (s *sidebar) replaceMatches(ms []search.Match) {
	r, f := &s.findRun, &s.find
	f.Confirm = false
	if f.Replacing || len(ms) == 0 {
		return
	}
	m, err := search.Compile(f.Query(), f.options())
	if err != nil {
		return
	}
	r.ensure()
	f.Replacing, f.Msg, f.Warn = true, "", false
	dir, with, done := f.Dir, f.Box[boxWith].String(), r.done
	ms = append([]search.Match(nil), ms...)
	run := func() {
		var res searchReplaced
		byFile := map[string][]search.Match{}
		var order []string
		for _, mt := range ms {
			if _, ok := byFile[mt.Path]; !ok {
				order = append(order, mt.Path)
			}
			byFile[mt.Path] = append(byFile[mt.Path], mt)
		}
		for _, p := range order {
			n, skipped, err := m.Replace(dir, p, byFile[p], with)
			res.done += n
			res.skipped += skipped
			if n > 0 {
				res.files++
			}
			if err != nil && res.err == "" {
				res.err = i18n.T("search.write_failed", p, firstLine(err.Error()))
			}
		}
		done <- res
	}
	if r.sync {
		run()
		s.tookReplace(context.Background(), <-done)
		return
	}
	go run()
}

// tookReplace says what a replace did and searches again.
func (s *sidebar) tookReplace(ctx context.Context, res searchReplaced) {
	f := &s.find
	f.Replacing = false
	f.Msg = i18n.T("search.replaced", plural(res.done, "search.occ_one", "search.occ_many"), plural(res.files, "search.file_one", "search.file_many"))
	if res.skipped > 0 {
		f.Msg += " " + i18n.T("search.skipped", res.skipped)
	}
	f.Warn = res.err != ""
	if f.Warn {
		f.Msg = res.err
	}
	s.searchAgain(ctx)
}

// firstLine is the first line of s.
func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}
