package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"

	"github.com/hamzayogurtcuoglu/i-mux/internal/completion"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/diffview"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editor"
	"github.com/hamzayogurtcuoglu/i-mux/internal/editpane"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gitops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/pager"
	"github.com/hamzayogurtcuoglu/i-mux/internal/searchview"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

func init() {
	register(&command{
		Name:   "__diff",
		Args:   "<status> <path>",
		Hidden: true,
		Run:    runDiff,
	})
	register(&command{
		Name:   "__search",
		Args:   "[--pane P]",
		Hidden: true,
		Run:    runSearch,
	})
	register(&command{
		Name:   "__edit",
		Args:   "[--line N] [--col N] [--pane P] [--client C] <path>",
		Hidden: true,
		Run:    runEdit,
	})
	register(&command{
		Name:   "__view",
		Args:   "[--line N] [--pane P] <path>",
		Hidden: true,
		Run:    runView,
	})
}

// runDiff shows a changed file's diff the way an editor does (D26): the
// whole file, line numbers, colored changes, side by side when wide. It runs
// in a popup in the project folder.
func runDiff(e *Env, args []string) error {
	fs := newFlags(e, "__diff")
	staged := fs.Bool("staged", false, "the staged side (index against HEAD)")
	worktree := fs.Bool("worktree", false, "the unstaged side (work tree against the index)")
	compare := fs.Bool("compare", false, "compare two files: <a> <b>")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return &UsageError{Msg: i18n.T("cli.usage", "__diff <status> <path>")}
	}
	status, path := pos[0], pos[1]
	var lines []diffview.Line
	if *compare {
		lines = diffview.Parse(compareDiff(status, path))
		path = filepath.Base(status) + " ↔ " + filepath.Base(path)
	} else if status == "?" {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines = diffview.AllAdded(string(b))
	} else {
		mode := "head"
		switch {
		case *staged:
			mode = "staged"
		case *worktree:
			mode = "worktree"
		}
		lines = diffview.Parse(gitDiff(path, mode))
	}
	w, _ := sidebar.Size(int(os.Stdout.Fd()))
	rows, changes, first := diffview.Render(lines, w-1-pager.MarksW, w >= 120) // columns for the marks and the scroll bar
	added, removed := diffview.Stats(lines)
	s := theme.S()
	header := []string{fmt.Sprintf(" %s%s\x1b[0m   %s+%d\x1b[0m %s−%d\x1b[0m", s.Title, path, s.Green, added, s.Red, removed), ""}
	p := &pager.Pager{Header: header, Lines: rows, Top: max(first-3, 0)} // a little context above the first change
	if first >= 0 {
		// The changes beside the scroll bar, as VS Code's diff editor (D64).
		p.Marks, p.Hint = make([]pager.Mark, len(rows)), i18n.T("pager.hint_diff")
		for i, c := range changes {
			if c&diffview.RowRemoved != 0 {
				p.Marks[i] |= pager.MarkRemoved
			}
			if c&diffview.RowAdded != 0 {
				p.Marks[i] |= pager.MarkAdded
			}
		}
	}
	if len(rows) == 0 {
		p.Lines = []string{"  " + i18n.T("view.no_diff")}
	}
	return pageWith(e, p)
}

// gitDiff is the file's whole-file diff: against HEAD ("head"; against the
// index in a repository without commits), the staged side or the work tree.
func gitDiff(path, mode string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	bases := [][]string{{"HEAD"}, {}}
	switch mode {
	case "staged":
		bases = [][]string{{"--cached"}}
	case "worktree":
		bases = [][]string{{}}
	}
	for _, base := range bases {
		// No lock (gitops.NoLocks): an agent may commit meanwhile.
		args := append(append(append([]string{}, gitops.NoLocksArgs...), "diff", "--no-color", "--no-ext-diff", "-U1000000"), base...)
		cmd := exec.CommandContext(ctx, "git", append(args, "--", path)...)
		cmd.Env = append(os.Environ(), gitops.NoLocksEnv...)
		out, err := cmd.Output()
		if err == nil {
			return string(out)
		}
	}
	return ""
}

// compareDiff is the whole-file diff of two files (Compare with Selected):
// `git diff --no-index`, else `diff -u`. Both exit 1 when the files differ.
func compareDiff(a, b string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, argv := range [][]string{
		{"git", "diff", "--no-index", "--no-color", "--no-ext-diff", "-U1000000", "--", a, b},
		{"diff", "-U1000000", a, b},
	} {
		out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
		var ee *exec.ExitError
		if err == nil || errors.As(err, &ee) && ee.ExitCode() == 1 {
			return string(out)
		}
	}
	return ""
}

