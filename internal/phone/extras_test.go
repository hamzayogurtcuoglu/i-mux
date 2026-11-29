package phone

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// extraEngine is a managingEngine with changes, limits and Auto-approve
// (D118), and a project with no agent.
type extraEngine struct {
	managingEngine
	approve bool
	diffs   []string
}

func (e *extraEngine) Projects(context.Context) ([]Project, error) {
	return []Project{
		{Name: "api", Session: "api", Pane: "%1", Agents: []Agent{{Pane: "%1", CLI: "claude"}, {Pane: "%2", CLI: "antigravity"}}},
		{Name: "web", Session: "web", Pane: "%7", Agents: []Agent{}},
	}, nil
}

func (e *extraEngine) Changes(_ context.Context, session string) ([]Change, error) {
	return []Change{{Path: "a.go", Status: "M", Added: 1, Removed: 1}, {Path: "new.txt", Status: "?", Untracked: true}}, nil
}

func (e *extraEngine) Diff(_ context.Context, session, path string, untracked bool) (string, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.diffs = append(e.diffs, session+"|"+path+"|"+map[bool]string{true: "u", false: "t"}[untracked])
	return "diff of " + path, false, nil
}

func (e *extraEngine) Limits(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"agents":[{"agent":"claude","status":"ok"}]}`), nil
}

func (e *extraEngine) Conversation(_ context.Context, pane string) (json.RawMessage, error) {
	return json.RawMessage(`{"agent":"claude","entries":[{"role":"user","text":"hi ` + pane + `"}]}`), nil
}

func (e *extraEngine) Approving() bool { return e.approve }

func (e *extraEngine) SetApprove(_ context.Context, on bool) error {
	e.approve = on
	return nil
}

// TestExtras (D118): changes and one listed file's diff, the limits,
// Auto-approve on and off (not from a phone that only watches), and a new
// agent in a project with none.
func TestExtras(t *testing.T) {
	eng := &extraEngine{}
	p, st := newPhone(t, eng)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, _ := p.events(ctx)
	hello := next(t, ch, "hello")
	if hello["approve"] != false || hello["changes"] != true || hello["limits"] != true || hello["conversation"] != true {
		t.Fatalf("hello: %v", hello)
	}

	code, m := p.reply(map[string]any{"op": "changes", "project": "api"})
	if cs, _ := m["changes"].([]any); code != 200 || len(cs) != 2 {
		t.Fatalf("changes: %d %v", code, m)
	}
	code, m = p.reply(map[string]any{"op": "diff", "project": "api", "path": "new.txt"})
	if code != 200 || m["diff"] != "diff of new.txt" {
		t.Fatalf("diff: %d %v", code, m)
	}
	if eng.diffs[0] != "api|new.txt|u" {
		t.Fatalf("diff asked: %v", eng.diffs)
	}
	for why, c := range map[string]map[string]any{
		"a path not listed": {"op": "diff", "project": "api", "path": "../../etc/passwd"},
		"no such project":   {"op": "changes", "project": "nope"},
	} {
		if code, _ := p.reply(c); code != http.StatusNotFound {
			t.Errorf("%s: %d", why, code)
		}
	}

	if code, m := p.reply(map[string]any{"op": "limits"}); code != 200 || !strings.Contains(string(mustJSON(t, m["limits"])), `"claude"`) {
		t.Fatalf("limits: %d %v", code, m)
	}

	// An agent's conversation (D126); never a project's other pane's.
	if code, m := p.reply(map[string]any{"op": "conversation", "pane": "%2"}); code != 200 || !strings.Contains(string(mustJSON(t, m["conversation"])), "hi %2") {
		t.Fatalf("conversation: %d %v", code, m)
	}
	for _, pane := range []string{"%7", "%99", ""} {
		if code, _ := p.reply(map[string]any{"op": "conversation", "pane": pane}); code == 200 {
			t.Errorf("conversation of %q given", pane)
		}
	}

	on := true
	if code := p.cmd(map[string]any{"op": "approve", "on": on}); code != http.StatusNoContent || !eng.approve {
		t.Fatalf("approve on: %d", code)
	}
	if code := p.cmd(map[string]any{"op": "approve"}); code != http.StatusBadRequest {
		t.Fatalf("approve without on: %d", code)
	}

	// A new agent in a project with none: its pane; any other act on it is
	// refused, as it is no agent.
	if code := p.cmd(map[string]any{"op": "act", "act": "new", "pane": "%7", "cli": "codex"}); code != http.StatusNoContent {
		t.Fatalf("new in an empty project: %d", code)
	}
	if code := p.cmd(map[string]any{"op": "act", "act": "close", "pane": "%7"}); code != http.StatusNotFound {
		t.Fatalf("close a project's shell: %d", code)
	}

	if err := st.SetReadOnly(p.id, true); err != nil {
		t.Fatal(err)
	}
	if code := p.cmd(map[string]any{"op": "approve", "on": false}); code != http.StatusForbidden || !eng.approve {
		t.Fatalf("a watching phone turned Auto-approve: %d", code)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// upload posts a photo for pane.
func (p *phone) upload(pane string, data []byte) int {
	p.t.Helper()
	m := p.seal(map[string]any{"op": "upload", "pane": pane, "data": base64.StdEncoding.EncodeToString(data)})
	body, _ := json.Marshal(map[string]string{"d": p.id, "m": m})
	resp, err := http.Post(p.srv.URL+"/api/upload", "application/json", bytes.NewReader(body))
	if err != nil {
		p.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// TestUpload (D118): a photo is kept with the pasted images and its path
// typed into the agent without Enter (@path for Antigravity); not an
// image, no agent, or a phone that only watches: refused.
func TestUpload(t *testing.T) {
	eng := &extraEngine{}
	st := &Store{Dir: t.TempDir()}
	imgs := filepath.Join(t.TempDir(), "my images")
	p := pairWith(t, &Server{Store: st, Engine: eng, Images: imgs, Every: 10 * time.Millisecond, AgentsEvery: 10 * time.Millisecond})
	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{1}, 100)...)

	if code := p.upload("%1", jpeg); code != http.StatusNoContent {
		t.Fatalf("upload: %d", code)
	}
	if code := p.upload("%2", jpeg); code != http.StatusNoContent {
		t.Fatalf("upload to Antigravity: %d", code)
	}
	files, _ := filepath.Glob(filepath.Join(imgs, "*.jpg"))
	if len(files) != 2 {
		t.Fatalf("saved: %v", files)
	}
	if b, _ := os.ReadFile(files[0]); !bytes.Equal(b, jpeg) {
		t.Fatal("the photo changed on the way")
	}
	esc := strings.ReplaceAll(imgs, " ", `\ `)
	if len(eng.sent) != 2 || !strings.HasPrefix(eng.sent[0], "%1|"+esc) || !strings.HasSuffix(eng.sent[0], ".jpg |") ||
		!strings.HasPrefix(eng.sent[1], "%2|@"+esc) {
		t.Fatalf("sent: %q", eng.sent)
	}

	for why, c := range map[string]struct {
		pane string
		data []byte
		want int
	}{
		"not an image": {"%1", []byte("#!/bin/sh\nrm -rf /\n"), http.StatusUnsupportedMediaType},
		"no agent":     {"%7", jpeg, http.StatusNotFound},
		"empty":        {"%1", nil, http.StatusBadRequest},
	} {
		if code := p.upload(c.pane, c.data); code != c.want {
			t.Errorf("%s: %d, want %d", why, code, c.want)
		}
	}
	_ = st.SetReadOnly(p.id, true)
	if code := p.upload("%1", jpeg); code != http.StatusForbidden {
		t.Fatalf("a watching phone's photo: %d", code)
	}
}
