package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/limits"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/watch"
)

// paneEngine answers display-message for a pane or a session by its -t.
type paneEngine struct{ byTarget map[string]string }

func (f *paneEngine) Run(_ context.Context, _ string, args []string) ([]byte, []byte, error) {
	for i, a := range args {
		if a == "-t" && i+1 < len(args) {
			if out, ok := f.byTarget[args[i+1]]; ok {
				return []byte(out), nil, nil
			}
		}
	}
	return nil, []byte("can't find"), errors.New("exit status 1")
}

// eventLog keeps the events an EventRunner ran, by kind.
type eventLog struct {
	mu  sync.Mutex
	got []plugin.Event
}

func (l *eventLog) run(_ context.Context, _, _ []string, _ string, in io.Reader, _, _ string, _ time.Duration) plugin.Outcome {
	b, _ := io.ReadAll(in)
	var ev plugin.Event
	if err := json.Unmarshal(b, &ev); err == nil {
		l.mu.Lock()
		l.got = append(l.got, ev)
		l.mu.Unlock()
	}
	return plugin.Outcome{}
}

const eventsPluginManifest = `id = "ev"
name = "Ev"
version = "1.0.0"
[[on]]
event = "agent.done"
run = ["x"]
[[on]]
event = "agent.needs_you"
run = ["x"]
[[on]]
event = "limit.hit"
run = ["x"]
[[on]]
event = "project.open"
run = ["x"]
`

// TestPluginWatch (D190): the watcher's events reach the plugins' entries
// with their pane's agent, session and project: an agent done or asking,
// a session that appeared (not one open before), a limit with its reset
// once (not the same limit read again, not one already over).
func TestPluginWatch(t *testing.T) {
	s, _ := useTestPlugins(t)
	s.LookPath = func(string) (string, error) { return "/bin/x", nil }
	dir := filepath.Join(t.TempDir(), "ev")
	testutil.WriteFile(t, filepath.Join(dir, plugin.ManifestFile), []byte(eventsPluginManifest))
	if _, err := s.Link(dir); err != nil {
		t.Fatal(err)
	}
	f := &paneEngine{byTarget: map[string]string{"%1": "claude\tproj-1\t/w/proj\n", "=two-2:": "/w/two\n"}}
	l := &eventLog{}
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.Local)
	pw := &pluginWatch{
		T:      &engine.Client{Bin: "imux-core", Socket: "test", Runner: f},
		Runner: &plugin.EventRunner{Store: func() *plugin.Store { return s }, Run: l.run},
		Now:    func() time.Time { return now },
	}
	ctx := context.Background()
	kinds := func() []string {
		pw.Runner.Wait()
		l.mu.Lock()
		defer l.mu.Unlock()
		var out []string
		for _, ev := range l.got {
			out = append(out, ev.Kind+" "+ev.Pane+" "+ev.Agent+" "+ev.Session+" "+ev.Project+" "+ev.Until)
		}
		l.got = nil
		slices.Sort(out)
		return out
	}

	pw.panes(ctx, []watch.PaneEvent{{Pane: "%1", Kind: watch.EventFinished}, {Pane: "%1", Kind: watch.EventNeedsYou}})
	if got := kinds(); !slices.Equal(got, []string{"agent.done %1 claude proj-1 /w/proj ", "agent.needs_you %1 claude proj-1 /w/proj "}) {
		t.Errorf("pane events: %q", got)
	}

	pw.tick(ctx, []watch.PaneRow{{ID: "%1", Session: "proj-1"}})
	pw.tick(ctx, []watch.PaneRow{{ID: "%1", Session: "proj-1"}, {ID: "%2", Session: "two-2"}, {ID: "%3", Session: "two-2"}})
	pw.tick(ctx, []watch.PaneRow{{ID: "%1", Session: "proj-1"}, {ID: "%2", Session: "two-2"}})
	if got := kinds(); !slices.Equal(got, []string{"project.open   two-2 /w/two "}) {
		t.Errorf("project events: %q", got)
	}

	ev := watch.Event{Pane: "%1", Agent: "claude", Severity: limits.SevLimit, Text: "5-hour limit reached ∙ resets 3pm", At: now}
	if !newLimit(ev) {
		t.Fatal("a new limit not told")
	}
	pw.limit(ctx, ev)
	want := "limit.hit %1 claude proj-1 /w/proj " + time.Date(2026, 12, 13, 15, 0, 0, 0, time.Local).Format(time.RFC3339)
	if got := kinds(); !slices.Equal(got, []string{want}) {
		t.Errorf("limit: %q, want %q", got, want)
	}
	// Once the state has it (the Actor recorded it), the same limit read again is not told.
	if err := state.Update(func(st *state.State) error {
		if st.Limits == nil {
			st.Limits = map[string]*state.Limit{}
		}
		st.Limits["claude"] = &state.Limit{At: now, Text: ev.Text, Pane: "%1", ExpiresAt: now.Add(5 * time.Hour), Severity: "limit"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if newLimit(ev) {
		t.Error("the same limit told again")
	}
	if newLimit(watch.Event{Pane: "%1", Agent: "claude", Severity: limits.SevLimit, Text: "limit reached ∙ resets 9am", At: now}) {
		t.Error("a limit over already told")
	}
	if newLimit(watch.Event{Pane: "%1", Agent: "claude", Severity: limits.SevWarn, Text: "approaching the limit", At: now}) {
		t.Error("a warning told as a limit")
	}
	if strings.Contains(strings.Join(kinds(), ","), "limit") {
		t.Error("ran more")
	}
}
