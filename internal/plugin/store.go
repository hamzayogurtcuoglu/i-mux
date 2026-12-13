package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/update"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

// Installed is a plugin as plugins.json records it.
type Installed struct {
	ID string `json:"id"`
	// Source is where it was installed from: owner/repo, and the subfolder
	// of the manifest ("owner/repo/plugins/x"); "" for a linked one.
	Source string `json:"source,omitempty"`
	Ref    string `json:"ref,omitempty"`    // the ref asked for ("" the default branch)
	Commit string `json:"commit,omitempty"` // the commit installed
	// Linked is a folder used in place (`imux plugin link`), never updated.
	Linked   string `json:"linked,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	At       int64  `json:"at"` // when it was installed or linked (Unix)
}

// Problem is why an installed plugin does not run.
type Problem struct {
	Kind   string // ProblemManifest, ProblemFolder, ProblemPlatform, ProblemImux, ProblemRequires
	Detail string
}

// The kinds of Problem.
const (
	ProblemFolder   = "folder"   // its folder or manifest is gone
	ProblemManifest = "manifest" // its manifest has an error (Detail)
	ProblemPlatform = "platform" // not for this system (Detail)
	ProblemImux     = "imux"     // needs a newer i-mux (Detail: the version)
	ProblemRequires = "requires" // a program it needs is not on PATH (Detail)
)

// String says the problem in the user's language.
func (p Problem) String() string {
	text := map[string]string{
		ProblemFolder:   i18n.T("plugin.problem.folder", p.Detail),
		ProblemManifest: i18n.T("plugin.problem.manifest", p.Detail),
		ProblemPlatform: i18n.T("plugin.problem.platform", p.Detail),
		ProblemImux:     i18n.T("plugin.problem.imux", p.Detail),
		ProblemRequires: i18n.T("plugin.problem.requires", p.Detail),
	}[p.Kind]
	if text == "" {
		return p.Kind + ": " + p.Detail
	}
	return text
}

// Plugin is an installed plugin, read: its record, its folder, its
// manifest (nil when it cannot be read) and why it does not run.
type Plugin struct {
	Installed
	Dir      string
	Manifest *Manifest
	Warnings []string
	Problem  *Problem
}

// Runs reports whether p is enabled and runs here.
func (p Plugin) Runs() bool { return !p.Disabled && p.Problem == nil }

// Store is the installed plugins under an i-mux home.
type Store struct {
	Home     string                       // i-mux's home (paths.Home)
	Version  string                       // the running i-mux, for min_imux
	System   string                       // the running system (System)
	LookPath func(string) (string, error) // finds a required program
	Now      func() time.Time             // the clock
	readFile func(string) ([]byte, error) // reads a manifest (tests)
}

// Default is the store of this i-mux.
func Default() *Store {
	ver, _, _ := version.Info()
	return &Store{Home: paths.Home(), Version: ver, System: System(), LookPath: exec.LookPath, Now: time.Now}
}

// Dir is where plugin id is installed.
func (s *Store) Dir(id string) string { return filepath.Join(s.Home, "plugins", id) }

// DataDir is plugin id's own folder: kept on update, removed with it.
func (s *Store) DataDir(id string) string { return filepath.Join(s.Home, "plugin-data", id) }

// listFile is plugins.json.
func (s *Store) listFile() string { return filepath.Join(s.Home, "plugins.json") }

type listDoc struct {
	Plugins []Installed `json:"plugins"`
}

// records reads plugins.json (none when it is missing).
func (s *Store) records() ([]Installed, error) {
	b, err := os.ReadFile(s.listFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d listDoc
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", s.listFile(), err)
	}
	return d.Plugins, nil
}

// save writes plugins.json whole, sorted by id.
func (s *Store) save(recs []Installed) error {
	slices.SortFunc(recs, func(a, b Installed) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		}
		return 0
	})
	b, err := json.MarshalIndent(listDoc{Plugins: recs}, "", "  ")
	if err != nil {
		return err
	}
	return paths.WriteFile(s.listFile(), append(b, '\n'))
}

// List reads every installed plugin, sorted by id.
func (s *Store) List() ([]Plugin, error) {
	recs, err := s.records()
	if err != nil {
		return nil, err
	}
	out := make([]Plugin, 0, len(recs))
	for _, r := range recs {
		out = append(out, s.read(r))
	}
	return out, nil
}

// Get reads installed plugin id.
func (s *Store) Get(id string) (Plugin, bool, error) {
	recs, err := s.records()
	if err != nil {
		return Plugin{}, false, err
	}
	for _, r := range recs {
		if r.ID == id {
			return s.read(r), true, nil
		}
	}
	return Plugin{}, false, nil
}

// folder is where r's manifest is.
func (s *Store) folder(r Installed) string {
	if r.Linked != "" {
		return r.Linked
	}
	return s.Dir(r.ID)
}

// read loads r's manifest and checks it runs here.
func (s *Store) read(r Installed) Plugin {
	p := Plugin{Installed: r, Dir: s.folder(r)}
	m, warnings, err := s.load(p.Dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		p.Problem = &Problem{Kind: ProblemFolder, Detail: p.Dir}
		return p
	case err != nil:
		p.Problem = &Problem{Kind: ProblemManifest, Detail: err.Error()}
		return p
	}
	p.Manifest, p.Warnings = m, warnings
	p.Problem = s.Check(m)
	return p
}

// load reads the manifest in dir.
func (s *Store) load(dir string) (*Manifest, []string, error) {
	read := s.readFile
	if read == nil {
		read = os.ReadFile
	}
	b, err := read(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil, nil, err
	}
	return Parse(b)
}

// Check is why m does not run here, nil when it does: another system, a
// newer i-mux, a program missing from PATH.
func (s *Store) Check(m *Manifest) *Problem {
	if !m.RunsOn(s.System) {
		return &Problem{Kind: ProblemPlatform, Detail: s.System}
	}
	if m.MinImux != "" && update.Newer(m.MinImux, s.Version) {
		return &Problem{Kind: ProblemImux, Detail: m.MinImux}
	}
	look := s.LookPath
	if look == nil {
		look = exec.LookPath
	}
	for _, prog := range m.RequiresFor(s.System) {
		if _, err := look(prog); err != nil {
			return &Problem{Kind: ProblemRequires, Detail: prog}
		}
	}
	return nil
}

// put records r, replacing the record of its id.
func (s *Store) put(r Installed) error {
	recs, err := s.records()
	if err != nil {
		return err
	}
	recs = slices.DeleteFunc(recs, func(x Installed) bool { return x.ID == r.ID })
	return s.save(append(recs, r))
}

// Link uses the plugin in dir in place: its author's working copy. A
// plugin of the same id installed from elsewhere is refused.
func (s *Store) Link(dir string) (Plugin, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Plugin{}, err
	}
	m, _, err := s.load(abs)
	if err != nil {
		return Plugin{}, err
	}
	if old, ok, err := s.Get(m.ID); err != nil {
		return Plugin{}, err
	} else if ok && old.Linked != abs {
		return Plugin{}, fmt.Errorf("a plugin %q is installed already (from %s): remove it first", m.ID, old.From())
	}
	r := Installed{ID: m.ID, Linked: abs, At: s.now().Unix()}
	if err := s.put(r); err != nil {
		return Plugin{}, err
	}
	return s.read(r), nil
}

// From says where r came from: its source, or the folder linked.
func (r Installed) From() string {
	if r.Linked != "" {
		return r.Linked
	}
	return r.Source
}

// Remove takes plugin id away: its folder (not a linked one's), its own
// files and its record.
func (s *Store) Remove(id string) error {
	recs, err := s.records()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(recs, func(r Installed) bool { return r.ID == id })
	if i < 0 {
		return fmt.Errorf("no plugin %q is installed", id)
	}
	if recs[i].Linked == "" {
		if err := os.RemoveAll(s.Dir(id)); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(s.DataDir(id)); err != nil {
		return err
	}
	return s.save(slices.Delete(recs, i, i+1))
}

// SetEnabled turns plugin id on or off.
func (s *Store) SetEnabled(id string, on bool) error {
	recs, err := s.records()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(recs, func(r Installed) bool { return r.ID == id })
	if i < 0 {
		return fmt.Errorf("no plugin %q is installed", id)
	}
	recs[i].Disabled = !on
	return s.save(recs)
}

func (s *Store) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}
