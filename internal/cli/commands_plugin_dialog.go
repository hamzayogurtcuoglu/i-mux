package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugindialog"
)

// pluginAbout is what shows a plugin (D191's preview, the Plugins view's
// details): what it is, where it comes from, each command and event with
// what it runs, what it needs, why it does not run here. Its lines
// indent two spaces a level; "" is a blank line.
func pluginAbout(s *plugin.Store, m *plugin.Manifest, from string, problem *plugin.Problem) []string {
	out := []string{fmt.Sprintf("%s %s (%s)", m.Name, m.Version, m.ID)}
	if m.Description != "" {
		out = append(out, m.Description)
	}
	out = append(out, from)
	if len(m.Commands) > 0 {
		out = append(out, "", i18n.T("plugin.preview.commands"))
		for _, c := range m.Commands {
			line := c.Title
			if c.Key != "" {
				line += " · " + i18n.T("plugin.preview.key", c.Key)
			}
			out = append(out, "  "+line+" · "+pluginWhere(c.Where()), "    "+pluginRuns(c.For(s.System)))
		}
	}
	if len(m.On) > 0 {
		out = append(out, "", i18n.T("plugin.preview.events"))
		for _, h := range m.On {
			out = append(out, "  "+h.Event, "    "+pluginRuns(h.For(s.System)))
		}
	}
	if req := m.RequiresFor(s.System); len(req) > 0 {
		out = append(out, "", i18n.T("plugin.preview.requires", strings.Join(req, ", ")))
	}
	if problem != nil {
		out = append(out, i18n.T("plugin.not_here", problem))
	}
	return out
}

// pluginFrom says where a plugin from GitHub comes from: its source, ref
// and commit.
func pluginFrom(source, ref, commit string) string {
	if ref == "" {
		ref = i18n.T("plugin.default_branch")
	}
	return i18n.T("plugin.preview.from", source, ref, shortCommit(commit))
}

// pluginDialog is the Plugins view's dialog (D192) on this terminal, in a
// popup: for a source (downloaded and shown, Install), an installed
// plugin (--id), its newer commit (--update) or an address asked first
// (--link).
func pluginDialog(e *Env, s *plugin.Store, what, arg string) error {
	in, ok := e.Stdin.(*os.File)
	out, ok2 := e.Stdout.(*os.File)
	if !ok || !ok2 || !isTerminal(in) {
		return &UsageError{Msg: i18n.T("cli.usage", pluginUsage)}
	}
	m := plugindialog.New(pluginBackend(e, s), what, arg, time.Now)
	return plugindialog.Run(m, in, out)
}

// pluginBackend is what the dialog asks of `imux plugin`: the CLI's
// download, preview and install.
func pluginBackend(e *Env, s *plugin.Store) plugindialog.Backend {
	return plugindialog.Backend{
		Fetch: func(ctx context.Context, source string) (*plugin.Staged, error) {
			src, err := plugin.ParseSource(source)
			if err != nil {
				return nil, err
			}
			ctx, cancel := context.WithTimeout(ctx, pluginTimeout)
			defer cancel()
			return s.Fetch(ctx, src, "")
		},
		FetchUpdate: func(ctx context.Context, id string) (*plugin.Staged, error) {
			ctx, cancel := context.WithTimeout(ctx, pluginTimeout)
			defer cancel()
			return s.FetchUpdate(ctx, id)
		},
		Describe: func(st *plugin.Staged) []string {
			out := pluginAbout(s, st.Manifest, pluginFrom(st.Source.String(), st.Ref, st.Commit), st.Problem)
			if old, ok, _ := s.Get(st.Manifest.ID); ok && old.Source == st.Source.String() {
				out = append(out, i18n.T("plugin.replaces", pluginVersion(old), shortCommit(old.Commit)))
			}
			for _, w := range st.Warnings {
				out = append(out, "⚠ "+strings.TrimSpace(w))
			}
			return append(out, "", i18n.T("plugin.preview.trust"))
		},
		Refused: func(st *plugin.Staged) error {
			if err := pluginRefused(st); err != nil {
				return err
			}
			return s.Clash(st)
		},
		Install: func(st *plugin.Staged) (string, error) {
			old, had, _ := s.Get(st.Manifest.ID)
			p, err := s.Install(st)
			if err != nil {
				return "", err
			}
			pluginChanged(e)
			msg := i18n.T("plugin.installed", p.Manifest.Name, p.Manifest.Version)
			if had && old.Commit != "" {
				msg = i18n.T("plugin.updated", p.ID, p.Manifest.Version, shortCommit(p.Commit))
			}
			if p.Problem != nil {
				msg += " " + i18n.T("plugin.not_here", p.Problem)
			}
			return msg, nil
		},
		Installed: func(id string) ([]string, error) { return pluginDetails(e, s, id) },
	}
}

// pluginDetails shows installed plugin id: what it adds and runs, where it
// comes from, whether it is on, its folder, its warnings and taken keys.
func pluginDetails(e *Env, s *plugin.Store, id string) ([]string, error) {
	all, err := s.List()
	if err != nil {
		return nil, err
	}
	var p plugin.Plugin
	ok := false
	for _, q := range all {
		if q.ID == id {
			p, ok = q, true
		}
	}
	if !ok {
		return nil, fmt.Errorf("no plugin %q is installed", id)
	}
	from := pluginFrom(p.Source, p.Ref, p.Commit)
	if p.Linked != "" {
		from = i18n.T("pd.linked", paths.Shorten(p.Linked))
	}
	var out []string
	if p.Manifest != nil {
		out = pluginAbout(s, p.Manifest, from, p.Problem)
	} else {
		out = []string{p.ID, from}
		if p.Problem != nil {
			out = append(out, i18n.T("plugin.not_here", p.Problem))
		}
	}
	state := i18n.T("pd.enabled")
	if p.Disabled {
		state = i18n.T("pd.disabled")
	}
	out = append(out, "", state, i18n.T("pd.folder", paths.Shorten(p.Dir)))
	for _, w := range p.Warnings {
		out = append(out, "⚠ "+strings.TrimSpace(w))
	}
	if p.Manifest != nil {
		taken := pluginTaken(e, all)
		for _, c := range p.Manifest.Commands {
			if by := taken[p.ID+"/"+c.ID]; by != "" {
				out = append(out, "⚠ "+pluginKeyNote(c, by))
			}
		}
	}
	return out, nil
}

// pluginMenu shows installed plugin id's ⋯ menu (D192) on client, or the
// question before removing it (confirm).
func pluginMenu(e *Env, id, client string, confirm bool) error {
	w, _, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	menu := w.PluginRowMenu(id, client)
	if confirm {
		menu = w.PluginRemoveMenu(id, client)
	}
	return w.Show(ctx, menu, client, "")
}
