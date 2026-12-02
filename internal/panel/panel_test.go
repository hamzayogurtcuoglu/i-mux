package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
	"github.com/hamzayogurtcuoglu/i-mux/internal/usage"
)

// agyChat writes an Antigravity conversation of project with msgs replies of
// 100 in / 10 out / 5 cache-read tokens each, last written at mtime.
func agyChat(t *testing.T, h *testutil.Homes, project, id string, mtime time.Time, msgs int) {
	t.Helper()
	var turns []testutil.AgyTurn
	for i := 0; i < msgs; i++ {
		turns = append(turns, testutil.AgyTurn{At: mtime, User: fmt.Sprintf("q%d", i), Reply: "a", Input: 100, Output: 10, Cache: 5})
	}
	testutil.WriteAntigravity(t, h, id, project, mtime, turns...)
}

func TestAntigravityToday(t *testing.T) {
	h := testutil.Isolate(t)
	loc := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = loc })
	now := testutil.FrozenTime // 14:32 UTC
	agyChat(t, h, h.Project, "aaaaaaaa-1", now.Add(-time.Hour), 2)
	agyChat(t, h, "/home/test/other", "bbbbbbbb-2", now.Add(-10*time.Hour), 3) // today, other project
	agyChat(t, h, h.Project, "cccccccc-3", now.Add(-20*time.Hour), 7)          // yesterday
	d := AntigravityToday(context.Background(), sources.New(config.Default()), now)
	if d.Chats != 2 || d.Requests != 5 || d.Input != 500 || d.Output != 50 || d.CacheRead != 25 {
		t.Fatalf("today %+v", d)
	}
	if !d.Date.Equal(time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("date %v", d.Date)
	}
}

func copilotSession(t *testing.T, h *testutil.Homes, id string, mtime time.Time, totals ...float64) {
	t.Helper()
	dir := filepath.Join(h.Copilot, "session-state", id)
	testutil.WriteFile(t, filepath.Join(dir, "workspace.yaml"), []byte("id: "+id+"\ncwd: "+h.Project+"\n"))
	body := `{"type":"session.start","id":"e0","timestamp":"2026-11-05T08:00:00.000Z","data":{"context":{"cwd":"` + testutil.JSONStr(h.Project) + `"}}}` + "\n"
	for i, v := range totals {
		typ := "session.usage_checkpoint"
		if i == len(totals)-1 {
			typ = "session.shutdown"
		}
		body += fmt.Sprintf(`{"type":%q,"id":"e%d","timestamp":"2026-11-05T09:00:0%d.000Z","data":{"totalPremiumRequests":%g}}`+"\n", typ, i+1, i, v)
	}
	p := filepath.Join(dir, "events.jsonl")
	testutil.WriteFile(t, p, []byte(body))
	testutil.Touch(t, p, mtime)
}

func TestCopilotMonth(t *testing.T) {
	h := testutil.Isolate(t)
	loc := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = loc })
	now := testutil.FrozenTime                                                                // Nov 5
	copilotSession(t, h, "11111111-aaaa-4000-8000-000000000001", now.Add(-time.Hour), 2, 3.5) // latest total 3.5
	copilotSession(t, h, "11111111-aaaa-4000-8000-000000000002", now.Add(-72*time.Hour), 1)   // Nov 2
	copilotSession(t, h, "11111111-aaaa-4000-8000-000000000003", now.AddDate(0, -1, 0), 40)   // October
	// Resumed this month (D139): only its growth since Nov 1 counts, and the
	// AI credits of this month's calls.
	copilotEvents(t, h, "11111111-aaaa-4000-8000-000000000004", now.Add(-2*time.Hour),
		usageCheckpoint("2026-10-30T10:00:00Z", 40),
		usageRecord("2026-10-30T10:01:00Z", 9e9),
		usageRecord("2026-11-04T10:00:00Z", 2.5e9),
		`{"type":"tool.execution_complete","data":{"kind":"session.usage_record","usage":{"copilotUsage":{"totalNanoAiu":1e12}}},"timestamp":"2026-11-04T10:01:00Z"}`,
		usageRecord("2026-11-04T10:05:00Z", 1e9),
		usageCheckpoint("2026-11-04T10:06:00Z", 45),
		usageRecord("2026-11-06T10:00:00Z", 7e9), // after now
	)
	m := CopilotMonth(context.Background(), sources.New(config.Default()), now)
	if m.Sessions != 3 || m.PremiumRequests != 9.5 || m.AICredits != 3.5 || !m.Start.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("month %+v", m)
	}
}

