package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
)

// fakeReq answers once answered is closed.
type fakeReq struct {
	id       string
	answered chan struct{}
	kind     string
}

func (r *fakeReq) Wait(ctx context.Context, until time.Time) *bus.Reply {
	select {
	case <-r.answered:
		rep := &bus.Reply{ID: r.id, Status: bus.StatusDone, Target: "web/codex", Text: "the cache is cold"}
		if r.kind == bus.KindTask {
			rep.Diff = " a.go | 2 +-"
		}
		return rep
	default:
	}
	if !until.IsZero() {
		select {
		case <-r.answered:
		case <-time.After(time.Until(until)):
		}
	}
	return &bus.Reply{ID: r.id, Status: bus.StatusPending, Target: "web/codex", Note: "the agent is working on it"}
}

func (r *fakeReq) Cancel(context.Context) {}

type fakeBackend struct {
	mu   sync.Mutex
	reqs []*fakeReq
	asks []bus.AskReq
}

func (f *fakeBackend) Agents(context.Context) ([]bus.Info, error) {
	return []bus.Info{
		{Pane: "%1", Address: "api/claude", Agent: "claude", Project: "api", State: "busy"},
		{Pane: "%2", Address: "web/codex", Agent: "codex", Project: "web", State: "idle"},
		{Pane: "%3", Project: "web", State: "idle"}, // a shell
	}, nil
}

func (f *fakeBackend) Ask(_ context.Context, req bus.AskReq) (Request, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asks = append(f.asks, req)
	r := &fakeReq{id: "req" + string(rune('a'+len(f.reqs))), answered: make(chan struct{}), kind: req.Kind}
	f.reqs = append(f.reqs, r)
	return r, nil
}

func (f *fakeBackend) Now() time.Time { return time.Now() }

func (f *fakeBackend) ask(i int) bus.AskReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asks[i]
}

func (f *fakeBackend) req(i int) *fakeReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[i]
}

// client talks to a server over pipes.
type client struct {
	t   *testing.T
	in  io.WriteCloser
	out *bufio.Scanner
	n   int
}

func (c *client) call(method string, params any) map[string]any {
	c.t.Helper()
	c.n++
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.n, "method": method, "params": params})
	if _, err := c.in.Write(append(b, '\n')); err != nil {
		c.t.Fatal(err)
	}
	for c.out.Scan() {
		var m map[string]any
		if err := json.Unmarshal(c.out.Bytes(), &m); err != nil {
			c.t.Fatalf("not JSON: %s", c.out.Text())
		}
		if m["id"] == float64(c.n) {
			return m
		}
	}
	c.t.Fatalf("no answer to %s", method)
	return nil
}

func (c *client) tool(name string, args map[string]any) (string, bool) {
	c.t.Helper()
	m := c.call("tools/call", map[string]any{"name": name, "arguments": args})
	res, _ := m["result"].(map[string]any)
	content, _ := res["content"].([]any)
	if len(content) != 1 {
		c.t.Fatalf("%s: %v", name, m)
	}
	return content[0].(map[string]any)["text"].(string), res["isError"] == true
}

// TestServer (D122): initialize with the client's version, the four tools,
// list_agents without the caller and shells, a question that waits too
// long gives an id and get_reply brings the answer, a task's diff stat, an
// unknown method, and a notification answered with nothing.
func TestServer(t *testing.T) {
	be := &fakeBackend{}
	s := &Server{Backend: be, Caller: "%1", CallerApp: "claude", Version: "v1.2.3"}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- s.Serve(context.Background(), inR, outW); outW.Close() }()
	c := &client{t: t, in: inW, out: bufio.NewScanner(outR)}

	init := c.call("initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "t"}})
	res := init["result"].(map[string]any)
	if res["protocolVersion"] != "2025-03-26" || res["serverInfo"].(map[string]any)["version"] != "v1.2.3" {
		t.Fatalf("initialize: %v", init)
	}
	if _, err := inW.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	tl := c.call("tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any)
	var names []string
	for _, x := range tl {
		names = append(names, x.(map[string]any)["name"].(string))
	}
	if strings.Join(names, " ") != "list_agents ask_agent delegate_task get_reply" {
		t.Fatalf("tools: %v", names)
	}

	text, isErr := c.tool("list_agents", nil)
	if isErr || !strings.Contains(text, "web/codex") || strings.Contains(text, "api/claude") || strings.Contains(text, "%3") {
		t.Fatalf("list_agents: %q", text)
	}

	text, isErr = c.tool("ask_agent", map[string]any{"target": "web/codex", "question": "why is it slow?", "wait_seconds": 0})
	if isErr || !strings.Contains(text, "not answered yet") || !strings.Contains(text, `"reqa"`) {
		t.Fatalf("a pending question: %q", text)
	}
	if a := be.ask(0); a.From != "%1" || a.FromAgent != "claude" || a.Kind != bus.KindAsk || a.Text != "why is it slow?" {
		t.Fatalf("the request: %+v", a)
	}
	close(be.req(0).answered)
	text, isErr = c.tool("get_reply", map[string]any{"id": "reqa", "wait_seconds": 10})
	if isErr || !strings.Contains(text, "Reply from web/codex") || !strings.Contains(text, "the cache is cold") {
		t.Fatalf("get_reply: %q", text)
	}

	go func() { time.Sleep(200 * time.Millisecond); close(be.req(1).answered) }()
	text, isErr = c.tool("delegate_task", map[string]any{"target": "web/codex", "task": "warm the cache", "wait_seconds": 10})
	if isErr || !strings.Contains(text, "a.go | 2 +-") {
		t.Fatalf("a task: %q", text)
	}

	if text, isErr := c.tool("ask_agent", map[string]any{"target": "web/codex"}); !isErr || !strings.Contains(text, "question") {
		t.Fatalf("no question: %q", text)
	}
	if text, isErr := c.tool("get_reply", map[string]any{"id": "nope"}); !isErr || !strings.Contains(text, "no request") {
		t.Fatalf("an unknown id: %q", text)
	}
	if m := c.call("nope/method", nil); m["error"].(map[string]any)["code"] != float64(-32601) {
		t.Fatalf("unknown method: %v", m)
	}
	inW.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
