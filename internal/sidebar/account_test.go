package sidebar

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestAgentRowAccount (D217): a Claude row shows its account and use; a
// click on it opens the account menu, elsewhere the row's own action; a
// narrow row drops the use, then the account; no account, no change.
func TestAgentRowAccount(t *testing.T) {
	i18n.SetLocale("en")
	now := testutil.FrozenTime
	p := PaneRow{ID: "%3", Agent: session.Claude, State: StateIdle, Since: now.Add(-3 * 60e9), Account: "Work", AccountUse: "72%"}
	l := agentRow(p, 40, now, 0, "")
	text := Plain(l.Text)
	at := strings.Index(text, "👤 Work 72%")
	if at < 0 {
		t.Fatalf("row %q", text)
	}
	col := len([]rune(text[:at]))
	if a := l.ActionAt(col); a.Kind != ActAccountMenu || a.Pane != "%3" {
		t.Fatalf("a click on the account: %+v (row %q, col %d)", a, text, col)
	}
	if a := l.ActionAt(col + runes("👤 Work 72%")); a.Kind != ActFocus {
		t.Fatalf("a click past the account: %+v", a)
	}
	if a := l.ActionAt(2); a.Kind != ActFocus {
		t.Fatalf("a click on the name: %+v", a)
	}
	if got := Plain(agentRow(p, 28, now, 0, "").Text); strings.Contains(got, "72%") || !strings.Contains(got, "Work") {
		t.Fatalf("narrow row %q", got)
	}
	if l := agentRow(p, 16, now, 0, ""); strings.Contains(Plain(l.Text), "Work") || l.Hot.W != 0 {
		t.Fatalf("narrower row %q %+v", Plain(l.Text), l.Hot)
	}
	p.Account, p.AccountUse = "", ""
	if l := agentRow(p, 40, now, 0, ""); strings.Contains(Plain(l.Text), "👤") || l.Hot.W != 0 {
		t.Fatalf("a row without an account %q", Plain(l.Text))
	}
}
