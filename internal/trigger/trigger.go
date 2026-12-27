// Package trigger starts the Scheduler's jobs when something happens
// (§9.3 "Scheduler", D228): a commit, a pull request or a red CI run on
// GitHub, an agent that finished, another job's report. The watcher asks
// Due every few seconds; what happened waits in a file of the job until its
// run takes it (Take).
package trigger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/auto"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// Limits (D228).
const (
	MaxPerHour = 12               // runs an event may start
	MaxRed     = 3                // red CI runs in a row that start a job
	AgentRest  = 30 * time.Second // how long all agents of a project rest
	AgentEvery = 5 * time.Minute  // between two runs for finished agents
)

// Problems of a job's event, shown on its row.
const (
	ProblemNoGit    = "no_git"    // not a git repository
	ProblemNoGitHub = "no_github" // its origin is not on github.com
	ProblemPrivate  = "private"   // not found without signing in
	ProblemLimit    = "limit"     // GitHub's limit is reached
	ProblemOffline  = "offline"   // GitHub cannot be reached
	ProblemRed      = "red"       // CI stayed red after MaxRed runs
	ProblemNoJob    = "no_job"    // the job it follows is gone
	ProblemCircle   = "circle"    // jobs that wait for each other
)

// Event is what happened, for the run it starts.
type Event struct {
	On      string    `json:"on"`
	At      time.Time `json:"at"`
	Text    string    `json:"text"`              // for the run's prompt (English)
	Outside bool      `json:"outside,omitempty"` // written by someone who may not write to the repository
}

// state is what a job's event has seen.
type state struct {
	When    string    `json:"when"`
	Since   time.Time `json:"since"` // the first look, which only remembers
	Head    string    `json:"head,omitempty"`
	PR      int       `json:"pr,omitempty"`
	Runs    []int64   `json:"runs,omitempty"`    // the CI runs seen
	SHA     string    `json:"sha,omitempty"`     // the red commit told last
	Red     int       `json:"red,omitempty"`     // the red ones told in a row
	RedOf   []string  `json:"red_of,omitempty"`  // the workflows red then
	Looked  bool      `json:"looked,omitempty"`  // GitHub answered once
	Seen    time.Time `json:"seen,omitempty"`    // the agent's end, or the job's run, told last
	Started time.Time `json:"started,omitempty"` // the last event
	Problem string    `json:"problem,omitempty"` // Problem…
	Repo    string    `json:"repo,omitempty"`    // the GitHub repository looked at
}

func stateFile(id string) string { return filepath.Join(auto.Dir(id), "trigger.json") }
func eventFile(id string) string { return filepath.Join(auto.Dir(id), "event.json") }

func load(id string) (state, bool) {
	var s state
	b, err := os.ReadFile(stateFile(id))
	if err != nil || json.Unmarshal(b, &s) != nil {
		return state{}, false
	}
	return s, true
}

func save(file string, v any) error {
	if err := paths.EnsureDir(filepath.Dir(file)); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return paths.WriteFile(file, append(b, '\n'))
}

// Problem is what keeps the job with id from its event ("" nothing).
func Problem(id string) string {
	s, _ := load(id)
	return s.Problem
}

// Take gives the event that waits for the job's run, once. The caller holds
// the job's run lock.
func Take(id string) (Event, bool) {
	var e Event
	b, err := os.ReadFile(eventFile(id))
	if err != nil {
		return e, false
	}
	if err := os.Remove(eventFile(id)); err != nil {
		return e, false // it would start again and again
	}
	return e, json.Unmarshal(b, &e) == nil
}

// forget drops what the job's event has seen: it has none, or is paused.
func forget(id string) {
	_ = os.Remove(stateFile(id))
	_ = os.Remove(eventFile(id))
}

// Watcher looks for the events of the jobs.
type Watcher struct {
	GitHub  *GitHub
	Working func(ctx context.Context, project string) bool // an agent of the project works
	Held    func(auto.Schedule) bool                       // its CLI is limited: the event waits

	mu       sync.Mutex
	finished map[string]done // by project
	recent   map[string]time.Time
}

type done struct {
	at    time.Time
	agent string
}

// Finished tells that an agent in one of project's panes ended its work.
func (w *Watcher) Finished(project, agent string, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.finished == nil {
		w.finished = map[string]done{}
	}
	w.finished[filepath.Clean(project)] = done{at, agent}
}

// errWait leaves the state as it was: look again later.
var errWait = errors.New("not yet")

// Due are the jobs of ss whose event happened, each with its event waiting
// for the run. A job that runs is looked at when it ended.
func (w *Watcher) Due(ctx context.Context, ss []auto.Schedule, now time.Time) []auto.Schedule {
	if w.recent == nil {
		w.recent = map[string]time.Time{}
	}
	var out []auto.Schedule
	for _, s := range ss {
		if !auto.ValidID(s.ID) {
			continue
		}
		when := s.Parsed()
		if when.On == "" || s.Paused {
			forget(s.ID)
			continue
		}
		if t, ok := w.recent[s.ID]; ok && now.Sub(t) < auto.MinEvery {
			continue // its run takes its lock
		}
		if _, err := os.Stat(s.File); err != nil {
			continue
		}
		if _, running := auto.Running(s.ID); running || full(s.ID, now) || w.Held != nil && w.Held(s) {
			continue
		}
		if _, err := os.Stat(eventFile(s.ID)); err != nil && !w.look(ctx, ss, s, when, now) {
			continue
		}
		w.recent[s.ID] = now
		out = append(out, s)
	}
	return out
}

