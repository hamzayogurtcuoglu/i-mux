package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseClaudeStatusline(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	in := `{"cwd":"/p","workspace":{"current_dir":"/w"},"rate_limits":{"five_hour":{"used_percentage":72.5,"resets_at":1800003600},"seven_day":{"used_percentage":18,"resets_at":"2027-01-20T09:00:00Z"}}}`
	s, dir := ParseClaudeStatusline([]byte(in), now)
	if s == nil || dir != "/w" || s.FiveHour.UsedPercent != 72.5 || !s.FiveHour.ResetsAt.Equal(time.Unix(1_800_003_600, 0)) ||
		s.Weekly.UsedPercent != 18 || s.Weekly.ResetsAt.Year() != 2027 {
		t.Fatalf("%+v %q", s, dir)
	}
	// Milliseconds; one window only; none at all; junk.
	s, _ = ParseClaudeStatusline([]byte(`{"rate_limits":{"five_hour":{"used_percentage":3,"resets_at":1800003600000}}}`), now)
	if s == nil || s.Weekly != nil || !s.FiveHour.ResetsAt.Equal(time.Unix(1_800_003_600, 0)) {
		t.Fatalf("ms %+v", s)
	}
	if s, dir := ParseClaudeStatusline([]byte(`{"cwd":"/p"}`), now); s != nil || dir != "/p" {
		t.Fatalf("no limits %+v", s)
	}
	if s, _ := ParseClaudeStatusline([]byte(`not json`), now); s != nil {
		t.Fatal("junk")
	}

	p := filepath.Join(t.TempDir(), "usage", "claude.json")
	full, _ := ParseClaudeStatusline([]byte(in), now)
	if err := Save(p, full); err != nil {
		t.Fatal(err)
	}
	got := Load(p)
	if got == nil || got.FiveHour.UsedPercent != 72.5 {
		t.Fatalf("load %+v", got)
	}
	// After the 5-hour window reset, it no longer holds and is left out.
	c := got.Live(now.Add(2 * time.Hour))
	if c == nil || c.FiveHour != nil || c.Weekly.UsedPercent != 18 || got.FiveHour.UsedPercent != 72.5 {
		t.Fatalf("live %+v", c)
	}
	// Once every window has reset, nothing holds (D139: no 0 % bars).
	if c := got.Live(time.Date(2027, 1, 21, 0, 0, 0, 0, time.UTC)); c != nil {
		t.Fatalf("all reset %+v", c)
	}
	if Load(filepath.Join(t.TempDir(), "x")) != nil {
		t.Fatal("missing")
	}
}

// A Claude gateway's spend limit (Claude Code 2.1, D139).
func TestParseSpendLimit(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	in := `{"rate_limits":{"spend_limit":{"used_percentage":9.1,"resets_at":1800300000,"used_usd":181.62,"limit_usd":2000,"period":"weekly"}}}`
	s, _ := ParseClaudeStatusline([]byte(in), now)
	if s == nil || s.FiveHour != nil || s.Weekly != nil || s.Spend == nil || s.Spend.UsedPercent != 9.1 ||
		s.Spend.UsedUSD != 181.62 || s.Spend.LimitUSD != 2000 || s.Spend.Period != "weekly" || !s.Spend.ResetsAt.Equal(time.Unix(1_800_300_000, 0)) {
		t.Fatalf("spend %+v", s)
	}
	if s.Live(now) == nil || s.Live(time.Unix(1_800_300_001, 0)) != nil {
		t.Fatal("spend holds until its reset")
	}
	// An older gateway gives only the percentage.
	s, _ = ParseClaudeStatusline([]byte(`{"rate_limits":{"spend_limit":{"used_percentage":50}}}`), now)
	if s == nil || s.Spend.UsedUSD != 0 || s.Live(now.Add(6*24*time.Hour)) == nil || s.Live(now.Add(8*24*time.Hour)) != nil {
		t.Fatalf("no dollars, no reset: a week %+v", s)
	}
}

