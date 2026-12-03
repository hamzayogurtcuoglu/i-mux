package workspace

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/launch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
)

func paneRow(p *Pane) string {
	return strings.Join([]string{p.ID, string(p.Agent), "1762300000000", p.CWD, p.CWD, "", "0", "proj", "@1", "node", "", "", p.Trail.String()}, "\t") + "\n"
}

// TestSwitchResumesWithDelta (T6.3): switching back to an agent that ran in
// the pane resumes its session with a delta; the full handoff is the
// fallback; --no-resume starts a new session.
func TestSwitchResumesWithDelta(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, f, h := testWS(t)
	w.SetBins(map[session.AgentID]agent.Resolved{
		"claude": {Agent: "claude", Installed: true, Path: "/opt/bin/claude", PathEnv: "/opt/bin"},
		"codex":  {Agent: "codex", Installed: true, Path: "/opt/bin/codex", PathEnv: "/opt/bin"},
	})
	tr, _ := multiHop(t, h)
	p := &Pane{ID: "%1", Agent: "codex", CWD: h.Project, Trail: tr}
	f.replies["display-message"] = paneRow(p)
	f.replies["list-panes"] = paneRow(p)
	finder := sources.New(config.Default())
	res, err := w.Switch(context.Background(), finder, SwitchReq{Pane: "%1", To: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Resumed || !res.Delta || res.Runes == 0 {
		t.Fatalf("result %+v", res)
	}
	var respawn []string
	for _, c := range f.calls {
		if slices.Contains(c, "respawn-pane") {
			respawn = c
		}
	}
	joined := strings.Join(respawn, " ")
	var spec, fallback string
	for i, a := range respawn {
		if a == "__exec" {
			spec = respawn[i+1]
		}
		if a == OptFallback && i+1 < len(respawn) {
			fallback = respawn[i+1]
		}
	}
	if spec == "" || fallback == "" || strings.Contains(joined, "-u -t %1 "+OptFallback) {
		t.Fatalf("respawn batch lacks the spec or the fallback: %s", joined)
	}
	s, err := launch.Read(spec, false)
	if err != nil {
		t.Fatal(err)
	}
	// The agent gets a short message; the delta itself is in the file.
	if len(s.Args) != 4 || !strings.HasPrefix(s.Args[0], "--add-dir=") || s.Args[1] != "--resume" || s.Args[2] != claudeA ||
		!strings.Contains(s.Args[3], "Welcome back") || strings.Count(s.Args[3], "\n") != 2 {
		t.Fatalf("resume argv %.300q", s.Args)
	}
	lines := strings.Split(s.Args[3], "\n")
	delta, err := os.ReadFile(lines[2])
	if err != nil || s.Args[0] != "--add-dir="+filepath.Dir(lines[2]) {
		t.Fatalf("handoff file %q: %v", lines[2], err)
	}
	if !strings.Contains(string(delta), "codex wrote the tests") || strings.Contains(string(delta), "claude original task") {
		t.Fatalf("delta %.300q", delta)
	}
	fb, err := launch.Read(fallback, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(fb.Args) != 4 || fb.Args[1] != "--session-id" || !strings.HasPrefix(fb.Args[3], "[i-mux handoff · Codex CLI → Claude Code") || fb.Pane != "%1" {
		t.Fatalf("fallback argv %.200q", fb.Args)
	}
	if !strings.Contains(joined, `"r":true`) || !strings.Contains(joined, `"id":"`+claudeA+`"`) {
		t.Fatalf("trail entry of the resume: %s", joined)
	}

	// --no-resume: a new session with the full handoff, no fallback.
	f.calls = nil
	res, err = w.Switch(context.Background(), finder, SwitchReq{Pane: "%1", To: "claude", NoResume: true})
	if err != nil || res.Resumed {
		t.Fatalf("no-resume: %+v %v", res, err)
	}
	for _, c := range f.calls {
		if slices.Contains(c, "respawn-pane") {
			if !strings.Contains(strings.Join(c, " "), "-u -t %1 "+OptFallback) {
				t.Fatalf("fallback not cleared: %q", c)
			}
		}
	}
}

// TestSwitchKeepsAnEditor (D143): an agent asked for in an editor pane (the
// Editor tab's sidebar's target: an agent's key, History's Continue in)
// opens beside it; the editor is never respawned.
func TestSwitchKeepsAnEditor(t *testing.T) {
	testutil.SkipOnWindows(t, "POSIX agent paths (/opt/bin); Windows spawns agents in the e2e suite")
	w, f, h := testWS(t)
	row := strings.Join([]string{"%5", "", "1762300000000", h.Project, h.Project, "Editor", "0", "proj", "@1", "imux", "", "", "", "editor"}, "\t") + "\n"
	f.replies["display-message"] = row
	f.replies["list-panes"] = row
	f.replies["split-window"] = "%8\n"
	if _, err := w.Switch(context.Background(), sources.New(config.Default()), SwitchReq{Pane: "%5", To: "claude"}); err != nil {
		t.Fatal(err)
	}
	respawned, split := false, false
	for _, c := range f.calls {
		line := strings.Join(c, " ")
		respawned = respawned || strings.Contains(line, "respawn-pane")
		split = split || strings.Contains(line, "split-window")
	}
	if respawned || !split {
		t.Errorf("respawned %v, split %v: %q", respawned, split, f.calls)
	}
}