// full reports a job that events started MaxPerHour times in the last hour.
func full(id string, now time.Time) bool {
	n := 0
	for _, r := range auto.Runs(id) {
		if !r.Manual && now.Sub(r.Start) < time.Hour {
			n++
		}
	}
	return n >= MaxPerHour
}

// look looks for s's event and keeps what it saw; an event is written for
// the run.
func (w *Watcher) look(ctx context.Context, ss []auto.Schedule, s auto.Schedule, when auto.When, now time.Time) bool {
	old, ok := load(s.ID)
	st := old
	if !ok || st.When != s.When {
		st, ok = state{When: s.When, Since: now, Seen: now}, false
	}
	var ev *Event
	var err error
	switch when.On {
	case auto.OnCommit:
		ev, err = commits(ctx, s.Project, &st)
	case auto.OnPR:
		ev, err = w.GitHub.pull(ctx, s.Project, &st, now)
	case auto.OnCI:
		ev, err = w.GitHub.ci(ctx, s.Project, &st, now)
	case auto.OnAgent:
		ev = w.agent(ctx, s.Project, &st, now)
	case auto.OnAfter:
		ev = after(ss, s, when.After, &st)
	}
	if err != nil {
		var p problem
		if !errors.As(err, &p) {
			return false
		}
		if ok { // only the problem is news
			st = old
		}
		st.Problem, ev = string(p), nil
	}
	if ev != nil {
		ev.On, ev.At, st.Started = when.On, now, now
		// The event first: lost between the two, it would be told twice
		// rather than never.
		if err := save(eventFile(s.ID), ev); err != nil {
			return false
		}
	}
	if !ok || !same(old, st) {
		if err := save(stateFile(s.ID), st); err != nil && ev != nil {
			_ = os.Remove(eventFile(s.ID)) // it would be told at every look
			return false
		}
	}
	return ev != nil
}

func same(a, b state) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// problem is a look that could not see (Problem…).
type problem string

func (p problem) Error() string { return string(p) }

// agent tells of the project's agents once all of them rest.
func (w *Watcher) agent(ctx context.Context, project string, st *state, now time.Time) *Event {
	w.mu.Lock()
	d, ok := w.finished[filepath.Clean(project)]
	w.mu.Unlock()
	if !ok || !d.at.After(st.Seen) || now.Sub(d.at) < AgentRest || now.Sub(st.Started) < AgentEvery {
		return nil
	}
	if w.Working != nil && w.Working(ctx, project) {
		return nil
	}
	st.Seen = d.at
	return &Event{Text: fmt.Sprintf("An agent (%s) that the user works with in this project finished its work at %s.", line(d.agent, 40), d.at.Format("15:04"))}
}

// after tells of the newest report of the job name in s's project.
func after(ss []auto.Schedule, s auto.Schedule, name string, st *state) *Event {
	st.Problem = ""
	first, ok := follows(ss, s, name)
	if !ok {
		st.Problem = ProblemNoJob
		return nil
	}
	for at, seen := first, map[string]bool{s.ID: true}; ; {
		if seen[at.ID] {
			st.Problem = ProblemCircle
			return nil
		}
		seen[at.ID] = true
		w := at.Parsed()
		if w.On != auto.OnAfter {
			break
		}
		next, ok := follows(ss, at, w.After)
		if !ok {
			break
		}
		at = next
	}
	for _, r := range auto.Runs(first.ID) { // newest first
		if !r.End.After(st.Seen) {
			return nil
		}
		if r.Status == auto.StatusOK {
			st.Seen = r.End
			return &Event{
				Text:    fmt.Sprintf("The job %q ended at %s with this report:\n\n%s", first.Name, r.End.Format("15:04"), quote(r.Report)),
				Outside: r.Outside,
			}
		}
	}
	return nil
}

// follows is the job name of s's project.
func follows(ss []auto.Schedule, s auto.Schedule, name string) (auto.Schedule, bool) {
	i := slices.IndexFunc(ss, func(o auto.Schedule) bool {
		return o.Project == s.Project && strings.EqualFold(o.Name, name)
	})
	if i < 0 {
		return auto.Schedule{}, false
	}
	return ss[i], true
}

// line is s on one line, without control characters, n runes at most.
func line(s string, n int) string {
	s = strings.Join(strings.Fields(text(s)), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// text is s without control characters but tabs and line breaks: it goes
// into a command line.
func text(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "?"))
}

// quote marks every line of what others wrote.
func quote(s string) string {
	return "> " + strings.ReplaceAll(strings.TrimRight(text(s), "\n"), "\n", "\n> ")
}
