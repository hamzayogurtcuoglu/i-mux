package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugindialog"
)

const pluginUsage = "plugin [list [--json] | install <owner/repo[/folder]> [--ref R] [--yes] | update [id…] [--yes] | link <folder> | remove <id> | enable <id> | disable <id> | run <id> <command> [--pane P] [-- args…] | dialog [<source>] [--id ID | --update ID | --link] | menu <id>]"

func init() {
	register(&command{
		Name:    "plugin",
		Args:    "[list [--json] | install <owner/repo[/folder]> [--ref R] [--yes] | update [id…] [--yes] | link <folder> | remove <id> | enable <id> | disable <id> | run <id> <command> [--pane P] [-- args…] | dialog [<source>] [--id ID | --update ID | --link] | menu <id>]",
		Summary: "cmd.plugin",
		Run:     runPlugin,
	})
}

// pluginStore is the store `imux plugin` works on; a test replaces it.
var pluginStore = plugin.Default

// runPlugin manages the installed plugins (D190, D191).
func runPlugin(e *Env, args []string) error {
	fl := newFlags(e, "plugin")
	asJSON := fl.Bool("json", false, "list: as JSON")
	ref := fl.String("ref", "", "install: the branch, tag or commit (the default branch when absent)")
	yes := fl.Bool("yes", false, "install, update: without asking")
	paneF := fl.String("pane", "", "run: the pane it runs for")
	clientF := fl.String("client", "", "run, menu: the client its popup or menu shows on")
	idF := fl.String("id", "", "dialog: an installed plugin's details")
	updateF := fl.String("update", "", "dialog: an installed plugin's newer commit, with Update")
	linkF := fl.Bool("link", false, "dialog: a GitHub address asked first")
	pos, err := parseFlags(fl, args)
	if err != nil {
		return err
	}
	usage := &UsageError{Msg: i18n.T("cli.usage", pluginUsage)}
	if len(pos) == 0 {
		pos = []string{"list"}
	}
	s := pluginStore()
	one := func() (string, error) {
		if len(pos) != 2 {
			return "", usage
		}
		return pos[1], nil
	}
	switch pos[0] {
	case "list", "ls":
		ps, err := s.List()
		if err != nil {
			return err
		}
		if *asJSON {
			return pluginJSON(e, ps)
		}
		return pluginTable(e, ps)
	case "install":
		source, err := one()
		if err != nil {
			return err
		}
		return pluginInstall(e, s, source, *ref, *yes)
	case "update":
		return pluginUpdate(e, s, pos[1:], *yes)
	case "dialog":
		what, arg := "", ""
		n := 0
		if len(pos) == 2 {
			what, arg, n = plugindialog.ForSource, pos[1], n+1
		}
		if *idF != "" {
			what, arg, n = plugindialog.ForInstalled, *idF, n+1
		}
		if *updateF != "" {
			what, arg, n = plugindialog.ForUpdate, *updateF, n+1
		}
		if *linkF {
			what, n = plugindialog.ForLink, n+1
		}
		if n != 1 || len(pos) > 2 {
			return usage
		}
		return pluginDialog(e, s, what, arg)
	case "menu", "confirm-rm":
		id, err := one()
		if err != nil {
			return err
		}
		return pluginMenu(e, id, *clientF, pos[0] == "confirm-rm")
	case "run":
		if len(pos) < 3 {
			return usage
		}
		return pluginRunCommand(e, s, pos[1], pos[2], *paneF, *clientF, pos[3:])
	case "link":
		dir, err := one()
		if err != nil {
			return err
		}
		p, err := s.Link(dir)
		if err != nil {
			return err
		}
		pluginChanged(e)
		pluginWarnings(e, p)
		fmt.Fprintln(e.Stdout, i18n.T("plugin.linked", p.ID, pluginVersion(p), paths.Shorten(p.Dir)))
		if p.Problem != nil {
			fmt.Fprintln(e.Stdout, i18n.T("plugin.not_here", p.Problem))
		}
		return nil
	case "remove", "rm", "enable", "disable":
		id, err := one()
		if err != nil {
			return err
		}
		switch pos[0] {
		case "enable", "disable":
			err = s.SetEnabled(id, pos[0] == "enable")
		default:
			err = s.Remove(id)
		}
		if err != nil {
			return err
		}
		pluginChanged(e)
		return nil
	}
	return usage
}

