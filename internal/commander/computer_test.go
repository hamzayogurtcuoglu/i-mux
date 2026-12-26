package commander

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/auto"
	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

func TestGateDirs(t *testing.T) {
	home(t)
	g, err := NewGate()
	if err != nil {
		t.Fatal(err)
	}
	if !IsGateDir(g) {
		t.Errorf("%s is not a gate", g)
	}
	if fi, _ := os.Stat(g); runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0 { // Windows: the profile's ACL
		t.Errorf("gate mode %v", fi.Mode())
	}
	for _, bad := range []string{"", "gate-1", filepath.Join(Dir(), "plan-1"), filepath.Join(Dir(), "gate-1", "x"), filepath.Join(os.TempDir(), "gate-1"), filepath.Join(Dir(), "..", "gate-1")} {
		if IsGateDir(bad) {
			t.Errorf("IsGateDir(%q)", bad)
		}
	}
}

// TestGate: a call waits in the gate until the bar answers it, a picture
// and all; the gate is left empty.
func TestGate(t *testing.T) {
	home(t)
	g, _ := NewGate()
	s := &Server{Gate: g}
	done := make(chan []map[string]any, 1)
	go func() {
		out, isErr := s.callComputer(context.Background(), "click", map[string]any{"x": 1.0, "y": 2.0, "what": "OK"})
		if isErr {
			t.Error("an answered call is an error")
		}
		done <- out
	}()
	var r *GateReq
	for end := time.Now().Add(5 * time.Second); r == nil && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		r, _ = NextGate(g, 0)
	}
	if r == nil || r.N != 1 || r.Tool != "click" || r.Args["what"] != "OK" {
		t.Fatalf("gate call %+v", r)
	}
	if !Waiting(g, 1) {
		t.Error("a call waiting does not wait")
	}
	if again, _ := NextGate(g, 1); again != nil {
		t.Error("a call taken comes again")
	}
	select {
	case <-done:
		t.Fatal("answered before the bar")
	case <-time.After(150 * time.Millisecond):
	}
	if err := AnswerGate(g, 1, GateAns{OK: true, Text: "Done."}, []byte("PNG")); err != nil {
		t.Fatal(err)
	}
	out := <-done
	if len(out) != 2 || out[0]["text"] != "Done." || out[1]["type"] != "image" || out[1]["data"] != "UE5H" {
		t.Errorf("answer %v", out)
	}
	if ents, _ := os.ReadDir(g); len(ents) != 0 {
		t.Errorf("gate left %v", ents)
	}
	if out, isErr := s.callComputer(context.Background(), "run_command", nil); !isErr || !strings.Contains(out[0]["text"].(string), "no tool") {
		t.Errorf("unknown tool: %v", out)
	}
	// Nobody answers: the call gives up, having done nothing.
	old := GateWait
	GateWait = 200 * time.Millisecond
	defer func() { GateWait = old }()
	out, isErr := s.callComputer(context.Background(), "type", map[string]any{"text": "x", "what": "y"})
	if !isErr || !strings.Contains(out[0]["text"].(string), "nothing was done") {
		t.Errorf("timeout: %v", out)
	}
	if ents, _ := os.ReadDir(g); len(ents) != 0 {
		t.Errorf("gate left %v", ents)
	}
	if Waiting(g, 2) {
		t.Error("a call given up still waits")
	}
}

func TestNextGateOrder(t *testing.T) {
	g := t.TempDir()
	for _, n := range []int{3, 2, 5} {
		b, _ := json.Marshal(GateReq{N: n, Tool: "screenshot"})
		_ = os.WriteFile(gateFile(g, "req", n, ".json"), b, 0o600)
	}
	_ = os.WriteFile(gateFile(g, "req", 4, ".json"), []byte(`{"n":9}`), 0o600) // a name that lies
	_ = os.WriteFile(filepath.Join(g, "req-x.json"), []byte(`{}`), 0o600)
	var got []int
	for seen := 0; ; {
		r, _ := NextGate(g, seen)
		if r == nil {
			break
		}
		got, seen = append(got, r.N), r.N
	}
	if !slices.Equal(got, []int{2, 3, 5}) {
		t.Errorf("order %v", got)
	}
}

