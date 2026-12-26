package watch

import (
	"context"
	"hash/fnv"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/approve"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// Approver answers the agents' prompts when the config says so
// (D112, D113, `on_permission = "approve"`): one key per matching prompt,
// and a count on the pane for the row's "✓ N". It is the watcher's, like
// the states: no process of its own, one engine query per tick that answers.
type Approver struct {
	T   *engine.Client
	On  bool
	Log *log.Logger
	// Words are the words that make a choice an approval (D113): the first
	// choice holding one, case-insensitive, is answered.
	Words []string
	// GiveUp is how long a prompt may stay after its key was sent before
	// i-mux leaves it to the user; 0 is DefaultGiveUp. IMUX_APPROVE_GIVEUP
	// shortens it for tests.
	GiveUp time.Duration

	answered map[string]*answer // pane instance → the prompt it answers
	noted    map[string]uint64  // pane instance → the last screen said about (D134)
	seen     map[string]uint64  // pane instance → its screen at the last tick
}

// answer is what became of one prompt, and how many the pane's agent has
// been answered.
type answer struct {
	hash   uint64 // the prompt on screen now (0 when none is), by its block
	at     time.Time
	failed bool // its key did not take: the user's, never tried again
	count  int
}

// DefaultGiveUp is how long a prompt may stay on screen after its key was
// sent before i-mux leaves it to the user: the key may not have taken, and
// nothing is ever typed twice into a pane (D112).
const DefaultGiveUp = 10 * time.Second

// giveUp is the Approver's GiveUp, set.
func (a *Approver) giveUp() time.Duration {
	if a.GiveUp > 0 {
		return a.GiveUp
	}
	return DefaultGiveUp
}

// Tick answers the prompts at the bottom of the agent panes' screens, each
// pane's last capture: once per prompt, one exec sends every key and bumps
// every count.
func (a *Approver) Tick(ctx context.Context, panes []PaneRow, screens map[string]string, now time.Time) {
	if !a.On || len(panes) == 0 {
		return
	}
	type pending struct {
		row   PaneRow
		inst  string
		hash  uint64
		key   string
		label string // the choice the words picked (OpenCode's highlight)
		sum   uint64 // the screen's hash, and whether it held still (D134)
		still bool
	}
	live := map[string]bool{}
	var out, colored []pending
	for _, p := range panes {
		inst := p.ID + "@" + strconv.FormatInt(p.Start.UnixMilli(), 10)
		live[inst] = true
		screen := screens[p.ID]
		if screen == "" || p.Commander { // the Commander's questions are the user's
			continue
		}
		sum := screenSum(screen)
		still := a.seen[inst] == sum
		if a.seen == nil {
			a.seen = map[string]uint64{}
		}
		a.seen[inst] = sum
		st := a.answered[inst]
		if st == nil {
			// A watcher that just started takes each pane's count from what
			// its option says.
			st = &answer{count: p.Approved}
			if a.answered == nil {
				a.answered = map[string]*answer{}
			}
			a.answered[inst] = st
		} else if p.Approved < st.count {
			// The pane was looked at: its count starts over (D112).
			st.count = p.Approved
		}
		q := approve.Find(screen)
		if q == nil {
			// No prompt: whatever was answered is over, and a prompt that
			// looks the same later is a new one.
			if st.hash != 0 {
				st.hash, st.failed, st.at = 0, false, time.Time{}
			}
			if Asking(screen) {
				// A screen that asks the user something, but no prompt
				// ends it (D134): said once, so the owner knows why no
				// answer came.
				a.note(inst, sum, still, "pane %s %s: the screen asks, but no prompt ends it; left to the user", p.ID, p.Agent)
			}
			continue
		}
		h := q.Hash()
		if h == 0 {
			h = 1 // 0 is "no prompt on screen"
		}
		if st.hash == h {
			if !st.failed && now.Sub(st.at) >= a.giveUp() {
				st.failed = true
				a.logf("pane %s %s: the answer did not take; the prompt stays with the user", p.ID, p.Agent)
			}
			continue
		}
		key, label, ok := approve.Answer(string(p.Agent), q, a.Words)
		if !ok || key == "" {
			a.note(inst, sum, still, "pane %s %s: no choice holds one of the words (%s); left to the user", p.ID, p.Agent, strings.Join(a.Words, ", "))
			continue
		}
		pd := pending{row: p, inst: inst, hash: h, key: key, label: label, sum: sum, still: still}
		if p.Agent == session.OpenCode {
			colored = append(colored, pd) // Enter takes the highlighted button
		} else {
			out = append(out, pd)
		}
	}
	a.prune(live)
	// OpenCode's buttons have no key of their own: Enter takes the
	// highlighted one, so the screens are read once more, with their colors,
	// to see which that is (capture-pane -e, one engine query for them all).
	if len(colored) > 0 {
		cmds := make([]engine.Cmd, 0, 2*len(colored))
		for _, pd := range colored {
			cmds = append(cmds, engine.DelimCmd("ap"+pd.row.ID), engine.Cmd{"capture-pane", "-p", "-e", "-t", pd.row.ID})
		}
		res, err := a.T.Run(ctx, cmds...)
		if err != nil {
			a.logf("colors: %v", err)
		} else {
			sec := engine.Sections(res)
			for _, pd := range colored {
				if approve.Highlighted(sec["ap"+pd.row.ID], pd.label) {
					out = append(out, pd)
				} else {
					a.note(pd.inst, pd.sum, pd.still, "pane %s %s: the colors do not show %q highlighted; left to the user", pd.row.ID, pd.row.Agent, pd.label)
				}
			}
		}
	}
	if len(out) == 0 {
		return
	}
	// One exec sends the keys and writes the counts; what each prompt became
	// is kept only once it ran.
	cmds := make([]engine.Cmd, 0, 2*len(out))
	type sent struct {
		pd   pending
		st   *answer
		next int
	}
	sents := make([]sent, 0, len(out))
	for _, pd := range out {
		st := a.answered[pd.inst]
		cmds = append(cmds,
			engine.Cmd{"send-keys", "-t", pd.row.ID, pd.key},
			engine.Cmd{"set-option", "-p", "-q", "-t", pd.row.ID, sidebar.OptApproved, strconv.Itoa(st.count + 1)},
		)
		sents = append(sents, sent{pd, st, st.count + 1})
	}
	if _, err := a.T.Run(ctx, cmds...); err != nil {
		a.logf("answer: %v", err)
		return
	}
	for _, s := range sents {
		s.st.hash, s.st.at, s.st.count = s.pd.hash, now, s.next
		a.logf("pane %s %s: answered a permission prompt", s.pd.row.ID, s.pd.row.Agent)
	}
}

// prune forgets panes that are gone.
func (a *Approver) prune(live map[string]bool) {
	for k := range a.answered {
		if !live[k] {
			delete(a.answered, k)
		}
	}
	for k := range a.noted {
		if !live[k] {
			delete(a.noted, k)
		}
	}
	for k := range a.seen {
		if !live[k] {
			delete(a.seen, k)
		}
	}
}

// note says why a pane that asks the user something got no answer (D134),
// once per screen and only for a screen that held still since the last
// tick: one still changing (an agent writing about permissions) is no prompt
// yet. A screen's content is never written; its hash keeps the note from
// repeating.
func (a *Approver) note(inst string, sum uint64, still bool, format string, args ...any) {
	if !still || a.noted[inst] == sum {
		return
	}
	if a.noted == nil {
		a.noted = map[string]uint64{}
	}
	a.noted[inst] = sum
	a.logf(format, args...)
}

// screenSum is a screen's hash (FNV-1a).
func screenSum(screen string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(screen))
	return h.Sum64()
}

func (a *Approver) logf(format string, args ...any) {
	if a.Log != nil {
		a.Log.Printf(format, args...)
	}
}
