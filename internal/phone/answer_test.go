package phone

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// answerEngine is a statesEngine whose agents may show a permission prompt
// (D137): its hash, and the answers pressed.
type answerEngine struct {
	statesEngine
	hash    string
	answers []string
}

func (e *answerEngine) PromptHash(context.Context, string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.hash, nil
}

func (e *answerEngine) Answer(_ context.Context, pane, cli string, yes bool, hash string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if hash != e.hash {
		return ErrPromptChanged
	}
	e.answers = append(e.answers, pane+"|"+cli+"|"+map[bool]string{true: "yes", false: "no"}[yes])
	return nil
}

// TestNotifyFinished (D137): an agent that worked DoneAfter and stopped is
// pushed once; a short run is not, nor a phone that turned it off.
func TestNotifyFinished(t *testing.T) {
	svc := &pushService{}
	ps := httptest.NewTLSServer(svc)
	defer ps.Close()
	letPushHost(t, ps.URL)
	eng := &answerEngine{statesEngine: statesEngine{state: map[string]string{"%1": "idle", "%2": "idle"}}}
	p, st := newPhone(t, eng)
	v, err := st.VAPID()
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(1_800_000_000, 0)
	s := &Server{Store: st, Engine: eng, Vapid: v, PushClient: ps.Client(), Now: func() time.Time { return clock }}
	ctx := context.Background()
	br, sub := newBrowser(t, ps.URL+"/push/abc")
	sub.Lang = "tr"
	if err := st.SetPush(p.id, &sub); err != nil {
		t.Fatal(err)
	}
	last := s.notifyOnce(ctx, nil)

	run := func(d time.Duration) {
		eng.set("%1", "working")
		last = s.notifyOnce(ctx, last)
		clock = clock.Add(d)
		eng.set("%1", "idle")
		last = s.notifyOnce(ctx, last)
	}
	run(10 * time.Second)
	if svc.count() != 0 {
		t.Fatal("a short run was pushed")
	}
	run(DoneAfter + time.Second)
	if svc.count() != 1 {
		t.Fatalf("pushes: %d, want 1", svc.count())
	}
	var n Notification
	if err := json.Unmarshal(br.open(t, svc.bodies[0]), &n); err != nil {
		t.Fatal(err)
	}
	if n.Title != "Claude · api" || n.Body != "işini bitirdi" || n.Pane != "%1" || len(n.Actions) != 0 {
		t.Fatalf("finished: %+v", n)
	}

	sub.NoDone = true
	if err := st.SetPush(p.id, &sub); err != nil {
		t.Fatal(err)
	}
	run(DoneAfter + time.Second)
	if svc.count() != 1 {
		t.Fatal("pushed with no_done")
	}
}

// TestNotifyActions (D137): a prompt's push carries its hash and Allow and
// Deny, but not to a locked phone or one that only watches.
func TestNotifyActions(t *testing.T) {
	svc := &pushService{}
	ps := httptest.NewTLSServer(svc)
	defer ps.Close()
	letPushHost(t, ps.URL)
	eng := &answerEngine{statesEngine: statesEngine{state: map[string]string{"%1": "working", "%2": "idle"}}, hash: "9f"}
	p, st := newPhone(t, eng)
	v, err := st.VAPID()
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st, Engine: eng, Vapid: v, PushClient: ps.Client()}
	ctx := context.Background()
	br, sub := newBrowser(t, ps.URL+"/push/abc")
	if err := st.SetPush(p.id, &sub); err != nil {
		t.Fatal(err)
	}
	last := s.notifyOnce(ctx, nil)
	block := func() Notification {
		t.Helper()
		eng.set("%1", "blocked")
		last = s.notifyOnce(ctx, last)
		eng.set("%1", "working")
		last = s.notifyOnce(ctx, last)
		var n Notification
		if err := json.Unmarshal(br.open(t, svc.bodies[svc.count()-1]), &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	n := block()
	if n.Prompt != "9f" || len(n.Actions) != 2 || n.Actions[0].Action != "yes" || n.Actions[1].Title != "Deny" || n.Answered["yes"] != "Allowed" {
		t.Fatalf("a prompt's push: %+v", n)
	}
	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if n := block(); n.Prompt != "" || len(n.Actions) != 0 {
		t.Fatalf("a watching phone got actions: %+v", n)
	}
	if err := st.SetReadOnly(p.id, false); err != nil {
		t.Fatal(err)
	}
	if err := st.update(p.id, func(d *Device) { d.Lock = &Passkey{ID: "x"} }); err != nil {
		t.Fatal(err)
	}
	if n := block(); n.Prompt != "" || len(n.Actions) != 0 {
		t.Fatalf("a locked phone got actions: %+v", n)
	}
}

// TestAnswer (D137): the answer op presses Allow or Deny on an agent's
// prompt only while it is the one of that hash; never from a phone that
// only watches, nor on a pane that is no agent.
func TestAnswer(t *testing.T) {
	eng := &answerEngine{statesEngine: statesEngine{state: map[string]string{"%1": "blocked", "%2": "idle"}}, hash: "9f"}
	p, st := newPhone(t, eng)
	yes, no := true, false
	if code := p.cmd(map[string]any{"op": "answer", "pane": "%1", "yes": yes, "prompt": "9f"}); code != http.StatusNoContent {
		t.Fatalf("allow: %d", code)
	}
	if code := p.cmd(map[string]any{"op": "answer", "pane": "%2", "yes": no, "prompt": "9f"}); code != http.StatusNoContent {
		t.Fatalf("deny: %d", code)
	}
	if got := eng.answers; len(got) != 2 || got[0] != "%1|claude|yes" || got[1] != "%2|codex|no" {
		t.Fatalf("answers: %v", got)
	}
	for why, c := range map[string]struct {
		cmd  map[string]any
		code int
	}{
		"another prompt": {map[string]any{"op": "answer", "pane": "%1", "yes": yes, "prompt": "aa"}, http.StatusConflict},
		"no yes":         {map[string]any{"op": "answer", "pane": "%1", "prompt": "9f"}, http.StatusBadRequest},
		"no hash":        {map[string]any{"op": "answer", "pane": "%1", "yes": yes}, http.StatusBadRequest},
		"no agent":       {map[string]any{"op": "answer", "pane": "%9", "yes": yes, "prompt": "9f"}, http.StatusNotFound},
	} {
		if code := p.cmd(c.cmd); code != c.code {
			t.Errorf("%s: %d, want %d", why, code, c.code)
		}
	}
	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if code := p.cmd(map[string]any{"op": "answer", "pane": "%1", "yes": yes, "prompt": "9f"}); code != http.StatusForbidden {
		t.Fatalf("a watching phone answered: %d", code)
	}
	if len(eng.answers) != 2 {
		t.Fatalf("answers after refusals: %v", eng.answers)
	}
}
