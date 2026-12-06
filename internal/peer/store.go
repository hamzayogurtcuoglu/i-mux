package peer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// Peer is a linked computer (D161): its name here, where its API is, and
// the pairing (device id and key) it gave this i-mux.
type Peer struct {
	Name     string    `json:"name"`
	Base     string    `json:"base"`
	ID       string    `json:"id"`
	Key      string    `json:"key"`
	Computer string    `json:"computer,omitempty"` // the name it gives itself
	Added    time.Time `json:"added"`
	// Off: disconnected here; the pairing is kept to connect again.
	Off bool `json:"off,omitempty"`
}

// Client is the peer's client.
func (p Peer) Client() (*Client, error) {
	k, err := phone.ParseKey(p.Key)
	if err != nil {
		return nil, err
	}
	return &Client{Base: p.Base, ID: p.ID, Key: k}, nil
}

// Errors of the store.
var (
	ErrNone   = errors.New("no linked computer with that name")
	ErrExists = errors.New("this computer is already linked")
)

// File is where the linked computers are kept (0600: it holds their keys).
func File() string { return filepath.Join(paths.Home(), "peers.json") }

// Load reads the linked computers, by name; none when there is no file.
func Load() ([]Peer, error) {
	b, err := os.ReadFile(File())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ps []Peer
	if err := json.Unmarshal(b, &ps); err != nil {
		return nil, fmt.Errorf("%s: %w", File(), err)
	}
	out := ps[:0]
	for _, p := range ps {
		if machine.CheckName(p.Name) == nil && p.ID != "" {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// locked runs fn holding peers.lock (D177): the changes of peers.json (a
// computer linked, connected, disconnected, removed) are made one at a
// time, by any i-mux process, so none undoes another.
func locked(fn func() error) error {
	if err := paths.EnsureDir(paths.Home()); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(paths.Home(), "peers.lock"), os.O_RDWR|os.O_CREATE, paths.FileMode)
	if err != nil {
		return err
	}
	defer f.Close() // closing lets go of the lock
	if _, err := sysx.Lock(f, true); err != nil {
		return err
	}
	return fn()
}

func save(ps []Peer) error {
	if err := paths.EnsureDir(paths.Home()); err != nil {
		return err
	}
	b, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return err
	}
	return paths.WriteFile(File(), append(b, '\n'))
}

// Get is the linked computer called name.
func Get(name string) (Peer, error) {
	ps, err := Load()
	if err != nil {
		return Peer{}, err
	}
	for _, p := range ps {
		if p.Name == name {
			return p, nil
		}
	}
	return Peer{}, ErrNone
}

// Add keeps p under a name free among the machines and linked computers
// (its own, else with -2, -3 …), and returns that name.
func Add(p Peer) (name string, err error) {
	err = locked(func() error {
		name, err = add(p)
		return err
	})
	return name, err
}

func add(p Peer) (string, error) {
	ps, err := Load()
	if err != nil {
		return "", err
	}
	taken := map[string]bool{}
	for _, x := range ps {
		taken[x.Name] = true
		if x.Base == p.Base && x.Computer == p.Computer && p.Computer != "" {
			return "", ErrExists
		}
	}
	if ms, err := machine.Load(); err == nil {
		for _, m := range ms {
			taken[m.Name] = true
		}
	}
	base := NameOf(p.Name)
	name := base
	for n := 2; taken[name]; n++ {
		suffix := "-" + strconv.Itoa(n)
		name = strings.TrimRight(base[:min(len(base), 32-len(suffix))], "-") + suffix
	}
	p.Name = name
	return name, save(append(ps, p))
}

// NameOf is a name i-mux can use for a computer called s (a machine's
// rules, D73): lowercase, every other run of characters a dash, at most 32
// ("Ahmet's PC" → "ahmet-s-pc").
func NameOf(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			continue
		}
		dash = true
	}
	n := b.String()
	if len(n) > 32 {
		n = strings.TrimRight(n[:32], "-")
	}
	if n == "" {
		n = "computer"
	}
	return n
}

// SetOff disconnects (true) or connects again (false) the computer name.
func SetOff(name string, off bool) error {
	return update(name, func(p *Peer) { p.Off = off })
}

func update(name string, f func(*Peer)) error {
	return locked(func() error { return updateLocked(name, f) })
}

func updateLocked(name string, f func(*Peer)) error {
	ps, err := Load()
	if err != nil {
		return err
	}
	for i := range ps {
		if ps[i].Name == name {
			f(&ps[i])
			return save(ps)
		}
	}
	return ErrNone
}

