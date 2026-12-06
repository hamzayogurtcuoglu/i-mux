package workspace

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestDeviceMenu (D155): a device's menu makes it read only (or lets it act
// again) and asks before removing it; a device that is gone says so.
func TestDeviceMenu(t *testing.T) {
	i18n.SetLocale("en")
	w, _, _ := testWS(t)
	st := &phone.Store{Dir: t.TempDir()}
	p, err := st.NewPairing(testutil.FrozenTime)
	if err != nil {
		t.Fatal(err)
	}
	d, err := st.Pair(p.Token, "iPhone", false, testutil.FrozenTime)
	if err != nil {
		t.Fatal(err)
	}
	m := w.DeviceMenu(st, d.ID, "%1", "c1")
	if m.Title != "📱 iPhone" || len(m.Items) != 3 ||
		!strings.Contains(m.Items[0].Cmd, "remote readonly "+d.ID+" on --pane %1 --client c1") ||
		!strings.Contains(m.Items[2].Cmd, "remote device-menu "+d.ID+" --confirm") {
		t.Fatalf("menu %+v", m)
	}
	if err := st.SetReadOnly(d.ID, true); err != nil {
		t.Fatal(err)
	}
	if m := w.DeviceMenu(st, d.ID, "", ""); !strings.Contains(m.Items[0].Cmd, "remote readonly "+d.ID+" off") {
		t.Errorf("read only: %+v", m.Items[0])
	}
	c := w.DeviceRemoveMenu(st, d.ID, "%1", "")
	if !strings.Contains(c.Title, "iPhone") || !strings.Contains(c.Items[0].Cmd, "remote forget "+d.ID) {
		t.Errorf("confirm %+v", c)
	}
	if m := w.DeviceMenu(st, "nope", "", ""); len(m.Items) != 1 || !m.Items[0].Disabled {
		t.Errorf("gone %+v", m)
	}
}

// TestComputerMenus (D161): + offers SSH and a link; a linked computer's
// menu disconnects or connects it and asks before removing it.
func TestComputerMenus(t *testing.T) {
	i18n.SetLocale("en")
	w, _, _ := testWS(t)
	m := w.AddComputerMenu("%1", "c1")
	if len(m.Items) != 2 || !strings.Contains(m.Items[0].Cmd, "machine add") || !strings.Contains(m.Items[1].Cmd, "peer add --popup --pane %1 --client c1") {
		t.Fatalf("add %+v", m)
	}
	pm := w.PeerMenu("ahmet-pc", "connected", false, "%1", "")
	if pm.Title != "🔗 ahmet-pc · connected" || !strings.Contains(pm.Items[0].Cmd, "peer disconnect ahmet-pc") || !strings.Contains(pm.Items[2].Cmd, "peer menu ahmet-pc --confirm") {
		t.Fatalf("menu %+v", pm)
	}
	if pm := w.PeerMenu("ahmet-pc", "disconnected", true, "", ""); !strings.Contains(pm.Items[0].Cmd, "peer connect ahmet-pc") {
		t.Errorf("off %+v", pm.Items[0])
	}
	if c := w.PeerRemoveMenu("ahmet-pc", "%1", ""); !strings.Contains(c.Items[0].Cmd, "peer rm ahmet-pc") {
		t.Errorf("confirm %+v", c)
	}
}

// TestPeerItemMenus (D165, D168): an agent or a terminal opens in a tab and
// is closed there (asked again) when the pairing may act; with the whole
// window offered, it opens its project with it selected, or its screen
// alone; a project opens whole and gets a new terminal; watching only,
// neither action.
func TestPeerItemMenus(t *testing.T) {
	i18n.SetLocale("en")
	w, _, _ := testWS(t)
	m := w.PeerItemMenu("box", "%1", "api · claude", false, true, "%2", "")
	if m.Title != "🔗 box · api · claude" || !strings.Contains(m.Items[0].Cmd, "peer open box %1") || !strings.Contains(m.Items[2].Cmd, "peer act box close %1 --confirm") {
		t.Fatalf("item %+v", m)
	}
	if m := w.PeerItemMenu("box", "%1", "x", false, false, "", ""); len(m.Items) != 3 || !m.Items[2].Disabled {
		t.Errorf("watching %+v", m)
	}
	m = w.PeerItemMenu("box", "%1", "api · claude", true, true, "", "")
	if m.Items[0].Name != "Open the project" || !strings.Contains(m.Items[0].Cmd, "peer open box %1") || strings.Contains(m.Items[0].Cmd, "--screen") ||
		!strings.Contains(m.Items[1].Cmd, "peer open box %1 --screen") || !strings.Contains(m.Items[3].Cmd, "peer act box close %1 --confirm") {
		t.Errorf("whole window %+v", m)
	}
	if m := w.PeerProjectMenu("box", "api-1", "api", "%9", false, true, "", ""); !strings.Contains(m.Items[0].Cmd, "peer agent-menu box api-1") || !strings.Contains(m.Items[1].Cmd, "peer act box new %9") {
		t.Errorf("project %+v", m)
	}
	if m := w.PeerProjectMenu("box", "api-1", "api", "%9", false, false, "", ""); !m.Items[0].Disabled {
		t.Errorf("project watching %+v", m)
	}
	if m := w.PeerProjectMenu("box", "api-1", "api", "%9", true, true, "", ""); !strings.Contains(m.Items[0].Cmd, "peer project box api-1") || !strings.Contains(m.Items[1].Cmd, "peer agent-menu box api-1") || !strings.Contains(m.Items[2].Cmd, "peer act box new %9") {
		t.Errorf("project whole %+v", m)
	}
	// New agent… (D170): there, its CLIs; here, this computer's installed ones.
	na := w.PeerNewAgentMenu("box", "api-1", "api", []phone.CLI{{ID: "codex", Name: "Codex"}}, "%2", "c1")
	there, here := "", ""
	for _, it := range na.Items {
		if strings.Contains(it.Cmd, "--there") {
			there += it.Cmd + "\n"
		}
		if strings.Contains(it.Cmd, "--here") {
			here += it.Cmd + "\n"
		}
	}
	if !strings.Contains(there, "peer agent box api-1 codex --there") || strings.Count(there, "\n") != 1 || !na.Items[0].Disabled {
		t.Errorf("there %+v", na)
	}
	if !strings.Contains(here, "peer agent box api-1 claude --here") {
		t.Errorf("here %+v", na)
	}
	if na := w.PeerNewAgentMenu("box", "api-1", "api", nil, "", ""); !na.Items[1].Disabled || na.Items[1].Cmd != "" {
		t.Errorf("no CLIs there %+v", na)
	}
	if c := w.PeerCloseMenu("box", "%1", "api · claude", "", ""); !strings.Contains(c.Items[0].Cmd, "peer act box close %1") || strings.Contains(c.Items[0].Cmd, "--confirm") {
		t.Errorf("close %+v", c)
	}
}
