// Package usage records the plan usage the agent CLIs report about
// themselves (ARCHITECTURE D25, D139): Claude Code's status-line input
// carries rate_limits.five_hour and .seven_day (and, behind a Claude
// gateway, .spend_limit) with used_percentage and resets_at; the user's own
// status line may show a gateway's budget instead.
package usage

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Window is one usage window.
type Window struct {
	UsedPercent float64   `json:"used_percent"`
	ResetsAt    time.Time `json:"resets_at,omitzero"`
}

// Spend is a Claude gateway's spend limit (D139). The dollars are 0 when
// the gateway does not give them.
type Spend struct {
	Window
	UsedUSD  float64 `json:"used_usd,omitempty"`
	LimitUSD float64 `json:"limit_usd,omitempty"`
	Period   string  `json:"period,omitempty"` // "daily", "weekly" or "monthly"
}

// Line is the last line the user's own status line printed with a
// percentage or an amount of money in it (D139).
type Line struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Snapshot is what an agent last reported: its windows as of At, and the
// user's own status line with its own time.
type Snapshot struct {
	At       time.Time `json:"at,omitzero"`
	FiveHour *Window   `json:"five_hour,omitempty"`
	Weekly   *Window   `json:"weekly,omitempty"`
	Spend    *Spend    `json:"spend,omitempty"`
	Line     *Line     `json:"line,omitempty"`
}