// Remove forgets the computer name: its pairing and its state.
func Remove(name string) error {
	return locked(func() error { return remove(name) })
}

func remove(name string) error {
	ps, err := Load()
	if err != nil {
		return err
	}
	out := ps[:0]
	found := false
	for _, p := range ps {
		if p.Name == name {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		return ErrNone
	}
	_ = os.Remove(StateFile(name))
	return save(out)
}

// Statuses of a linked computer, besides machine's ok, connecting and
// offline.
const (
	StatusRefused = "refused" // the pairing is gone there, or locked
	StatusOff     = "off"     // disconnected here
)

// State is what the watcher last heard from a linked computer: a machine's
// state (D73), so the sidebar draws it as one, and the pairing's limits.
type State struct {
	machine.State
	ReadOnly bool `json:"read_only,omitempty"`
	Guest    bool `json:"guest,omitempty"`
	// Term: it shows a project's whole window (D168).
	Term bool `json:"term,omitempty"`
	// Clis are its installed agent CLIs (D170), cleaned.
	Clis []phone.CLI `json:"clis,omitempty"`
}

// CleanClis are a computer's CLIs as it sent them, cleaned and bounded.
func CleanClis(cs []phone.CLI) []phone.CLI {
	var out []phone.CLI
	for _, c := range cs {
		if len(out) == 16 {
			break
		}
		id, name := machine.Clean(c.ID), machine.Clean(c.Name)
		if id == "" || strings.ContainsAny(id, " /\\") || id == "shell" {
			continue
		}
		out = append(out, phone.CLI{ID: id, Name: name})
	}
	return out
}

// StateFile is where a linked computer's State is kept.
func StateFile(name string) string { return filepath.Join(paths.Home(), "peers", name+".json") }

// ReadState reads a linked computer's State (connecting when none yet).
func ReadState(name string) State {
	b, err := os.ReadFile(StateFile(name))
	if err != nil {
		return State{State: machine.State{Status: machine.StatusConnecting}}
	}
	var s State
	if json.Unmarshal(b, &s) != nil {
		return State{State: machine.State{Status: machine.StatusConnecting}}
	}
	return s
}

// WriteState keeps a linked computer's State (0600).
func WriteState(name string, s State) error {
	if err := paths.EnsureDir(filepath.Dir(StateFile(name))); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return paths.WriteFile(StateFile(name), b)
}

// WriteStateOf keeps p's State as WriteState does, under peers.lock and
// only while p's pairing is still linked (D177): the watcher, hearing from a
// computer as it is removed, does not bring its state file back. ErrNone
// when it is gone.
func WriteStateOf(p Peer, s State) error {
	return locked(func() error {
		ps, err := Load()
		if err != nil {
			return err
		}
		for _, x := range ps {
			if x.Name == p.Name && x.ID == p.ID {
				return WriteState(p.Name, s)
			}
		}
		return ErrNone
	})
}

// Projects are a computer's projects as a machine's (D73), every text it
// sent cleaned and the counts bounded: it is untrusted.
func Projects(ps []phone.Project) []machine.Project {
	out := []machine.Project{}
	for _, p := range ps {
		if len(out) == machine.MaxProjects {
			break
		}
		if p.Mirror {
			continue // a here agent's folder there: another computer's project (D172)
		}
		mp := machine.Project{Session: machine.Clean(p.Session), Name: machine.Clean(p.Name), Branch: machine.Clean(p.Branch), Panes: []machine.Pane{}}
		if machine.ValidPane(p.Pane) {
			mp.NewIn = p.Pane
		}
		for _, a := range p.Agents {
			if len(mp.Panes) == machine.MaxPanes {
				break
			}
			if !machine.ValidPane(a.Pane) {
				continue
			}
			mp.Panes = append(mp.Panes, machine.Pane{ID: a.Pane, Agent: machine.Clean(a.CLI), Name: machine.Clean(a.Name), State: machine.Clean(a.State), Since: a.Since})
		}
		// Its terminals, when the pairing may see them (D160, D165).
		for _, sh := range p.Shells {
			if len(mp.Panes) == machine.MaxPanes {
				break
			}
			if !machine.ValidPane(sh.Pane) {
				continue
			}
			name := machine.Clean(sh.Name)
			if name == "" {
				name = machine.Clean(sh.Cmd)
			}
			mp.Panes = append(mp.Panes, machine.Pane{ID: sh.Pane, Name: name, State: "shell", Shell: true})
		}
		out = append(out, mp)
	}
	return out
}
