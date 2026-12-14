package workspace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/quickpick"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// PluginStore is the installed plugins (D190); tests replace it.
var PluginStore = plugin.Default

// pluginCommands are the commands of the plugins that run here (none when
// plugins.json cannot be read: the menus go on without them).
func pluginCommands() []plugin.Entry {
	es, err := PluginStore().Commands()
	if err != nil {
		return nil
	}
	// A command in here runs from a terminal only (D200).
	return slices.DeleteFunc(es, func(e plugin.Entry) bool { return e.Command.Where() == plugin.InHere })
}

// PluginKeys are the plugins' commands with a key, for the engine's config.
func PluginKeys(es []plugin.Entry) []engine.PluginKey {
	var ks []engine.PluginKey
	for _, e := range es {
		if e.Command.Key != "" {
			ks = append(ks, engine.PluginKey{Key: e.Command.Key, Plugin: e.Plugin.ID, Command: e.Command.ID})
		}
	}
	return ks
}

// pluginBound is the key each plugin command is bound to ("plugin/command"
// → key), the ones whose key is taken left out.
func (w *WS) pluginBound(es []plugin.Entry) map[string]string {
	in := &engine.ConfInput{Cfg: w.Cfg, PluginKeys: PluginKeys(es)}
	out := map[string]string{}
	for _, k := range engine.PluginBinds(in) {
		out[k.Plugin+"/"+k.Command] = k.Key
	}
	return out
}

// pluginsItem is the menus' Plugins… item: none without a command to run.
func (w *WS) pluginsItem(p *Pane, client string) (MenuItem, bool) {
	if len(pluginCommands()) == 0 {
		return MenuItem{}, false
	}
	return MenuItem{Name: i18n.T("menu.plugins"), Key: "i", Cmd: w.ui(append([]string{"__menu", "--plugins"}, uiTarget(p.ID, client)...)...)}, true
}

// PluginRunArgv is imux's arguments that run a plugin's command for pane
// on client.
func PluginRunArgv(id, cmd, pane, client string) []string {
	a := []string{"plugin", "run", id, cmd, "--pane", pane}
	if client != "" {
		a = append(a, "--client", client)
	}
	return a
}

// PluginsPick is the Plugins… Quick Pick: the plugins' commands grouped by
// plugin, each with its key, run for pane p on client once chosen.
func (w *WS) PluginsPick(p *Pane, client string) *quickpick.Pick {
	es := pluginCommands()
	bound := w.pluginBound(es)
	pick := &quickpick.Pick{
		Title:       i18n.T("plugins.title"),
		Placeholder: i18n.T("plugins.placeholder"),
		Empty:       i18n.T("plugins.empty"),
		Client:      client,
		Pane:        p.ID,
	}
	for _, e := range es {
		desc := ""
		if k := bound[e.Plugin.ID+"/"+e.Command.ID]; k != "" {
			desc = prefixed(k)
		}
		pick.Items = append(pick.Items, quickpick.Item{
			Label: e.Command.Title, Description: desc, Group: e.Plugin.Manifest.Name,
			Argv: PluginRunArgv(e.Plugin.ID, e.Command.ID, p.ID, client),
		})
	}
	return pick
}

// pluginKeyItems are the help's Plugins group: each command bound to a key.
func (w *WS) pluginKeyItems(p *Pane, client string) []quickpick.Item {
	es := pluginCommands()
	bound := w.pluginBound(es)
	var items []quickpick.Item
	for _, e := range es {
		k := bound[e.Plugin.ID+"/"+e.Command.ID]
		if k == "" {
			continue
		}
		items = append(items, quickpick.Item{
			Label: e.Plugin.Manifest.Name + ": " + e.Command.Title, Description: prefixed(k),
			Group: i18n.T("help.group_plugins"), Argv: PluginRunArgv(e.Plugin.ID, e.Command.ID, p.ID, client),
		})
	}
	return items
}

// ShowPlugins opens the Plugins… Quick Pick on client.
func (w *WS) ShowPlugins(ctx context.Context, p *Pane, client string) error {
	pick := w.PluginsPick(p, client)
	if len(pick.Items) == 0 {
		w.Message(ctx, client, p.ID, i18n.T("plugins.none"))
		return nil
	}
	cw, ch := w.clientSize(ctx, client)
	return quickpick.Show(ctx, w.T, w.Self, pick, cw, ch)
}

