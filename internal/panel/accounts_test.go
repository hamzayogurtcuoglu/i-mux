package panel

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session/opencode"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/usage"
)

// TestAccountsInThePanel (D214, T188.2, T188.4): the subscription's Claude
// with percentages, Claude 🔑 work behind a gateway with a spend limit, and
// Claude 🔑 glm with a limit seen on screen are three rows, each with its
// own reading and lines; a spend above 100 % is limited and drawn as it is.
func TestAccountsInThePanel(t *testing.T) {
	testutil.Isolate(t)
	loc := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = loc })
	now := testutil.FrozenTime
	save := func(env string, s *usage.Snapshot) {
		t.Helper()
		if err := usage.Save(paths.ClaudeUsageOf(env), s); err != nil {
			t.Fatal(err)
		}
	}
	save("", &usage.Snapshot{At: now, FiveHour: &usage.Window{UsedPercent: 72, ResetsAt: now.Add(28 * time.Minute)}, Weekly: &usage.Window{UsedPercent: 18, ResetsAt: now.Add(72 * time.Hour)}})
	save("work", &usage.Snapshot{At: now, Spend: &usage.Spend{Window: usage.Window{UsedPercent: 112.5, ResetsAt: now.Add(48 * time.Hour)}, UsedUSD: 562.5, LimitUSD: 500, Period: "weekly"}})
	glmReset := now.Add(2 * time.Hour)
	st := &state.State{Limits: map[string]*state.Limit{
		"claude@glm": {At: now, Text: "usage limit reached", ResetAt: glmReset, ExpiresAt: glmReset, Source: "screen", Severity: "limit"},
	}}
	installed := func(id session.AgentID) bool { return id == session.Claude }
	rep := Collect(context.Background(), config.Default(), st, installed, now)
	var rows []Row
	for _, r := range rep.Agents {
		if r.Agent == session.Claude {
			rows = append(rows, r)
		}
	}
	if len(rows) != 3 || rows[0].Env != "" || rows[1].Env != "glm" || rows[2].Env != "work" {
		t.Fatalf("Claude's rows: %+v", rows)
	}
	sub, glm, work := rows[0], rows[1], rows[2]
	if sub.Status != "ok" {
		t.Errorf("the subscription is %q: a glm limit must not limit it", sub.Status)
	}
	if glm.Status != "limited" || glm.Limit == nil || !glm.Limit.ResetAt.Equal(glmReset) {
		t.Errorf("glm: %+v", glm)
	}
	if work.Status != "limited" || work.Limit == nil || work.Limit.Source != "usage" || !work.Limit.ResetAt.Equal(now.Add(48*time.Hour)) {
		t.Errorf("work above its spend limit: %+v", work)
	}
	has := func(r Row, kind, label, txt string, pct float64) bool {
		for _, l := range r.Lines {
			if l.Kind == kind && l.Label == label && strings.Contains(l.Text, txt) && (kind != "bar" || l.Percent == pct) {
				return true
			}
		}
		return false
	}
	if !has(sub, "bar", "5-hour", "", 72) || !has(sub, "bar", "weekly", "", 18) {
		t.Errorf("subscription lines: %+v", sub.Lines)
	}
	if !has(work, "bar", "spend", "", 112.5) || !has(work, "text", "", "$562.50 of $500 this week", 0) {
		t.Errorf("gateway lines: %+v", work.Lines)
	}
	if !has(glm, "text", "", "usage limit reached", 0) {
		t.Errorf("glm lines: %+v", glm.Lines)
	}

	var b strings.Builder
	if err := rep.Table(&b); err != nil {
		t.Fatal(err)
	}
	out := stripANSI(b.String())
	for _, want := range []string{"Claude 🔑 glm", "Claude 🔑 work", "spend     ████████████████████ 112%", "$562.50 of $500 this week"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	b.Reset()
	if err := rep.JSON(&b); err != nil {
		t.Fatal(err)
	}
	var back struct {
		Agents []struct {
			Agent string `json:"agent"`
			Env   string `json:"env"`
			Lines []Line `json:"lines"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(b.String()), &back); err != nil {
		t.Fatal(err)
	}
	if back.Agents[2].Env != "work" || len(back.Agents[2].Lines) == 0 || back.Agents[2].Lines[0].Kind != "bar" {
		t.Errorf("json: %s", b.String())
	}
}

// TestPlanLimited (D214): a window at 100 % or more limits the row until it
// resets; one past its reset does not; a limit seen on screen wins.
func TestPlanLimited(t *testing.T) {
	now := testutil.FrozenTime
	row := func(u *Usage) Row { return Row{Agent: session.Claude, Status: "ok", Usage: u} }
	r := row(&Usage{RateLimits: &session.RateLimitSnapshot{PrimaryUsedPercent: 100, PrimaryResetsAt: now.Add(time.Hour), SecondaryUsedPercent: 40}})
	planLimited(&r, now)
	if r.Status != "limited" || !r.Limit.ResetAt.Equal(now.Add(time.Hour)) {
		t.Errorf("5-hour at 100 %%: %+v", r)
	}
	r = row(&Usage{RateLimits: &session.RateLimitSnapshot{PrimaryUsedPercent: 99.9, PrimaryResetsAt: now.Add(time.Hour)}})
	if planLimited(&r, now); r.Status != "ok" {
		t.Errorf("99.9 %% is not full: %+v", r)
	}
	r = row(&Usage{Spend: &usage.Spend{Window: usage.Window{UsedPercent: 130, ResetsAt: now.Add(-time.Minute)}}})
	if planLimited(&r, now); r.Status != "ok" {
		t.Errorf("a spend past its reset is over: %+v", r)
	}
	screen := &state.Limit{At: now, Text: "x", ResetAt: now.Add(3 * time.Hour), Severity: "limit"}
	r = row(&Usage{Spend: &usage.Spend{Window: usage.Window{UsedPercent: 100, ResetsAt: now.Add(time.Hour)}}})
	r.Limit, r.Status = screen, "limited"
	if planLimited(&r, now); r.Limit != screen {
		t.Error("a limit seen on screen was replaced")
	}
}

// TestLinesOfEveryKind (D214, T188.4): the lines the phone draws, for each
// kind of reading: a gateway's percentage without dollars, Copilot's quota,
// OpenCode Go (a limited window at least 100 %) and Codex's windows.
func TestLinesOfEveryKind(t *testing.T) {
	testutil.Isolate(t)
	now := testutil.FrozenTime
	in := now.Add(3 * time.Hour)
	for _, c := range []struct {
		name string
		row  Row
		want []Line
	}{
		{
			"gateway without dollars",
			Row{Agent: session.Claude, Installed: true, Usage: &Usage{Spend: &usage.Spend{Window: usage.Window{UsedPercent: 40, ResetsAt: in}}}},
			[]Line{bar("spend", 40, in)},
		},
		{
			"copilot quota",
			Row{Agent: session.Copilot, Installed: true, Usage: &Usage{CopilotQuota: &CopilotQuota{Entitlement: 300, Used: 150, UsedPercent: 50, ResetsAt: in}}},
			[]Line{bar("monthly", 50, in), text("150 of 300 used")},
		},
		{
			"opencode go",
			Row{Agent: session.OpenCode, Installed: true, Usage: &Usage{OpenCodeGo: &opencode.GoUsage{FiveHour: &opencode.GoWindow{UsedPercent: 80, Limited: true, ResetsAt: in}, Weekly: &opencode.GoWindow{UsedPercent: 20, ResetsAt: in}}}},
			[]Line{bar("5-hour", 100, in), bar("weekly", 20, in)},
		},
		{
			"codex",
			Row{Agent: session.Codex, Installed: true, Usage: &Usage{RateLimits: &session.RateLimitSnapshot{PrimaryWindowMinutes: 300, PrimaryUsedPercent: 81, PrimaryResetsAt: in, SecondaryWindowMins: 10080, SecondaryUsedPercent: 23, SecondaryResetsAt: in}}},
			[]Line{bar("5-hour", 81, in), bar("weekly", 23, in)},
		},
	} {
		got := c.row.lines(now)
		for i, w := range c.want {
			if i >= len(got) || got[i].Kind != w.Kind || got[i].Label != w.Label || got[i].Percent != w.Percent || !got[i].ResetsAt.Equal(w.ResetsAt) || !strings.HasPrefix(got[i].Text, w.Text) {
				t.Errorf("%s: lines %+v, want %+v first", c.name, got, c.want)
				break
			}
		}
	}
}