func TestMCPGateMode(t *testing.T) {
	home(t)
	g, _ := NewGate()
	s := &Server{Backend: newFake(), Plan: filepath.Join(Dir(), "plan-t.jsonl"), Gate: g}
	in := `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{}}` + "\n" + `{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"send_message","arguments":{"agent":"%2","message":"x"}}}` + "\n"
	var out bytes.Buffer
	if err := s.Serve(context.Background(), "v1", strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if !strings.Contains(lines[0], "Computer mode") || strings.Contains(lines[0], "coding agents") {
		t.Errorf("initialize: %s", lines[0])
	}
	lines = lines[1:]
	var list map[string]any
	_ = json.Unmarshal([]byte(lines[0]), &list)
	var names []string
	for _, tl := range list["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	if !slices.Equal(names, []string{"screenshot", "click", "type", "key", "scroll"}) {
		t.Errorf("tools %v", names)
	}
	if !strings.Contains(lines[1], "no tool send_message") {
		t.Errorf("agents' tool in Computer mode: %s", lines[1])
	}
	if steps, _ := ReadPlan(s.Plan); len(steps) != 0 {
		t.Errorf("plan %v", steps)
	}
}

// desk is a fake desktop with the chosen window 5 and the terminal 9.
func desk(t *testing.T) (*Worker, *desktop.Fake) {
	t.Helper()
	d := &desktop.Fake{Dir: t.TempDir()}
	ws := `[{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":2560,"h":1440}]`
	if err := os.WriteFile(filepath.Join(d.Dir, "windows.json"), []byte(ws), 0o600); err != nil {
		t.Fatal(err)
	}
	wins, _ := d.Windows(context.Background())
	return &Worker{Desk: d, Win: wins[1], Home: "9"}, d
}

func did(d *desktop.Fake) string {
	b, _ := os.ReadFile(filepath.Join(d.Dir, "actions.log"))
	return string(b)
}

func clearActions(d *desktop.Fake) { _ = os.Remove(filepath.Join(d.Dir, "actions.log")) }

func TestWorkerCheck(t *testing.T) {
	k, _ := desk(t)
	req := func(tool string, args map[string]any) GateReq { return GateReq{N: 1, Tool: tool, Args: args} }
	if _, err := k.Check(req("click", map[string]any{"x": 1.0, "y": 1.0, "what": "OK"})); err == nil {
		t.Error("a click before any picture")
	}
	if s, err := k.Check(req("screenshot", nil)); err != nil || !s.Look() {
		t.Fatalf("screenshot: %v", err)
	}
	k.Do(context.Background(), Step{Tool: "screenshot"}) // 1280x720
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"click", map[string]any{"x": 1.0, "y": 1.0}},
		{"click", map[string]any{"x": 1.0, "y": 1.0, "what": "  "}},
		{"click", map[string]any{"x": 1280.0, "y": 1.0, "what": "edge"}},
		{"click", map[string]any{"x": -1.0, "y": 1.0, "what": "edge"}},
		{"click", map[string]any{"x": "1", "y": 1.0, "what": "edge"}},
		{"scroll", map[string]any{"x": 1.0, "y": 1.0, "what": "list", "direction": "left"}},
		{"scroll", map[string]any{"x": 1.0, "y": 1.0, "what": "list", "direction": "up", "amount": 11.0}},
		{"type", map[string]any{"text": " \x1b ", "what": "box"}},
		{"type", map[string]any{"text": strings.Repeat("a", MaxType+1), "what": "box"}},
		{"key", map[string]any{"key": "win+r", "what": "run"}},
		{"key", map[string]any{"key": "ctrl+alt+delete", "what": "x"}},
		{"key", map[string]any{"key": "q", "what": "x"}},
		{"drag", map[string]any{"what": "x"}},
	} {
		if s, err := k.Check(req(c.tool, c.args)); err == nil {
			t.Errorf("%s %v passed as %+v", c.tool, c.args, s)
		}
	}
	s, err := k.Check(req("click", map[string]any{"x": 10.0, "y": 20.0, "what": "Send\x1b[2J", "button": "right", "double": true}))
	if err != nil || s.X != 10 || s.Y != 20 || !s.Right || !s.Double || strings.Contains(s.What, "\x1b") {
		t.Errorf("click %+v %v", s, err)
	}
	s, err = k.Check(req("scroll", map[string]any{"x": 10.0, "y": 20.0, "what": "list", "direction": "up"}))
	if err != nil || s.N != -3 {
		t.Errorf("scroll %+v %v", s, err)
	}
	s, err = k.Check(req("type", map[string]any{"text": "hi\tthere\nok", "what": "box"}))
	if err != nil || s.Text != "hi there\nok" {
		t.Errorf("type %q %v", s.Text, err)
	}
	s, err = k.Check(req("key", map[string]any{"key": "Ctrl+L", "what": "address bar"}))
	if err != nil || s.Combo.String() != "ctrl+l" {
		t.Errorf("key %v %v", s.Combo, err)
	}
	k.steps = MaxSteps
	if _, err := k.Check(req("key", map[string]any{"key": "enter", "what": "x"})); err == nil {
		t.Error("a step past the most")
	}
	if _, err := k.Check(req("screenshot", nil)); err != nil {
		t.Error("looking past the most")
	}
}

