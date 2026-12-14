// Package mcpserver is i-mux's MCP server (D122): over stdio, it gives an
// agent the tools to see the other live agents, ask one a question, give
// one a task and get the reply. A CLI starts it (`imux mcp serve`) in the
// agent's own pane, so it knows who is asking.
package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// Protocol versions the server speaks, newest first.
var Versions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// Backend is what the tools run on: the agent bus (tests replace it).
type Backend interface {
	Agents(ctx context.Context) ([]bus.Info, error)
	Ask(ctx context.Context, req bus.AskReq) (Request, error)
	Now() time.Time
}

// Request is a question or task on its way (bus.Request).
type Request interface {
	Wait(ctx context.Context, until time.Time) *bus.Reply
	Cancel(ctx context.Context)
}

// Waits: a tool call waits at most MaxWait for a reply, else returns an id;
// a request is given up after Lifetime.
var (
	DefaultWait = 45 * time.Second
	MaxWait     = 50 * time.Second
	Lifetime    = map[string]time.Duration{bus.KindAsk: 30 * time.Minute, bus.KindTask: 2 * time.Hour}
	// Step is how long one wait of a request's goroutine lasts.
	Step = 2 * time.Second
)

// Server is one MCP session over a pair of streams.
type Server struct {
	Backend   Backend
	Caller    string // the pane the CLI runs in (from the environment)
	CallerApp string // its agent ($IMUX_AGENT)
	Version   string // i-mux's
	// Remote is the linked computer's project the agent works on (D170);
	// nil for none, as almost always.
	Remote Remote
	// Plugins are the plugins' agent commands, each a tool (D202); nil for
	// none.
	Plugins Plugins

	mu       sync.Mutex
	requests map[string]*tracked
	out      *json.Encoder
	outMu    sync.Mutex
}

// tracked is a request the server keeps waiting on.
type tracked struct {
	mu    sync.Mutex
	last  *bus.Reply
	done  chan struct{}
	final bool
}

func (t *tracked) get() (*bus.Reply, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.last, t.final
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve reads requests from in and answers on out until in ends.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.out = json.NewEncoder(out)
	s.requests = map[string]*tracked{}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	var wg sync.WaitGroup
	defer wg.Wait()
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var m message
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			s.send(map[string]any{"jsonrpc": "2.0", "id": nil, "error": rpcError{-32700, "parse error"}})
			continue
		}
		if len(m.ID) == 0 || string(m.ID) == "null" {
			continue // a notification (initialized, cancelled): nothing to answer
		}
		// Tool calls may wait: each answers on its own.
		wg.Add(1)
		go func(m message) {
			defer wg.Done()
			res, rerr := s.handle(ctx, m)
			reply := map[string]any{"jsonrpc": "2.0", "id": m.ID}
			if rerr != nil {
				reply["error"] = rerr
			} else {
				reply["result"] = res
			}
			s.send(reply)
		}(m)
	}
	return sc.Err()
}

func (s *Server) send(v any) {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	_ = s.out.Encode(v)
}

func (s *Server) handle(ctx context.Context, m message) (any, *rpcError) {
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(m.Params, &p)
		v := Versions[0]
		if slices.Contains(Versions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "i-mux", "version": s.Version},
			"instructions":    s.instructions(),
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		list := append([]map[string]any{}, tools...)
		if s.Remote != nil {
			list = append(append([]map[string]any{}, remoteTools...), tools...)
		}
		return map[string]any{"tools": append(list, s.pluginTools()...)}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		text, isErr := s.call(ctx, p.Name, p.Arguments)
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isErr,
		}, nil
	}
	return nil, &rpcError{-32601, "method not found: " + m.Method}
}

const instructions = "i-mux runs several coding agents side by side, in any project and any CLI. " +
	"Use these tools only when your user asked you to involve another agent. A request from another " +
	"project waits for the user to deliver it."

var tools = []map[string]any{
	{
		"name":        "list_agents",
		"description": "List the other live agents i-mux runs: their address (<project>/<agent> or a name), CLI, project and whether they are idle or busy.",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
	},
	{
		"name": "ask_agent",
		"description": "Ask another live agent a question and get its answer. The target is an address from list_agents. " +
			"Waits up to wait_seconds; if the answer is not ready, returns a request id for get_reply.",
		"inputSchema": schema("question", "The question, with what the other agent needs to answer it."),
	},
	{
		"name": "delegate_task",
		"description": "Give another live agent a task (it works in its own project) and get its summary and `git diff --stat` when done. " +
			"Waits up to wait_seconds; usually returns a request id: call get_reply with it later.",
		"inputSchema": schema("task", "The task, complete and self-contained."),
	},
	{
		"name":        "get_reply",
		"description": "Get the reply to an earlier ask_agent or delegate_task by its request id, waiting up to wait_seconds.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":           map[string]any{"type": "string", "description": "The request id."},
				"wait_seconds": map[string]any{"type": "integer", "description": "How long to wait, at most 50.", "minimum": 0, "maximum": 50},
			},
			"required": []string{"id"},
		},
	},
}

func schema(field, desc string) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"target":       map[string]any{"type": "string", "description": "The agent: <project>/<agent>, a name, or an agent name, from list_agents."},
			field:          map[string]any{"type": "string", "description": desc},
			"wait_seconds": map[string]any{"type": "integer", "description": "How long to wait for the reply, at most 50.", "minimum": 0, "maximum": 50},
		},
		"required": []string{"target", field},
	}
}

