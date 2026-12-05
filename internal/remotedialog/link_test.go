package remotedialog

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// TestLinkDialog (D161): Link with nothing asks for the link; a pasted link
// is linked in the background; what failed is said; what it linked is said
// and the dialog closes a while after; Esc closes.
func TestLinkDialog(t *testing.T) {
	i18n.SetLocale("en")
	now := clockNow
	var asked []string
	fail := true
	m := NewLink(func(link string) (string, error) {
		asked = append(asked, link)
		if fail {
			return "", errors.New("the other computer refused")
		}
		return "Linked: ahmet-pc (1 projects, 1 agents).", nil
	}, func() time.Time { return now })
	text := strings.Join(plain(m.Render(74, 30)), "\n")
	for _, want := range []string{"🔗 Link another computer", "Connect a device", "Someone else", "Copy link", "Link", "Cancel", "works once"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if op := m.Key("enter"); op != nil || !strings.Contains(strings.Join(plain(m.Render(74, 30)), "\n"), "Paste the link first") {
		t.Fatal("empty link")
	}
	m.Paste("  https://u.github.io/#c=r.example.com/AAAAAAAAAAAAAAAAAAAAAA&p=x.y \n")
	op := m.Key("enter")
	if op == nil || !strings.Contains(strings.Join(plain(m.Render(74, 30)), "\n"), "Linking") {
		t.Fatal("not linking")
	}
	op()(m)
	if asked[0] != "https://u.github.io/#c=r.example.com/AAAAAAAAAAAAAAAAAAAAAA&p=x.y" || !strings.Contains(strings.Join(plain(m.Render(74, 30)), "\n"), "✕ the other computer refused") {
		t.Fatalf("failed: %v\n%s", asked, strings.Join(plain(m.Render(74, 30)), "\n"))
	}
	fail = false
	m.Render(74, 30)
	op = m.Click(m.buttons[0].x+1, m.buttons[0].y+1) // Link
	op()(m)
	if !strings.Contains(strings.Join(plain(m.Render(74, 30)), "\n"), "✓ Linked: ahmet-pc") || m.Done() {
		t.Fatal("linked")
	}
	now = now.Add(3 * time.Second)
	m.Tick()
	if !m.Done() {
		t.Error("not closed after linking")
	}
	m2 := NewLink(nil, time.Now)
	m2.Key("esc")
	if !m2.Done() {
		t.Error("esc")
	}
	for i, l := range plain(m.Render(40, 30)) {
		if d := sidebar.DisplayWidth(l); d > 40 {
			t.Errorf("row %d is %d wide: %q", i, d, l)
		}
	}
}

func plain(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = sidebar.Plain(r)
	}
	return out
}
