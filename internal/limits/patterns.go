// Package limits detects usage-limit messages on agent screens (§10): the
// pattern sets per agent, the reset-time parser and, later, usage stats for
// the limits panel.
package limits

import (
	"fmt"
	"regexp"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// Severity of a pattern.
type Severity string

const (
	SevLimit  Severity = "limit"  // switch-worthy
	SevWarn   Severity = "warn"   // approaching a limit: status bar only
	SevIgnore Severity = "ignore" // looks like a limit but is not (model fallback)
)

// Spec is an uncompiled pattern.
type Spec struct {
	Re       string
	Severity Severity
}

// Pattern is a compiled pattern with an id for logs ("claude.limit.1").
type Pattern struct {
	ID       string
	Re       *regexp.Regexp
	Severity Severity
}

// Defaults are the built-in patterns (§10.1). Matching is case-insensitive
// and per line. Claude separates the reset time with " ∙ ", so no pattern
// depends on a separator.
var Defaults = map[session.AgentID][]Spec{
	session.Claude: {
		{`opus limit reached, now using`, SevIgnore},
		{`(?:5-hour|weekly|opus weekly|usage) limit reached`, SevLimit},
		{`claude (?:ai )?usage limit reached`, SevLimit},
		{`limit reached\s*[–—-]\s*contact an admin`, SevLimit},
		{`you'?ve hit your .*limit`, SevLimit},
		{`approaching (?:5-hour|weekly|opus weekly|opus usage) limit`, SevWarn},
		// Money (D214): a Claude apps gateway's spend limit ("spend limit
		// reached · resets Dec 1", before gateway v2.1.319 "spend limit
		// reached (daily; resets 2026-08-08 00:00 UTC)"), Claude Code's
		// warnings on the way, an API key's credit, extra usage run out.
		// These words are also in code an agent shows and in the output of
		// the user's own program (T188.5): only a line that begins with them,
		// or with Claude Code's "API Error", is the agent's.
		{`^(?:api error\b.*)?spend limit reached`, SevLimit},
		{`^(?:api error\b.*)?(?:your )?credit balance is too low`, SevLimit},
		{`^(?:you'?re )?out of (?:extra usage|credits)`, SevLimit},
		{`^(?:you'?ve )?(?:used|reached|over) \d+ ?% of your (?:\w+ )?spend limit`, SevWarn},
		{`^approaching (?:your )?(?:\w+ )?spend limit`, SevWarn},
	},
	// Antigravity CLI does not document its quota message (Q31). It runs
	// Gemini models, so Gemini CLI's verified wording is kept next to the
	// usual phrasings.
	session.Antigravity: {
		{`usage limit reached for`, SevLimit},
		{`exhausted your daily quota`, SevLimit},
		{`exceeded your current quota`, SevLimit},
		{`quota (?:exceeded|exhausted|reached|runs? out)`, SevLimit},
		{`you'?ve (?:reached|hit|exhausted|run out of) your .*(?:quota|limit)`, SevLimit},
		{`out of (?:quota|credits)`, SevLimit},
		{`resource_exhausted`, SevLimit},
		{`^insufficient (?:credits|balance)`, SevLimit},
	},
	session.Copilot: {
		{`exceeded your premium request allowance`, SevLimit},
		{`(?:session|weekly) limit reached`, SevLimit},
		// `copilot help limits` (1.0.118, D139): the session's, the week's,
		// the model's and the plain rate limit, and warnings at 50–95 %.
		{`you['’]?ve (?:hit|reached) (?:your|the) (?:session |weekly )?rate limit`, SevLimit},
		{`you['’]?ve used over \d+% of your (?:session |weekly )?usage limit`, SevWarn},
	},
	session.Codex: {
		{`you'?ve hit your usage limit`, SevLimit},
		// Money (D214): an API key's quota in Codex's own words, credits run
		// out; only at a line's start (T188.5), as OpenAI's own error words
		// are in code and in the user's program's output too.
		{`^(?:stream error:? )?quota exceeded\. check your plan and billing`, SevLimit},
		{`^(?:you'?re )?out of credits`, SevLimit},
	},
	// OpenCode shows its provider's errors; the provider decides the words.
	session.OpenCode: {
		{`rate limit (?:exceeded|reached)`, SevLimit},
		{`too many requests`, SevLimit},
		{`\b429\b.*(?:rate|limit|quota|requests)`, SevLimit},
		{`quota (?:exceeded|exhausted)`, SevLimit},
		{`insufficient (?:credits|quota|balance)`, SevLimit},
		{`out of (?:credits|quota)`, SevLimit},
		// Money through its providers (D214), at a line's start (T188.5).
		{`^(?:api error\b.*)?(?:your )?credit balance is too low`, SevLimit},
		{`^(?:api error\b.*)?spend limit reached`, SevLimit},
	},
}

// Set is the compiled patterns of every agent.
type Set map[session.AgentID][]Pattern

// Compile builds the pattern set from the defaults and the user's config:
// per-agent `patterns` are added (or replace the defaults with
// replace_default_patterns = true).
func Compile(cfg *config.Config) (Set, error) {
	set := Set{}
	for _, id := range session.AllAgents {
		ac := cfg.Agent(string(id))
		var specs []Spec
		if !ac.ReplaceDefaultPatterns {
			specs = append(specs, Defaults[id]...)
		}
		for _, p := range ac.Patterns {
			specs = append(specs, Spec{Re: p.Re, Severity: Severity(p.Severity)})
		}
		n := map[Severity]int{}
		for _, sp := range specs {
			re, err := config.CompilePattern(sp.Re)
			if err != nil {
				return nil, fmt.Errorf("agents.%s.patterns: %w", id, err)
			}
			n[sp.Severity]++
			set[id] = append(set[id], Pattern{ID: fmt.Sprintf("%s.%s.%d", id, sp.Severity, n[sp.Severity]), Re: re, Severity: sp.Severity})
		}
	}
	return set, nil
}

// Match returns the pattern that decides line: ignore patterns win over
// limit patterns, which win over warn patterns.
func (s Set) Match(id session.AgentID, line string) (Pattern, bool) {
	var best *Pattern
	rank := map[Severity]int{SevIgnore: 3, SevLimit: 2, SevWarn: 1}
	for i := range s[id] {
		p := &s[id][i]
		if (best == nil || rank[p.Severity] > rank[best.Severity]) && p.Re.MatchString(line) {
			best = p
		}
	}
	if best == nil {
		return Pattern{}, false
	}
	return *best, true
}