// statusline is the part of Claude Code's status-line input imux reads.
type statusline struct {
	CWD       string `json:"cwd"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
	} `json:"workspace"`
	RateLimits struct {
		FiveHour   *rawWindow `json:"five_hour"`
		SevenDay   *rawWindow `json:"seven_day"`
		SpendLimit *rawSpend  `json:"spend_limit"`
	} `json:"rate_limits"`
}

type rawWindow struct {
	UsedPercentage *float64        `json:"used_percentage"`
	ResetsAt       json.RawMessage `json:"resets_at"`
}

type rawSpend struct {
	rawWindow
	UsedUSD  float64 `json:"used_usd"`
	LimitUSD float64 `json:"limit_usd"`
	Period   string  `json:"period"`
}

// resetTime reads resets_at: unix seconds (or milliseconds), or an
// RFC 3339 string.
func resetTime(raw json.RawMessage) time.Time {
	if len(raw) == 0 || string(raw) == "null" {
		return time.Time{}
	}
	var n float64
	if json.Unmarshal(raw, &n) == nil && n > 0 {
		if n > 1e12 {
			return time.UnixMilli(int64(n))
		}
		sec, frac := math.Modf(n)
		return time.Unix(int64(sec), int64(frac*1e9))
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (w *rawWindow) window() *Window {
	if w == nil || w.UsedPercentage == nil {
		return nil
	}
	return &Window{UsedPercent: *w.UsedPercentage, ResetsAt: resetTime(w.ResetsAt)}
}

func (s *rawSpend) spend() *Spend {
	if s == nil {
		return nil
	}
	w := s.window()
	if w == nil {
		return nil
	}
	return &Spend{Window: *w, UsedUSD: s.UsedUSD, LimitUSD: s.LimitUSD, Period: s.Period}
}

// ParseClaudeStatusline reads Claude Code's status-line input. It returns
// the usage (nil when the input has no rate limits) and the session's
// folder.
func ParseClaudeStatusline(b []byte, now time.Time) (*Snapshot, string) {
	var in statusline
	if json.Unmarshal(b, &in) != nil {
		return nil, ""
	}
	dir := in.Workspace.CurrentDir
	if dir == "" {
		dir = in.CWD
	}
	rl := in.RateLimits
	s := &Snapshot{At: now, FiveHour: rl.FiveHour.window(), Weekly: rl.SevenDay.window(), Spend: rl.SpendLimit.spend()}
	if s.FiveHour == nil && s.Weekly == nil && s.Spend == nil {
		return nil, dir
	}
	return s, dir
}

// Record keeps what one status-line run saw (D139): the windows when Claude
// reported any (they replace the old ones), and the user's own line when it
// printed one worth keeping (BudgetLine). Nothing is written otherwise.
func Record(path string, s *Snapshot, line string, now time.Time) error {
	if s == nil && line == "" {
		return nil
	}
	cur := Load(path)
	if cur == nil {
		cur = &Snapshot{}
	}
	if s != nil {
		c := *s
		c.Line = cur.Line
		c.Spend = keepDollars(c.Spend, cur.Spend)
		cur = &c
	}
	if line != "" {
		cur.Line = &Line{Text: line, At: now}
	}
	return Save(path, cur)
}

// keepDollars is the new spend reading with the old one's dollars when it
// came without them for the same period (D214): Claude gives the dollars
// about every five minutes and the percentage with every reply, so most
// readings lack them.
func keepDollars(cur, old *Spend) *Spend {
	if cur == nil || old == nil || cur.UsedUSD != 0 || cur.LimitUSD != 0 || old.LimitUSD == 0 {
		return cur
	}
	if cur.ResetsAt.IsZero() || !cur.ResetsAt.Equal(old.ResetsAt) {
		return cur // a new period, or one that cannot be told: the old dollars are the last one's
	}
	c := *cur
	c.UsedUSD, c.LimitUSD = old.UsedUSD, old.LimitUSD
	if c.Period == "" {
		c.Period = old.Period
	}
	return &c
}

var escRe = regexp.MustCompile("\x1b(?:\\[[0-9;?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|[()][0-9A-Za-z]|[=>78DEHMNOc])")

// BudgetLine is the first line of a status line's output that shows a
// percentage or an amount of money, as a gateway's budget does, without
// colors and with its spaces collapsed; "" when no line does.
func BudgetLine(out []byte) string {
	for _, l := range strings.Split(escRe.ReplaceAllString(string(out), ""), "\n") {
		l = strings.Join(strings.FieldsFunc(l, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
		if strings.ContainsAny(l, "%$€£¥₺") {
			if r := []rune(l); len(r) > 200 {
				l = string(r[:199]) + "…"
			}
			return l
		}
	}
	return ""
}

// Save writes a snapshot (0600) atomically; several Claude sessions may
// write at once, so each writes its own temporary file.
func Save(path string, s *Snapshot) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(f.Name(), path)
	}
	if werr != nil {
		_ = os.Remove(f.Name())
	}
	return werr
}

// Load reads a snapshot (nil when missing).
func Load(path string) *Snapshot {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var s Snapshot
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	return &s
}

// Live is the reading without the windows that no longer hold at now
// (D139): a window whose reset time has passed is left out (its percentage
// is a past window's), as is one without a reset time once the reading is
// older than the window. It is nil when no window holds; the user's line is
// not part of it.
func (s *Snapshot) Live(now time.Time) *Snapshot {
	if s == nil {
		return nil
	}
	c := &Snapshot{At: s.At}
	if holds(s.FiveHour, s.At, 5*time.Hour, now) {
		c.FiveHour = s.FiveHour
	}
	if holds(s.Weekly, s.At, 7*24*time.Hour, now) {
		c.Weekly = s.Weekly
	}
	if s.Spend != nil && holds(&s.Spend.Window, s.At, s.Spend.length(), now) {
		c.Spend = s.Spend
	}
	if c.FiveHour == nil && c.Weekly == nil && c.Spend == nil {
		return nil
	}
	return c
}

func holds(w *Window, at time.Time, length time.Duration, now time.Time) bool {
	switch {
	case w == nil:
		return false
	case !w.ResetsAt.IsZero():
		return now.Before(w.ResetsAt)
	}
	return now.Sub(at) < length
}

// length is how long a spend limit's period lasts.
func (s *Spend) length() time.Duration {
	switch s.Period {
	case "daily":
		return 24 * time.Hour
	case "monthly":
		return 31 * 24 * time.Hour
	}
	return 7 * 24 * time.Hour
}

// UserStatusLine finds the status-line command the user configured for
// Claude Code in dir (local project settings, project, then user), or "".
func UserStatusLine(home, dir string) string {
	var files []string
	if dir != "" {
		files = append(files, filepath.Join(dir, ".claude", "settings.local.json"), filepath.Join(dir, ".claude", "settings.json"))
	}
	files = append(files, filepath.Join(home, ".claude", "settings.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var s struct {
			StatusLine *struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"statusLine"`
		}
		if json.Unmarshal(b, &s) == nil && s.StatusLine != nil && s.StatusLine.Type == "command" &&
			strings.TrimSpace(s.StatusLine.Command) != "" && !strings.Contains(s.StatusLine.Command, "__statusline") {
			return s.StatusLine.Command
		}
	}
	return ""
}
