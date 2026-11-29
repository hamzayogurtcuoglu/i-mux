package watch

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/clock"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/limits"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// fakeServer answers the detector's two execs.
type fakeServer struct {
	clients  string            // list-clients rows
	panes    string            // list-panes rows
	screens  map[string]string // pane → capture
	screensE map[string]string // pane → capture with colors (capture-pane -e)
	execs    [][]string
}

func (f *fakeServer) Run(_ context.Context, _ string, args []string) ([]byte, []byte, error) {
	f.execs = append(f.execs, args)
	var b strings.Builder
	for i := 0; i < len(args); i++ {
		if args[i] == "display-message" && i+2 < len(args) && strings.HasPrefix(args[i+2], engine.Delim) {
			b.WriteString(strings.ReplaceAll(args[i+2], "%%", "%") + "\n") // as the engine expands it
		}
		switch args[i] {
		case "list-clients":
			b.WriteString(f.clients)
		case "list-panes":
			b.WriteString(f.panes)
		case "capture-pane":
			// -p -e -t <pane> reads the screen with its colors (D112).
			if args[i+2] == "-e" {
				b.WriteString(f.screensE[args[i+4]])
			} else {
				b.WriteString(f.screens[args[i+4]])
			}
		}
	}
	return []byte(b.String()), nil, nil
}

func (f *fakeServer) captures() int {
	n := 0
	for _, e := range f.execs {
		for _, a := range e {
			if a == "capture-pane" {
				n++
			}
		}
	}
	return n
}

type harness struct {
	f      *fakeServer
	d      *Detector
	clk    *clock.Fixed
	events []Event
	act    bool // OnEvent's return value (prompted)
}

func newHarness(t *testing.T) *harness {
	cfg := config.Default()
	set, err := limits.Compile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{f: &fakeServer{screens: map[string]string{}}, clk: testutil.Clock(), act: true}
	h.d = &Detector{
		T:        &engine.Client{Bin: "imux-core", Socket: "t", Runner: h.f},
		Patterns: set, Cfg: cfg.Limits, Now: h.clk.Now,
		OnEvent: func(_ context.Context, ev Event, _ []Client) bool {
			h.events = append(h.events, ev)
			return h.act && ev.Severity == limits.SevLimit
		},
	}
	return h
}

func (h *harness) tick(t *testing.T) (attached bool, execs int) {
	t.Helper()
	before := len(h.f.execs)
	a, err := h.d.Tick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return a, len(h.f.execs) - before
}

