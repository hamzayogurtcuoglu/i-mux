package sidebar

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editor"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/webview"
)

// Global options of the explorer's menus (§9.3 "Explorer menus and hover").
// A menu's commands are formats, so the path they act on is not in them: it
// is set here just before the menu opens.
const (
	OptFile     = "@imux_file"      // the path a menu is about (absolute)
	OptFileRoot = "@imux_file_root" // its project folder
	OptFileName = "@imux_file_name" // a name typed in a prompt
	OptFileClip = "@imux_file_clip" // "cut:<path>" or "copy:<path>"
	OptCompare  = "@imux_compare"   // the file selected for compare
	OptReveal   = "@imux_reveal"    // "<n>:reveal:<path>" or "<n>:collapse:<root>"
	OptFileDrop = "@imux_file_drop" // the text pasted for files dropped on the explorer (D218)
)

// Menu kinds of the explorer.
const (
	MenuFile   = "file"
	MenuFolder = "folder"
	MenuRoot   = "root" // empty space and the title: the project folder
	MenuMore   = "more" // the title's ⋯ (More Actions, D63)
)

// MenuState is what decides which items an explorer menu has.
type MenuState struct {
	Kind    string      // MenuFile, MenuFolder, MenuRoot, MenuMore
	Agent   bool        // the target pane runs an agent (Add to Agent)
	Clip    bool        // something was cut or copied (Paste)
	Compare string      // the file selected for compare, "" for none
	Path    string      // the menu's path (absolute)
	Reveal  string      // i18n key of the reveal item, "" without a file manager
	VSCode  bool        // VS Code's CLI is there
	Upload  bool        // a file picker is there (Upload…, D218)
	Down    bool        // a Downloads folder is there (Download, D218)
	Hidden  bool        // hidden files are shown (⋯: ✓ Show Hidden Files)
	More    []string    // the title's buttons ⋯ lists: those that did not fit (OpNewFile ...)
	Slot    engine.Slot // the menu's own options (D124); "" the global ones
}

// FileMenuItems lists an explorer menu as display-menu arguments: name,
// key, command; "" alone is a separator. Every command is `imux __file`.
func FileMenuItems(self, client, pane string, st MenuState) []string {
	var items []string
	sep := func() {
		if len(items) > 0 && items[len(items)-1] != "" {
			items = append(items, "")
		}
	}
	cmd := func(op string) string {
		args := append([]string{"__file", op}, st.Slot.Flag()...)
		if client != "" {
			args = append(args, "--client", client)
		}
		if pane != "" {
			args = append(args, "--pane", pane)
		}
		return engine.RunShell(self, args...)
	}
	add := func(label, key, op string) {
		items = append(items, engine.EscapeFormat(i18n.T(label)), key, cmd(op))
	}
	if st.Kind == MenuMore {
		// The title's ⋯: its buttons that did not fit, Go to File, then
		// the hidden files' switch.
		for _, op := range st.More {
			switch op {
			case OpNewFile:
				add("file.new_file", "n", op)
			case OpNewFolder:
				add("file.new_folder", "N", op)
			case OpRefresh:
				add("file.refresh", "r", op)
			case OpCollapse:
				add("file.collapse", "z", op)
			}
		}
		sep()
		add("file.goto", "p", "goto")
		sep()
		op, label := "show-hidden", "  "+i18n.T("file.show_hidden")
		if st.Hidden {
			op, label = "hide-hidden", "✓ "+i18n.T("file.show_hidden")
		}
		return append(items, engine.EscapeFormat(label), "h", cmd(op))
	}
	file, root := st.Kind == MenuFile, st.Kind == MenuRoot
	if file {
		add("file.open", "o", "open")
		if pane != "" {
			add("file.open_side", "s", "side")
		}
		if st.VSCode {
			add("file.vscode", "c", "vscode")
		}
		add("file.view", "v", "view")
		if webview.Previewable(st.Path) {
			add("file.preview", "w", "preview") // the live preview in the browser (D47)
		}
	} else {
		add("file.new_file", "n", "new-file")
		add("file.new_folder", "N", "new-folder")
		if st.Upload {
			add("file.upload", "u", "upload")
		}
	}
	sep()
	if st.Reveal != "" {
		add(st.Reveal, "f", "reveal")
	}
	if st.Down && !root {
		add("file.download", "D", "download")
	}
	if pane != "" {
		add("file.terminal", "t", "terminal")
	}
	if !file {
		add("file.find", "/", "find")
	}
	if st.Agent && !root {
		add("file.add_to_agent", "a", "add")
	}
	if file {
		sep()
		add("file.compare_select", "k", "compare-select")
		if st.Compare != "" && st.Compare != st.Path {
			items = append(items, engine.EscapeFormat(i18n.T("file.compare_with", filepath.Base(st.Compare))), "K",
				engine.RunShell(self, append(append([]string{"__file", "compare"}, st.Slot.Flag()...), clientArgs(client)...)...))
		}
	}
	sep()
	if !root {
		add("file.cut", "x", "cut")
		add("file.copy", "y", "copy")
	}
	if st.Clip {
		add("file.paste", "p", "paste")
	}
	sep()
	add("file.copy_path", "P", "copy-path")
	if !root {
		add("file.copy_relative_path", "l", "copy-relative-path")
		sep()
		add("file.rename", "r", "rename")
		add("file.delete", "d", "delete")
	} else {
		sep()
		add("file.collapse", "z", "collapse")
	}
	if n := len(items); n > 0 && items[n-1] == "" {
		items = items[:n-1]
	}
	return items
}

