package mcpserver

import (
	"bufio"
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePlugins has one agent command, browse_agent, while on is true.
type fakePlugins struct {
	mu   sync.Mutex
	on   bool
	runs [][]string
	out  string
	code int
	slow bool
}

func (f *fakePlugins) Tools() []PluginTool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.on {
		return nil
	}
	return []PluginTool{{Name: "browse_agent", Description: "Drive the browser", Plugin: "browse", Command: "agent"}}
}

func (f *fakePlugins) Run(ctx context.Context, plugin, command, pane string, args []string) ([]byte, []byte, int, error) {
	f.mu.Lock()
	f.runs = append(f.runs, append([]string{plugin, command, pane}, args...))
	out, code, slow := f.out, f.code, f.slow
	f.mu.Unlock()
	if slow {
		<-ctx.Done()
		return []byte("half"), nil, 0, ctx.Err()
	}
	return []byte(out), []byte("a warning\n"), code, nil
}

// TestPluginTools (D202): a plugin's agent command is a tool with one
// input, args; a call runs it for the caller's pane with the words and
// gives its output, standard error after; an exit status, a cut, the time
// limit and bad args are said; a plugin gone is no tool.
func TestPluginTools(t *testing.T) {
	pl := &fakePlugins{on: true, out: "Page: Example\n[1] link More"}
	s := &Server{Backend: &fakeBackend{}, Caller: "%4", Plugins: pl}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() { _ = s.Serve(context.Background(), inR, outW); outW.Close() }()
	defer inW.Close()
	c := &client{t: t, in: inW, out: bufio.NewScanner(outR)}
	init := c.call("initialize", map[string]any{"protocolVersion": "2025-06-18"})
	if ins := init["result"].(map[string]any)["instructions"].(string); !strings.Contains(ins, "browse_agent") {
		t.Errorf("instructions: %q", ins)
	}
	tl := c.call("tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any)
	last := tl[len(tl)-1].(map[string]any)
	props := last["inputSchema"].(map[string]any)["properties"].(map[string]any)
	if len(tl) != 5 || last["name"] != "browse_agent" || last["description"] != "Drive the browser" || props["args"].(map[string]any)["type"] != "array" {
		t.Fatalf("tools: %v", tl)
	}
	text, isErr := c.tool("browse_agent", map[string]any{"args": []any{"open", "https://example.com"}})
	if isErr || text != "Page: Example\n[1] link More\na warning" {
		t.Errorf("a call: %q %v", text, isErr)
	}
	if got := strings.Join(pl.runs[0], " "); got != "browse agent %4 open https://example.com" {
		t.Errorf("ran %q", got)
	}
	pl.code = 1
	if text, isErr := c.tool("browse_agent", map[string]any{"args": []any{"click", "9"}}); !isErr || !strings.Contains(text, "(exit status 1)") {
		t.Errorf("a failure: %q %v", text, isErr)
	}
	pl.code = 0
	if text, isErr := c.tool("browse_agent", map[string]any{"args": "help"}); !isErr || !strings.Contains(text, "list of words") {
		t.Errorf("args not a list: %q %v", text, isErr)
	}
	prevOut, prevTime := PluginOutput, PluginTimeout
	PluginOutput, PluginTimeout = 11, 100*time.Millisecond
	defer func() { PluginOutput, PluginTimeout = prevOut, prevTime }()
	pl.out = "ğğğğğğğğ" // 16 bytes and a warning: cut on a character, not in one
	if text, _ := c.tool("browse_agent", nil); text != "ğğğğğ\n… (16 more bytes cut)" {
		t.Errorf("cut: %q", text)
	}
	pl.slow = true
	if text, isErr := c.tool("browse_agent", nil); !isErr || !strings.Contains(text, "half") || !strings.Contains(text, "stopped after") {
		t.Errorf("too long: %q %v", text, isErr)
	}
	pl.mu.Lock()
	pl.on = false
	pl.mu.Unlock()
	if text, isErr := c.tool("browse_agent", nil); !isErr || !strings.Contains(text, "no tool") {
		t.Errorf("a plugin gone: %q %v", text, isErr)
	}
	if tl := c.call("tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any); len(tl) != 4 {
		t.Errorf("tools without the plugin: %d", len(tl))
	}
}
