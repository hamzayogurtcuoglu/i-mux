package cli

import (
	"context"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/limits"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/watch"
)

// pluginWatch gives the watcher's events to the plugins' [[on]] entries
// (D190): an agent's turn ended or it asks (PaneStates' events), a limit
// read (the Actor's), a project opened (a session the last tick had not).
type pluginWatch struct {
	T        *engine.Client
	Runner   *plugin.EventRunner
	Now      func() time.Time
	projects plugin.Projects
}

// paneKinds are the plugin events of PaneStates' events.
var paneKinds = map[string]string{watch.EventFinished: plugin.EventAgentDone, watch.EventNeedsYou: plugin.EventAgentNeedsYou}

// panes runs the entries for PaneStates' events.
func (pw *pluginWatch) panes(ctx context.Context, evs []watch.PaneEvent) {
	for _, e := range evs {
		if kind := paneKinds[e.Kind]; kind != "" && pw.Runner.Wants(kind) {
			pw.Runner.Fire(pw.paneEvent(ctx, kind, e.Pane, pw.Now()))
		}
	}
}

// paneEvent is an event of pane: its agent, session and project's folder.
func (pw *pluginWatch) paneEvent(ctx context.Context, kind, pane string, at time.Time) plugin.Event {
	ev := plugin.Event{Kind: kind, Pane: pane, At: at.Format(time.RFC3339)}
	if out, err := pw.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{@imux_agent}\t#{session_name}\t#{session_path}"}); err == nil {
		if r := engine.Rows(out, 3); len(r) > 0 {
			ev.Agent, ev.Session, ev.Project = r[0][0], r[0][1], r[0][2]
		}
	}
	return ev
}

// newLimit reports whether ev is a limit not told yet: one the state does
// not have for its pane already (the watcher restarted, the same screen
// read again), and not over. It runs before the Actor records ev.
func newLimit(ev watch.Event) bool {
	if ev.Severity != limits.SevLimit {
		return false
	}
	if reset := limits.ParseReset(ev.Text, ev.At, time.Local); !reset.IsZero() && !reset.After(ev.At) {
		return false
	}
	if st, err := state.Read(); err == nil {
		if old := st.ActiveLimit(string(ev.Agent), ev.At); old != nil && old.Text == ev.Text && old.Pane == ev.Pane {
			return false
		}
	}
	return true
}

// limit runs the entries for a limit newLimit let through.
func (pw *pluginWatch) limit(ctx context.Context, ev watch.Event) {
	if !pw.Runner.Wants(plugin.EventLimitHit) {
		return
	}
	pe := pw.paneEvent(ctx, plugin.EventLimitHit, ev.Pane, ev.At)
	if pe.Agent == "" {
		pe.Agent = string(ev.Agent)
	}
	if reset := limits.ParseReset(ev.Text, ev.At, time.Local); !reset.IsZero() {
		pe.Until = reset.Format(time.RFC3339)
	}
	pw.Runner.Fire(pe)
}

// tick runs the project.open entries for the sessions that appeared.
func (pw *pluginWatch) tick(ctx context.Context, panes []watch.PaneRow) {
	sessions := make([]string, 0, len(panes))
	for _, p := range panes {
		sessions = append(sessions, p.Session)
	}
	opened := pw.projects.New(sessions)
	if len(opened) == 0 || !pw.Runner.Wants(plugin.EventProjectOpen) {
		return
	}
	for _, s := range opened {
		ev := plugin.Event{Kind: plugin.EventProjectOpen, Session: s, At: pw.Now().Format(time.RFC3339)}
		if out, err := pw.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", "=" + s + ":", "#{session_path}"}); err == nil {
			ev.Project = strings.TrimSpace(out)
		}
		pw.Runner.Fire(ev)
	}
}
