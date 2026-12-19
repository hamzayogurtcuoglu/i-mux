package watch

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestLimitPerAccount (D214, T188.1): a limit seen in a pane with 🔑 glm is
// Claude-on-GLM's: the subscription's Claude stays unlimited, and the
// reverse.
func TestLimitPerAccount(t *testing.T) {
	a, _, _ := newActor(t, "off")
	ev := limitEvent()
	ev.Env = "glm"
	if _, err := a.Record(ev); err != nil {
		t.Fatal(err)
	}
	st, _ := state.Read()
	if st.ActiveLimit("claude@glm", ev.At) == nil {
		t.Fatalf("the glm account is not limited: %v", st.Limits)
	}
	if st.ActiveLimit("claude", ev.At) != nil {
		t.Fatal("a glm limit limited the subscription's Claude")
	}
	if a.W.LimitedUntilIn("claude", "glm") == "" || a.W.LimitedUntil("claude") != "" {
		t.Fatal("LimitedUntil does not tell the accounts apart")
	}

	ev = limitEvent() // the subscription's
	if _, err := a.Record(ev); err != nil {
		t.Fatal(err)
	}
	st, _ = state.Read()
	if st.ActiveLimit("claude", ev.At) == nil || st.ActiveLimit("claude@work", ev.At) != nil {
		t.Fatalf("accounts mixed: %v", st.Limits)
	}
}

// TestSwitchTargetsOfAnAccount (D214): a pane with 🔑 glm switches to agents
// that run with glm too: Codex limited on glm is not offered there, but is
// in a pane without an environment.
func TestSwitchTargetsOfAnAccount(t *testing.T) {
	a, r, sp := newActor(t, "auto")
	withBins(a)
	a.W.Cfg.Order = []string{"claude", "codex", "antigravity"}
	_ = state.Update(func(s *state.State) error {
		s.SetLimit("codex@glm", &state.Limit{At: testutil.FrozenTime, ExpiresAt: testutil.FrozenTime.Add(time.Hour), Severity: "limit"})
		return nil
	})
	ev := limitEvent()
	ev.Env = "glm"
	a.OnEvent(context.Background(), ev, clients)
	if len(sp.args) != 1 || !strings.Contains(strings.Join(sp.args[0], " "), "switch antigravity") {
		t.Fatalf("a glm pane switched to %q, want antigravity (codex is limited on glm)", sp.args)
	}
	_ = r

	a, _, sp = newActor(t, "auto")
	withBins(a)
	a.W.Cfg.Order = []string{"claude", "codex", "antigravity"}
	_ = state.Update(func(s *state.State) error {
		s.SetLimit("codex@glm", &state.Limit{At: testutil.FrozenTime, ExpiresAt: testutil.FrozenTime.Add(time.Hour), Severity: "limit"})
		return nil
	})
	a.OnEvent(context.Background(), limitEvent(), clients)
	if len(sp.args) != 1 || !strings.Contains(strings.Join(sp.args[0], " "), "switch codex") {
		t.Fatalf("a pane without an environment switched to %q, want codex", sp.args)
	}
}