// pluginChanged tells the running i-mux the plugins changed: their keys
// and menus follow (T166.3).
var pluginChanged = func(*Env) {}

// pluginVersion is p's version, "?" when its manifest is not read.
func pluginVersion(p plugin.Plugin) string {
	if p.Manifest == nil {
		return "?"
	}
	return p.Manifest.Version
}

// pluginState says whether p runs: on, off, or why it does not.
func pluginState(p plugin.Plugin) string {
	switch {
	case p.Disabled:
		return i18n.T("plugin.disabled")
	case p.Problem != nil:
		return "✕ " + p.Problem.String()
	}
	return "✓"
}

// pluginTable lists the plugins for a person.
func pluginTable(e *Env, ps []plugin.Plugin) error {
	if len(ps) == 0 {
		fmt.Fprintln(e.Stdout, i18n.T("plugin.none"))
		return nil
	}
	taken := pluginTaken(e, ps)
	tw := tabwriter.NewWriter(e.Stdout, 0, 4, 2, ' ', 0)
	for _, p := range ps {
		from := p.Source
		switch {
		case p.Linked != "":
			from = i18n.T("plugin.linked_from", paths.Shorten(p.Linked))
		case p.Commit != "":
			from += "@" + p.Commit[:min(7, len(p.Commit))]
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", p.ID, pluginVersion(p), from, pluginState(p))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, p := range ps {
		pluginKeyNotes(e, p, taken)
	}
	return nil
}

// pluginRow is a plugin as `imux plugin list --json` prints it.
type pluginRow struct {
	ID          string          `json:"id"`
	Name        string          `json:"name,omitempty"`
	Version     string          `json:"version,omitempty"`
	Description string          `json:"description,omitempty"`
	Source      string          `json:"source,omitempty"`
	Ref         string          `json:"ref,omitempty"`
	Commit      string          `json:"commit,omitempty"`
	Linked      string          `json:"linked,omitempty"`
	Dir         string          `json:"dir"`
	Enabled     bool            `json:"enabled"`
	Runs        bool            `json:"runs"`
	Problem     string          `json:"problem,omitempty"`
	Commands    []pluginCommand `json:"commands"`
	Events      []string        `json:"events"`
}

type pluginCommand struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Key   string `json:"key,omitempty"`
	// KeyTakenBy is who has Key instead (i-mux, engine or a plugin's id):
	// the command runs from the menu only.
	KeyTakenBy string `json:"key_taken_by,omitempty"`
	In         string `json:"in"`
}

// pluginJSON lists the plugins for a program.
func pluginJSON(e *Env, ps []plugin.Plugin) error {
	taken := pluginTaken(e, ps)
	rows := make([]pluginRow, 0, len(ps))
	for _, p := range ps {
		r := pluginRow{
			ID: p.ID, Source: p.Source, Ref: p.Ref, Commit: p.Commit, Linked: p.Linked, Dir: p.Dir,
			Enabled: !p.Disabled, Runs: p.Runs(), Commands: []pluginCommand{}, Events: []string{},
		}
		if p.Problem != nil {
			r.Problem = p.Problem.String()
		}
		if m := p.Manifest; m != nil {
			r.Name, r.Version, r.Description = m.Name, m.Version, m.Description
			for _, c := range m.Commands {
				r.Commands = append(r.Commands, pluginCommand{ID: c.ID, Title: c.Title, Key: c.Key, KeyTakenBy: taken[p.ID+"/"+c.ID], In: c.Where()})
			}
			for _, h := range m.On {
				r.Events = append(r.Events, h.Event)
			}
		}
		rows = append(rows, r)
	}
	enc := json.NewEncoder(e.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(rows)
}

// pluginWarnings prints a manifest's warnings.
func pluginWarnings(e *Env, p plugin.Plugin) {
	for _, w := range p.Warnings {
		fmt.Fprintln(e.Stderr, i18n.T("cli.warning", p.ID+": "+strings.TrimSpace(w)))
	}
}