// copilotEvents writes a Copilot session whose events.jsonl holds lines.
func copilotEvents(t *testing.T, h *testutil.Homes, id string, mtime time.Time, lines ...string) {
	t.Helper()
	dir := filepath.Join(h.Copilot, "session-state", id)
	testutil.WriteFile(t, filepath.Join(dir, "workspace.yaml"), []byte("id: "+id+"\ncwd: "+h.Project+"\n"))
	start := `{"type":"session.start","id":"e0","timestamp":"2026-10-30T08:00:00.000Z","data":{"context":{"cwd":"` + testutil.JSONStr(h.Project) + `"}}}`
	p := filepath.Join(dir, "events.jsonl")
	testutil.WriteFile(t, p, []byte(start+"\n"+strings.Join(lines, "\n")+"\n"))
	testutil.Touch(t, p, mtime)
}

func usageCheckpoint(at string, total float64) string {
	return fmt.Sprintf(`{"type":"session.usage_checkpoint","data":{"totalNanoAiu":1,"totalPremiumRequests":%g},"id":"c","timestamp":%q}`, total, at)
}

func usageRecord(at string, nano float64) string {
	return fmt.Sprintf(`{"type":"session.usage_record","data":{"usage":{"model":"m","copilotUsage":{"totalNanoAiu":%g}}},"id":"r","timestamp":%q}`, nano, at)
}

func TestCodexLimits(t *testing.T) {
	h := testutil.Isolate(t)
	f := sources.New(config.Default())
	write := func(id, extra string, mtime time.Time) {
		p := filepath.Join(h.Codex, "sessions", "2026", "11", "05", "rollout-2026-11-05T08-00-00-"+id+".jsonl")
		testutil.WriteFile(t, p, []byte(`{"timestamp":"2026-11-05T08:00:00.000Z","type":"session_meta","payload":{"id":"`+id+`","cwd":"`+testutil.JSONStr(h.Project)+`"}}`+"\n"+extra))
		testutil.Touch(t, p, mtime)
	}
	write("cccccccc-0000-4000-8000-000000000001", "", testutil.FrozenTime)
	if CodexLimits(context.Background(), f) != nil {
		t.Fatal("no rate_limits should give nil")
	}
	write("cccccccc-0000-4000-8000-000000000002", `{"timestamp":"2026-11-05T08:00:10.000Z","type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":{"primary":{"used_percent":42.5,"window_minutes":300,"resets_in_seconds":3600}}}}`+"\n", testutil.FrozenTime.Add(-time.Hour))
	rl := CodexLimits(context.Background(), f)
	if rl == nil || rl.PrimaryUsedPercent != 42.5 || rl.PrimaryResetsAt.IsZero() {
		t.Fatalf("rate limits %+v", rl)
	}
}

