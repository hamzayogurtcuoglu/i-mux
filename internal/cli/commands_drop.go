package cli

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:   "__drop",
		Args:   "--from=P [--pane=P] [--side=S] [--x=N --y=N] [--window=W] [--client=C]",
		Hidden: true,
		Run:    runDrop,
	})
}

// runDrop is what the engine runs when the drag of a file out of a pane
// ends (drag-item, D144), however it ends: the file the pane recorded
// (editpane.OptDrag) goes where it was dropped. On the centre of an agent
// or a terminal its path is typed there. From an editor, that editor is
// told the drag is over and moves the file itself when it was dropped on
// another editor, a pane's side or the tab bar (its unsaved edits with it);
// from the sidebar, the file opens in the editor dropped on, in a new
// editor on the side dropped on, in the tab of the tab bar dropped on, or
// in a new tab dropped outside the tabs (D152). Dropped on an editor's tab
// strip (its first line), it goes there at the column dropped on.
func runDrop(e *Env, args []string) error {
	fs := newFlags(e, "__drop")
	from := fs.String("from", "", "the pane the drag left")
	pane := fs.String("pane", "", "the pane dropped on (empty: none); on a tab of the tab bar, its active pane")
	side := fs.String("side", "", "left, right, top, bottom, centre, window (a tab) or new (the tab bar outside the tabs); empty: none")
	x := fs.String("x", "", "the column dropped on in the pane (from 0)")
	y := fs.String("y", "", "the line dropped on in the pane (from 0)")
	fs.String("window", "", "the tab dropped on (side window)")
	client := fs.String("client", "", "the client")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	if *from == "" {
		return &UsageError{Msg: i18n.T("cli.usage", "__drop --from=P")}
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	out, err := w.T.Run(ctx,
		engine.Cmd{"display-message", "-p", "-t", *from, "#{" + editpane.OptDrag + "}\t#{" + editpane.OptRole + "}\t#{@imux_cwd}\t#{pane_current_path}"},
		engine.Cmd{"set-option", "-p", "-u", "-t", *from, editpane.OptDrag})
	if err != nil {
		return err
	}
	r := engine.Rows(out, 4)
	if len(r) == 0 || r[0][0] == "" {
		return nil
	}
	path, editor, root := r[0][0], r[0][1] == editpane.RoleEditor, r[0][2]
	if root == "" {
		root = r[0][3]
	}
	// at is the column of an editor's tab strip dropped on, plus one
	// (D152): its first line is its strip, which the engine's
	// pane-drop-header makes a drop on its centre.
	at := 0
	if n, err := strconv.Atoi(*x); err == nil && n >= 0 && *y == "0" && *side == "centre" {
		at = n + 1
	}
	// done tells an editor the drag is over, and where its file goes.
	done := func(target, s string) error {
		if !editor {
			return nil
		}
		return editpane.Send(ctx, w.T, *from, editpane.Request{Op: editpane.OpDrop, Path: path, Target: target, Side: s, At: at}, false)
	}
	switch {
	case *side == editpane.SideNew && editor:
		return done("", *side)
	case *side == editpane.SideNew:
		return editpane.NewTab(ctx, w.T, w.Self, editpane.Target{Pane: *from, Root: root, Client: *client}, editpane.Request{Path: path})
	case *side == editpane.SideWindow && (*pane == "" || *pane == *from):
		return done("", "")
	case *side == editpane.SideWindow && editor:
		return done(*pane, *side)
	case *side == editpane.SideWindow:
		return editpane.OpenIn(ctx, w.T, w.Self, editpane.Target{Pane: *pane, Root: root, Client: *client}, editpane.Request{Path: path})
	}
	if *pane == "" || *side == "" || *pane == *from {
		return done("", "")
	}
	out, err = w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", *pane, "#{@imux_role}\t#{@imux_agent}\t#{pane_dead}"})
	t := engine.Rows(out, 3)
	if err != nil || len(t) == 0 || t[0][2] == "1" || t[0][0] == sidebar.RoleSidebar {
		return done("", "")
	}
	role, agent := t[0][0], session.AgentID(strings.TrimSpace(t[0][1]))
	switch {
	case *side == "centre" && role == sidebar.RoleEmpty:
		return done("", "") // the "No agents" pane takes no file
	case *side == "centre" && role != editpane.RoleEditor:
		// An agent's or a terminal's input: the path typed in, no Enter,
		// the pane focused; the file stays where it was.
		text := typedPath(path)
		if agent != "" {
			text = ImageText(agent, []string{path})
		}
		_, err := w.T.Run(ctx,
			engine.Cmd{"set-buffer", "-b", "imux-drop", "--", text},
			engine.Cmd{"paste-buffer", "-p", "-d", "-b", "imux-drop", "-t", *pane},
			engine.Cmd{"select-pane", "-t", *pane})
		_ = done("", "")
		return err
	case editor && *side == "centre" && role == editpane.RoleEditor && dirtyIn(ctx, w, *from, path) && dirtyIn(ctx, w, *pane, path):
		// Unsaved edits on both sides: neither is dropped.
		w.Message(ctx, *client, *pane, i18n.T("editor.move_both_edited", filepath.Base(path)))
		return done("", "")
	case editor:
		return done(*pane, *side) // the editor moves it, with its edits
	case *side == "centre":
		return editpane.Send(ctx, w.T, *pane, editpane.Request{Path: path, At: at}, true)
	}
	return editpane.SplitAt(ctx, w.T, w.Self, w.EditorTarget(*pane, root, *client), *pane, *side, editpane.Request{Path: path})
}

// typedPath is path as typed into a terminal, then a blank: as it is when
// a shell reads nothing in it, else in single quotes, which no shell
// expands (`'\”` for a quote in a POSIX shell, `”` in PowerShell, the
// shell of panes on Windows).
func typedPath(path string) string {
	safe := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("/._-+=,:@%", r) || r == '\\' && !sysx.POSIXShell || r > 127 && r != 0xa0
	}
	if strings.IndexFunc(path, func(r rune) bool { return !safe(r) }) < 0 {
		return path + " "
	}
	if sysx.POSIXShell {
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "' "
	}
	return "'" + strings.ReplaceAll(path, "'", "''") + "' "
}

// dirtyIn reports whether editor pane has path open with unsaved edits.
func dirtyIn(ctx context.Context, w *workspace.WS, pane, path string) bool {
	out, err := w.T.Run(ctx, engine.Cmd{"show-options", "-pqv", "-t", pane, editpane.OptFiles})
	if err != nil {
		return false
	}
	t, _ := editpane.ParseTabs(out)
	for _, f := range t.Files {
		if f.Dirty && sysx.PathKey(f.Path) == sysx.PathKey(path) {
			return true
		}
	}
	return false
}
