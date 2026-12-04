package workspace

import (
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
