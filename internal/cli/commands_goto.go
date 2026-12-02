package cli

import (
	"context"
	"os"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/gotofile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

func init() {
	register(&command{
		Name:   "__goto",
		Args:   "[--pane P --client C | --run [--pane P]]",
		Hidden: true,
		Run:    runGoto,
	})
}

// runGoto is Go to File (§9.3, Ctrl+P). From the key binding it opens the
// popup in the pane's project folder (on the sidebar: its target pane's);
// with --run it is the popup, and the chosen file opens in the editor.
func runGoto(e *Env, args []string) error {
	fs := newFlags(e, "__goto")
	run := fs.Bool("run", false, "the popup itself")
	paneF := fs.String("pane", "", "the pane the key was pressed in")
	clientF := fs.String("client", "", "the client to open the popup on")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	if *run {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		hidden := false
		if cfg, err := loadConfig(e); err == nil {
			hidden = cfg.Explorer.ShowHidden
		}
		path, line, err := gotofile.Run(gotofile.Options{In: os.Stdin, Out: os.Stdout, Dir: dir, ShowHidden: hidden})
		if err != nil || path == "" {
			return err
		}
		args := gotofile.LineArgs(path, line)
		if *paneF != "" {
			// The file opens in the editor pane of the pane's tab (D138).
			args = append([]string{"--pane", *paneF}, args...)
		}
		return runEdit(e, args)
	}
	pane, err := targetPane(*paneF)
	if err != nil {
		return err
	}
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	dir := paneDir(ctx, w.T, pane)
	c := engine.Cmd{"display-popup"}
	if *clientF != "" {
		c = append(c, "-c", *clientF)
	}
	c = append(c, "-E", "-w", "80%", "-h", "70%")
	if dir != "" {
		c = append(c, "-d", engine.EscapeFormat(dir)) // -d is a format
	}
	return w.T.Spawn(append(c, engine.Program(w.Self, "__goto", "--run", "--pane", pane)...))
}

// paneDir is the folder of a pane's project: its agent's folder, else its
// shell's; on the sidebar, that of the pane it acts on.
func paneDir(ctx context.Context, t *engine.Client, pane string) string {
	const f = "#{" + sidebar.OptRole + "}\t#{@imux_last}\t#{@imux_cwd}\t#{pane_current_path}"
	out, err := t.Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, f})
	if err != nil {
		return ""
	}
	r := engine.Rows(out, 4)
	if len(r) == 0 {
		return ""
	}
	if r[0][0] == sidebar.RoleSidebar && r[0][1] != "" && r[0][1] != pane {
		return paneDir(ctx, t, r[0][1])
	}
	if d := strings.TrimSpace(r[0][2]); d != "" {
		return d
	}
	return strings.TrimSpace(r[0][3])
}