func ms(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

func TestDetectorExecBudget(t *testing.T) {
	h := newHarness(t)
	start := ms(testutil.FrozenTime.Add(-time.Hour))
	h.f.panes = "%1\tclaude\t" + start + "\t0\t40\ts\n%2\t\t\t0\t40\ts\n%3\tantigravity\t" + start + "\t1\t40\ts\t0\n%4\tcodex\t" + start + "\t0\t10\ts\n"
	// No client attached: one exec, no captures.
	attached, n := h.tick(t)
	if attached || n != 1 || h.f.captures() != 0 {
		t.Fatalf("detached: attached=%v execs=%d captures=%d", attached, n, h.f.captures())
	}
	// A control-mode client does not count.
	h.f.clients = "ctl\t1\ts\t1\n"
	if attached, _ := h.tick(t); attached {
		t.Fatal("control client counted as attached")
	}
	h.f.clients += "/dev/pts/1\t0\ts\t2\n"
	attached, n = h.tick(t)
	if !attached || n != 2 {
		t.Fatalf("attached: %v, %d execs (want ≤ 2)", attached, n)
	}
	last := strings.Join(h.f.execs[len(h.f.execs)-1], " ")
	// Live agent panes only (not the shell %2, not the dead %3), bottom
	// scan_lines of the screen.
	if !strings.Contains(last, "capture-pane -p -J -t %1") || !strings.Contains(last, "capture-pane -p -J -t %4") ||
		strings.Contains(last, "%2") || strings.Contains(last, "%3") {
		t.Fatalf("capture batch: %s", last)
	}
}

// TestDetectorReapNudge: a dead pane without exit status or signal (the engine lost
// its SIGCHLD) gets a run-shell job so the engine reaps it, at most maxNudges
// times; a dead pane with a status does not.
func TestDetectorReapNudge(t *testing.T) {
	h := newHarness(t)
	start := ms(testutil.FrozenTime.Add(-time.Minute))
	nudged := func() bool {
		return strings.Contains(strings.Join(h.f.execs[len(h.f.execs)-1], " "), "run-shell -b true")
	}
	h.f.panes = "%1\tclaude\t" + start + "\t1\t40\ts\t0\n" // dead, reaped (status 0)
	if _, n := h.tick(t); n != 1 || nudged() {
		t.Fatalf("reaped pane: %d execs, %q", n, h.f.execs[len(h.f.execs)-1])
	}
	h.f.panes = "%1\tclaude\t" + start + "\t1\t40\ts\t\n" // dead, not reaped
	for i := 1; i <= maxNudges; i++ {
		if _, n := h.tick(t); n != 2 || !nudged() {
			t.Fatalf("tick %d: %d execs, %q", i, n, h.f.execs[len(h.f.execs)-1])
		}
	}
	if _, n := h.tick(t); n != 1 {
		t.Fatalf("nudged more than %d times", maxNudges)
	}
	// Reaped, then dead again (respawned and exited): nudged again.
	h.f.panes = "%1\tclaude\t" + start + "\t0\t40\ts\t\n"
	h.tick(t)
	h.f.panes = "%1\tclaude\t" + start + "\t1\t40\ts\t\n"
	if h.tick(t); !nudged() {
		t.Fatal("not nudged after a new death")
	}
}

func TestDetectorGuards(t *testing.T) {
	h := newHarness(t)
	now := testutil.FrozenTime
	h.f.clients = "/dev/pts/1\t0\tproj\t1\n"
	h.f.panes = "%1\tclaude\t" + ms(now.Add(-time.Hour)) + "\t0\t30\tproj\n"
	limitLine := "│ 5-hour limit reached ∙ resets 3pm │"
	h.f.screens["%1"] = "working...\n" + limitLine + "\n"
	h.tick(t)
	if len(h.events) != 1 || h.events[0].Severity != limits.SevLimit || h.events[0].Text != "5-hour limit reached ∙ resets 3pm" ||
		h.events[0].Pane != "%1" || h.events[0].Session != "proj" || h.events[0].PatternID == "" {
		t.Fatalf("first event %+v", h.events)
	}
	// Same screen: skipped by hash. Redrawn screen with the same line: seen.
	h.tick(t)
	h.f.screens["%1"] = "spinner ⠋\n" + limitLine + "\n"
	h.tick(t)
	if len(h.events) != 1 {
		t.Fatalf("repeat line prompted again: %+v", h.events)
	}
	// A different limit line during the cooldown: no prompt; a warn line
	// still reaches the status bar.
	h.clk.Set(now.Add(5 * time.Minute))
	h.f.screens["%1"] = "Weekly limit reached ∙ resets Nov 8, 9am\nApproaching weekly limit\n"
	h.tick(t)
	if len(h.events) != 2 || h.events[1].Severity != limits.SevWarn {
		t.Fatalf("cooldown: %+v", h.events)
	}
	// After the cooldown a new limit line prompts again.
	h.clk.Set(now.Add(11 * time.Minute))
	h.f.screens["%1"] = "Opus weekly limit reached ∙ resets 3pm\n"
	h.tick(t)
	if len(h.events) != 3 || h.events[2].Severity != limits.SevLimit {
		t.Fatalf("after cooldown: %+v", h.events)
	}
	// The ignore pattern never fires.
	h.f.screens["%1"] = "Claude Opus limit reached, now using Sonnet 4\n"
	h.clk.Set(now.Add(30 * time.Minute))
	h.tick(t)
	if len(h.events) != 3 {
		t.Fatalf("ignore pattern fired: %+v", h.events[3:])
	}
}

func TestDetectorGraceAndNewRun(t *testing.T) {
	h := newHarness(t)
	now := testutil.FrozenTime
	h.f.clients = "/dev/pts/1\t0\tproj\t1\n"
	// A resumed session re-renders an old limit message 5 s after start.
	h.f.panes = "%1\tclaude\t" + ms(now.Add(-5*time.Second)) + "\t0\t30\tproj\n"
	line := "5-hour limit reached ∙ resets 3pm"
	h.f.screens["%1"] = line + "\n"
	h.tick(t)
	h.clk.Set(now.Add(time.Minute)) // grace over, line still on screen
	h.f.screens["%1"] = line + "\nmore output\n"
	h.tick(t)
	if len(h.events) != 0 {
		t.Fatalf("message within grace prompted: %+v", h.events)
	}
	// A new run in the same pane (new @imux_start) has a fresh seen-set.
	h.f.panes = "%1\tantigravity\t" + ms(now.Add(-time.Minute)) + "\t0\t30\tproj\n"
	h.f.screens["%1"] = "Usage limit reached for gemini-2.5-pro.\n"
	h.act = false
	h.tick(t)
	if len(h.events) != 1 || h.events[0].Agent != "antigravity" {
		t.Fatalf("new run: %+v", h.events)
	}
	// The pane closes: its state is dropped.
	h.f.panes = ""
	h.tick(t)
	if len(h.d.hashes) != 0 || len(h.d.seen) != 0 {
		t.Fatalf("state kept for gone panes: %v %v", h.d.hashes, h.d.seen)
	}
}

func TestLastLines(t *testing.T) {
	if got := strings.Join(lastLines("a\nb\nc\nd\n\n   \n\n", 2), ","); got != "c,d" {
		t.Fatalf("got %q", got)
	}
	if got := strings.Join(lastLines("x\n", 25), ","); got != "x" {
		t.Fatalf("got %q", got)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"\x1b[31m│ 5-hour limit reached ∙ resets 3pm │\x1b[0m": "5-hour limit reached ∙ resets 3pm",
		"  ⎿  You've hit your usage limit.   ":                 "You've hit your usage limit.",
		"> fix   the  bug":                                     "fix the bug",
		"────────":                                             "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestDetectorWork: only the agent at work makes its pane "working": not
// the watcher meeting the pane (a restarted watcher keeps the last one's
// times), not a quiet pane resized or its redraw after that, not the user
// typing in the agent's input, and for an agent that says when it works
// (Copilot here, OpenCode at the end, D78) not a screen without its busy
// line (D55: the user moving through one of its lists); its busy line on a
// still screen is work.
func TestDetectorWork(t *testing.T) {
	h := newHarness(t)
	now := testutil.FrozenTime
	h.f.clients = "/dev/pts/1\t0\tproj\t1\n"
	panes := func(w int) string {
		return "%1\tcopilot\t" + ms(now.Add(-time.Hour)) + "\t0\t6\tproj\t\t" + strconv.Itoa(w) + "\n" +
			"%2\tclaude\t" + ms(now.Add(-time.Hour)) + "\t0\t6\tproj\t\t80\n" +
			"%3\topencode\t" + ms(now.Add(-time.Hour)) + "\t0\t6\tproj\t\t80\n"
	}
	h.f.panes = panes(80)
	screen := func(progress, input string, busy bool) string {
		footer := " Autopilot · 12 KiB"
		if busy {
			footer = " Autopilot · ◉ Working · 12 KiB ctrl+c interrupt"
		}
		return "answer\n" + progress + "\n────\n❯ " + input + "\n────\n" + footer + "\n"
	}
	h.f.screens["%1"] = screen("", "", false)
	h.f.screens["%2"] = "> \n"
	h.f.screens["%3"] = "answer\n> \n"
	h.d.Seed = map[string]time.Time{"%2": now.Add(-time.Second)}
	step := func() { h.clk.Set(h.clk.Now().Add(2500 * time.Millisecond)); h.tick(t) }
	h.tick(t)
	if got := h.d.changed["%1"]; now.Sub(got) < WorkingFor {
		t.Fatalf("a pane met for the first time worked at %v", got)
	}
	if got := h.d.changed["%2"]; !got.Equal(now.Add(-time.Second)) {
		t.Fatalf("the seed was not kept: %v", got)
	}
	working := func(p string) bool { return h.clk.Now().Sub(h.d.changed[p]) < WorkingFor }

	h.f.screens["%1"] = screen("", "fix the te", false)
	step()
	if working("%1") {
		t.Fatal("typing counted as work")
	}
	h.f.panes = panes(60) // the panel opened
	h.f.screens["%1"] = screen("", "fix the t\ne", false)
	step()
	h.f.screens["%1"] = screen("", "fix the te", false) // the agent redraws
	step()
	if working("%1") {
		t.Fatal("a resize counted as work")
	}
	// The user moves through one of Copilot's lists: above the input too.
	h.f.screens["%1"] = screen("▸ Current session\n  Issue\n  Pull request", "#", false)
	step()
	h.f.screens["%1"] = screen("  Current session\n▸ Issue\n  Pull request", "#", false)
	step()
	if working("%1") {
		t.Fatal("moving through a list counted as work")
	}
	h.f.screens["%1"] = screen("⠋ Thinking", "", true)
	step()
	if !working("%1") {
		t.Fatal("the agent at work did not count")
	}
	h.f.panes = panes(80) // resized while working: still at work
	h.f.screens["%1"] = screen("⠙ Thinking", "", true)
	step()
	if !working("%1") {
		t.Fatal("work during a resize was lost")
	}
	step() // a long tool call: the screen stays, saying it works
	step()
	if !working("%1") {
		t.Fatal("a still screen with the busy line stopped counting")
	}
	h.f.screens["%1"] = screen("done", "", false)
	step()
	step()
	if working("%1") {
		t.Fatal("still working after the busy line went")
	}
	// OpenCode says it too (D78): its screen changing is work only with
	// its footer's "esc interrupt".
	h.f.screens["%3"] = "answer\nmore\n> \n"
	step()
	if working("%3") {
		t.Fatal("OpenCode's screen changing without its footer counted as work")
	}
	h.f.screens["%3"] = "answer\nmore\n> \n ⣾ esc interrupt\n"
	step()
	if !working("%3") {
		t.Fatal("OpenCode at work did not count")
	}
}
