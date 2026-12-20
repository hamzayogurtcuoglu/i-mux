package workspace

import (
	"context"
	"strconv"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/accounts"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textfmt"
)

// AccountName is env's account in `imux account use`: its environment, or
// "main" for Main (D217).
func AccountName(env string) string {
	if env == "" {
		return "main"
	}
	return env
}

// AccountMenu is the account menu of Claude pane p (D217): every Claude
// account, ● on the pane's, with how much of it is used and when it resets
// (or its limit), then Add account… and Rename…. Picking one is `imux
// account use`, which asks first while the agent works.
func (w *WS) AccountMenu(ctx context.Context, p *Pane, client string, now time.Time) *Menu {
	st := w.State()
	tgt := uiTarget(p.ID, client)
	m := &Menu{Title: i18n.T("account.title", session.ShortName(session.Claude))}
	for i, a := range accounts.Claude() {
		mark := "  "
		if a.Env == p.Env {
			mark = "● "
		}
		name := mark + a.Label
		if l := st.ActiveLimit(state.LimitKey(string(session.Claude), a.Env), now); l != nil && l.Blocking() {
			at := l.ResetAt
			if at.IsZero() {
				at = l.ExpiresAt
			}
			name += "  ⛔ " + i18n.T("account.limited", textfmt.Clock(now, at))
		} else if u := accounts.UseOf(a.Env, now); u.Known {
			name += "  " + strconv.Itoa(int(u.Percent+0.5)) + "%"
			if !u.ResetsAt.IsZero() {
				name += "  " + i18n.T("account.resets", textfmt.Clock(now, u.ResetsAt))
			}
		}
		it := MenuItem{Name: name}
		if i < 9 {
			it.Key = strconv.Itoa(i + 1)
		}
		if a.Env != p.Env {
			it.Cmd = w.ui(append([]string{"account", "use", AccountName(a.Env)}, tgt...)...)
		}
		m.Items = append(m.Items, it)
	}
	m.Items = append(m.Items, Separator(),
		MenuItem{Name: i18n.T("account.add"), Key: "a", Cmd: w.ui(append([]string{"account", "dialog"}, tgt...)...)},
		MenuItem{Name: i18n.T("account.rename", accounts.Label(p.Env)), Key: "r", Cmd: w.ui(append([]string{"account", "rename-dialog", AccountName(p.Env)}, tgt...)...)})
	return m
}
