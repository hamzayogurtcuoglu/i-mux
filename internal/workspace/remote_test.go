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
