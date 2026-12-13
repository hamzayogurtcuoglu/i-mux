package plugin

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const eventsManifest = `id = "ev"
name = "Ev"
version = "1.0.0"

[[on]]
event = "agent.done"
run = ["python3", "${IMUX_PLUGIN_DIR}/done.py"]

[[on]]
event = "agent.done"
run = ["python3", "second.py"]

[[on]]
event = "limit.hit"
run = ["python3", "limit.py"]
`

// fakeRun records the runs of an EventRunner; block holds each run until
// it is closed.
type fakeRun struct {
	mu    sync.Mutex
	runs  []string
	stdin []Event
	env   [][]string
	dirs  []string
	block chan struct{}
}

func (f *fakeRun) run(_ context.Context, argv, env []string, dir string, in io.Reader, _, label string, timeout time.Duration) Outcome {
	b, _ := io.ReadAll(in)
	var ev Event
	_ = json.Unmarshal(b, &ev)
	f.mu.Lock()
	f.runs = append(f.runs, label+" "+strings.Join(argv, " ")+" "+timeout.String())
	f.stdin, f.env, f.dirs = append(f.stdin, ev), append(f.env, env), append(f.dirs, dir)
	f.mu.Unlock()
	if f.block != nil {
		<-f.block
	}
	return Outcome{}
}

// TestEventRunner (D190): an event runs the enabled plugins' entries for
// it, the event as JSON on stdin, with D190's variables, stopped after 60
// s; an entry still running drops the next event (logged); a disabled
// plugin runs nothing.
func TestEventRunner(t *testing.T) {
	s := testStore(t)
	dir := pluginDir(t, eventsManifest)
	if _, err := s.Link(dir); err != nil {
		t.Fatal(err)
	}
	f := &fakeRun{}
	x := &EventRunner{Store: func() *Store { return s }, Bin: "/bin/imux", Run: f.run}
	if !x.Wants(EventAgentDone) || !x.Wants(EventLimitHit) || x.Wants(EventProjectOpen) {
		t.Fatal("Wants")
	}
	ev := Event{Kind: EventAgentDone, Pane: "%1", Agent: "claude", Project: t.TempDir(), Session: "proj-1", At: "2026-12-13T10:00:00Z"}
	x.Fire(ev)
	x.Wait()
	slices.Sort(f.runs)
	want := []string{"on agent.done python3 " + dir + "/done.py 1m0s", "on agent.done python3 second.py 1m0s"}
	if !slices.Equal(f.runs, want) {
		t.Fatalf("runs %q, want %q", f.runs, want)
	}
	if f.stdin[0] != ev || f.dirs[0] != ev.Project {
		t.Errorf("stdin %+v in %s", f.stdin[0], f.dirs[0])
	}
	for _, kv := range []string{"IMUX_PANE=%1", "IMUX_SESSION=proj-1", "IMUX_PROJECT=" + ev.Project, "IMUX_PLUGIN_ID=ev", "IMUX_BIN=/bin/imux"} {
		if !slices.Contains(f.env[0], kv) {
			t.Errorf("env lacks %q", kv)
		}
	}
	// One run per entry at a time: the second event finds both running.
	f.runs, f.block = nil, make(chan struct{})
	x.Fire(ev)
	time.Sleep(50 * time.Millisecond)
	x.Fire(ev)
	close(f.block)
	x.Wait()
	if len(f.runs) != 2 {
		t.Errorf("%d runs, want 2 (the second event dropped): %q", len(f.runs), f.runs)
	}
	if b, _ := os.ReadFile(s.LogFile("ev")); strings.Count(string(b), "on agent.done: dropped, the last run has not ended") != 2 {
		t.Errorf("the drops are not logged:\n%s", b)
	}
	// Done: they run again.
	f.runs, f.block = nil, nil
	x.Fire(ev)
	x.Wait()
	if len(f.runs) != 2 {
		t.Errorf("after the runs ended: %q", f.runs)
	}
	// A disabled plugin runs nothing.
	if err := s.SetEnabled("ev", false); err != nil {
		t.Fatal(err)
	}
	f.runs = nil
	x.Fire(ev)
	x.Wait()
	if len(f.runs) != 0 || x.Wants(EventAgentDone) {
		t.Errorf("a disabled plugin ran: %q", f.runs)
	}
}

// TestProjects: the sessions of the first look were open before; a
// session that appears after is new, once.
func TestProjects(t *testing.T) {
	var pr Projects
	if got := pr.New([]string{"a", "a", "b"}); len(got) != 0 {
		t.Errorf("first look: %q", got)
	}
	if got := pr.New([]string{"a", "b", "c", "c"}); !slices.Equal(got, []string{"c"}) {
		t.Errorf("c opened: %q", got)
	}
	if got := pr.New([]string{"a", "c"}); len(got) != 0 {
		t.Errorf("b closed: %q", got)
	}
	if got := pr.New([]string{"a", "b", "c"}); !slices.Equal(got, []string{"b"}) {
		t.Errorf("b again: %q", got)
	}
}