func TestReportTableAndJSON(t *testing.T) {
	h := testutil.Isolate(t)
	loc := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = loc })
	now := testutil.FrozenTime
	agyChat(t, h, h.Project, "aaaaaaaa-1", now.Add(-time.Hour), 2)
	reset := now.Add(28 * time.Minute)
	st := &state.State{Limits: map[string]*state.Limit{
		"claude": {At: now.Add(-12 * time.Minute), Text: "5-hour limit reached ∙ resets 3pm", ResetAt: reset, ExpiresAt: reset, Source: "screen", Pane: "%1", Severity: "limit"},
		"codex":  {At: now, ExpiresAt: now.Add(time.Hour), Severity: "warn", Text: "approaching"},
	}}
	installed := func(id session.AgentID) bool { return id != "copilot" }
	rep := Collect(context.Background(), config.Default(), st, installed, now)
	var b strings.Builder
	if err := rep.Table(&b); err != nil {
		t.Fatal(err)
	}
	out := stripANSI(b.String())
	for _, want := range []string{
		"Claude", "◆ limit reached · back at 15:00", `"5-hour limit reached ∙ resets 3pm" (seen 12 min ago)`,
		"Send Claude a message in an imux pane",
		"Antigravity", "● available", "Antigravity keeps its quota to itself", "today: 2 requests · 200 in / 20 out · 10 cache read",
		"Copilot", "not installed",
		"Codex", "◐ approaching a limit", "Send Codex a message",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	// What Claude's status line recorded shows as bars, per window.
	if err := usage.Save(paths.ClaudeUsage(), &usage.Snapshot{
		At:       now,
		FiveHour: &usage.Window{UsedPercent: 72, ResetsAt: reset},
		Weekly:   &usage.Window{UsedPercent: 18, ResetsAt: now.Add(72 * time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	b.Reset()
	if err := Collect(context.Background(), config.Default(), st, installed, now).Table(&b); err != nil {
		t.Fatal(err)
	}
	out = stripANSI(b.String())
	t.Logf("\n%s", out)
	for _, want := range []string{"5-hour    ██████████████░░░░░░  72%  resets 15:00", "weekly    ████░░░░░░░░░░░░░░░░  18%  resets "} {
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
			Agent  string `json:"agent"`
			Status string `json:"status"`
			Limit  *struct {
				Severity string `json:"severity"`
			} `json:"limit"`
			Usage struct {
				Window  string `json:"window"`
				Replies int    `json:"replies"`
			} `json:"usage"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(b.String()), &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Agents) != 5 || back.Agents[0].Agent != "claude" || back.Agents[0].Status != "limited" || back.Agents[0].Limit.Severity != "limit" ||
		back.Agents[1].Agent != "antigravity" || back.Agents[1].Usage.Window != "today" || back.Agents[1].Usage.Replies != 2 ||
		back.Agents[3].Status != "warn" {
		t.Fatalf("json %+v\n%s", back, b.String())
	}
	if short(812) != "812" || short(34500) != "34.5K" || short(2_000_000) != "2M" {
		t.Fatal("short")
	}
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// Only readings that still hold are drawn (D139): an old Claude reading
// gives its date and the user's own status line, a Copilot quota past its
// reset gives when Copilot wrote it, beside this month's use here.
func TestTableReadingsThatHold(t *testing.T) {
	h := testutil.Isolate(t)
	loc := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = loc })
	now := testutil.FrozenTime // Nov 5 14:32
	if err := usage.Save(paths.ClaudeUsage(), &usage.Snapshot{
		At:     now.Add(-8 * 24 * time.Hour),
		Weekly: &usage.Window{UsedPercent: 52, ResetsAt: now.Add(-5 * 24 * time.Hour)},
		Line:   &usage.Line{Text: "gw | $181.62 / $2,000 (9.1%) weekly", At: now.Add(-2 * time.Minute)},
	}); err != nil {
		t.Fatal(err)
	}
	quota := `{"type":"model.model_call_success","timestamp":"2026-10-26T05:29:00Z","data":{"quotaSnapshots":{"premium_interactions":{"isUnlimitedEntitlement":false,"entitlementRequests":200000,"usedRequests":169400,"remainingPercentage":15.3,"resetDate":"2026-11-01T00:00:00Z"}}}}`
	copilotEvents(t, h, "11111111-aaaa-4000-8000-000000000011", now.Add(-time.Hour),
		quota, usageRecord("2026-11-04T10:00:00Z", 11744e9), usageCheckpoint("2026-11-04T10:01:00Z", 32))
	installed := func(id session.AgentID) bool { return id == session.Claude || id == session.Copilot }
	table := func() string {
		var b strings.Builder
		if err := Collect(context.Background(), config.Default(), &state.State{}, installed, now).Table(&b); err != nil {
			t.Fatal(err)
		}
		return stripANSI(b.String())
	}
	out := table()
	for _, want := range []string{
		"your status line: gw | $181.62 / $2,000 (9.1%) weekly (2 min ago)",
		"No plan usage from Claude since Oct 28 14:32",
		"last written Oct 26 05:29: 84.7% used, reset Nov 1 00:00",
		"Copilot no longer writes its plan usage to its files",
		"this month on this computer: 11.7K AI credits · 32 premium requests",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	for _, gone := range []string{"   weekly    ", "   monthly   ", "52%", "of 200000 used"} {
		if strings.Contains(out, gone) {
			t.Errorf("table shows the old %q:\n%s", gone, out)
		}
	}
	var b strings.Builder
	if err := Collect(context.Background(), config.Default(), &state.State{}, installed, now).JSON(&b); err != nil {
		t.Fatal(err)
	}
	var back struct {
		Agents []struct {
			Usage struct {
				RateLimits   *json.RawMessage `json:"rate_limits"`
				ReportedAt   time.Time        `json:"reported_at"`
				StatusLine   *usage.Line      `json:"status_line"`
				AICredits    float64          `json:"ai_credits"`
				CopilotQuota *CopilotQuota    `json:"copilot_quota"`
			} `json:"usage"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(b.String()), &back); err != nil {
		t.Fatal(err)
	}
	claude, copilot := back.Agents[0].Usage, back.Agents[2].Usage
	if claude.RateLimits != nil || claude.ReportedAt.IsZero() || claude.StatusLine == nil ||
		copilot.AICredits != 11744 || copilot.CopilotQuota == nil || !copilot.CopilotQuota.Expired {
		t.Fatalf("json %s", b.String())
	}

	// Claude's own windows win over the status line: a gateway's spend limit.
	if err := usage.Save(paths.ClaudeUsage(), &usage.Snapshot{
		At:    now.Add(-time.Minute),
		Spend: &usage.Spend{Window: usage.Window{UsedPercent: 9.1, ResetsAt: now.Add(48 * time.Hour)}, UsedUSD: 181.6177, LimitUSD: 2000, Period: "weekly"},
		Line:  &usage.Line{Text: "gw | 9.1%", At: now},
	}); err != nil {
		t.Fatal(err)
	}
	out = table()
	for _, want := range []string{"spend     ██░░░░░░░░░░░░░░░░░░   9%  resets Nov 7 14:32", "$181.62 of $2,000 this week"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "your status line") || strings.Contains(out, "No plan usage from Claude") {
		t.Errorf("status line shown beside Claude's own windows:\n%s", out)
	}
	if money(2000) != "2,000" || money(181.6177) != "181.62" || money(1234567.5) != "1,234,567.50" || money(12) != "12" {
		t.Fatal("money")
	}
}

func TestCopilotQuota(t *testing.T) {
	h := testutil.Isolate(t)
	ev := func(used, rem float64, unlimited bool) string {
		u := "false"
		if unlimited {
			u = "true"
		}
		return `{"type":"model.model_call_success","timestamp":"2026-11-05T10:00:00Z","data":{"quotaSnapshots":{"chat":{"isUnlimitedEntitlement":true,"entitlementRequests":-1,"usedRequests":0,"remainingPercentage":100},` +
			`"premium_interactions":{"isUnlimitedEntitlement":` + u + `,"entitlementRequests":200,"usedRequests":` + trimFloat(used) + `,"remainingPercentage":` + trimFloat(rem) + `,"resetDate":"2026-12-01T00:00:00Z"}}}}`
	}
	q := ParseCopilotQuota([]byte(ev(1.6, 99.2, false)))
	if q == nil || q.Entitlement != 200 || q.Used != 1.6 || q.UsedPercent < 0.79 || q.UsedPercent > 0.81 || q.ResetsAt.Day() != 1 || q.At.IsZero() {
		t.Fatalf("quota %+v", q)
	}
	if q := ParseCopilotQuota([]byte(ev(5, 100, true))); q == nil || !q.Unlimited || q.UsedPercent != 0 {
		t.Fatalf("unlimited %+v", q)
	}
	if ParseCopilotQuota([]byte(`{"type":"x","data":{}}`)) != nil || ParseCopilotQuota(nil) != nil {
		t.Fatal("no snapshot")
	}
	// The newest snapshot of a session folder's events.jsonl.
	dir := filepath.Join(h.Copilot, "session-state", "11111111-aaaa-4000-8000-000000000009")
	testutil.WriteFile(t, filepath.Join(dir, "workspace.yaml"), []byte("id: x\ncwd: "+h.Project+"\n"))
	testutil.WriteFile(t, filepath.Join(dir, "events.jsonl"), []byte(ev(1, 99.5, false)+"\n"+`{"type":"user.message","data":{"content":"x"}}`+"\n"+ev(3, 98.5, false)+"\n"))
	testutil.Touch(t, filepath.Join(dir, "events.jsonl"), testutil.FrozenTime.Add(-time.Hour))
	q = CopilotQuotaNow(context.Background(), sources.New(config.Default()))
	if q == nil || q.Used != 3 {
		t.Fatalf("newest %+v", q)
	}
	// A session written later whose snapshot is older (resumed with a
	// Copilot that no longer writes one) does not hide the newer one (D139).
	older := strings.Replace(ev(2, 99, false), "2026-11-05T10:00:00Z", "2026-11-04T10:00:00Z", 1)
	copilotEvents(t, h, "11111111-aaaa-4000-8000-000000000010", testutil.FrozenTime, older, usageRecord("2026-11-05T14:00:00Z", 1e9))
	q = CopilotQuotaNow(context.Background(), sources.New(config.Default()))
	if q == nil || q.Used != 3 || q.At.Day() != 5 {
		t.Fatalf("newest by its time %+v", q)
	}
}
