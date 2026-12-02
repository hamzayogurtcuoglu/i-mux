// Package panel gathers the data of the limits panel (`imux limits`, §11)
// from local files only: limits detected on screen (state.json) and usage
// read from the agents' session stores.
package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/limits"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session/jsonl"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
)

// maxSessions bounds how many sessions one panel row loads.
const maxSessions = 500

// Day is usage over a calendar day.
type Day struct {
	Date     time.Time // local midnight
	Requests int       // model replies
	limits.Tokens
	Chats int
}

// StartOfDay returns local midnight of t's day.
func StartOfDay(t time.Time) time.Time {
	l := t.Local()
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.Local)
}

// AntigravityToday sums requests (model replies) and tokens of every
// Antigravity conversation, in any project, modified today in the local time
// zone.
func AntigravityToday(ctx context.Context, f *sources.Finder, now time.Time) Day {
	d := Day{Date: StartOfDay(now)}
	refs := f.Find(ctx, []session.AgentID{session.Antigravity}, session.Query{Since: d.Date, Limit: maxSessions})
	for _, r := range refs {
		if r.UpdatedAt.Before(d.Date) {
			continue
		}
		s, err := f.Load(ctx, r, time.Time{})
		if err != nil {
			continue
		}
		d.Chats++
		d.Requests += s.Usage.Replies
		d.Input += s.Usage.InputTokens
		d.Output += s.Usage.OutputTokens
		d.CacheRead += s.Usage.CacheReadTokens
		d.CacheWrite += s.Usage.CacheWriteTokens
	}
	return d
}

// Month is this calendar month's Copilot use on this computer.
type Month struct {
	Start           time.Time // local first day of the month
	PremiumRequests float64
	AICredits       float64
	Sessions        int
}

// StartOfMonth returns local midnight of the first day of t's month.
func StartOfMonth(t time.Time) time.Time {
	l := t.Local()
	return time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, time.Local)
}

// CopilotMonth sums this calendar month's use (D139): AI credits from each
// model call's session.usage_record, and premium requests as the growth of
// each session's session.usage_checkpoint / session.shutdown total since
// the month began, so a session resumed this month brings only this
// month's part. Each events.jsonl is read backwards until it leaves the
// month; no session is loaded.
func CopilotMonth(ctx context.Context, f *sources.Finder, now time.Time) Month {
	m := Month{Start: StartOfMonth(now)}
	refs := f.Find(ctx, []session.AgentID{session.Copilot}, session.Query{Since: m.Start, Limit: maxSessions})
	for _, r := range refs {
		if r.UpdatedAt.Before(m.Start) || ctx.Err() != nil {
			continue
		}
		credits, premium, ok := copilotMonthIn(eventsFile(r.Path), m.Start, now)
		if !ok {
			continue
		}
		m.Sessions++
		m.AICredits += credits
		m.PremiumRequests += premium
	}
	return m
}

var (
	usageRecordKey = []byte(`"session.usage_record"`)
	checkpointKey  = []byte(`"session.usage_checkpoint"`)
	shutdownKey    = []byte(`"session.shutdown"`)
)

// copilotUsageEvent is the part of a usage event CopilotMonth reads.
type copilotUsageEvent struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Data      struct {
		TotalPremiumRequests *float64 `json:"totalPremiumRequests"`
		Usage                struct {
			CopilotUsage struct {
				TotalNanoAiu float64 `json:"totalNanoAiu"`
			} `json:"copilotUsage"`
		} `json:"usage"`
	} `json:"data"`
}

// copilotMonthIn returns the AI credits and premium requests of one
// session's events in [from, to].
func copilotMonthIn(path string, from, to time.Time) (credits, premium float64, ok bool) {
	fh, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer fh.Close()
	fi, err := fh.Stat()
	if err != nil {
		return 0, 0, false
	}
	var nano float64
	var newest, before *float64 // the newest total, and the newest from before the month
	rv := jsonl.NewReverse(fh, fi.Size(), 0)
	for before == nil && rv.Scan() {
		line := rv.Bytes()
		if !bytes.Contains(line, usageRecordKey) && !bytes.Contains(line, checkpointKey) && !bytes.Contains(line, shutdownKey) {
			continue
		}
		var ev copilotUsageEvent
		if json.Unmarshal(line, &ev) != nil || ev.Timestamp.After(to) {
			continue
		}
		switch ev.Type {
		case "session.usage_record":
			if !ev.Timestamp.Before(from) {
				nano += ev.Data.Usage.CopilotUsage.TotalNanoAiu
			}
		case "session.usage_checkpoint", "session.shutdown":
			switch t := ev.Data.TotalPremiumRequests; {
			case t == nil:
			case ev.Timestamp.Before(from):
				before = t
			case newest == nil:
				newest = t
			}
		}
	}
	if newest != nil {
		premium = *newest
		if before != nil {
			premium = max(premium-*before, 0)
		}
	}
	return nano / 1e9, premium, true
}

