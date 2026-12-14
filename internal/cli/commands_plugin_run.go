package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:    "__plugin-exec",
		Args:    "[--dir D] [--env K=V]… -- <program> [args…]",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runPluginExec,
	})
	pluginChanged = func(e *Env) {
		// The plugins' keys follow: the engine's config is written again
		// and a running engine reloads it (D190); the Plugins views too.
		if w, _, err := newWorkspace(e, false); err == nil {
			ctx := context.Background()
			_ = w.EnsureConf(ctx)
			w.RefreshSidebars(ctx)
		}
	}
}

// pluginExec is sysx.Exec; tests replace it.
var pluginExec = sysx.Exec

// runPluginExec starts a plugin's program in place of itself, in its
// folder and with its variables, with no shell (D190): the program a
// popup, a pane or a tab of a plugin's command runs.
func runPluginExec(e *Env, args []string) error {
	usage := &UsageError{Msg: i18n.T("cli.usage", "__plugin-exec [--dir D] [--env K=V]… -- <program> [args…]")}
	dir, vars := "", []string{}
	i := 0
	for ; i < len(args) && args[i] != "--"; i++ {
		if i+1 >= len(args) {
			return usage
		}
		switch args[i] {
		case "--dir":
			dir = args[i+1]
		case "--env":
			vars = append(vars, args[i+1])
		default:
			return usage
		}
		i++
	}
	if i >= len(args)-1 {
		return usage
	}
	argv := args[i+1:]
	if dir != "" {
		if err := os.Chdir(dir); err != nil {
			return err
		}
		vars = append(vars, "PWD="+dir)
	}
	argv = sysx.Command(argv[0], argv[1:]...) // an npm shim's program (§7.9)
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return err
	}
	return pluginExec(path, argv, plugin.Merge(os.Environ(), vars))
}

// pluginRunCommand runs command cmd of plugin id for pane (D190): in a
// popup on client, a pane beside, a tab, here in the background with its
// output in the plugin's log, or in this terminal with args (D200).
func pluginRunCommand(e *Env, s *plugin.Store, id, cmd, paneFlag, client string, args []string) error {
	p, c, err := s.Command(id, cmd)
	if err != nil {
		return err
	}
	argv := s.Argv(p, c.Argv)
	if len(argv) == 0 {
		return errors.New(i18n.T("plugin.run.nothing", id, cmd))
	}
	where := c.Where()
	if len(args) > 0 && where != plugin.InHere {
		return &UsageError{Msg: i18n.T("plugin.run.args", id, cmd)}
	}
	argv = append(argv, args...)
	ctx := context.Background()
	self, _ := workspace.Self()
	at := plugin.Where{Bin: self}
	var w *workspace.WS
	if pane, err := targetPane(paneFlag); err == nil && pane != "" {
		if w, _, err = newWorkspace(e, false); err != nil {
			return err
		}
		pp, err := w.PaneTarget(ctx, pane) // a sidebar's commands act on its target pane
		if err != nil {
			return err
		}
		at.Bin, at.Pane, at.Session, at.Project = w.Self, pp.ID, pp.Session, pp.CWD
		if pi, err := w.Project(ctx, pp.Session); err == nil {
			at.Project = pi.Dir
		}
	}
	if at.Project == "" {
		if at.Project, err = os.Getwd(); err != nil {
			return err
		}
	}
	at.Term = where != plugin.InBackground
	env := s.Environ(p, at)
	if where == plugin.InHere {
		return pluginRunHere(e, argv, plugin.Merge(os.Environ(), env), at.Project)
	}
	if where == plugin.InBackground {
		o := plugin.Run(ctx, argv, plugin.Merge(os.Environ(), env), at.Project, nil, s.LogFile(p.ID), "command "+c.ID, 0)
		switch {
		case o.Err != nil:
			return o.Err
		case o.Exit != 0:
			return errors.New(i18n.T("plugin.run.failed", p.Manifest.Name, c.Title, o.Exit, paths.Shorten(s.LogFile(p.ID))))
		}
		return nil
	}
	if w == nil {
		return errors.New(i18n.T("plugin.run.no_pane", pluginWhere(where)))
	}
	prog := []string{w.Self, "__plugin-exec", "--dir", at.Project}
	for _, kv := range env {
		prog = append(prog, "--env", kv)
	}
	prog = append(append(prog, "--"), argv...)
	title := c.Title
	if where == plugin.InPopup {
		title = p.Manifest.Name + " · " + c.Title
	}
	return w.OpenPlugin(ctx, where, at.Pane, client, at.Project, title, prog)
}

// pluginRunHere runs argv in dir with env in this terminal (D200): the
// caller's standard input, output and error, its exit status the caller's,
// no time limit.
func pluginRunHere(e *Env, argv, env []string, dir string) error {
	argv = sysx.Command(argv[0], argv[1:]...) // an npm shim's program (§7.9)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = dir, env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = e.Stdin, e.Stdout, e.Stderr
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code := ee.ExitCode()
		if code <= 0 {
			code = ExitError
		}
		return &ExitCodeError{Code: code}
	}
	return err
}

// pluginTaken is who has each plugin command's key instead of it
// ("id/command" → engine.KeyIMux, engine.KeyEngine or a plugin's id).
func pluginTaken(e *Env, ps []plugin.Plugin) map[string]string {
	cfg, err := loadConfig(e)
	if err != nil {
		return nil
	}
	var es []plugin.Entry
	for _, p := range ps {
		if p.Runs() {
			for _, c := range p.Manifest.Commands {
				es = append(es, plugin.Entry{Plugin: p, Command: c})
			}
		}
	}
	in := &engine.ConfInput{Cfg: cfg, PluginKeys: workspace.PluginKeys(es)}
	out := map[string]string{}
	for _, k := range in.PluginKeys {
		if by := engine.KeyTakenBy(in, k); by != "" {
			out[k.Plugin+"/"+k.Command] = by
		}
	}
	return out
}

// pluginKeyNote says that command c's key is taken, and by whom.
func pluginKeyNote(c plugin.Command, by string) string {
	switch by {
	case engine.KeyIMux:
		return i18n.T("plugin.key_imux", c.Key, c.Title)
	case engine.KeyEngine:
		return i18n.T("plugin.key_engine", c.Key, c.Title)
	}
	return i18n.T("plugin.key_plugin", c.Key, by, c.Title)
}

// pluginKeyNotes prints the notes of p's taken keys.
func pluginKeyNotes(e *Env, p plugin.Plugin, taken map[string]string) {
	if p.Manifest == nil {
		return
	}
	for _, c := range p.Manifest.Commands {
		if by := taken[p.ID+"/"+c.ID]; by != "" {
			fmt.Fprintf(e.Stdout, "%s: %s\n", p.ID, pluginKeyNote(c, by))
		}
	}
}
