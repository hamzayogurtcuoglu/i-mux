package phone

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// envEngine is a managingEngine with the desktop's environments (D194), an
// agent and a terminal that run with one, and a pane to start agents in.
type envEngine struct {
	managingEngine
	envs []string
}

func (e *envEngine) Projects(context.Context) ([]Project, error) {
	return []Project{{
		Name: "api", Session: "api-1", Pane: "%9",
		Agents: []Agent{{Pane: "%1", CLI: "claude", State: "idle", Env: "glm"}, {Pane: "%2", CLI: "codex"}},
		Shells: []Shell{{Pane: "%5", Cmd: "zsh", Env: "glm"}},
	}}, nil
}

func (e *envEngine) Envs(context.Context) ([]string, error) { return e.envs, nil }

// TestEnvs (D194): the owner's phone with control is told it may use
// environments, lists them by name, sees the one each pane runs with, and
// applies or removes one on an agent's or a terminal's pane; everything
// else is refused before the engine is asked.
func TestEnvs(t *testing.T) {
	eng := &envEngine{envs: []string{"glm", "work"}}
	p, st := newPhone(t, eng)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, code := p.events(ctx)
	if code != 200 {
		t.Fatalf("events: %d", code)
	}
	if hello := next(t, ch, "hello"); hello["envs"] != true {
		t.Fatalf("hello: %v", hello)
	}
	b, _ := json.Marshal(next(t, ch, "agents")["projects"])
	if !strings.Contains(string(b), `{"cli":"claude","env":"glm","pane":"%1","state":"idle"}`) || !strings.Contains(string(b), `{"cmd":"zsh","env":"glm","pane":"%5"}`) {
		t.Fatalf("the agents' environments: %s", b)
	}
	if code, m := p.reply(map[string]any{"op": "envs"}); code != 200 || fmt.Sprint(m["envs"]) != "[glm work]" {
		t.Fatalf("envs: %d %v", code, m)
	}

	for _, c := range []map[string]any{
		{"op": "act", "act": "env", "pane": "%2", "name": "work"},
		{"op": "act", "act": "env", "pane": "%1"},
		{"op": "act", "act": "env", "pane": "%5", "name": "glm"},
	} {
		if code := p.cmd(c); code != http.StatusNoContent {
			t.Fatalf("%v: %d", c, code)
		}
	}
	want := []Action{{Op: "env", Pane: "%2", Name: "work"}, {Op: "env", Pane: "%1"}, {Op: "env", Pane: "%5", Name: "glm"}}
	if fmt.Sprint(eng.acts) != fmt.Sprint(want) {
		t.Fatalf("acts:\n%v\nwant\n%v", eng.acts, want)
	}

	for why, c := range map[string]struct {
		cmd  map[string]any
		code int
	}{
		"deleted meanwhile":  {map[string]any{"op": "act", "act": "env", "pane": "%1", "name": "gone"}, http.StatusUnprocessableEntity},
		"a path":             {map[string]any{"op": "act", "act": "env", "pane": "%1", "name": "../config"}, http.StatusBadRequest},
		"a flag":             {map[string]any{"op": "act", "act": "env", "pane": "%1", "name": "--yes"}, http.StatusBadRequest},
		"upper case":         {map[string]any{"op": "act", "act": "env", "pane": "%1", "name": "GLM"}, http.StatusBadRequest},
		"two words":          {map[string]any{"op": "act", "act": "env", "pane": "%1", "name": "glm work"}, http.StatusBadRequest},
		"not a listed pane":  {map[string]any{"op": "act", "act": "env", "pane": "%8", "name": "glm"}, http.StatusNotFound},
		"the No agents pane": {map[string]any{"op": "act", "act": "env", "pane": "%9", "name": "glm"}, http.StatusNotFound},
		"no pane":            {map[string]any{"op": "act", "act": "env", "name": "glm"}, http.StatusBadRequest},
	} {
		if code := p.cmd(c.cmd); code != c.code {
			t.Errorf("%s: %d, want %d", why, code, c.code)
		}
	}
	if len(eng.acts) != 3 {
		t.Fatalf("acts after the refusals: %v", eng.acts)
	}

	// Made read only while connected: a new hello without envs, and both
	// refused.
	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if hello := next(t, ch, "hello"); hello["envs"] != nil || hello["read_only"] != true {
		t.Fatalf("a read-only hello: %v", hello)
	}
	if code, _ := p.reply(map[string]any{"op": "envs"}); code != http.StatusForbidden {
		t.Errorf("a read-only phone's envs: %d", code)
	}
	if code := p.cmd(map[string]any{"op": "act", "act": "env", "pane": "%1", "name": "glm"}); code != http.StatusForbidden {
		t.Errorf("a read-only phone's env: %d", code)
	}
	if len(eng.acts) != 3 {
		t.Fatalf("a read-only phone acted: %v", eng.acts)
	}
}

// TestEnvsGuest (D194, D160): a guest is never told of environments: no
// envs in hello, none on its agents, and both refused, with control too.
func TestEnvsGuest(t *testing.T) {
	eng := &envEngine{envs: []string{"glm"}}
	st := &Store{Dir: t.TempDir()}
	s := &Server{Store: st, Engine: eng, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond}
	g := pairGuest(t, s)
	if err := st.SetReadOnly(g.id, false); err != nil {
		t.Fatal(err)
	}
	code, ms := g.pollOnce(true, "")
	if code != 200 || len(ms) < 2 {
		t.Fatalf("poll %d %v", code, kinds(ms))
	}
	if ms[0]["envs"] != nil || ms[0]["guest"] != true {
		t.Errorf("a guest's hello: %v", ms[0])
	}
	if b, _ := json.Marshal(ms[1]["projects"]); strings.Contains(string(b), "glm") || strings.Contains(string(b), `"env"`) {
		t.Errorf("a guest's projects: %s", b)
	}
	if code, _ := g.reply(map[string]any{"op": "envs"}); code != http.StatusForbidden {
		t.Errorf("a guest's envs: %d", code)
	}
	if code := g.cmd(map[string]any{"op": "act", "act": "env", "pane": "%1", "name": "glm"}); code != http.StatusForbidden {
		t.Errorf("a guest's env: %d", code)
	}
	if len(eng.acts) != 0 {
		t.Fatalf("a guest acted: %v", eng.acts)
	}
}

// TestNoEnvs: an engine without environments offers none and refuses
// both, as an engine without actions refuses act.
func TestNoEnvs(t *testing.T) {
	p, _ := newPhone(t, &managingEngine{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, _ := p.events(ctx)
	if hello := next(t, ch, "hello"); hello["envs"] != nil {
		t.Fatalf("envs without an Enver: %v", hello)
	}
	if code, _ := p.reply(map[string]any{"op": "envs"}); code != http.StatusNotImplemented {
		t.Errorf("envs: %d", code)
	}
	if code := p.cmd(map[string]any{"op": "act", "act": "env", "pane": "%1", "name": "glm"}); code != http.StatusNotImplemented {
		t.Errorf("env: %d", code)
	}
}
