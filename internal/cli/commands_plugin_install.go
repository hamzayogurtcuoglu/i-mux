package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
)

// pluginTimeout bounds a plugin's download, as Fetch's client does.
const pluginTimeout = 3 * time.Minute

// pluginInstall installs a plugin from GitHub (D191): downloaded, shown
// with what it runs, then installed once the user says yes (or --yes).
func pluginInstall(e *Env, s *plugin.Store, source, ref string, yes bool) error {
	src, err := plugin.ParseSource(source)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.Stdout, i18n.T("plugin.fetching", src))
	ctx, cancel := context.WithTimeout(context.Background(), pluginTimeout)
	defer cancel()
	st, err := s.Fetch(ctx, src, ref)
	if err != nil {
		return err
	}
	defer st.Discard()
	pluginPreview(e, s, st)
	if err := pluginRefused(st); err != nil {
		return err
	}
	if old, ok, _ := s.Get(st.Manifest.ID); ok && old.Source == st.Source.String() {
		fmt.Fprintln(e.Stdout, i18n.T("plugin.replaces", pluginVersion(old), shortCommit(old.Commit)))
	}
	if !yes {
		if ok, err := pluginAsk(e, i18n.T("plugin.ask_install", st.Manifest.Name)); !ok {
			return err
		}
	}
	p, err := s.Install(st)
	if err != nil {
		return err
	}
	pluginChanged(e)
	fmt.Fprintln(e.Stdout, i18n.T("plugin.installed", p.Manifest.Name, p.Manifest.Version))
	if p.Problem != nil {
		fmt.Fprintln(e.Stdout, i18n.T("plugin.not_here", p.Problem))
	}
	return nil
}

// pluginUpdate updates the plugins ids, every one installed from GitHub
// when none is named: each newer commit shown and asked about as an
// install is.
func pluginUpdate(e *Env, s *plugin.Store, ids []string, yes bool) error {
	all := len(ids) == 0
	if all {
		ps, err := s.List()
		if err != nil {
			return err
		}
		for _, p := range ps {
			if p.Linked == "" {
				ids = append(ids, p.ID)
			}
		}
		if len(ids) == 0 {
			fmt.Fprintln(e.Stdout, i18n.T("plugin.nothing_to_update"))
			return nil
		}
	}
	var failed []string
	for _, id := range ids {
		if err := pluginUpdateOne(e, s, id, yes); err != nil {
			if !all && len(ids) == 1 {
				return err
			}
			fmt.Fprintln(e.Stderr, id+": "+err.Error())
			failed = append(failed, id)
		}
	}
	if len(failed) > 0 {
		return errors.New(i18n.T("plugin.update_failed", strings.Join(failed, ", ")))
	}
	return nil
}

