package workspace

import (
	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// DeviceMenu is a paired device's menu in the Remote view (D155): read
// only on or off, remove (asked again).
func (w *WS) DeviceMenu(st *phone.Store, id, pane, client string) *Menu {
	d := st.Device(id)
	if d == nil {
		return &Menu{Title: i18n.T("remote.title"), Items: []MenuItem{{Name: i18n.T("remote.device_gone"), Disabled: true}}}
	}
	tgt := uiTarget(pane, client)
	ro, label := "on", i18n.T("remote.make_read_only")
	if d.ReadOnly {
		ro, label = "off", i18n.T("remote.allow_control")
	}
	return &Menu{Title: sidebar.DeviceIcon(d.Name, sidebar.IconsEmoji) + " " + d.Name, Items: []MenuItem{
		{Name: label, Key: "r", Cmd: w.ui(append([]string{"remote", "readonly", d.ID, ro}, tgt...)...)},
		Separator(),
		{Name: i18n.T("remote.remove"), Key: "x", Cmd: w.ui(append([]string{"remote", "device-menu", d.ID, "--confirm"}, tgt...)...)},
	}}
}

// DeviceRemoveMenu asks before a device is removed: it can no longer reach
// this computer until it is paired again.
func (w *WS) DeviceRemoveMenu(st *phone.Store, id, pane, client string) *Menu {
	name := id
	if d := st.Device(id); d != nil {
		name = d.Name
	}
	return &Menu{Title: i18n.T("remote.remove_title", name), Items: []MenuItem{
		{Name: i18n.T("remote.remove_yes"), Key: "y", Cmd: w.ui(append([]string{"remote", "forget", id}, uiTarget(pane, client)...)...)},
		{Name: i18n.T("click.cancel"), Key: "n"},
	}}
}

// AddComputerMenu is OTHER COMPUTERS' +: a computer over SSH (D74), or
// another i-mux with its link (D161).
func (w *WS) AddComputerMenu(pane, client string) *Menu {
	tgt := uiTarget(pane, client)
	return &Menu{Title: i18n.T("peer.add_title"), Items: []MenuItem{
		{Name: "💻 " + i18n.T("peer.add_ssh"), Key: "s", Cmd: w.popupCmd("80%", "60%", "machine", "add")},
		{Name: "🔗 " + i18n.T("peer.add_link"), Key: "l", Cmd: w.popupCmd("74", "70%", append([]string{"peer", "add", "--popup"}, tgt...)...)},
	}}
}

// PeerMenu is a linked computer's menu (D161): connect or disconnect, and
// remove (asked again).
func (w *WS) PeerMenu(name, state string, off bool, pane, client string) *Menu {
	tgt := uiTarget(pane, client)
	toggle := MenuItem{Name: i18n.T("peer.do_disconnect"), Key: "d", Cmd: w.ui(append([]string{"peer", "disconnect", name}, tgt...)...)}
	if off {
		toggle = MenuItem{Name: i18n.T("peer.do_connect"), Key: "c", Cmd: w.ui(append([]string{"peer", "connect", name}, tgt...)...)}
	}
	return &Menu{Title: "🔗 " + name + " · " + state, Items: []MenuItem{
		toggle,
		Separator(),
		{Name: i18n.T("peer.do_remove"), Key: "x", Cmd: w.ui(append([]string{"peer", "menu", name, "--confirm"}, tgt...)...)},
	}}
}

// PeerRemoveMenu asks before a linked computer is forgotten: a new link is
// needed to link it again.
func (w *WS) PeerRemoveMenu(name, pane, client string) *Menu {
	return &Menu{Title: i18n.T("peer.remove_title", name), Items: []MenuItem{
		{Name: i18n.T("peer.remove_yes"), Key: "y", Cmd: w.ui(append([]string{"peer", "rm", name}, uiTarget(pane, client)...)...)},
		{Name: i18n.T("click.cancel"), Key: "n"},
	}}
}

// PeerItemMenu is a linked computer's agent's or terminal's menu (D165):
// open its project's whole window with it selected when the other computer
// offers it (D168), or its screen alone; close it there when the pairing
// may act (asked again).
func (w *WS) PeerItemMenu(name, item, label string, window, canAct bool, pane, client string) *Menu {
	tgt := uiTarget(pane, client)
	m := &Menu{Title: "🔗 " + name + " · " + label}
	if window {
		m.Items = append(m.Items,
			MenuItem{Name: i18n.T("peer.open_window"), Key: "o", Cmd: w.ui(append([]string{"peer", "open", name, item}, tgt...)...)},
			MenuItem{Name: i18n.T("peer.agent_only"), Key: "s", Cmd: w.ui(append([]string{"peer", "open", name, item, "--screen"}, tgt...)...)})
	} else {
		m.Items = append(m.Items, MenuItem{Name: i18n.T("peer.open_tab"), Key: "o", Cmd: w.ui(append([]string{"peer", "open", name, item}, tgt...)...)})
	}
	if canAct {
		m.Items = append(m.Items, Separator(),
			MenuItem{Name: i18n.T("peer.close_item"), Key: "x", Cmd: w.ui(append([]string{"peer", "act", name, "close", item, "--confirm"}, tgt...)...)})
	} else {
		m.Items = append(m.Items, Separator(), MenuItem{Name: i18n.T("peer.watch_only_note"), Disabled: true})
	}
	return m
}

// PeerProjectMenu is a linked computer's project's menu (D165): its whole
// window when the other computer offers it (D168); a new terminal there
// when the pairing may act.
func (w *WS) PeerProjectMenu(name, session, project, newIn string, window, canAct bool, pane, client string) *Menu {
	m := &Menu{Title: "🔗 " + name + " · " + project}
	if window {
		m.Items = append(m.Items, MenuItem{
			Name: i18n.T("peer.open_window"), Key: "o",
			Cmd: w.ui(append([]string{"peer", "project", name, session}, uiTarget(pane, client)...)...),
		})
	}
	if canAct && newIn != "" {
		m.Items = append(m.Items, MenuItem{
			Name: i18n.T("peer.new_agent"), Key: "a",
			Cmd: w.ui(append([]string{"peer", "agent-menu", name, session}, uiTarget(pane, client)...)...),
		}, MenuItem{
			Name: i18n.T("peer.new_terminal"), Key: "t",
			Cmd: w.ui(append([]string{"peer", "act", name, "new", newIn}, uiTarget(pane, client)...)...),
		})
	} else {
		m.Items = append(m.Items, MenuItem{Name: i18n.T("peer.watch_only_note"), Disabled: true})
	}
	return m
}

// PeerNewAgentMenu asks where a new agent for a linked computer's project
// runs (D170): there, one of its CLIs (there, its account), or here, one of
// this computer's CLIs working on its files with the remote tools.
func (w *WS) PeerNewAgentMenu(name, session, project string, there []phone.CLI, pane, client string) *Menu {
	tgt := uiTarget(pane, client)
	agentCmd := func(cli, where string) string {
		return w.ui(append([]string{"peer", "agent", name, session, cli, where}, tgt...)...)
	}
	m := &Menu{Title: i18n.T("peer.new_agent_title", project, name)}
	m.Items = append(m.Items, MenuItem{Name: i18n.T("peer.agent_there", name), Disabled: true})
	if len(there) == 0 {
		m.Items = append(m.Items, MenuItem{Name: "  " + i18n.T("peer.no_clis_there"), Disabled: true})
	}
	for i, c := range there {
		it := MenuItem{Name: "  " + c.Name, Cmd: agentCmd(c.ID, "--there")}
		if i < 9 {
			it.Key = string(rune('1' + i))
		}
		m.Items = append(m.Items, it)
	}
	m.Items = append(m.Items, Separator(), MenuItem{Name: i18n.T("peer.agent_here"), Disabled: true})
	for _, a := range agent.Ordered(w.Cfg) {
		it := MenuItem{Name: "  " + a.Short, Key: a.Key, Cmd: agentCmd(string(a.ID), "--here")}
		if !w.Installed(a.ID) {
			it.Name += " " + i18n.T("menu.not_installed")
			it.Disabled, it.Key, it.Cmd = true, "", ""
		}
		m.Items = append(m.Items, it)
	}
	return m
}

// PeerCloseMenu asks before an agent or a terminal is closed on the other
// computer.
func (w *WS) PeerCloseMenu(name, item, label, pane, client string) *Menu {
	return &Menu{Title: i18n.T("peer.close_title", label, name), Items: []MenuItem{
		{Name: i18n.T("peer.close_yes"), Key: "y", Cmd: w.ui(append([]string{"peer", "act", name, "close", item}, uiTarget(pane, client)...)...)},
		{Name: i18n.T("click.cancel"), Key: "n"},
	}}
}
