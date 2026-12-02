package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editor"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editview"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

func init() {
	register(&command{
		Name:   "__editor",
		Args:   "[--root DIR] [--line N] [--col N] [--len N] [--preview] [--restore] <path>...",
		Hidden: true,
		Run:    runEditorPane,
	})
}

// builtinEditor reports whether files open in i-mux's own editor (D138):
// no other editor chosen, and AI completion (Neovim + Copilot) off.
func builtinEditor(cfg *config.Config) bool {
	return cfg != nil && !cfg.Completion.Enabled && editor.Builtin(cfg.Editor)
}

// runEditorPane is i-mux's editor in an editor pane (D138): the files of
// its arguments first (with --restore, the tabs recorded on the pane: a
// restored tab of i-mux), then those handed over to the pane.
func runEditorPane(e *Env, args []string) error {
	fs := newFlags(e, "__editor")
	root := fs.String("root", "", "the project folder")
	line := fs.Int("line", 0, "the first file's line")
	col := fs.Int("col", 0, "the first file's column")
	n := fs.Int("len", 0, "characters selected from the column (a search's match)")
	preview := fs.Bool("preview", false, "open the first file as a preview tab")
	restore := fs.Bool("restore", false, "open the tabs recorded on the pane")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 && !*restore {
		return &UsageError{Msg: i18n.T("cli.usage", "__editor [--root DIR] <path>...")}
	}
	cfg, err := loadConfig(e)
	if err != nil {
		return err
	}
	if *root == "" {
		*root, _ = os.Getwd()
	}
	var reqs []editpane.Request
	for i, p := range pos {
		r := editpane.Request{Path: absPath(*root, p)}
		if i == 0 {
			r.Line, r.Col, r.Len, r.Preview = *line, *col, *n, *preview
		}
		reqs = append(reqs, r)
	}
	o := editview.Options{In: os.Stdin, Out: os.Stdout, Root: *root, Open: reqs, Icons: sidebar.IconTheme(cfg), Refresh: refreshTheme}
	if pane := engine.PaneOfEnv(); pane != "" {
		if w, _, err := newWorkspace(e, false); err == nil && editpane.IsEditor(context.Background(), w.T, pane) {
			h := editpane.NewHost(w.T, pane)
			o.Host = h
			if t, ok := h.Tabs(); ok && *restore {
				t = t.There()
				o.Open, o.Active = append(t.Requests(), o.Open...), t.Active
			}
		}
	}
	if len(o.Open) == 0 {
		return nil // nothing left to bring back: the pane closes
	}
	return editview.Run(o)
}

// refreshTheme reads the config's theme again, without a word on the
// screen (the editor's pane gets the focus).
func refreshTheme() {
	if cfg, _, err := config.Load(paths.Config()); err == nil && cfg != nil {
		applyTheme(cfg)
	}
}

// absPath is p from dir when it is relative.
func absPath(dir, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	if dir == "" {
		if a, err := filepath.Abs(p); err == nil {
			return a
		}
	}
	return filepath.Join(dir, p)
}

// editBuiltin opens path in i-mux's editor: in the editor pane of pane's
// tab when a pane is known (made there the first time), else in this
// terminal (a popup).
func editBuiltin(e *Env, cfg *config.Config, path string, req editpane.Request, pane, client string) error {
	cwd, _ := os.Getwd()
	req.Path = absPath(cwd, path)
	if pane != "" {
		if w, _, err := newWorkspace(e, false); err == nil {
			ctx := context.Background()
			root := paneDir(ctx, w.T, pane)
			if root == "" {
				root = cwd
			}
			err = editpane.Open(ctx, w.T, w.Self, editpane.Target{Pane: pane, Root: root, Client: client}, req)
			if err == nil {
				return nil
			}
		}
	}
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return errors.New("no terminal for the editor")
	}
	return editview.Run(editview.Options{In: os.Stdin, Out: os.Stdout, Root: cwd, Open: []editpane.Request{req}, Icons: sidebar.IconTheme(cfg)})
}
