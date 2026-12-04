package workspace

import (
	"context"
	"strconv"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
)

// Conversation names (§9.3 "Named conversations"): an agent's name in the
// sidebar (@imux_name) is also its conversation's, so History shows it; a
// name given in History is the agent's again when the conversation comes
// back. Names live in state.json by conversation key ("agent:id").

// RememberNames gives each named pane's conversations its name: every run
// of the pane's trail, as the name stays when the chat moves to another
// CLI. only, when not nil, limits it to some panes. A conversation is named
// only when i-mux knows it is the pane's (D149, runRef); one that two named
// panes claim gets neither name. A conversation that has no file yet is
// named the next time (History calls it when it opens). It also records
// where each fork's conversation came from, once i-mux knows it (D154).
func (w *WS) RememberNames(ctx context.Context, f *sources.Finder, only func(*Pane) bool) {
	panes, err := w.Panes(ctx)
	if err != nil {
		return
	}
	names := map[string]string{}
	owner := map[string]string{} // conversation key → the pane that named it
	clash := map[string]bool{}
	forks := map[string]string{} // a fork's conversation → its source (D154)
	for _, p := range panes {
		if p.IsSidebar() || p.IsEmpty() || only != nil && !only(p) {
			continue
		}
		for i, e := range p.Trail {
			if e.ForkOf == "" {
				continue
			}
			if r, ok := w.runRef(ctx, f, p, panes, i); ok && r.Key() != e.ForkOf {
				forks[r.Key()] = e.ForkOf
			}
		}
		if p.Name == "" {
			continue
		}
		for i := range p.Trail {
			r, ok := w.runRef(ctx, f, p, panes, i)
			if !ok {
				continue
			}
			k := r.Key()
			if o, seen := owner[k]; seen && o != p.ID && names[k] != p.Name {
				clash[k] = true
				continue
			}
			names[k], owner[k] = p.Name, p.ID
		}
	}
	for k := range clash {
		delete(names, k)
	}
	if len(names) == 0 && len(forks) == 0 {
		return
	}
	st := w.State()
	changed := false
	for k, n := range names {
		if st.Names[k] != n {
			changed = true
		}
	}
	for k, src := range forks {
		if st.Forks[k] != src {
			changed = true
		}
	}
	if !changed {
		return
	}
	_ = state.Update(func(s *state.State) error {
		for k, n := range names {
			s.SetName(k, n)
		}
		for k, src := range forks {
			s.SetFork(k, src)
		}
		return nil
	})
	w.st = nil // read again
}

// runRef is the conversation of run i of p's trail when i-mux knows it is
// that run's (D149): the current run as Discover finds it (runs of the same
// agent in the same folder matched by start time, conversations other runs
// claim left out), an earlier run only by the file or id the trail
// recorded, never by the newest conversation of the folder.
func (w *WS) runRef(ctx context.Context, f *sources.Finder, p *Pane, all []*Pane, i int) (session.Ref, bool) {
	if i < 0 || i >= len(p.Trail) {
		return session.Ref{}, false
	}
	e := p.Trail[i]
	var r session.Ref
	var err error
	if i == len(p.Trail)-1 && e.End == 0 && !p.Dead && p.Agent == e.Agent {
		r, err = w.Discover(ctx, f, p, all)
	} else {
		r, err = w.refKnown(ctx, f, e, p.CWD)
	}
	return r, err == nil && r.ID != ""
}

// CurrentConversation is the conversation pane p runs now, when i-mux knows
// it (runRef).
func (w *WS) CurrentConversation(ctx context.Context, f *sources.Finder, p *Pane) (session.Ref, bool) {
	all, err := w.Panes(ctx)
	if err != nil {
		return session.Ref{}, false
	}
	return w.runRef(ctx, f, p, all, len(p.Trail)-1)
}

// SetName gives pane name (D149), or the next free one ("name 2", "name 3"
// …) when another pane of its project has it, case and surrounding spaces
// ignored; "" takes its name away. It returns the name given.
func (w *WS) SetName(ctx context.Context, pane, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		_, err := w.T.Run(ctx, engine.Cmd{"set-option", "-p", "-u", "-t", pane, sidebar.OptName})
		return "", err
	}
	if panes, err := w.Panes(ctx); err == nil {
		name = FreeName(name, takenNames(panes, pane))
	}
	_, err := w.T.Run(ctx, engine.Cmd{"set-option", "-p", "-t", pane, sidebar.OptName, name})
	return name, err
}

// takenNames are the names of pane's project's other panes, folded
// (nameFold); none when pane is not among panes.
func takenNames(panes []*Pane, pane string) map[string]bool {
	project := ""
	for _, p := range panes {
		if p.ID == pane {
			project = p.Session
		}
	}
	taken := map[string]bool{}
	if project == "" {
		return taken
	}
	for _, p := range panes {
		if p.ID != pane && p.Session == project && p.Name != "" && !p.IsSidebar() {
			taken[nameFold(p.Name)] = true
		}
	}
	return taken
}

// FreeName is name when taken (folded names) does not have it, else the
// first "name N" (N from 2) that it does not have.
func FreeName(name string, taken map[string]bool) string {
	if !taken[nameFold(name)] {
		return name
	}
	for n := 2; ; n++ {
		if c := name + " " + strconv.Itoa(n); !taken[nameFold(c)] {
			return c
		}
	}
}

func nameFold(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// NameOf is conversation key's name ("" when it has none).
func (w *WS) NameOf(key string) string { return w.State().Names[key] }

// NameConversation names conversation key ("" removes the name) and gives
// the name to the open panes whose current run is that conversation.
func (w *WS) NameConversation(ctx context.Context, f *sources.Finder, key, name string) error {
	if err := state.Update(func(s *state.State) error { s.SetName(key, name); return nil }); err != nil {
		return err
	}
	w.st = nil
	panes, err := w.Panes(ctx)
	if err != nil {
		return nil
	}
	changed := false
	for _, p := range panes {
		if p.IsSidebar() || p.IsEmpty() || len(p.Trail) == 0 {
			continue
		}
		if r, ok := w.runRef(ctx, f, p, panes, len(p.Trail)-1); !ok || r.Key() != key {
			continue
		}
		given, err := w.SetName(ctx, p.ID, name)
		if err != nil {
			continue
		}
		changed = true
		if given != name {
			// Taken in its project (D149): the conversation is named as
			// its pane is.
			_ = state.Update(func(s *state.State) error { s.SetName(key, given); return nil })
			w.st = nil
		}
	}
	if changed {
		w.RefreshSidebars(ctx)
	}
	return nil
}

// nameFromConversation gives pane the name of the conversation it now
// continues (key), when that has one.
func (w *WS) nameFromConversation(ctx context.Context, pane, key string) {
	if n := w.NameOf(key); n != "" {
		_, _ = w.SetName(ctx, pane, n)
	}
}