// runEdit opens a file in the editor at --line: i-mux's own (D138), in the
// editor pane of --pane's tab, or here when no pane is known (a popup);
// else the editor chosen, here (D27). Without any editor it shows the file.
func runEdit(e *Env, args []string) error {
	fs := newFlags(e, "__edit")
	line := fs.Int("line", 0, "line to open at")
	col := fs.Int("col", 0, "column to open at")
	paneF := fs.String("pane", "", "a pane of the tab whose editor pane takes the file")
	clientF := fs.String("client", "", "the client")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "__edit [--line N] [--pane P] <path>")}
	}
	cfg, err := loadConfig(e)
	if err != nil {
		return err
	}
	if builtinEditor(cfg) {
		return editBuiltin(e, cfg, pos[0], editpane.Request{Line: *line, Col: *col}, *paneF, *clientF)
	}
	argv, env := editorCmd(cfg, pos[0], *line)
	if argv == nil {
		return runView(e, []string{"--line", strconv.Itoa(*line), pos[0]})
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// editorCmd is the editor argv and extra environment for path at line:
// Neovim with Copilot when AI completion is on and set up (D30), else the
// configured editor.
func editorCmd(cfg *config.Config, path string, line int) ([]string, []string) {
	if cfg.Completion.Enabled {
		if argv, env := completion.Editor(path, line); argv != nil {
			return argv, env
		}
	}
	return editor.Command(editor.Choose(cfg.Editor), path, line), nil
}

// runView shows a file with line numbers, at --line: bat when installed,
// else less -N.
func runView(e *Env, args []string) error {
	fs := newFlags(e, "__view")
	line := fs.Int("line", 0, "line to show first")
	paneF := fs.String("pane", "", "a pane of the tab whose editor pane takes the file (v)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "__view [--line N] <path>")}
	}
	top := max(*line-5, 0)
	if bat, err := exec.LookPath("bat"); err == nil {
		args := []string{"--color=always", "--paging=never", "--style=numbers,changes"}
		if *line > 0 {
			args = append(args, "--highlight-line", strconv.Itoa(*line))
		}
		out, err := exec.Command(bat, append(args, "--", pos[0])...).Output()
		if err == nil {
			return pageFile(e, pos[0], pager.Text(string(out)), top, *paneF)
		}
	}
	b, err := os.ReadFile(pos[0])
	if err != nil {
		return err
	}
	lines := pager.Text(string(b))
	for i, l := range lines {
		mark := theme.S().Faint
		if i+1 == *line {
			mark = theme.S().Yellow
		}
		lines[i] = fmt.Sprintf("%s%5d\x1b[0m  %s", mark, i+1, l)
	}
	return pageFile(e, pos[0], lines, top, *paneF)
}

// pageFile shows a file's lines in the pager, where v opens the editor at
// the first line shown (in the editor pane of pane's tab, D138).
func pageFile(e *Env, path string, lines []string, top int, pane string) error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return page(e, nil, lines, top)
	}
	p := &pager.Pager{Lines: lines, Top: top, Editable: true}
	if err := pager.Run(p, os.Stdin, os.Stdout); err != nil || !p.Edit {
		return err
	}
	args := []string{"--line", strconv.Itoa(p.Top + 1)}
	if pane != "" {
		args = append(args, "--pane", pane)
	}
	return runEdit(e, append(args, path))
}

// runSearch is the project search popup (D26); a chosen result opens in the
// editor at its line (in the editor pane of --pane's tab, D138).
func runSearch(e *Env, args []string) error {
	fs := newFlags(e, "__search")
	paneF := fs.String("pane", "", "a pane of the tab whose editor pane takes the result")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	theme, hidden := sidebar.IconsEmoji, false
	if cfg, err := loadConfig(e); err == nil {
		theme, hidden = sidebar.IconTheme(cfg), cfg.Explorer.ShowHidden
	}
	m, err := searchview.Run(searchview.Options{In: os.Stdin, Out: os.Stdout, Dir: dir, Theme: theme, ShowHidden: hidden})
	if err != nil || m == nil {
		return err
	}
	edit := []string{"--line", strconv.Itoa(m.Line)}
	if *paneF != "" {
		edit = append(edit, "--pane", *paneF)
	}
	return runEdit(e, append(edit, m.Path))
}

// ViewArgs is how a view command for path at line is passed to a popup.
func ViewArgs(self, path string, line int) []string {
	a := []string{self, "__view"}
	if line > 0 {
		a = append(a, "--line", strconv.Itoa(line))
	}
	return append(a, path)
}

// page shows drawn lines in i-mux's pager (§9.3 "Scroll bars") from line
// top, under header; printed as they are when not on a terminal.
func page(e *Env, header, lines []string, top int) error {
	return pageWith(e, &pager.Pager{Header: header, Lines: lines, Top: top})
}

// pageWith shows p in the pager; not on a terminal, its text is printed.
func pageWith(e *Env, p *pager.Pager) error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		for _, l := range append(p.Header, p.Lines...) {
			fmt.Fprintln(e.Stdout, l)
		}
		return nil
	}
	return pager.Run(p, os.Stdin, os.Stdout)
}