// TestWorkerDo: an approved step acts in the chosen window only, at the
// point of the picture, and gives the terminal its front back.
func TestWorkerDo(t *testing.T) {
	k, d := desk(t)
	ctx := context.Background()
	a, img := k.Do(ctx, Step{Tool: "screenshot"})
	if !a.OK || len(img) == 0 || !strings.Contains(a.Text, "1280x720") || did(d) != "shot 5\n" {
		t.Fatalf("screenshot %+v %q", a, did(d))
	}
	clearActions(d)
	a, img = k.Do(ctx, Step{Tool: "click", What: "OK", X: 640, Y: 360})
	if !a.OK || len(img) == 0 || !strings.HasPrefix(a.Text, "Done.") {
		t.Errorf("click %+v", a)
	}
	// The picture is half size: its 640,360 is the screen's 100+1280, 50+720.
	if want := "focus 5\nshot 5\nclick 1380 770 right=false double=false\nshot 5\nfocus 9\n"; did(d) != want {
		t.Errorf("click did\n%s\nwant\n%s", did(d), want)
	}
	clearActions(d)
	k.Do(ctx, Step{Tool: "type", What: "box", Text: "hi"})
	k.Do(ctx, Step{Tool: "key", What: "box", Combo: desktop.Combo{Mods: []string{"ctrl"}, Key: "s"}})
	k.Do(ctx, Step{Tool: "scroll", What: "list", X: 0, Y: 0, N: -2})
	if want := "focus 5\ntype \"hi\"\nshot 5\nfocus 9\nfocus 5\nkey ctrl+s\nshot 5\nfocus 9\nfocus 5\nshot 5\nscroll 100 50 -2\nshot 5\nfocus 9\n"; did(d) != want {
		t.Errorf("steps did\n%s\nwant\n%s", did(d), want)
	}
	if k.steps != 4 {
		t.Errorf("steps %d", k.steps)
	}

	// Another window keeps the front: nothing is done.
	clearActions(d)
	_ = os.WriteFile(filepath.Join(d.Dir, "front"), []byte("9"), 0o600)
	_ = os.WriteFile(filepath.Join(d.Dir, "front.locked"), nil, 0o600)
	a, _ = k.Do(ctx, Step{Tool: "type", What: "box", Text: "secret"})
	if a.OK || strings.Contains(did(d), "type") || !strings.Contains(a.Text, "nothing was done") {
		t.Errorf("locked front: %+v\n%s", a, did(d))
	}
	_ = os.Remove(filepath.Join(d.Dir, "front.locked"))

	// The window moved since the picture: nothing is done, a new picture.
	clearActions(d)
	ws := `[{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"Mail","x":300,"y":50,"w":2560,"h":1440}]`
	_ = os.WriteFile(filepath.Join(d.Dir, "windows.json"), []byte(ws), 0o600)
	a, img = k.Do(ctx, Step{Tool: "click", What: "OK", X: 10, Y: 10})
	if a.OK || len(img) == 0 || strings.Contains(did(d), "click") || !strings.Contains(a.Text, "moved") {
		t.Errorf("moved: %+v\n%s", a, did(d))
	}
	// The next click goes by the new picture.
	clearActions(d)
	k.Do(ctx, Step{Tool: "click", What: "OK", X: 10, Y: 10})
	if !strings.Contains(did(d), "click 320 70 ") {
		t.Errorf("after the move:\n%s", did(d))
	}

	// No terminal to come back to: the window stays in front.
	clearActions(d)
	k.Home = "0"
	k.Do(ctx, Step{Tool: "key", What: "x", Combo: desktop.Combo{Key: "enter"}})
	if strings.Contains(did(d), "focus 0") {
		t.Errorf("focused 0:\n%s", did(d))
	}
}

// TestWorkerAway: a window that is not on screen comes to the front for its
// picture and the terminal comes back; nothing is pressed for it.
func TestWorkerAway(t *testing.T) {
	k, d := desk(t)
	ctx := context.Background()
	ws := `[{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":2560,"h":1440,"away":true}]`
	_ = os.WriteFile(filepath.Join(d.Dir, "windows.json"), []byte(ws), 0o600)
	a, img := k.Do(ctx, Step{Tool: "screenshot"})
	if want := "focus 5\nshot 5\nfocus 9\n"; !a.OK || len(img) == 0 || did(d) != want {
		t.Errorf("look %+v did\n%s\nwant\n%s", a, did(d), want)
	}
	if k.steps != 0 {
		t.Errorf("a look counted as %d steps", k.steps)
	}
	// It does not come to the front: no picture of anything else.
	clearActions(d)
	_ = os.WriteFile(filepath.Join(d.Dir, "front.locked"), nil, 0o600)
	a, img = k.Do(ctx, Step{Tool: "screenshot"})
	if a.OK || img != nil || strings.Contains(did(d), "shot") {
		t.Errorf("locked front: %+v\n%s", a, did(d))
	}
}

