package limits

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

func TestDefaultPatterns(t *testing.T) {
	set, err := Compile(config.Default())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		agent session.AgentID
		line  string
		want  Severity // "" = no match
	}{
		{"claude", "5-hour limit reached ∙ resets 3pm", SevLimit},
		{"claude", "  Weekly limit reached ∙ resets Nov 8, 9am", SevLimit},
		{"claude", "Opus weekly limit reached ∙ resets 3pm", SevLimit},
		{"claude", "Usage limit reached ∙ resets 3:45pm (Europe/Istanbul)", SevLimit},
		{"claude", "Claude usage limit reached. Your limit will reset at 3pm|1762354800", SevLimit},
		{"claude", "Claude AI usage limit reached|1762354800", SevLimit},
		{"claude", "Limit reached – contact an admin to increase your limits", SevLimit},
		{"claude", "You've hit your weekly limit", SevLimit},
		{"claude", "Approaching 5-hour limit ∙ resets 3pm", SevWarn},
		{"claude", "approaching Opus weekly limit", SevWarn},
		{"claude", "Claude Opus limit reached, now using Sonnet 4", SevIgnore},
		{"claude", "I'll check the rate limit middleware", ""},
		{"claude", "> fix the usage limit counter in billing.go", ""},
		{"antigravity", "Usage limit reached for gemini-2.5-pro.", SevLimit},
		{"antigravity", "You have exhausted your daily quota on this model.", SevLimit},
		{"antigravity", "[API Error: RESOURCE_EXHAUSTED]", SevLimit},
		{"antigravity", "Quota exceeded for quota metric", SevLimit},
		{"copilot", "You have exceeded your premium request allowance.", SevLimit},
		{"copilot", "Weekly limit reached", SevLimit},
		{"copilot", "You've hit the rate limit for this model.", SevLimit},
		{"copilot", "You've hit your session rate limit.", SevLimit},
		{"copilot", "You’ve reached your weekly rate limit.", SevLimit},
		{"copilot", "You've hit your rate limit.", SevLimit},
		{"copilot", "You've used over 75% of your weekly usage limit. Your limit resets Dec 7.", SevWarn},
		{"copilot", "> add a rate limit to the login handler", ""},
		{"codex", "■ You've hit your usage limit. Upgrade to Pro or try again in 2 days 3 hours.", SevLimit},
		{"codex", "you have hit the usage limit of the API", ""},
		// Money (D214).
		{"claude", "spend limit reached · resets Dec 1 · request an increase at https://go.example.com/claude-limits", SevLimit},
		{"claude", "API Error: 429 spend limit reached (daily; resets 2026-08-08 00:00 UTC)", SevLimit},
		{"claude", "Credit balance is too low", SevLimit},
		{"claude", "Your credit balance is too low to access the Anthropic API.", SevLimit},
		{"claude", "You're out of extra usage", SevLimit},
		{"claude", "You've used 75% of your monthly spend limit", SevWarn},
		{"claude", "Approaching your spend limit", SevWarn},
		{"claude", "spend limit unavailable", ""},
		{"claude", "> raise the spend limit for the billing page", ""},
		{"codex", "Quota exceeded. Check your plan and billing details.", SevLimit},
		{"codex", "stream error: Quota exceeded. Check your plan and billing details.", SevLimit},
		{"codex", "You're out of credits.", SevLimit},
		// The same words in code or in the user's program's output (T188.5).
		{"codex", "Error: 429 You exceeded your current quota, please check your plan and billing details.", ""},
		{"codex", `if (err.code === "insufficient_quota") {`, ""},
		{"codex", "+    throw new Error('Quota exceeded. Check your plan and billing details.')", ""},
		{"claude", `12 + if msg == "Your credit balance is too low to access the Anthropic API." {`, ""},
		{"claude", "FAIL billing_test.go:40: want \"spend limit reached\"", ""},
		{"claude", "API Error: 400 {\"type\":\"error\",\"error\":{\"message\":\"Your credit balance is too low to access the Anthropic API.\"}}", SevLimit},
		{"opencode", "  console.log('credit balance is too low')", ""},
		{"antigravity", "log: insufficient credits", ""},
		{"opencode", "Your credit balance is too low to access the Anthropic API.", SevLimit},
		{"opencode", "spend limit reached · resets Dec 1", SevLimit},
		{"antigravity", "Insufficient credits for this request", SevLimit},
	}
	for _, c := range cases {
		p, ok := set.Match(c.agent, c.line)
		got := Severity("")
		if ok {
			got = p.Severity
			if !strings.HasPrefix(p.ID, string(c.agent)+"."+string(p.Severity)+".") {
				t.Errorf("pattern id %q", p.ID)
			}
		}
		if got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.agent, c.line, got, c.want)
		}
	}
}

func TestConfigPatterns(t *testing.T) {
	cfg := config.Default()
	cfg.Agents["antigravity"].Patterns = []config.Pattern{{Re: `my custom stop`, Severity: "limit"}, {Re: `almost out`, Severity: "warn"}}
	set, err := Compile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := set.Match("antigravity", "MY CUSTOM STOP here"); !ok || p.Severity != SevLimit {
		t.Fatal("added pattern")
	}
	if _, ok := set.Match("antigravity", "Quota exceeded"); !ok {
		t.Fatal("defaults kept when adding")
	}
	cfg.Agents["antigravity"].ReplaceDefaultPatterns = true
	set, _ = Compile(cfg)
	if _, ok := set.Match("antigravity", "Quota exceeded"); ok {
		t.Fatal("defaults should be replaced")
	}
	if p, ok := set.Match("antigravity", "almost out of requests"); !ok || p.Severity != SevWarn {
		t.Fatal("replacement warn pattern")
	}
	cfg.Agents["antigravity"].Patterns = []config.Pattern{{Re: `(`, Severity: "limit"}}
	if _, err := Compile(cfg); err == nil {
		t.Fatal("invalid regex accepted")
	}
}
