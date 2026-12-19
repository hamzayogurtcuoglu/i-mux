// Package state reads and updates ~/.imux/state.json: detected limits, the
// agent binary cache and one-time notices.
//
// Writers serialize with flock(state.lock) and replace the file atomically
// (temp file, fsync, rename), so readers never see a partial file and
// concurrent writers never lose each other's updates. Unknown top-level
// fields survive a read-modify-write.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// SchemaVersion is the current state.json version.
const SchemaVersion = 1

// Limit is a detected usage limit of one agent.
type Limit struct {
	At        time.Time `json:"at"`
	Text      string    `json:"text"`
	ResetAt   time.Time `json:"reset_at,omitzero"`
	ExpiresAt time.Time `json:"expires_at"`
	Source    string    `json:"source"` // "screen" | "session"
	Pane      string    `json:"pane,omitempty"`
	Severity  string    `json:"severity"` // "limit" | "warn"
}

// Active reports whether the limit is still in effect at now.
func (l *Limit) Active(now time.Time) bool {
	return l != nil && now.Before(l.ExpiresAt)
}

// Bin caches where an agent binary lives and the PATH it needs.
type Bin struct {
	Path      string    `json:"path"`
	PathEnv   string    `json:"path_env"`
	Version   string    `json:"version,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
}

// State is the content of state.json.
type State struct {
	Version int               `json:"version"`
	Limits  map[string]*Limit `json:"limits,omitempty"`
	Bins    map[string]*Bin   `json:"bins,omitempty"`
	Notices map[string]bool   `json:"notices,omitempty"`
	// BusSends holds recent send timestamps (unix ms) per sender pane, for
	// the bus rate limit.
	BusSends map[string][]int64 `json:"bus_sends,omitempty"`
	// Recent holds the project folders started most recently, newest first.
	Recent []Recent `json:"recent,omitempty"`
	// Pinned holds the conversations pinned in History ("agent:id"), the
	// newest pin first.
	Pinned []string `json:"pinned,omitempty"`
	// Names holds the user's names of conversations ("agent:id" → name):
	// an agent's name in the sidebar is its conversation's in History.
	Names map[string]string `json:"names,omitempty"`
	// Forks holds where forked conversations came from ("agent:id" → the
	// "agent:id" it was forked from, D154): History marks them.
	Forks map[string]string `json:"forks,omitempty"`
	// Latest is the newest i-mux release the watcher saw ("0.27.0") and
	// LatestChecked when it asked (unix seconds).
	Latest        string `json:"latest,omitempty"`
	LatestChecked int64  `json:"latest_checked,omitempty"`
	// ProjectOrder is the projects' folders in the order the user dragged
	// them to in the sidebar (D205); projects it does not name follow.
	ProjectOrder []string `json:"project_order,omitempty"`

	extra map[string]json.RawMessage
}

// known lists the JSON keys of typed fields.
var known = []string{"version", "limits", "bins", "notices", "bus_sends", "recent", "pinned", "names", "forks", "latest", "latest_checked", "project_order"}

type plain State // no methods: avoids recursion

// UnmarshalJSON keeps unknown top-level fields.
func (s *State) UnmarshalJSON(b []byte) error {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return err
	}
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = State(p)
	for _, k := range known {
		delete(all, k)
	}
	if len(all) > 0 {
		s.extra = all
	}
	return nil
}

// MarshalJSON writes typed fields over the preserved unknown ones.
func (s State) MarshalJSON() ([]byte, error) {
	typed, err := json.Marshal(plain(s))
	if err != nil {
		return nil, err
	}
	if len(s.extra) == 0 {
		return typed, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(typed, &m); err != nil {
		return nil, err
	}
	for k, v := range s.extra {
		if _, ok := m[k]; !ok {
			m[k] = v
		}
	}
	return json.Marshal(m)
}

func newState() *State { return &State{Version: SchemaVersion} }

// Read returns the current state. A missing or unreadable file yields an
// empty state (rebuilt on the next update, which keeps an unreadable one as
// state.json.broken first, D177).
func Read() (*State, error) {
	b, err := os.ReadFile(paths.State())
	if errors.Is(err, os.ErrNotExist) {
		return newState(), nil
	}
	if err != nil {
		return nil, err
	}
	s := newState()
	if err := json.Unmarshal(b, s); err != nil {
		return newState(), nil
	}
	if s.Version == 0 {
		s.Version = SchemaVersion
	}
	return s, nil
}

// Update runs fn on the current state under an exclusive lock and writes the
// result atomically. If fn returns an error, nothing is written.
func Update(fn func(s *State) error) error {
	if err := paths.EnsureDir(paths.Home()); err != nil {
		return err
	}
	lf, err := os.OpenFile(paths.StateLock(), os.O_RDWR|os.O_CREATE, paths.FileMode)
	if err != nil {
		return err
	}
	defer lf.Close()
	if _, err := sysx.Lock(lf, true); err != nil {
		return err
	}
	defer sysx.Unlock(lf) //nolint:errcheck // released on close anyway

	keepBroken()
	s, err := Read()
	if err != nil {
		return err
	}
	if err := fn(s); err != nil {
		return err
	}
	s.Version = SchemaVersion
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return paths.WriteFile(paths.State(), append(b, '\n'))
}

// keepBroken copies a state.json that does not parse to state.json.broken
// before Update replaces it (D177): what it held (pins, names, recent
// folders) can still be read. Update holds the lock.
func keepBroken() {
	b, err := os.ReadFile(paths.State())
	if err != nil || len(b) == 0 || json.Unmarshal(b, newState()) == nil {
		return
	}
	_ = paths.WriteFile(paths.State()+".broken", b)
}

// Blocking reports whether the limit stops the agent (a "warn" record is
// only shown in the status bar).
func (l *Limit) Blocking() bool { return l != nil && l.Severity != "warn" }

// LimitKey is the key of an account's limit (D214): the agent alone for a
// pane without an environment, "claude@glm" for one with 🔑 glm. An
// environment's name never holds "@".
func LimitKey(agent, env string) string {
	if env == "" {
		return agent
	}
	return agent + "@" + env
}

// ActiveLimit returns the agent's blocking limit if it is still in effect.
func (s *State) ActiveLimit(agent string, now time.Time) *Limit {
	if s == nil {
		return nil
	}
	l := s.Limits[agent]
	if l.Active(now) && l.Blocking() {
		return l
	}
	return nil
}

// ActiveRecord returns the agent's limit or warning if still in effect.
func (s *State) ActiveRecord(agent string, now time.Time) *Limit {
	if s == nil {
		return nil
	}
	if l := s.Limits[agent]; l.Active(now) {
		return l
	}
	return nil
}

// DropExpired removes limits that are no longer in effect and reports whether
// anything changed.
func (s *State) DropExpired(now time.Time) bool {
	changed := false
	for k, l := range s.Limits {
		if !l.Active(now) {
			delete(s.Limits, k)
			changed = true
		}
	}
	return changed
}

// SetLimit records a limit for agent.
func (s *State) SetLimit(agent string, l *Limit) {
	if s.Limits == nil {
		s.Limits = map[string]*Limit{}
	}
	s.Limits[agent] = l
}

// SetBin records the binary cache entry for agent.
func (s *State) SetBin(agent string, b *Bin) {
	if s.Bins == nil {
		s.Bins = map[string]*Bin{}
	}
	s.Bins[agent] = b
}

// SetNotice marks a one-time notice as shown.
func (s *State) SetNotice(key string) {
	if s.Notices == nil {
		s.Notices = map[string]bool{}
	}
	s.Notices[key] = true
}

// IsPinned reports whether conversation key ("agent:id") is pinned.
func (s *State) IsPinned(key string) bool { return slices.Contains(s.Pinned, key) }

// Pin puts key first among the pinned conversations.
func (s *State) Pin(key string) {
	s.Unpin(key)
	s.Pinned = append([]string{key}, s.Pinned...)
}

// Unpin removes key from the pinned conversations.
func (s *State) Unpin(key string) {
	s.Pinned = slices.DeleteFunc(s.Pinned, func(k string) bool { return k == key })
	if len(s.Pinned) == 0 {
		s.Pinned = nil
	}
}

// MaxNames bounds the named conversations kept (the oldest names go).
const MaxNames = 500

// SetName names conversation key ("agent:id"); "" removes its name.
func (s *State) SetName(key, name string) {
	if name == "" {
		delete(s.Names, key)
		if len(s.Names) == 0 {
			s.Names = nil
		}
		return
	}
	if s.Names == nil {
		s.Names = map[string]string{}
	}
	if _, ok := s.Names[key]; !ok && len(s.Names) >= MaxNames {
		for k := range s.Names { // any one: names are rarely this many
			delete(s.Names, k)
			break
		}
	}
	s.Names[key] = name
}

// MaxForks bounds the forks' origins kept (any one goes past it).
const MaxForks = 500

// SetFork records that conversation key was forked from src ("" forgets it).
func (s *State) SetFork(key, src string) {
	if src == "" {
		delete(s.Forks, key)
		if len(s.Forks) == 0 {
			s.Forks = nil
		}
		return
	}
	if s.Forks == nil {
		s.Forks = map[string]string{}
	}
	if _, ok := s.Forks[key]; !ok && len(s.Forks) >= MaxForks {
		for k := range s.Forks {
			delete(s.Forks, k)
			break
		}
	}
	s.Forks[key] = src
}

// Recent is a project folder and when it was last started.
type Recent struct {
	Path string `json:"path"`
	At   int64  `json:"at"` // unix seconds
}

// MaxRecent bounds the recent folders kept.
const MaxRecent = 30

// AddRecent puts dir first in the recent folders.
func (s *State) AddRecent(dir string, at time.Time) {
	out := []Recent{{Path: dir, At: at.Unix()}}
	for _, r := range s.Recent {
		if r.Path != dir && len(out) < MaxRecent {
			out = append(out, r)
		}
	}
	s.Recent = out
}