// instructions are the server's: a linked computer's project first when the
// agent works on one (D170).
func (s *Server) instructions() string {
	text := instructions
	if s.Remote != nil {
		text = remoteInstructions(s.Remote.Where()) + " " + text
	}
	if len(s.pluginTools()) > 0 {
		text += " " + pluginInstructions
	}
	return text
}

const pluginInstructions = "The tools named <plugin>_<command> are the installed i-mux plugins' commands for agents " +
	"(browse_agent drives a real browser beside you that your user sees): use them when they help your task, " +
	"and call one with args [\"help\"] first to learn its commands."

// call runs a tool: its text, and whether it is an error.
func (s *Server) call(ctx context.Context, name string, args map[string]any) (string, bool) {
	if out, isErr, ok := s.callRemote(ctx, name, args); ok {
		return out, isErr
	}
	if out, isErr, ok := s.callPlugin(ctx, name, args); ok {
		return out, isErr
	}
	str := func(k string) string { v, _ := args[k].(string); return strings.TrimSpace(v) }
	wait := DefaultWait
	if n, ok := args["wait_seconds"].(float64); ok {
		wait = min(max(time.Duration(n)*time.Second, 0), MaxWait)
	}
	switch name {
	case "list_agents":
		return s.list(ctx)
	case "ask_agent", "delegate_task":
		kind, field := bus.KindAsk, "question"
		if name == "delegate_task" {
			kind, field = bus.KindTask, "task"
		}
		if str("target") == "" || str(field) == "" {
			return "target and " + field + " are needed", true
		}
		r, err := s.Backend.Ask(ctx, bus.AskReq{From: s.Caller, FromAgent: session.AgentID(s.CallerApp), Target: str("target"), Text: str(field), Kind: kind})
		if err != nil {
			return err.Error(), true
		}
		id := s.track(r, kind)
		return s.await(ctx, id, wait)
	case "get_reply":
		return s.await(ctx, str("id"), wait)
	}
	return "no tool " + name, true
}

// track keeps a request moving in its own goroutine until it is final or
// its Lifetime is over.
func (s *Server) track(r Request, kind string) string {
	t := &tracked{done: make(chan struct{})}
	first := r.Wait(context.Background(), time.Time{}) // queued: its id
	t.last = first
	s.mu.Lock()
	s.requests[first.ID] = t
	s.mu.Unlock()
	go func() {
		ctx := context.Background()
		end := s.Backend.Now().Add(Lifetime[kind])
		for {
			rep := r.Wait(ctx, s.Backend.Now().Add(Step))
			final := rep.Status == bus.StatusDone || rep.Status == bus.StatusRefused
			if !final && !s.Backend.Now().Before(end) {
				r.Cancel(ctx)
				rep.Status, final = bus.StatusTimeout, true
			}
			t.mu.Lock()
			t.last, t.final = rep, final
			t.mu.Unlock()
			if final {
				close(t.done)
				return
			}
		}
	}()
	return first.ID
}

// await waits up to wait for request id's reply and says where it stands.
func (s *Server) await(ctx context.Context, id string, wait time.Duration) (string, bool) {
	s.mu.Lock()
	t := s.requests[id]
	s.mu.Unlock()
	if t == nil {
		return "no request " + id + " (i-mux keeps requests while this session runs)", true
	}
	select {
	case <-t.done:
	case <-time.After(wait):
	case <-ctx.Done():
	}
	rep, final := t.get()
	return format(rep, final), rep.Status == bus.StatusRefused || rep.Status == bus.StatusTimeout
}

// format is a reply as the agent reads it.
func format(rep *bus.Reply, final bool) string {
	var b strings.Builder
	switch {
	case rep.Status == bus.StatusDone:
		fmt.Fprintf(&b, "Reply from %s:\n\n%s", rep.Target, rep.Text)
		if rep.Diff != "" {
			fmt.Fprintf(&b, "\n\nChanges in its project (git diff --stat):\n%s", rep.Diff)
		}
		if rep.Partial {
			b.WriteString("\n\n(read from its screen: no session file)")
		}
	case !final:
		fmt.Fprintf(&b, "Request %s to %s is not answered yet: %s. Call get_reply with id %q to wait for it.", rep.ID, rep.Target, rep.Note, rep.ID)
		if rep.Status == bus.StatusPermission && rep.Text != "" {
			fmt.Fprintf(&b, "\n\nSo far:\n%s", rep.Text)
		}
	default:
		fmt.Fprintf(&b, "Request %s to %s: %s. %s", rep.ID, rep.Target, rep.Status, rep.Note)
	}
	return b.String()
}

// list is list_agents' text: every other agent, one per line.
func (s *Server) list(ctx context.Context) (string, bool) {
	ps, err := s.Backend.Agents(ctx)
	if err != nil {
		return err.Error(), true
	}
	var b strings.Builder
	for _, p := range ps {
		if p.Agent == "" || p.Pane == s.Caller || p.State == "exited" {
			continue
		}
		addr := p.Address
		if addr == "" {
			addr = p.Pane
		}
		fmt.Fprintf(&b, "%s\t%s\tproject %s\t%s\n", addr, p.Agent, p.Project, p.State)
	}
	if b.Len() == 0 {
		return "No other agent is running in i-mux.", false
	}
	return "address\tCLI\tproject\tstate\n" + b.String(), false
}
