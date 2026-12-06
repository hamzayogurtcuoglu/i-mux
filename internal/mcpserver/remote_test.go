package mcpserver

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

// fakeRemote is a linked computer's project.
type fakeRemote struct{ calls []string }

func (f *fakeRemote) Where() string { return `"api" on the computer "box"` }
func (f *fakeRemote) List(_ context.Context, p string) (string, error) {
	f.calls = append(f.calls, "list "+p)
	return "src/\n", nil
}

func (f *fakeRemote) Read(_ context.Context, p string, from int) (string, error) {
	f.calls = append(f.calls, "read "+p)
	return "1\tpackage main\n", nil
}

func (f *fakeRemote) Write(_ context.Context, p, text string) (string, error) {
	f.calls = append(f.calls, "write "+p+" "+text)
	return "wrote " + p, nil
}

func (f *fakeRemote) Run(_ context.Context, cmd string, _ int) (string, bool, error) {
	f.calls = append(f.calls, "run "+cmd)
	if cmd == "false" {
		return "exit code 1\n", true, nil
	}
	if cmd == "away" {
		return "", true, errors.New("the other computer is not connected to its relay")
	}
	return "exit code 0\nok\n", false, nil
}

// TestRemoteTools (D170): with a linked computer's project, the server
// offers the four remote tools first and says where the project is; their
// calls go to it; without one, neither.
func TestRemoteTools(t *testing.T) {
	fr := &fakeRemote{}
	s := &Server{Backend: &fakeBackend{}, Caller: "%1", Version: "v1", Remote: fr}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() { _ = s.Serve(context.Background(), inR, outW); outW.Close() }()
	c := &client{t: t, in: inW, out: bufio.NewScanner(outR)}
	init := c.call("initialize", map[string]any{"protocolVersion": "2025-06-18"})
	if ins := init["result"].(map[string]any)["instructions"].(string); !strings.Contains(ins, `"api" on the computer "box"`) || !strings.Contains(ins, "remote_run") {
		t.Fatalf("instructions: %q", ins)
	}
	tl := c.call("tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any)
	var names []string
	for _, x := range tl {
		names = append(names, x.(map[string]any)["name"].(string))
	}
	if strings.Join(names, " ") != "remote_list remote_read remote_write remote_run list_agents ask_agent delegate_task get_reply" {
		t.Fatalf("tools: %v", names)
	}
	if text, isErr := c.tool("remote_read", map[string]any{"path": "main.go"}); isErr || !strings.Contains(text, "package main") {
		t.Errorf("read: %q", text)
	}
	if _, isErr := c.tool("remote_write", map[string]any{"path": "a.go", "content": "x"}); isErr {
		t.Error("write")
	}
	if text, isErr := c.tool("remote_run", map[string]any{"command": "false"}); !isErr || !strings.Contains(text, "exit code 1") {
		t.Errorf("a failing command: %q %v", text, isErr)
	}
	if text, isErr := c.tool("remote_run", map[string]any{"command": "away"}); !isErr || !strings.Contains(text, "not connected") {
		t.Errorf("away: %q", text)
	}
	if _, isErr := c.tool("remote_read", map[string]any{}); !isErr {
		t.Error("no path")
	}
	if got := strings.Join(fr.calls, ", "); got != "read main.go, write a.go x, run false, run away" {
		t.Errorf("calls %s", got)
	}

	plain := &Server{Backend: &fakeBackend{}, Caller: "%1", Version: "v1"}
	inR2, inW2 := io.Pipe()
	outR2, outW2 := io.Pipe()
	go func() { _ = plain.Serve(context.Background(), inR2, outW2); outW2.Close() }()
	c2 := &client{t: t, in: inW2, out: bufio.NewScanner(outR2)}
	tl = c2.call("tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any)
	if len(tl) != 4 {
		t.Errorf("without a linked project: %d tools", len(tl))
	}
	if text, isErr := c2.tool("remote_run", map[string]any{"command": "ls"}); !isErr || !strings.Contains(text, "no tool") {
		t.Errorf("remote tool without a project: %q", text)
	}
	inW.Close()
	inW2.Close()
}
