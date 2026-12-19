package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/envfile"
	"github.com/hamzayogurtcuoglu/i-mux/internal/handoff/clean"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/limits"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session/opencode"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/textfmt"
	"github.com/hamzayogurtcuoglu/i-mux/internal/usage"
)

// Report is the limits panel. Its JSON form (`imux limits --json`) is
// documented in docs/LIMITS.md; field names are stable.
type Report struct {
	GeneratedAt time.Time `json:"generated_at"`
	Agents      []Row     `json:"agents"`
}

// Row is one agent.
type Row struct {
	Agent     session.AgentID `json:"agent"`
	Name      string          `json:"name"`
	Installed bool            `json:"installed"`
	// Status is "limited", "warn" or "ok" (from limits detected on screen).
	Status string       `json:"status"`
	Limit  *state.Limit `json:"limit,omitempty"`
	Usage  *Usage       `json:"usage,omitempty"`
	// Env is the environment of another account of the agent (D214): its
	// panes with 🔑 env; "" for the agent's own row.
	Env string `json:"env,omitempty"`
	// Lines are the row's lines as the panel draws them (D214).
	Lines []Line `json:"lines,omitempty"`
}

// Usage is the agent's local usage. Window says what it covers: "5h"
// (Claude), "today" (Antigravity), "month" (Copilot), "latest" (Codex) or
// "opencode" (OpenCode: the last 5 hours' tokens, and its Go plan's windows
// when it has one, D80).
type Usage struct {
	Window          string                     `json:"window"`
	From            time.Time                  `json:"from,omitzero"`
	Replies         int                        `json:"replies,omitempty"`
	InputTokens     int64                      `json:"input_tokens,omitempty"`
	OutputTokens    int64                      `json:"output_tokens,omitempty"`
	CacheReadTokens int64                      `json:"cache_read_tokens,omitempty"`
	CacheWrite      int64                      `json:"cache_write_tokens,omitempty"`
	PremiumRequests float64                    `json:"premium_requests,omitempty"`
	AICredits       float64                    `json:"ai_credits,omitempty"`
	CopilotQuota    *CopilotQuota              `json:"copilot_quota,omitempty"`
	Sessions        int                        `json:"sessions,omitempty"`
	RateLimits      *session.RateLimitSnapshot `json:"rate_limits,omitempty"`
	OpenCodeGo      *opencode.GoUsage          `json:"opencode_go,omitempty"`
	// Claude (D139): a gateway's spend limit while it holds, when Claude
	// last reported its plan, and the user's own status line.
	Spend      *usage.Spend `json:"spend,omitempty"`
	ReportedAt time.Time    `json:"reported_at,omitzero"`
	StatusLine *usage.Line  `json:"status_line,omitempty"`
}

