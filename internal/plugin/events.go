package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"sync"
	"time"
)

// EventTimeout is how long an [[on]] entry may run before it is stopped
// (D190).
const EventTimeout = 60 * time.Second

// Event is what an [[on]] entry reads on stdin, as JSON (D190).
type Event struct {
	Kind    string `json:"kind"`              // EventAgentDone, EventAgentNeedsYou, EventLimitHit, EventProjectOpen
	Pane    string `json:"pane,omitempty"`    // the agent's pane
	Agent   string `json:"agent,omitempty"`   // its agent ("claude")
	Project string `json:"project,omitempty"` // the project's folder
	Session string `json:"session,omitempty"` // the project's session
	Until   string `json:"until,omitempty"`   // limit.hit: when it lifts (RFC 3339), "" not known
	At      string `json:"at"`                // when it happened (RFC 3339)
}

// Runner runs an entry as Run does; tests replace it.
type Runner func(ctx context.Context, argv, env []string, dir string, in io.Reader, log, label string, timeout time.Duration) Outcome

// EventRunner runs the enabled plugins' [[on]] entries for the watcher's
// events, in the background: one run per entry at a time, an event that
// comes while it runs logged and dropped, each run stopped after Timeout.
type EventRunner struct {
	Store   func() *Store
	Bin     string      // IMUX_BIN
	Log     *log.Logger // the watcher's log
	Run     Runner      // nil: Run
	Timeout time.Duration
	mu      sync.Mutex
	running map[string]bool // "plugin/entry" → a run has not ended
	wg      sync.WaitGroup
}

// Wants reports whether an enabled plugin has an entry for kind, so the
// watcher asks the engine about the event only then.
func (x *EventRunner) Wants(kind string) bool {
	ps, err := x.Store().List()
	if err != nil {
		return false
	}
	for _, p := range ps {
		if p.Runs() {
			for _, h := range p.Manifest.On {
				if h.Event == kind {
					return true
				}
			}
		}
	}
	return false
}

// Fire starts the entries for ev.
func (x *EventRunner) Fire(ev Event) {
	s := x.Store()
	ps, err := s.List()
	if err != nil {
		x.logf("plugins: %v", err)
		return
	}
	in, err := json.Marshal(ev)
	if err != nil {
		return
	}
	run, timeout := x.Run, x.Timeout
	if run == nil {
		run = Run
	}
	if timeout <= 0 {
		timeout = EventTimeout
	}
	for _, p := range ps {
		if !p.Runs() {
			continue
		}
		for i, h := range p.Manifest.On {
			if h.Event != ev.Kind {
				continue
			}
			label := "on " + ev.Kind
			key := p.ID + "/" + strconv.Itoa(i)
			if !x.start(key) {
				x.logf("plugin %s: %s dropped, its last run has not ended", p.ID, label)
				fmt.Fprintf(&Log{Path: s.LogFile(p.ID), Max: MaxLog}, "--- %s %s: dropped, the last run has not ended\n", time.Now().Format("2006-01-02 15:04:05"), label)
				continue
			}
			argv := s.Argv(p, h.Argv)
			env := Merge(os.Environ(), s.Environ(p, Where{Bin: x.Bin, Pane: ev.Pane, Project: ev.Project, Session: ev.Session}))
			dir := ev.Project
			if dir == "" {
				dir, _ = os.UserHomeDir()
			}
			logFile := s.LogFile(p.ID)
			x.wg.Add(1)
			go func() {
				defer x.wg.Done()
				defer x.end(key)
				o := run(context.Background(), argv, env, dir, bytes.NewReader(in), logFile, label, timeout)
				switch {
				case o.Err != nil:
					x.logf("plugin %s: %s: %v", p.ID, label, o.Err)
				case o.TimedOut:
					x.logf("plugin %s: %s stopped after %s", p.ID, label, timeout)
				case o.Exit != 0:
					x.logf("plugin %s: %s ended with exit %d", p.ID, label, o.Exit)
				}
			}()
		}
	}
}

// Wait waits for the runs started (tests).
func (x *EventRunner) Wait() { x.wg.Wait() }

func (x *EventRunner) start(key string) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.running == nil {
		x.running = map[string]bool{}
	}
	if x.running[key] {
		return false
	}
	x.running[key] = true
	return true
}

func (x *EventRunner) end(key string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	delete(x.running, key)
}

func (x *EventRunner) logf(format string, args ...any) {
	if x.Log != nil {
		x.Log.Printf(format, args...)
	}
}

// Projects tells the sessions that appear from one look to the next:
// project.open's source in the watcher. The sessions of its first look
// were open before it.
type Projects struct {
	seen map[string]bool
}

// New is the sessions in sessions that the last look had not; none on the
// first look.
func (pr *Projects) New(sessions []string) []string {
	first := pr.seen == nil
	now := map[string]bool{}
	var out []string
	for _, s := range sessions {
		if now[s] {
			continue
		}
		now[s] = true
		if !first && !pr.seen[s] {
			out = append(out, s)
		}
	}
	pr.seen = now
	return out
}
