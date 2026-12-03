package cli

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

func init() {
	register(&command{
		Name:   "__editor-op",
		Args:   "<op> --pane P [--from P] [--slot N] [--client C]",
		Hidden: true,
		Run:    runEditorOp,
	})
}

// runEditorOp does what an OPEN FILES menu's item asks (D142), on the file
// in the menu's own options (D124) and editor pane --pane: an operation on
// its tabs (editpane.Ops), show (the file, the pane focused), copy-path,
// copy-relative-path, or reveal (the sidebar of --from turned to Files with
// the file selected).
func runEditorOp(e *Env, args []string) error {
	fs := newFlags(e, "__editor-op")
	pane := fs.String("pane", "", "the editor pane")
	from := fs.String("from", "", "the sidebar's pane (reveal, messages)")
	slotF := fs.String("slot", "", "the menu's own options (D124)")
	client := fs.String("client", "", "client for messages")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	usage := &UsageError{Msg: i18n.T("cli.usage", "__editor-op <op> --pane P")}
	if len(pos) != 1 || *pane == "" {
		return usage
	}
	op := pos[0]
	if !slices.Contains(editpane.Ops, op) && !slices.Contains([]string{"show", "copy-path", "copy-relative-path", "reveal"}, op) {
		return usage
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	var slot engine.Slot
	if engine.ValidSlot(*slotF) {
		slot = engine.Slot(*slotF)
	}
	out, err := w.T.Run(ctx,
		engine.DelimCmd("file"), engine.Cmd{"show-options", "-gqv", slot.Name(sidebar.OptFile)},
		engine.DelimCmd("root"), engine.Cmd{"show-options", "-gqv", slot.Name(sidebar.OptFileRoot)})
	if err != nil {
		return err
	}
	sec := engine.Sections(out)
	path, root := strings.TrimRight(sec["file"], "\n"), strings.TrimRight(sec["root"], "\n")
	switch op {
	case "show":
		return editpane.Send(ctx, w.T, *pane, editpane.Request{Path: path, Preview: true}, true)
	case "copy-path", "copy-relative-path":
		text := path
		if r, err := filepath.Rel(root, path); op == "copy-relative-path" && root != "" && err == nil {
			text = filepath.ToSlash(r) // as the editor's tab menu copies it
		}
		// The engine's buffer, sent on to the terminal's clipboard (OSC 52),
		// and the system's.
		_, _ = w.T.Run(ctx, engine.Cmd{"set-buffer", "-w", "--", text})
		_ = (&fileops.System{}).CopyText(ctx, text)
		w.Message(ctx, *client, *from, i18n.T("file.copied", text))
		return nil
	case "reveal":
		target := *from
		if target == "" {
			target = *pane
		}
		editpane.ShowInFiles(ctx, w.T, target, path)
		return nil
	}
	return editpane.Send(ctx, w.T, *pane, editpane.Request{Op: op, Path: path}, false)
}