// Collect builds the report from state.json and the session stores.
func Collect(ctx context.Context, cfg *config.Config, st *state.State, installed func(session.AgentID) bool, now time.Time) *Report {
	f := sources.New(cfg)
	r := &Report{GeneratedAt: now}
	for _, a := range agent.Ordered(cfg) {
		row := Row{Agent: a.ID, Name: a.Name, Installed: installed(a.ID), Status: "ok"}
		if l := st.ActiveRecord(string(a.ID), now); l != nil {
			row.Limit = l
			row.Status = "limited"
			if !l.Blocking() {
				row.Status = "warn"
			}
		}
		switch a.ID {
		case session.Claude:
			w := limits.ClaudeUsage(f.Env, now, 5*time.Hour)
			row.Usage = &Usage{
				Window: "5h", From: w.From, Replies: w.Replies, InputTokens: w.Input, OutputTokens: w.Output,
				CacheReadTokens: w.CacheRead, CacheWrite: w.CacheWrite, Sessions: w.Files,
			}
			claudePlan(row.Usage, usage.Load(paths.ClaudeUsage()), now)
		case session.Antigravity:
			d := AntigravityToday(ctx, f, now)
			row.Usage = &Usage{
				Window: "today", From: d.Date, Replies: d.Requests, InputTokens: d.Input, OutputTokens: d.Output,
				CacheReadTokens: d.CacheRead, Sessions: d.Chats,
			}
		case session.Copilot:
			m := CopilotMonth(ctx, f, now)
			row.Usage = &Usage{
				Window: "month", From: m.Start, PremiumRequests: m.PremiumRequests, AICredits: m.AICredits, Sessions: m.Sessions,
				CopilotQuota: CopilotQuotaNow(ctx, f),
			}
			if q := row.Usage.CopilotQuota; q != nil && !q.ResetsAt.IsZero() && !now.Before(q.ResetsAt) {
				q.Expired = true
			}
		case session.Codex:
			row.Usage = &Usage{Window: "latest", RateLimits: CodexLimits(ctx, f)}
		case session.OpenCode:
			row.Usage = &Usage{Window: "opencode", From: now.Add(-5 * time.Hour)}
			if p, ok := f.Provider(session.OpenCode).(interface {
				Tokens(context.Context, time.Time) (int64, int64, int, error)
			}); ok {
				if in, out, n, err := p.Tokens(ctx, now.Add(-5*time.Hour)); err == nil {
					row.Usage.InputTokens, row.Usage.OutputTokens, row.Usage.Sessions = in, out, n
				}
			}
			if row.Installed {
				if p, ok := f.Provider(session.OpenCode).(interface {
					GoUsage(context.Context) (*opencode.GoUsage, error)
				}); ok {
					if g, err := p.GoUsage(ctx); err == nil && g != nil {
						row.Usage.OpenCodeGo = g
						goLimited(&row, g, now)
					}
				}
			}
		}
		planLimited(&row, now)
		r.Agents = append(r.Agents, row)
		// The agent's other accounts: its environments with a reading or a
		// limit (D214).
		for _, env := range accounts(a.ID, st) {
			ar := Row{Agent: a.ID, Name: a.Name + " 🔑 " + env, Env: env, Installed: row.Installed, Status: "ok"}
			if l := st.ActiveRecord(state.LimitKey(string(a.ID), env), now); l != nil {
				ar.Limit, ar.Status = l, "limited"
				if !l.Blocking() {
					ar.Status = "warn"
				}
			}
			if a.ID == session.Claude {
				ar.Usage = &Usage{Window: "plan"}
				claudePlan(ar.Usage, usage.Load(paths.ClaudeUsageOf(env)), now)
			}
			planLimited(&ar, now)
			r.Agents = append(r.Agents, ar)
		}
	}
	for i := range r.Agents {
		r.Agents[i].Lines = r.Agents[i].lines(now)
	}
	return r
}