// The user's own status line is kept when it shows a budget, beside the
// windows Claude reports (D139).
func TestRecord(t *testing.T) {
	p := filepath.Join(t.TempDir(), "usage", "claude.json")
	now := time.Unix(1_800_000_000, 0)
	if err := Record(p, nil, "", now); err != nil || Load(p) != nil {
		t.Fatal("nothing to record writes nothing")
	}
	if err := Record(p, nil, "gw | $181.62 / $2,000 (9.1%) weekly", now); err != nil {
		t.Fatal(err)
	}
	got := Load(p)
	if got == nil || got.Line == nil || got.Line.Text != "gw | $181.62 / $2,000 (9.1%) weekly" || !got.Line.At.Equal(now) || !got.At.IsZero() {
		t.Fatalf("line %+v", got)
	}
	win := &Snapshot{At: now.Add(time.Minute), Weekly: &Window{UsedPercent: 18}}
	if err := Record(p, win, "", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := Load(p); got.Weekly == nil || got.Line == nil || got.Line.Text == "" {
		t.Fatalf("windows replace windows, the line stays %+v", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Fatalf("temporary files left: %v", entries)
	}
}

func TestBudgetLine(t *testing.T) {
	for out, want := range map[string]string{
		"\x1b[38;5;75mgw\x1b[0m |  ██░░  \x1b[1m$181.62 / $2,000 (9.1%)\x1b[0m weekly\r\n": "gw | ██░░ $181.62 / $2,000 (9.1%) weekly",
		"main • Opus\nctx 45%\n":                   "ctx 45%",
		"\x1b]8;;https://x\x07link\x1b]8;;\x07 €3": "link €3",
		"main • Opus\n":                            "",
		"":                                         "",
	} {
		if got := BudgetLine([]byte(out)); got != want {
			t.Errorf("BudgetLine(%q) = %q, want %q", out, got, want)
		}
	}
	if got := BudgetLine([]byte(strings.Repeat("x", 300) + "%")); len([]rune(got)) != 200 {
		t.Errorf("long line kept %d runes", len([]rune(got)))
	}
}

func TestUserStatusLine(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	w := func(p, s string) {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(s), 0o600)
	}
	if UserStatusLine(home, dir) != "" {
		t.Fatal("none")
	}
	w(filepath.Join(home, ".claude/settings.json"), `{"statusLine":{"type":"command","command":"~/bin/line.sh"}}`)
	if UserStatusLine(home, dir) != "~/bin/line.sh" {
		t.Fatal("user")
	}
	w(filepath.Join(dir, ".claude/settings.json"), `{"statusLine":{"type":"command","command":"proj.sh"}}`)
	if UserStatusLine(home, dir) != "proj.sh" {
		t.Fatal("project wins")
	}
	w(filepath.Join(dir, ".claude/settings.local.json"), `{"statusLine":{"type":"command","command":"imux __statusline claude"}}`)
	if UserStatusLine(home, dir) != "proj.sh" {
		t.Fatal("imux's own line is skipped")
	}
}

// TestRecordKeepsDollars (D214): Claude gives a spend limit's dollars about
// every five minutes and its percentage with every reply; a reading
// without dollars keeps those of the same period, never a past period's.
func TestRecordKeepsDollars(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude@work.json")
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	reset := now.Add(48 * time.Hour)
	spend := func(pct, used, limit float64, period string, r time.Time) *Snapshot {
		return &Snapshot{At: now, Spend: &Spend{Window: Window{UsedPercent: pct, ResetsAt: r}, UsedUSD: used, LimitUSD: limit, Period: period}}
	}
	if err := Record(path, spend(60, 300, 500, "weekly", reset), "", now); err != nil {
		t.Fatal(err)
	}
	if err := Record(path, spend(62, 0, 0, "", reset), "", now); err != nil {
		t.Fatal(err)
	}
	got := Load(path).Spend
	if got.UsedPercent != 62 || got.UsedUSD != 300 || got.LimitUSD != 500 || got.Period != "weekly" {
		t.Fatalf("dollars lost: %+v", got)
	}
	// Fresh dollars replace the old ones.
	_ = Record(path, spend(63, 315, 500, "weekly", reset), "", now)
	if got = Load(path).Spend; got.UsedUSD != 315 {
		t.Fatalf("fresh dollars: %+v", got)
	}
	// A new period starts without the last one's dollars.
	_ = Record(path, spend(1, 0, 0, "", reset.Add(7*24*time.Hour)), "", now)
	if got = Load(path).Spend; got.UsedUSD != 0 || got.LimitUSD != 0 {
		t.Fatalf("a past period's dollars kept: %+v", got)
	}
	// Without a reset time the period cannot be told: no dollars kept (T188.5).
	_ = Record(path, spend(96, 480, 500, "daily", time.Time{}), "", now)
	_ = Record(path, spend(2, 0, 0, "", time.Time{}), "", now)
	if got = Load(path).Spend; got.UsedUSD != 0 || got.LimitUSD != 0 {
		t.Fatalf("dollars kept without a reset time: %+v", got)
	}
}
