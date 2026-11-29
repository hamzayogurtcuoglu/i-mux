//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
)

// TestAsk (D122): `imux ask` reaches an agent by its project and agent,
// waits for it, and prints its answer, read from its session file; a task
// says done in JSON.
func TestAsk(t *testing.T) {
	h := newH(t, "[bus]\nidle_after = \"1s\"\n")
	h.startSession("claude")
	h.run("claude", 1)
	if err := os.WriteFile(filepath.Join(h.Log, "claude.converse"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	project := filepath.Base(h.Homes.Project)

	out, errOut, err := h.imux("ask", project+"/claude", "what is two plus two", "--timeout", "60s")
	if err != nil || !strings.Contains(out, "fake answer to:") || !strings.Contains(out, "what is two plus two") {
		t.Fatalf("ask: %v\nstdout: %s\nstderr: %s", err, out, errOut)
	}
	if !strings.Contains(h.stdinOf("claude", 1), "i-mux") {
		t.Fatalf("the request in the agent: %q", h.stdinOf("claude", 1))
	}

	out, errOut, err = h.imux("task", "claude", "add a README", "--json", "--timeout", "60s")
	var rep struct {
		Status, Reply, Target string
	}
	if err != nil || json.Unmarshal([]byte(out), &rep) != nil || rep.Status != "done" || !strings.Contains(rep.Reply, "add a README") {
		t.Fatalf("task: %v %+v\nstdout: %s\nstderr: %s", err, rep, out, errOut)
	}
	if rep.Target != project+"/claude" {
		t.Fatalf("target: %q", rep.Target)
	}
}

// TestAskAcrossProjects (D122): a request from another project waits for
// the user's Deliver, then the answer comes back; with cross_project off it
// is refused.
func TestAskAcrossProjects(t *testing.T) {
	h := newH(t, "[bus]\nidle_after = \"1s\"\n")
	agent := h.startSession("claude")
	h.run("claude", 1)
	if err := os.WriteFile(filepath.Join(h.Log, "claude.converse"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	project := filepath.Base(h.Homes.Project)
	other := t.TempDir()
	caller := strings.TrimSpace(h.mustEngine("new-session", "-d", "-s", "other", "-c", other, "-P", "-F", "#{pane_id}"))

	type result struct {
		out, errOut string
		err         error
	}
	done := make(chan result, 1)
	go func() {
		o, e, err := h.imuxEnv([]string{engine.EnvPane + "=" + caller}, "ask", project+"/claude", "from the other project", "--timeout", "60s")
		done <- result{o, e, err}
	}()
	// The request is parked for the user: deliver it as the menu's Deliver.
	var parked string
	h.waitFor("the request parked for the user", 20*time.Second, func() bool {
		m, _ := filepath.Glob(filepath.Join(os.Getenv("IMUX_HOME"), "bus", "*.txt"))
		if len(m) == 1 {
			parked = m[0]
		}
		return parked != ""
	})
	if h.stdinOf("claude", 1) != "" {
		t.Fatal("delivered before the user said so")
	}
	h.mustImux("__deliver", parked, "--pane", agent)
	r := <-done
	if r.err != nil || !strings.Contains(r.out, "from the other project") {
		t.Fatalf("ask across projects: %v\nstdout: %s\nstderr: %s", r.err, r.out, r.errOut)
	}

	if err := os.WriteFile(filepath.Join(os.Getenv("IMUX_HOME"), "config.toml"),
		[]byte(strings.Replace(h.readFile(filepath.Join(os.Getenv("IMUX_HOME"), "config.toml")), "[bus]\n", "[bus]\ncross_project = \"off\"\n", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, errOut, err := h.imuxEnv([]string{engine.EnvPane + "=" + caller}, "ask", project+"/claude", "again"); err == nil || !strings.Contains(errOut, "cross_project") {
		t.Fatalf("with cross_project off: %v %s", err, errOut)
	}
}

// TestMCPServeAsk (D122): `imux mcp serve`, started as a CLI starts it,
// answers initialize and asks a live agent through ask_agent, whose answer
// comes back as the tool's text.
func TestMCPServeAsk(t *testing.T) {
	h := newH(t, "[bus]\nidle_after = \"1s\"\n")
	h.startSession("claude")
	h.run("claude", 1)
	if err := os.WriteFile(filepath.Join(h.Log, "claude.converse"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	project := filepath.Base(h.Homes.Project)
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ask_agent","arguments":{"target":"` + project + `/claude","question":"through mcp","wait_seconds":50}}}`,
	}, "\n") + "\n"
	cmd := exec.Command(h.Bin, "mcp", "serve")
	cmd.Dir = h.Homes.Project
	cmd.Stdin = strings.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("mcp serve: %v\n%s", err, out)
	}
	var answers []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not JSON: %s", l)
		}
		answers = append(answers, m)
	}
	if len(answers) != 2 {
		t.Fatalf("answers: %s", out)
	}
	text := ""
	for _, m := range answers {
		if m["id"] == float64(2) {
			c := m["result"].(map[string]any)["content"].([]any)
			text = c[0].(map[string]any)["text"].(string)
		}
	}
	if !strings.Contains(text, "fake answer to:") || !strings.Contains(text, "through mcp") {
		t.Fatalf("ask_agent: %q", text)
	}
}