// eventsFile is a Copilot session's events.jsonl (path is its folder or
// the file itself).
func eventsFile(path string) string {
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return filepath.Join(path, "events.jsonl")
	}
	return path
}

// CodexLimits returns the newest rate-limit snapshot Codex wrote (nil when
// no session has one: older Codex versions do not write it).
func CodexLimits(ctx context.Context, f *sources.Finder) *session.RateLimitSnapshot {
	refs := f.Find(ctx, []session.AgentID{session.Codex}, session.Query{Limit: 20})
	for _, r := range refs {
		s, err := f.Load(ctx, r, time.Time{})
		if err != nil {
			continue
		}
		if rl := s.Usage.RateLimits; rl != nil {
			return rl
		}
	}
	return nil
}

// CopilotQuota is Copilot's monthly plan quota as its session files last
// recorded it (quotaSnapshots.premium_interactions of a
// model.model_call_success event). Its figures are premium requests, or AI
// credits on Copilot's AI-credit billing: the snapshot does not say which.
type CopilotQuota struct {
	Entitlement float64   `json:"entitlement"` // per month; 0 when unlimited
	Used        float64   `json:"used"`
	UsedPercent float64   `json:"used_percent"`
	Unlimited   bool      `json:"unlimited,omitempty"`
	ResetsAt    time.Time `json:"resets_at,omitzero"`
	At          time.Time `json:"at"`
	// Expired is set once ResetsAt has passed: the figures are a past
	// period's (D139).
	Expired bool `json:"expired,omitempty"`
}

// CopilotQuotaNow reads the newest quota snapshot, by its own time, of
// Copilot's recent sessions (nil when none has one: newer Copilot versions
// no longer write it, D139).
func CopilotQuotaNow(ctx context.Context, f *sources.Finder) *CopilotQuota {
	var best *CopilotQuota
	for _, r := range f.Find(ctx, []session.AgentID{session.Copilot}, session.Query{Limit: 20}) {
		if best != nil && r.UpdatedAt.Before(best.At) {
			break // newest first: an older file holds no newer snapshot
		}
		if q := copilotQuotaIn(r.Path); q != nil && (best == nil || q.At.After(best.At)) {
			best = q
		}
	}
	return best
}

var quotaKey = []byte(`"quotaSnapshots"`)

// copilotQuotaIn returns the last quota snapshot of a session (its folder,
// or its events.jsonl), reading it backwards.
func copilotQuotaIn(path string) *CopilotQuota {
	fh, err := os.Open(eventsFile(path))
	if err != nil {
		return nil
	}
	defer fh.Close()
	fi, err := fh.Stat()
	if err != nil {
		return nil
	}
	rv := jsonl.NewReverse(fh, fi.Size(), 0)
	for rv.Scan() {
		if bytes.Contains(rv.Bytes(), quotaKey) {
			if q := ParseCopilotQuota(rv.Bytes()); q != nil {
				return q
			}
		}
	}
	return nil
}

// ParseCopilotQuota reads the premium_interactions snapshot of one event.
func ParseCopilotQuota(line []byte) *CopilotQuota {
	var ev struct {
		Timestamp time.Time `json:"timestamp"`
		Data      struct {
			QuotaSnapshots map[string]struct {
				Unlimited   bool     `json:"isUnlimitedEntitlement"`
				Entitlement float64  `json:"entitlementRequests"`
				Used        float64  `json:"usedRequests"`
				Remaining   *float64 `json:"remainingPercentage"`
				ResetDate   string   `json:"resetDate"`
			} `json:"quotaSnapshots"`
		} `json:"data"`
	}
	if len(line) == 0 || json.Unmarshal(line, &ev) != nil {
		return nil
	}
	p, ok := ev.Data.QuotaSnapshots["premium_interactions"]
	if !ok {
		return nil
	}
	q := &CopilotQuota{Unlimited: p.Unlimited, Used: p.Used, At: ev.Timestamp}
	if !p.Unlimited && p.Entitlement > 0 {
		q.Entitlement = p.Entitlement
		q.UsedPercent = p.Used / p.Entitlement * 100
	}
	if p.Remaining != nil && !p.Unlimited {
		q.UsedPercent = 100 - *p.Remaining
	}
	if t, err := time.Parse(time.RFC3339, p.ResetDate); err == nil {
		q.ResetsAt = t
	}
	return q
}
