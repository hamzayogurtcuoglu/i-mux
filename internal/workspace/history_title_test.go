package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session/claude"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestHistoryTitles (D208): History lists a conversation by the user's
// name, else the title Claude Code gave it, else its first request; a
// name i-mux gave a fork gives way to the agent's title.
func TestHistoryTitles(t *testing.T) {
	w, _, h := testWS(t)
	forkBins(w)
	f := sources.New(config.Default())
	ids := map[string]string{
		"named":   "11111111-0000-4000-8000-000000000001",
		"titled":  "22222222-0000-4000-8000-000000000002",
		"plain":   "33333333-0000-4000-8000-000000000003",
		"default": "44444444-0000-4000-8000-000000000004",
	}
	titles := map[string]string{"named": "AI one", "titled": "Login redirect", "default": "Forked work"}
	i := 0
	for k, id := range ids {
		i++
		at := testutil.FrozenTime.Add(-time.Duration(i) * time.Minute)
		writeClaudeSession(t, h, id, "first request of "+k, at)
		if ti := titles[k]; ti != "" {
			p := filepath.Join(h.Claude, "projects", claude.EncodeCWD(h.Project), id+".jsonl")
			fh, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = fh.WriteString(`{"type":"ai-title","aiTitle":"` + ti + `","sessionId":"` + id + `"}` + "\n")
			_ = fh.Close()
			testutil.Touch(t, p, at)
		}
	}
	if err := state.Update(func(s *state.State) error {
		s.SetName("claude:"+ids["named"], "backend fix")
		s.SetName("claude:"+ids["default"], "Claude ⑂ 2")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.st = nil
	got := map[string]string{}
	for _, c := range w.History(context.Background(), f, h.Project) {
		got[c.Ref.ID] = c.Title
	}
	for k, want := range map[string]string{
		"named":   "backend fix",
		"titled":  "Login redirect",
		"plain":   "first request of plain",
		"default": "Forked work",
	} {
		if got[ids[k]] != want {
			t.Errorf("%s: %q, want %q (all %q)", k, got[ids[k]], want, got)
		}
	}
}
