//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/askbox"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestCommanderPhone (D229, T204.2): the phone's command opens a locked
// Commander. With no terminal attached its question is refused while no phone
// may answer, and waits for one that may; the phone's no does nothing. With
// the box on the computer too, the phone's yes closes it and the step runs.
func TestCommanderPhone(t *testing.T) {
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	t.Setenv("IMUX_HOME", h.Homes.Imux) // the phone's side here reads the questions as its server does
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.commander"), nil)
	agent := h.startSession("codex")
	h.run("codex", 1)
	ctx := context.Background()
	eng := &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin, CLIs: []phone.CLI{{ID: "claude", Name: "Claude", Commander: true}}}
	if err := eng.Act(ctx, phone.Action{Op: "new", Pane: agent, CLI: "claude", Commander: true}); err != nil {
		t.Fatal(err)
	}
	if argv := strings.Join(h.run("claude", 1), "\x00"); !strings.Contains(argv, "--tools\x00\x00--strict-mcp-config\x00") {
		t.Fatalf("opened from the phone it is not locked: %q", argv)
	}
	k := &commander{h: h}
	h.waitFor("the Commander listed", 10*time.Second, func() bool {
		ps, _ := eng.Projects(ctx)
		for _, p := range ps {
			for _, a := range p.Agents {
				if a.Commander {
					k.pane = a.Pane
				}
			}
		}
		return k.pane != ""
	})
	if h.paneOpt(k.pane, "#{window_id}") == h.paneOpt(agent, "#{window_id}") {
		t.Error("it halved the agent's tab")
	}
	k.line(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	closing := `{"agent":"` + agent + " codex (" + filepath.Base(h.Homes.Project) + `)"}`
	k.call("close_agent", closing)
	k.answer("no i-mux terminal open")

	// A phone locked with a passkey, and phone access on. The record says the
	// server follows the binary, so that nothing here stops this process.
	st := phone.DefaultStore()
	pend, err := st.NewPairing(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	d, err := st.Pair(pend.Token, "my phone", false, time.Now())
	if err == nil {
		err = st.SetLock(d.ID, &phone.Passkey{ID: "x"})
	}
	if err == nil {
		err = st.SetOn(true)
	}
	if err != nil {
		t.Fatal(err)
	}
	info, _ := json.Marshal(phone.Info{PID: os.Getpid(), Follows: true, Exe: h.Bin})
	testutil.WriteFile(t, filepath.Join(st.Dir, "server.json"), info)

	question := func() askbox.Pending {
		t.Helper()
		var qs []askbox.Pending
		h.waitFor("the question for the phone", 15*time.Second, func() bool { qs = eng.Questions(ctx); return len(qs) == 1 })
		if q := qs[0]; q.Pane != k.pane || !strings.Contains(strings.Join(q.Text, " "), "close codex") {
			t.Fatalf("the question %+v", q)
		}
		return qs[0]
	}
	k.call("close_agent", closing)
	q := question()
	if err := eng.AnswerQuestion(ctx, q.ID, q.Hash, askbox.Reply{N: -1, From: d.Name}); err != nil {
		t.Fatal(err)
	}
	k.answer("said no")
	if o := h.mustEngine("list-panes", "-a", "-F", "#{pane_id}"); !strings.Contains(o, agent+"\n") {
		t.Fatal("codex was closed by a no")
	}

	c, _ := h.attach(140, 40)
	h.mustEngine("select-window", "-t", k.pane)
	time.Sleep(500 * time.Millisecond)
	mark := c.Mark()
	k.call("close_agent", closing)
	c.waitScreenAfter(h, mark, "close codex", 15*time.Second)
	q = question()
	mark = c.Mark()
	if err := eng.AnswerQuestion(ctx, q.ID, q.Hash, askbox.Reply{N: 0, From: d.Name}); err != nil {
		t.Fatal(err)
	}
	k.answer(`"isError":false`)
	c.waitScreenAfter(h, mark, "Answered on my phone", 10*time.Second)
	h.waitFor("codex closed", 10*time.Second, func() bool {
		return !strings.Contains(h.mustEngine("list-panes", "-a", "-F", "#{pane_id}"), agent+"\n")
	})
	if es, _ := filepath.Glob(filepath.Join(paths.Menus(), "*.ask.json")); len(es) != 0 {
		t.Errorf("questions left behind: %v", es)
	}
}
