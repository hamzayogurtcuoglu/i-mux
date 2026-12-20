package workspace

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/usage"
)

// TestAccountMenu (D217): every Claude account, ● on the pane's (whose
// item does nothing), each with its use and reset; the others switch with
// `imux account use`; then Add account… and Rename…; the agent's menu has
// Account… once there are two.
func TestAccountMenu(t *testing.T) {
	w, _, h := testWS(t)
	i18n.SetLocale("en")
	now := testutil.FrozenTime
	p := &Pane{ID: "%4", Agent: session.Claude, CWD: h.Project, Env: "personal"}
	if m, err := w.AgentMenu(context.Background(), p, "/dev/pts/2"); err == nil && strings.Contains(menuText(m), "Account") {
		t.Fatal("Account… with one account")
	}
	writeEnv(t, "personal", "CLAUDE_CONFIG_DIR=/x\n")
	writeEnv(t, "proxy", "HTTPS_PROXY=http://proxy.invalid\n")
	_ = usage.Save(paths.ClaudeUsageOf("personal"), &usage.Snapshot{At: now, FiveHour: &usage.Window{UsedPercent: 15.4, ResetsAt: now.Add(2 * time.Hour)}})
	m := w.AccountMenu(context.Background(), p, "/dev/pts/2", now)
	if len(m.Items) != 5 {
		t.Fatalf("items %+v", m.Items)
	}
	main, pers := m.Items[0], m.Items[1]
	if main.Name != "  Main" || !strings.Contains(main.Cmd, "account use main --pane %4 --client /dev/pts/2") || main.Key != "1" {
		t.Fatalf("Main %+v", main)
	}
	if !strings.HasPrefix(pers.Name, "● Personal  15%  resets ") || pers.Cmd != "" {
		t.Fatalf("Personal %+v", pers)
	}
	if !strings.Contains(m.Items[3].Cmd, "account dialog --pane %4") || !strings.Contains(m.Items[4].Cmd, "account rename-dialog personal --pane %4") {
		t.Fatalf("add, rename %+v %+v", m.Items[3], m.Items[4])
	}
	if strings.Contains(menuText(m), "Proxy") {
		t.Fatal("an environment that is not an account is listed")
	}
	am, err := w.AgentMenu(context.Background(), p, "/dev/pts/2")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(menuText(am), "👤 Account…") {
		t.Fatalf("agent menu %s", menuText(am))
	}
}

func menuText(m *Menu) string {
	var b strings.Builder
	for _, it := range m.Items {
		b.WriteString(it.Name + "\n")
	}
	return b.String()
}