func clientArgs(client string) []string {
	if client == "" {
		return nil
	}
	return []string{"--client", client}
}

// fileMenu opens the explorer's menu for a, at the pointer (x, y in the
// sidebar, 1-based).
func (s *sidebar) fileMenu(ctx context.Context, client string, a Action, x, y int) {
	root := s.model.CWD
	if root == "" {
		return
	}
	abs := root
	switch a.Section {
	case MenuRoot:
	case MenuMore:
		abs = filepath.Join(root, s.newIn()) // where its New File… and New Folder… create
	default:
		abs = filepath.Join(root, a.Path)
	}
	// The menu's own slot (D124): another menu meanwhile takes nothing of it.
	slot := engine.NewSlot()
	engine.PruneSlots(ctx, s.t, time.Now())
	out, err := s.t.Run(ctx,
		slot.Stamp(time.Now()),
		engine.Cmd{"set-option", "-g", slot.Name(OptFile), abs},
		engine.Cmd{"set-option", "-g", slot.Name(OptFileRoot), root},
		engine.DelimCmd("clip"), engine.Cmd{"show-options", "-gqv", OptFileClip},
		engine.DelimCmd("cmp"), engine.Cmd{"show-options", "-gqv", OptCompare})
	if err != nil {
		return
	}
	sec := engine.Sections(out)
	st := MenuState{
		Kind:    a.Section,
		Agent:   s.targetAgent() != "",
		Clip:    strings.TrimSpace(sec["clip"]) != "",
		Compare: strings.TrimSpace(sec["cmp"]),
		Path:    abs,
		Reveal:  s.revealKey,
		VSCode:  editor.VSCode() != "",
		Upload:  s.canPick,
		Down:    s.canDown,
		Hidden:  s.o.Source.ShowHidden(),
		Slot:    slot,
	}
	title := filepath.Base(abs)
	if a.Section == MenuMore {
		_, st.More = explorerButtons(s.model.icons(), s.win.Width-railW)
		title = i18n.T("sidebar.explorer")
	}
	items := FileMenuItems(s.o.Self, client, s.model.Target, st)
	c := append(s.t.Menu(ctx), "-t", s.o.Pane)
	if client != "" {
		c = append(c, "-c", client)
	}
	px, py := MenuAt(x, y)
	c = append(append(c, "-T", engine.EscapeFormat(title), "-x", px, "-y", py, "--"), items...)
	_ = s.t.ShowMenu(ctx, c)
}

// dropped hands text pasted on the explorer to `imux __file drop` (D218):
// a terminal pastes the paths of files dropped on it, which it copies into
// the selected folder; any other text it leaves alone.
func (s *sidebar) dropped(ctx context.Context, text string) {
	root := s.model.CWD
	if root == "" || strings.TrimSpace(text) == "" || len(text) > fileops.MaxDropText {
		return
	}
	slot := engine.NewSlot()
	engine.PruneSlots(ctx, s.t, time.Now())
	if _, err := s.t.Run(ctx,
		slot.Stamp(time.Now()),
		engine.Cmd{"set-option", "-g", slot.Name(OptFile), filepath.Join(root, s.newIn())},
		engine.Cmd{"set-option", "-g", slot.Name(OptFileRoot), root},
		engine.Cmd{"set-option", "-g", slot.Name(OptFileDrop), text}); err != nil {
		return
	}
	args := append(append([]string{"__file", "drop"}, slot.Flag()...), clientArgs(s.win.Client)...)
	if s.model.Target != "" {
		args = append(args, "--pane", s.model.Target)
	}
	s.spawn(args)
}

