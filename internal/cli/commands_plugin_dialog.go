package cli

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugindialog"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

// pluginAbout is what shows a plugin (D191's preview, the Plugins view's
// details, D201): what it is, how a person uses it (how), why it does not
// run here, then under Details, dimmed (plugindialog.Dim), where it comes
// from, each command and event with what it runs and what it needs. Its
// lines indent two spaces a level; "" is a blank line.
func pluginAbout(s *plugin.Store, m *plugin.Manifest, from string, problem *plugin.Problem, how []string) []string {
	out := []string{fmt.Sprintf("%s %s (%s)", m.Name, m.Version, m.ID)}
	if m.Description != "" {
		out = append(out, m.Description)
	}
	if len(how) > 0 {
		out = append(out, "", i18n.T("plugin.how"))
		for _, l := range how {
			out = append(out, "  "+l)
		}
	}
	if problem != nil {
		out = append(out, "", i18n.T("plugin.not_here", problem))
	}
	dim := func(l string) { out = append(out, plugindialog.Dim+l) }
	out = append(out, "")
	dim(i18n.T("plugin.details"))
	dim("  " + from)
	for _, c := range m.Commands {
		dim("  " + c.Title + " · " + pluginRuns(c.For(s.System)))
	}
	for _, h := range m.On {
		dim("  " + h.Event + " · " + pluginRuns(h.For(s.System)))
	}
	if req := m.RequiresFor(s.System); len(req) > 0 {
		dim("  " + i18n.T("plugin.preview.requires", strings.Join(req, ", ")))
	}
	return out
}

// pluginHow is how a person uses plugin m (D201), in plain words: each
// command's key after the engine's prefix ("Ctrl+b, then u"), or the
// Plugins… menu when it has none or the key is taken (taken: "id/command"
// → by whom); its rail icon; a here command as what an agent runs; each
// event handler as running by itself.
func pluginHow(m *plugin.Manifest, prefix string, taken map[string]string) []string {
	var out []string
	for _, c := range m.Commands {
		where := pluginWhere(c.Where())
		switch {
		case c.In == plugin.InHere:
			out = append(out, i18n.T("plugin.how.here", c.Title, "imux plugin run "+m.ID+" "+c.ID+" -- …"))
			continue
		case c.Key != "" && taken[m.ID+"/"+c.ID] == "":
			out = append(out, i18n.T("plugin.how.key", workspace.KeyName(prefix), workspace.KeyName(c.Key), c.Title, where))
		case c.Key != "":
			out = append(out, pluginKeyNote(c, taken[m.ID+"/"+c.ID]))
		default:
			out = append(out, i18n.T("plugin.how.menu", c.Title, where))
		}
		if c.Rail != "" {
			out = append(out, i18n.T("plugin.how.rail", c.Rail, c.Title))
		}
	}
	for _, h := range m.On {
		out = append(out, i18n.T("plugin.how.event", pluginEvent(h.Event)))
	}
	return out
}

// pluginEvent says when an event comes, in plain words.
func pluginEvent(ev string) string {
	if key := "plugin.event." + ev; i18n.Has(key) {
		return i18n.T(key)
	}
	return ev
}

// pluginPrefix is the engine's prefix key ("C-b" when no engine answers);
// tests replace it.
var pluginPrefix = func() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := engine.New(paths.EngineConf()).Run(ctx, engine.Cmd{"show-options", "-gv", "prefix"})
	if p := strings.TrimSpace(out); err == nil && p != "" && p != "None" {
		return p
	}
	return "C-b"
}

// pluginHowOf is pluginHow for m as it would be installed: its keys taken
// by i-mux, the engine or the other installed plugins left out.
func pluginHowOf(e *Env, s *plugin.Store, m *plugin.Manifest) []string {
	all, _ := s.List()
	all = slices.DeleteFunc(all, func(p plugin.Plugin) bool { return p.ID == m.ID })
	all = append(all, plugin.Plugin{Installed: plugin.Installed{ID: m.ID}, Manifest: m})
	return pluginHow(m, pluginPrefix(), pluginTaken(e, all))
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
			out := pluginAbout(s, st.Manifest, pluginFrom(st.Source.String(), st.Ref, st.Commit), st.Problem, pluginHowOf(e, s, st.Manifest))
			if old, ok, _ := s.Get(st.Manifest.ID); ok && old.Source == st.Source.String() && old.Commit != st.Commit {
				out = append(out, plugindialog.Dim+"  "+i18n.T("plugin.replaces", pluginVersion(old), shortCommit(old.Commit)))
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
		State:     func(st *plugin.Staged) string { return pluginStanding(s, st) },
	}
}

// pluginStanding is how a downloaded plugin stands to the installed one of
// its id (D201): the same source at the same commit, another commit, or
// not installed from that source.
func pluginStanding(s *plugin.Store, st *plugin.Staged) string {
	old, ok, _ := s.Get(st.Manifest.ID)
	switch {
	case !ok || old.Linked != "" || !strings.EqualFold(old.Source, st.Source.String()):
		return plugindialog.StateNew
	case old.Commit == st.Commit:
		return plugindialog.StateCurrent
	}
	return plugindialog.StateNewer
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
		out = pluginAbout(s, p.Manifest, from, p.Problem, pluginHow(p.Manifest, pluginPrefix(), pluginTaken(e, all)))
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
	var notes []string
	for _, w := range p.Warnings {
		notes = append(notes, "⚠ "+strings.TrimSpace(w))
	}
	if p.Manifest != nil {
		taken := pluginTaken(e, all)
		for _, c := range p.Manifest.Commands {
			if by := taken[p.ID+"/"+c.ID]; by != "" {
				notes = append(notes, "⚠ "+pluginKeyNote(c, by))
			}
		}
	}
	// The state and the warnings above the details, the folder in them.
	at := slices.Index(out, plugindialog.Dim+i18n.T("plugin.details"))
	if at < 0 {
		at = len(out)
	}
	head := append([]string{}, out[:at]...)
	head = append(head, state)
	head = append(head, notes...)
	if at < len(out) {
		head = append(head, "")
	}
	out = append(head, out[at:]...)
	out = append(out, plugindialog.Dim+"  "+i18n.T("pd.folder", paths.Shorten(p.Dir)))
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