// accounts are the environments of agent id's other accounts, sorted: those
// with a recorded limit and, for Claude, a reading of its own (D214).
func accounts(id session.AgentID, st *state.State) []string {
	seen := map[string]bool{}
	if st != nil {
		for k := range st.Limits {
			if a, env, ok := strings.Cut(k, "@"); ok && a == string(id) && envfile.ValidName(env) {
				seen[env] = true
			}
		}
	}
	if id == session.Claude {
		if ents, err := os.ReadDir(filepath.Dir(paths.ClaudeUsage())); err == nil {
			for _, e := range ents {
				name, ok := strings.CutSuffix(e.Name(), ".json")
				if env, ok2 := strings.CutPrefix(name, "claude@"); ok && ok2 && envfile.ValidName(env) {
					seen[env] = true
				}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for env := range seen {
		out = append(out, env)
	}
	sort.Strings(out)
	return out
}

// planLimited marks the row limited while a plan window it reports holds at
// 100 % or more (D214: a spend limit may go above 100), until the last such
// window resets, as goLimited does for OpenCode Go; a limit seen on screen
// stays as it is.
func planLimited(row *Row, now time.Time) {
	if row.Limit != nil && row.Limit.Blocking() || row.Usage == nil {
		return
	}
	var until time.Time
	full := false
	check := func(pct float64, resets time.Time) {
		if pct >= 100 && (resets.IsZero() || resets.After(now)) {
			full = true
			if resets.After(until) {
				until = resets
			}
		}
	}
	if rl := row.Usage.RateLimits; rl != nil && row.Agent == session.Claude {
		check(rl.PrimaryUsedPercent, rl.PrimaryResetsAt)
		check(rl.SecondaryUsedPercent, rl.SecondaryResetsAt)
	}
	if sp := row.Usage.Spend; sp != nil {
		check(sp.UsedPercent, sp.ResetsAt)
	}
	if !full {
		return
	}
	row.Status = "limited"
	row.Limit = &state.Limit{At: now, ResetAt: until, ExpiresAt: until, Source: "usage", Severity: "limit"}
}

// goLimited marks OpenCode limited while a Go window it stops at is in
// effect, until the last such window resets (D80); a limit seen on screen
// stays as it is.
func goLimited(row *Row, g *opencode.GoUsage, now time.Time) {
	if row.Limit != nil {
		return
	}
	var until time.Time
	limited := false
	for _, w := range g.Windows() {
		if w.Limited && (w.ResetsAt.IsZero() || w.ResetsAt.After(now)) {
			limited = true
			if w.ResetsAt.After(until) {
				until = w.ResetsAt
			}
		}
	}
	if !limited {
		return
	}
	row.Status = "limited"
	row.Limit = &state.Limit{At: now, ResetAt: until, ExpiresAt: until, Source: "opencode", Severity: "limit"}
}

// JSON writes the report as indented JSON.
func (r *Report) JSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// claudePlan fills what Claude's status line last reported (D25, D139):
// only the windows that still hold, when Claude last reported, and the
// user's own status line.
func claudePlan(u *Usage, snap *usage.Snapshot, now time.Time) {
	if snap == nil {
		return
	}
	u.ReportedAt = snap.At
	u.StatusLine = snap.Line
	live := snap.Live(now)
	if live == nil {
		return
	}
	u.Spend = live.Spend
	if live.FiveHour == nil && live.Weekly == nil {
		return
	}
	rl := &session.RateLimitSnapshot{At: live.At}
	if w := live.FiveHour; w != nil {
		rl.PrimaryUsedPercent, rl.PrimaryWindowMinutes, rl.PrimaryResetsAt = w.UsedPercent, 300, w.ResetsAt
	}
	if w := live.Weekly; w != nil {
		rl.SecondaryUsedPercent, rl.SecondaryWindowMins, rl.SecondaryResetsAt = w.UsedPercent, 10080, w.ResetsAt
	}
	u.RateLimits = rl
}

// Line is one line of an agent's block (D214): a bar (a window's label,
// its percentage, which may go above 100, and its reset) or a text. The
// panel is drawn from them, and the phone draws the same lines.
type Line struct {
	Kind     string    `json:"kind"` // "bar" or "text"
	Label    string    `json:"label,omitempty"`
	Percent  float64   `json:"percent,omitempty"`
	ResetsAt time.Time `json:"resets_at,omitzero"`
	Text     string    `json:"text,omitempty"`
}

func bar(label string, pct float64, resets time.Time) Line {
	return Line{Kind: "bar", Label: label, Percent: pct, ResetsAt: resets}
}

func text(s string) Line { return Line{Kind: "text", Text: s} }

// Lines are row's lines as the panel draws them under its name.
func (row Row) lines(now time.Time) []Line {
	if !row.Installed {
		return nil
	}
	u := row.Usage
	if u == nil {
		u = &Usage{}
	}
	var out []Line
	quota := false // Copilot's quota is drawn: its month line would only repeat it
	switch {
	case row.Agent == session.Claude:
		out = claudeLines(out, u, now)
	case row.Agent == session.Copilot:
		out, quota = copilotLines(out, u.CopilotQuota, now)
	case u.OpenCodeGo != nil:
		for _, gw := range []struct {
			name string
			w    *opencode.GoWindow
		}{
			{i18n.T("limits.win_5h"), u.OpenCodeGo.FiveHour},
			{i18n.T("limits.win_week"), u.OpenCodeGo.Weekly},
			{i18n.T("limits.win_month"), u.OpenCodeGo.Monthly},
		} {
			if gw.w == nil {
				continue
			}
			pct := gw.w.UsedPercent
			if gw.w.Limited {
				pct = max(pct, 100)
			}
			out = append(out, bar(gw.name, pct, gw.w.ResetsAt))
		}
	case u.RateLimits != nil:
		out = rateLines(out, u.RateLimits)
	case row.Agent == session.Codex:
		out = append(out, text(i18n.T("limits.pct_later_codex")))
	case row.Agent == session.OpenCode:
		out = append(out, text(i18n.T("limits.opencode")))
	default:
		out = append(out, text(i18n.T("limits.no_pct", agent.MustGet(row.Agent).Short)))
	}
	if t := usageText(row, now); t != "" && !quota {
		out = append(out, text(t))
	}
	if row.Limit != nil && row.Limit.Text != "" {
		out = append(out, text(i18n.T("limits.seen", clean.OneLine(row.Limit.Text, 70), textfmt.Ago(now, row.Limit.At))))
	}
	return out
}

// title is the row's name in the panel: the agent's, and its environment's
// for another account (D214).
func (row Row) title() string {
	name := agent.MustGet(row.Agent).Short
	if row.Env != "" {
		name += " 🔑 " + row.Env
	}
	return name
}

// Table writes the human-readable panel: a block per agent with a bar per
// usage window (§9.3 "Sidebar v5", limits panel).
func (r *Report) Table(w io.Writer) error {
	now := r.GeneratedAt
	var b strings.Builder
	for i, row := range r.Agents {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, " %s%-12s%s %s\n", bold, row.title(), reset, statusText(row, now))
		lines := row.Lines
		if lines == nil {
			lines = row.lines(now)
		}
		for _, l := range lines {
			if l.Kind == "bar" {
				b.WriteString(windowLine(l.Label, l.Percent, l.ResetsAt, now))
			} else {
				fmt.Fprintf(&b, "   %s%s%s\n", dim, l.Text, reset)
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// rateLines are a rate-limit snapshot's windows.
func rateLines(out []Line, rl *session.RateLimitSnapshot) []Line {
	if rl.PrimaryWindowMinutes > 0 || rl.PrimaryUsedPercent > 0 {
		out = append(out, bar(windowName(rl.PrimaryWindowMinutes, "5h"), rl.PrimaryUsedPercent, rl.PrimaryResetsAt))
	}
	if rl.SecondaryWindowMins > 0 || rl.SecondaryUsedPercent > 0 {
		out = append(out, bar(windowName(rl.SecondaryWindowMins, "week"), rl.SecondaryUsedPercent, rl.SecondaryResetsAt))
	}
	return out
}

// claudeLines are Claude's windows that still hold; without one, the
// user's own status line and when Claude last reported (D139).
func claudeLines(out []Line, u *Usage, now time.Time) []Line {
	if u.RateLimits != nil {
		out = rateLines(out, u.RateLimits)
	}
	if s := u.Spend; s != nil {
		out = append(out, bar(i18n.T("limits.win_spend"), s.UsedPercent, s.ResetsAt))
		if s.LimitUSD > 0 {
			out = append(out, text(strings.TrimSpace(i18n.T("limits.spend", money(s.UsedUSD), money(s.LimitUSD), periodText(s.Period)))))
		}
	}
	if u.RateLimits != nil || u.Spend != nil {
		return out
	}
	if l := u.StatusLine; l != nil {
		out = append(out, text(i18n.T("limits.status_line", clean.OneLine(l.Text, 100), textfmt.Ago(now, l.At))))
	}
	switch {
	case !u.ReportedAt.IsZero():
		out = append(out, text(i18n.T("limits.claude_since", textfmt.Clock(now, u.ReportedAt))))
	case u.StatusLine == nil:
		out = append(out, text(i18n.T("limits.pct_later_claude")))
	}
	return out
}

// copilotLines are Copilot's plan quota while its period holds, or when
// Copilot last wrote it (D139); quota reports whether the quota is drawn.
func copilotLines(out []Line, cq *CopilotQuota, now time.Time) (lines []Line, quota bool) {
	switch {
	case cq != nil && !cq.Expired && cq.Unlimited:
		return append(out, text(i18n.T("limits.copilot_unlimited"))), true
	case cq != nil && !cq.Expired:
		out = append(out, bar(i18n.T("limits.win_month"), cq.UsedPercent, cq.ResetsAt))
		line := i18n.T("limits.copilot_used", trimFloat(cq.Used), trimFloat(cq.Entitlement))
		if !cq.At.IsZero() {
			line += " · " + i18n.T("limits.as_of", textfmt.Ago(now, cq.At))
		}
		return append(out, text(line)), true
	case cq != nil && !cq.Unlimited:
		out = append(out, text(i18n.T("limits.copilot_old", textfmt.Clock(now, cq.At), trimFloat(cq.UsedPercent), textfmt.Clock(now, cq.ResetsAt))))
	}
	return append(out, text(i18n.T("limits.copilot_usage"))), false
}

// money renders dollars: 2000 as "2,000", 181.6177 as "181.62".
func money(f float64) string {
	whole, frac, _ := strings.Cut(strings.TrimSuffix(strconv.FormatFloat(f, 'f', 2, 64), ".00"), ".")
	var s strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 && c != '-' && whole[i-1] != '-' {
			s.WriteByte(',')
		}
		s.WriteRune(c)
	}
	if frac != "" {
		return s.String() + "." + frac
	}
	return s.String()
}

// periodText names a spend limit's period: "this week".
func periodText(p string) string {
	switch p {
	case "daily":
		return i18n.T("limits.period_daily")
	case "weekly":
		return i18n.T("limits.period_weekly")
	case "monthly":
		return i18n.T("limits.period_monthly")
	}
	return ""
}

const (
	bold  = "\x1b[1m"
	dim   = "\x1b[2m"
	reset = "\x1b[0m"
)

// windowName names a usage window by its length.
func windowName(minutes int, fallback string) string {
	switch {
	case minutes == 0 && fallback == "5h", minutes > 0 && minutes <= 6*60:
		return i18n.T("limits.win_5h")
	case minutes == 0, minutes >= 6*24*60:
		return i18n.T("limits.win_week")
	}
	return i18n.T("limits.win_hours", minutes/60)
}

// windowLine is "   5-hour   ███████░░░  72%   resets 15:00".
func windowLine(name string, pct float64, resets, now time.Time) string {
	const width = 20
	p := min(max(pct, 0), 100)
	full := int(p/100*width + 0.5)
	s := theme.S()
	color := s.Green
	switch {
	case p >= 90:
		color = s.Red
	case p >= 70:
		color = s.Yellow
	}
	bar := color + strings.Repeat("█", full) + reset + dim + strings.Repeat("░", width-full) + reset
	when := ""
	if !resets.IsZero() {
		when = "  " + dim + i18n.T("limits.resets", textfmt.Clock(now, resets)) + reset
	}
	return fmt.Sprintf("   %-9s %s %3.0f%%%s\n", name, bar, max(pct, 0), when) // above 100 as it is (D214)
}

func statusText(row Row, now time.Time) string {
	switch {
	case !row.Installed:
		return i18n.T("limits.not_installed")
	case row.Status == "limited":
		t := row.Limit.ResetAt
		if t.IsZero() {
			t = row.Limit.ExpiresAt
		}
		if t.IsZero() { // a full window without a reset time (D214)
			return theme.S().Red + "◆ " + i18n.T("limits.limited") + reset
		}
		return theme.S().Red + "◆ " + i18n.T("limits.limited_until", textfmt.Clock(now, t)) + reset
	case row.Status == "warn":
		return theme.S().Yellow + "◐ " + i18n.T("limits.approaching") + reset
	}
	return theme.S().Green + "●" + reset + " " + i18n.T("limits.ok")
}

func usageText(row Row, now time.Time) string {
	u := row.Usage
	if u == nil {
		return ""
	}
	tokens := func() string {
		s := i18n.T("limits.tokens", short(u.InputTokens), short(u.OutputTokens))
		if u.CacheReadTokens > 0 {
			s += " · " + i18n.T("limits.cache", short(u.CacheReadTokens))
		}
		return s
	}
	switch u.Window {
	case "5h":
		return i18n.T("limits.claude", u.Replies) + " · " + tokens()
	case "today":
		return i18n.T("limits.today", u.Replies) + " · " + tokens()
	case "month":
		var parts []string
		if u.AICredits > 0 {
			parts = append(parts, i18n.T("limits.ai_credits", short(int64(u.AICredits+0.5))))
		}
		if u.PremiumRequests > 0 || len(parts) == 0 {
			parts = append(parts, i18n.T("limits.premium", strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", u.PremiumRequests), "0"), ".")))
		}
		return i18n.T("limits.copilot_month", strings.Join(parts, " · "))
	case "latest":
		return "" // Codex: its windows are drawn as bars
	case "opencode":
		return i18n.T("limits.opencode_tokens", short(u.InputTokens), short(u.OutputTokens), u.Sessions)
	}
	return ""
}

// short renders a token count: 812, 34.5K, 1.2M.
func short(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 1_000_000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1000), ".0") + "K"
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1e6), ".0") + "M"
}

// trimFloat prints 1.6 as "1.6" and 200 as "200".
func trimFloat(f float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", f), "0"), ".")
}