// HTMLMenuItems is the menu a click on an HTML file opens (D51), as
// display-menu arguments: open in the browser (its own window) or in a new
// tab, both live (D47), edit, view. Like the explorer's, its commands are
// `imux __file`.
func HTMLMenuItems(self, client, pane string, slot engine.Slot) []string {
	var items []string
	add := func(label, key, op string) {
		args := append([]string{"__file", op}, slot.Flag()...)
		if client != "" {
			args = append(args, "--client", client)
		}
		if pane != "" {
			args = append(args, "--pane", pane)
		}
		items = append(items, engine.EscapeFormat(i18n.T(label)), key, engine.RunShell(self, args...))
	}
	add("html.window", "w", "preview-window")
	add("html.tab", "t", "preview-tab")
	items = append(items, "")
	add("html.edit", "e", "open")
	add("html.view", "v", "view")
	return items
}

// htmlMenu asks how to open the HTML file of a, at (x, y) in the sidebar.
func (s *sidebar) htmlMenu(ctx context.Context, client string, a Action, x, y int) {
	root := s.model.CWD
	abs := filepath.Join(root, a.Path)
	slot := engine.NewSlot()
	if _, err := s.t.Run(ctx,
		slot.Stamp(time.Now()),
		engine.Cmd{"set-option", "-g", slot.Name(OptFile), abs},
		engine.Cmd{"set-option", "-g", slot.Name(OptFileRoot), root}); err != nil {
		return
	}
	c := append(s.t.Menu(ctx), "-t", s.o.Pane)
	if client != "" {
		c = append(c, "-c", client)
	}
	px, py := MenuAt(x, y)
	c = append(append(c, "-T", engine.EscapeFormat(filepath.Base(abs)), "-x", px, "-y", py, "--"), HTMLMenuItems(s.o.Self, client, s.model.Target, slot)...)
	_ = s.t.ShowMenu(ctx, c)
}

// MenuAt is display-menu's -x and -y for a menu whose top left corner is
// at column x, row y (1-based) of the target pane. The engine works them out:
// popup_pane_left / popup_pane_top are in its own coordinates (the
// terminal's up to 3.7, the window's from 3.8, where the status line is not
// counted), and popup_pane_top already holds the menu's height (-y is its
// bottom line).
func MenuAt(x, y int) (string, string) {
	return "#{e|+:#{popup_pane_left}," + strconv.Itoa(x-1) + "}",
		"#{e|+:#{popup_pane_top}," + strconv.Itoa(y-1) + "}"
}

// newIn is the folder the title's New File… and New Folder… create in,
// relative to the project: the selected row's (a folder, or a file's
// folder) while it is in the tree, else the project folder (""), as the
// editor does.
func (s *sidebar) newIn() string {
	if s.selected == "" {
		return ""
	}
	for _, r := range s.model.Tree {
		if r.Path != s.selected {
			continue
		}
		if r.Dir {
			return r.Path
		}
		if d := filepath.Dir(r.Path); d != "." {
			return d
		}
		return ""
	}
	return ""
}

// targetAgent is the agent of the target pane ("" for none).
func (s *sidebar) targetAgent() string {
	for _, p := range s.model.Panes {
		if p.ID == s.model.Target {
			return string(p.Agent)
		}
	}
	return ""
}

// reveal acts on OptReveal: the folders above a created, renamed or pasted
// path open and it is selected and scrolled to; "collapse" closes them all;
// "refresh" reads the git status anew. The first value a sidebar sees is
// only remembered.
func (s *sidebar) reveal(v string) bool {
	if v == s.lastReveal {
		return false
	}
	first := !s.revealSeen
	s.lastReveal, s.revealSeen = v, true
	if first {
		return false
	}
	f := strings.SplitN(v, ":", 3)
	if len(f) != 3 || s.model.CWD == "" {
		return false
	}
	switch f[1] {
	case "collapse":
		if filepath.Clean(f[2]) != filepath.Clean(s.model.CWD) {
			return false
		}
		s.o.Source.Expanded = map[string]bool{}
		s.scroll = 0
		return true
	case "refresh":
		if filepath.Clean(f[2]) != filepath.Clean(s.model.CWD) {
			return false
		}
		s.o.Source.Forget(s.model.CWD)
		return true
	case "reveal":
		rel, err := filepath.Rel(s.model.CWD, f[2])
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return false
		}
		if s.o.Source.Expanded == nil {
			s.o.Source.Expanded = map[string]bool{}
		}
		for d := filepath.Dir(rel); d != "." && d != "/"; d = filepath.Dir(d) {
			s.o.Source.Expanded[d] = true
		}
		s.selected = rel
		s.revealRow = rel
		return true
	}
	return false
}

// keepVisible scrolls the explorer so the revealed row shows.
func (s *sidebar) keepVisible() {
	if s.revealRow == "" {
		return
	}
	defer func() { s.revealRow = "" }()
	n := s.win.Height - 1 // the title row
	for i, r := range s.model.Tree {
		if r.Path != s.revealRow {
			continue
		}
		if n > 0 && (i < s.scroll || i >= s.scroll+n) {
			s.scroll = max(i-n/2, 0)
			s.model.Scroll = s.scroll
		}
		return
	}
}