func pluginUpdateOne(e *Env, s *plugin.Store, id string, yes bool) error {
	old, ok, err := s.Get(id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no plugin %q is installed", id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pluginTimeout)
	defer cancel()
	st, err := s.FetchUpdate(ctx, id)
	if err != nil {
		return err
	}
	if st == nil {
		fmt.Fprintln(e.Stdout, i18n.T("plugin.up_to_date", id, pluginVersion(old), shortCommit(old.Commit)))
		return nil
	}
	defer st.Discard()
	pluginPreview(e, s, st)
	if err := pluginRefused(st); err != nil {
		return err
	}
	if !yes {
		if ok, err := pluginAsk(e, i18n.T("plugin.ask_update", id, pluginVersion(old), st.Manifest.Version)); !ok {
			return err
		}
	}
	p, err := s.Install(st)
	if err != nil {
		return err
	}
	pluginChanged(e)
	fmt.Fprintln(e.Stdout, i18n.T("plugin.updated", id, p.Manifest.Version, shortCommit(p.Commit)))
	return nil
}

// pluginRefused is why st is not installed: made for another system or a
// newer i-mux. A program missing from PATH is said, not refused: it can be
// installed after.
func pluginRefused(st *plugin.Staged) error {
	if st.Problem != nil && st.Problem.Kind != plugin.ProblemRequires {
		return errors.New(i18n.T("plugin.cannot_run", st.Problem))
	}
	return nil
}

// pluginPreview shows st before it is installed: what it is, where from,
// each command and event with what it runs, what it needs, and that it
// runs as the user.
func pluginPreview(e *Env, s *plugin.Store, st *plugin.Staged) {
	m, w := st.Manifest, e.Stdout
	fmt.Fprintf(w, "\n  %s %s (%s)\n", m.Name, m.Version, m.ID)
	if m.Description != "" {
		fmt.Fprintf(w, "  %s\n", m.Description)
	}
	ref := st.Ref
	if ref == "" {
		ref = i18n.T("plugin.default_branch")
	}
	fmt.Fprintf(w, "  %s\n", i18n.T("plugin.preview.from", st.Source, ref, shortCommit(st.Commit)))
	if len(m.Commands) > 0 {
		fmt.Fprintf(w, "\n  %s\n", i18n.T("plugin.preview.commands"))
		for _, c := range m.Commands {
			line := c.Title
			if c.Key != "" {
				line += " · " + i18n.T("plugin.preview.key", c.Key)
			}
			fmt.Fprintf(w, "    %s · %s\n      %s\n", line, pluginWhere(c.Where()), pluginRuns(c.For(s.System)))
		}
	}
	if len(m.On) > 0 {
		fmt.Fprintf(w, "\n  %s\n", i18n.T("plugin.preview.events"))
		for _, h := range m.On {
			fmt.Fprintf(w, "    %s\n      %s\n", h.Event, pluginRuns(h.For(s.System)))
		}
	}
	if req := m.RequiresFor(s.System); len(req) > 0 {
		fmt.Fprintf(w, "\n  %s\n", i18n.T("plugin.preview.requires", strings.Join(req, ", ")))
	}
	if st.Problem != nil {
		fmt.Fprintf(w, "  %s\n", i18n.T("plugin.not_here", st.Problem))
	}
	pluginWarnings(e, plugin.Plugin{Installed: plugin.Installed{ID: m.ID}, Warnings: st.Warnings})
	fmt.Fprintf(w, "\n  %s\n\n", i18n.T("plugin.preview.trust"))
}

// pluginRuns says the argv a command or event runs, quoted where needed.
func pluginRuns(argv []string) string {
	if len(argv) == 0 {
		return i18n.T("plugin.preview.not_here")
	}
	words := make([]string, len(argv))
	for i, a := range argv {
		if a == "" || strings.ContainsAny(a, " \t\"'\\$`") {
			a = strconv.Quote(a)
		}
		words[i] = a
	}
	return i18n.T("plugin.preview.runs", strings.Join(words, " "))
}

// pluginAsk asks q: only a yes goes ahead. No answer at all (no terminal,
// stdin closed) is an error that says --yes.
func pluginAsk(e *Env, q string) (bool, error) {
	fmt.Fprint(e.Stdout, q)
	line, err := bufio.NewReader(e.Stdin).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	if err != nil && a == "" {
		fmt.Fprintln(e.Stdout)
		return false, errors.New(i18n.T("plugin.need_yes"))
	}
	switch a {
	case "y", "yes", "e", "evet":
		return true, nil
	}
	fmt.Fprintln(e.Stdout, i18n.T("plugin.skipped"))
	return false, nil
}

// pluginWhere says where a command runs (its `in`).
func pluginWhere(in string) string {
	if w := map[string]string{
		plugin.InPopup:      i18n.T("plugin.in.popup"),
		plugin.InPane:       i18n.T("plugin.in.pane"),
		plugin.InTab:        i18n.T("plugin.in.tab"),
		plugin.InBackground: i18n.T("plugin.in.background"),
	}[in]; w != "" {
		return w
	}
	return in
}

// shortCommit is a commit's first 7 characters.
func shortCommit(c string) string { return c[:min(7, len(c))] }