// clientSize is client's width and height (0, 0 when unknown).
func (w *WS) clientSize(ctx context.Context, client string) (cw, ch int) {
	if client == "" {
		return 0, 0
	}
	if out, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-c", client, "#{client_width}\t#{client_height}"}); err == nil {
		_, _ = fmt.Sscanf(strings.TrimSpace(out), "%d\t%d", &cw, &ch)
	}
	return cw, ch
}

// PluginPopup is the share of the window a plugin's popup takes (D190).
const PluginPopup = "80%"

// OpenPlugin opens prog (imux __plugin-exec …, a plugin's command) where
// the command runs (D190): plugin.InPopup on client over pane, closed when
// it ends well; plugin.InPane beside pane; plugin.InTab after pane's tab,
// named title, with a sidebar. Every one starts in cwd.
func (w *WS) OpenPlugin(ctx context.Context, where, pane, client, cwd, title string, prog []string) error {
	switch where {
	case plugin.InPopup:
		// A status-line message would freeze the popup's drawing (popmenu.Popup).
		clear := engine.Cmd{"display-message", "-d", "1"}
		pop := engine.Cmd{"display-popup"}
		if client != "" {
			clear = append(clear, "-c", client)
			pop = append(pop, "-c", client)
		}
		pop = append(pop, "-t", pane, "-EE", "-w", PluginPopup, "-h", PluginPopup, "-d", cwd, "-T", engine.EscapeFormat(" "+title+" "))
		return w.T.SpawnEnv([]string{engine.EnvPane + "=" + pane}, append(clear, ""), append(pop, engine.Program(prog...)...))
	case plugin.InPane:
		if _, err := w.T.Run(ctx, append(splitCmd(pane, cwd, true, false), engine.Program(prog...)...)); err != nil {
			return err
		}
		w.RefreshSidebars(ctx)
		return nil
	case plugin.InTab:
		win, err := w.T.Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{window_id}"})
		if err != nil {
			return err
		}
		out, err := w.T.Run(ctx, append(newWindowCmd(strings.TrimSpace(win), cwd, false), engine.Program(prog...)...))
		if err != nil {
			return err
		}
		np, err := newPaneID(out)
		if err != nil {
			return err
		}
		_, _ = w.T.Run(ctx, engine.Cmd{"set-option", "-w", "-t", np, "@imux_tab", title})
		w.maybeSidebar(ctx, np)
		return nil
	}
	return fmt.Errorf("a plugin's command does not open %q", where)
}

// PluginRowMenu is an installed plugin's ⋯ in the Plugins view (D192):
// Details…, Disable or Enable, Update (one installed from GitHub: the
// dialog shows what the newer commit runs) and Remove…, which asks.
func (w *WS) PluginRowMenu(id, client string) *Menu {
	title := "📦 " + id
	p, ok, err := PluginStore().Get(id)
	if err == nil && ok && p.Manifest != nil {
		title = "📦 " + p.Manifest.Name + " " + p.Manifest.Version
	}
	dialog := func(args ...string) string {
		return w.popupCmd(sidebar.PluginDialogW, sidebar.PluginDialogH, append([]string{"plugin", "dialog"}, args...)...)
	}
	items := []MenuItem{{Name: i18n.T("plugins.details"), Key: "d", Cmd: dialog("--id", id)}}
	if ok {
		if p.Disabled {
			items = append(items, MenuItem{Name: i18n.T("plugins.enable"), Key: "e", Cmd: w.ui("plugin", "enable", id)})
		} else {
			items = append(items, MenuItem{Name: i18n.T("plugins.disable"), Key: "e", Cmd: w.ui("plugin", "disable", id)})
		}
		if p.Linked == "" {
			items = append(items, MenuItem{Name: i18n.T("plugins.update"), Key: "u", Cmd: dialog("--update", id)})
		}
	}
	items = append(items, Separator(),
		MenuItem{Name: i18n.T("plugins.remove"), Key: "x", Cmd: w.ui(append([]string{"plugin", "confirm-rm", id}, clientTarget(client)...)...)})
	return &Menu{Title: title, Items: items}
}

// PluginRemoveMenu asks before removing plugin id.
func (w *WS) PluginRemoveMenu(id, client string) *Menu {
	return &Menu{Title: i18n.T("plugins.remove_title", id), Items: []MenuItem{
		{Name: i18n.T("plugins.remove_yes"), Key: "y", Cmd: w.ui("plugin", "remove", id)},
		{Name: i18n.T("click.cancel"), Key: "n"},
	}}
}

// clientTarget is --client client, nothing without one.
func clientTarget(client string) []string {
	if client == "" {
		return nil
	}
	return []string{"--client", client}
}