func TestBarComputer(t *testing.T) {
	i18n.SetLocale("en")
	m := NewModel("s-1", "")
	if c := m.Key("tab"); c != cmdComputer {
		t.Fatalf("tab = %v", c)
	}
	m.waiting("opening")
	if c := m.Key("enter"); c != cmdNone || m.phase != phWait {
		t.Error("a key while the desktop opens")
	}
	m.picking(nil)
	if m.phase != phAsk || m.computer || !strings.Contains(screen(m, 80, 12), "No window") {
		t.Errorf("no windows:\n%s", screen(m, 80, 12))
	}
	m.Key("tab")
	m.picking([]desktop.Window{{ID: "1", App: "chrome", Title: "Mail", W: 100, H: 100, Away: true}, {ID: "2", App: "code", Title: "x.go\x1b[31m", W: 100, H: 100}})
	m.Key("down")
	m.Key("down")
	sc := screen(m, 80, 12)
	if !strings.Contains(sc, "Mail · not on screen") || strings.Count(sc, "not on screen") != 1 || !strings.Contains(sc, "▶ code") || strings.Contains(sc, "\x1b[31m") {
		t.Errorf("pick:\n%s", sc)
	}
	if c := m.Key("enter"); c != cmdPick {
		t.Fatalf("enter = %v", c)
	}
	if w := m.chose(); w.ID != "2" || !m.computer || m.session != "" || m.phase != phAsk {
		t.Fatalf("chose %+v", w)
	}
	if m.step(auto.Item{Name: "mcp__imux__click"}) != "" {
		t.Error("an agents' step in Computer mode")
	}
	m.Paste("open my mail")
	if c := m.Key("enter"); c != cmdAsk {
		t.Fatal("ask")
	}
	m.started(nil)
	m.asking(Step{Tool: "type", What: "the search box", Text: "invoice"})
	sc = screen(m, 80, 12)
	if !strings.Contains(sc, `"invoice"`) || !strings.Contains(sc, "the search box") || !strings.Contains(sc, "Enter") {
		t.Errorf("approve:\n%s", sc)
	}
	if c := m.Key("x"); c != cmdNone || m.phase != phApprove {
		t.Error("another key approved")
	}
	if c := m.Key("n"); c != cmdNo {
		t.Fatal("n")
	}
	m.answered(false)
	if m.phase != phRun || !strings.Contains(screen(m, 80, 12), "refused") && !strings.Contains(screen(m, 80, 12), "no") {
		t.Errorf("refused:\n%s", screen(m, 80, 12))
	}
	m.asking(Step{Tool: "click", What: "Send", X: 3, Y: 4})
	if c := m.Key("enter"); c != cmdYes {
		t.Fatal("yes")
	}
	m.answered(true)
	m.stepDone(Step{Tool: "click", What: "Send", X: 3, Y: 4}, GateAns{OK: true})
	m.asking(Step{Tool: "key", What: "x", Combo: desktop.Combo{Key: "enter"}})
	if c := m.Key("esc"); c != cmdStop {
		t.Fatal("esc")
	}
	m.finished(nil, true, "")
	if c := m.Key("tab"); c != cmdAgents {
		t.Fatalf("tab back = %v", c)
	}
	m.toAgents()
	if m.computer || m.win != nil {
		t.Error("still Computer mode")
	}
}

func TestDescribeStep(t *testing.T) {
	i18n.SetLocale("en")
	for _, c := range []struct {
		s    Step
		want string
	}{
		{Step{Tool: "click", What: "OK", X: 1, Y: 2}, "OK"},
		{Step{Tool: "click", What: "OK", Right: true}, "OK"},
		{Step{Tool: "scroll", What: "list", N: -2}, "list"},
		{Step{Tool: "key", What: "bar", Combo: desktop.Combo{Key: "enter"}}, "enter"},
		{Step{Tool: "type", What: "box", Text: "line1\nline2"}, `\n`},
	} {
		if got := describeStep(c.s); !strings.Contains(got, c.want) {
			t.Errorf("describeStep(%+v) = %q", c.s, got)
		}
	}
	i18n.SetLocale("tr")
	defer i18n.SetLocale("en")
	if describeStep(Step{Tool: "click", What: "OK"}) == "" {
		t.Error("tr")
	}
}
