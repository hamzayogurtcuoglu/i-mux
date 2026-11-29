package mcpconf

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// The test binary is a fake stdio MCP server when IMUX_FAKE_MCP is set: a
// log line, then answers to initialize and tools/list.
func TestMain(m *testing.M) {
	if os.Getenv("IMUX_FAKE_MCP") != "" {
		fakeServer(os.Stdin, os.Stdout)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeServer(in io.Reader, out io.Writer) {
	fmt.Fprintln(out, "fake server starting (a log line, not JSON-RPC)")
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil || len(m.ID) == 0 {
			continue
		}
		switch m.Method {
		case "initialize":
			fmt.Fprintf(out, `{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"fake"}}}`+"\n", m.ID)
		case "tools/list":
			fmt.Fprintf(out, `{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"create_issue","description":"Create an issue (%s)"},{"name":"search","description":"Search code"}]}}`+"\n", m.ID, os.Getenv("FAKE_TOKEN"))
		}
	}
}

// TestProbeStdio: a command's tools, its environment passed on, a log line
// skipped; a command that is not there says why.
func TestProbeStdio(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("IMUX_FAKE_MCP", "1")
	tools, err := Probe(context.Background(), Spec{Name: "gh", Command: exe, Env: map[string]string{"FAKE_TOKEN": "tok"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 2 || tools[0].Name != "create_issue" || tools[0].Description != "Create an issue (tok)" {
		t.Fatalf("tools: %+v", tools)
	}
	if _, err := Probe(context.Background(), Spec{Name: "x", Command: "/no/such/mcp-server"}); err == nil {
		t.Fatal("a missing command probed")
	}
}

// TestProbeHTTP: a URL's tools over Streamable HTTP, its headers and the
// session id sent, an event-stream answer read.
func TestProbeHTTP(t *testing.T) {
	var auth, session []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		auth = append(auth, r.Header.Get("Authorization"))
		session = append(session, r.Header.Get("Mcp-Session-Id"))
		switch {
		case strings.Contains(string(b), `"initialize"`):
			w.Header().Set("Mcp-Session-Id", "s1")
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","capabilities":{}}}`)
		case strings.Contains(string(b), `"tools/list"`):
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"tools\":[{\"name\":\"docs_search\",\"description\":\"Search the docs\"}]}}\n\n")
		default:
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	defer srv.Close()
	tools, err := Probe(context.Background(), Spec{Name: "docs", URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer x"}})
	if err != nil || len(tools) != 1 || tools[0].Name != "docs_search" {
		t.Fatalf("tools: %+v %v", tools, err)
	}
	if auth[0] != "Bearer x" || session[0] != "" || session[len(session)-1] != "s1" {
		t.Fatalf("headers: %v %v", auth, session)
	}
}
