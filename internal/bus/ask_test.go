package bus

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// TestAskGuards (D122): never one's own pane, only agents, a task chain at
// most MaxTaskDepth deep, cross_project off, an empty text; the request
// carries its id and the caller's project.
func TestAskGuards(t *testing.T) {
	now := testutil.FrozenTime
	f := &fakeEngine{
		panes:    row("%1", "claude", "api-1", false, now) + row("%2", "", "api-1", false, now) + row("%3", "codex", "web-2", false, now),
		sessions: "api-1\t/home/test/api\nweb-2\t/home/test/web\n",
	}
	b, _ := newBus(t, f)
	ctx := context.Background()
	cases := []struct {
		req AskReq
		err error
	}{
		{AskReq{From: "%1", Target: "%1", Text: "hi"}, ErrSelf},
		{AskReq{From: "%1", Target: "%2", Text: "hi"}, ErrNotAgent},
		{AskReq{From: "%1", Target: "web/codex", Text: "  "}, ErrEmptyText},
	}
	for _, c := range cases {
		if _, err := b.Ask(ctx, c.req); !errors.Is(err, c.err) {
			t.Errorf("%+v: %v, want %v", c.req, err, c.err)
		}
	}

	r, err := b.Ask(ctx, AskReq{From: "%1", FromAgent: session.Claude, Target: "web/codex", Text: "review it", Kind: KindTask})
	if err != nil {
		t.Fatal(err)
	}
	if r.Address != "web/codex" || !r.confirm || !strings.HasPrefix(r.text, "[from claude api] ") || !strings.Contains(r.text, r.ID) || !strings.HasSuffix(r.text, " review it") {
		t.Fatalf("request: %+v %q", r, r.text)
	}

	f.options = "2\n" // the caller is a task's task already
	if _, err := b.Ask(ctx, AskReq{From: "%1", Target: "web/codex", Text: "more", Kind: KindTask}); !errors.Is(err, ErrChain) {
		t.Fatalf("a third task: %v", err)
	}
	if _, err := b.Ask(ctx, AskReq{From: "%1", Target: "web/codex", Text: "a question is fine"}); err != nil {
		t.Fatalf("a question from a task's task: %v", err)
	}
	f.options = ""

	b.W.Cfg.Bus.CrossProject = "off"
	if _, err := b.Ask(ctx, AskReq{From: "%1", Target: "web/codex", Text: "hi"}); !errors.Is(err, ErrCrossOff) {
		t.Fatalf("cross_project off: %v", err)
	}
	b.W.Cfg.Bus.CrossProject = "allow"
	if r, err := b.Ask(ctx, AskReq{From: "%1", Target: "web/codex", Text: "hi"}); err != nil || r.confirm {
		t.Fatalf("cross_project allow: %v %+v", err, r)
	}
}

// TestAnswerAfter: the last assistant text after the request's own entry,
// not an earlier answer; not found before the request is in the session.
func TestAnswerAfter(t *testing.T) {
	s := &session.Session{Entries: []session.Entry{
		{Role: session.RoleUser, Text: "an older question"},
		{Role: session.RoleAssistant, Text: "an older answer"},
	}}
	if _, found := AnswerAfter(s, "ab12cd34"); found {
		t.Fatal("found before the request")
	}
	s.Entries = append(s.Entries,
		session.Entry{Role: session.RoleUser, Text: "[from claude api] (i-mux request ab12cd34: …) why?"},
		session.Entry{Role: session.RoleAssistant, Text: "let me look"},
		session.Entry{Role: session.RoleAssistant, Text: ""},
		session.Entry{Role: session.RoleAssistant, Text: "because of the cache"},
	)
	if text, found := AnswerAfter(s, "ab12cd34"); !found || text != "because of the cache" {
		t.Fatalf("answer: %q %v", text, found)
	}
}
