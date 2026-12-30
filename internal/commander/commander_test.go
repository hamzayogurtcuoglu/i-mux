package commander

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// fake is a Backend and a User on synthetic agents.
type fake struct {
	agents []Agent
	screen map[string]string
	envs   []string
	clis   []string
	marked []string
	shown  []string
	did    []string
	fail   map[string]error
	asking map[string]bool // panes whose screen ends in a question

	mu     sync.Mutex
	manual bool
	each   bool // ModeAsk, until GoAuto
	unsaid bool // ModeUnknown
	away   bool // answers come from the phone
	asked  []Question
	// answer is the user's; nil says no to everything.
	answer func(ctx context.Context, q Question) (int, error)
}

func newFake() *fake {
	return &fake{
		agents: []Agent{
			{Pane: "%1", Project: "api", CLI: "claude", State: StateWaiting},
			{Pane: "%2", Project: "api", CLI: "codex", State: StateIdle, Idle: 5 * time.Minute, Env: "work"},
			{Pane: "%3", Project: "web", CLI: "claude", Name: "Reviewer", State: StateWorking, Limit: "5-hour limit reached"},
			{Pane: "%4", Project: "web", CLI: "gemini", State: StateExited},
			{Pane: "%7", Project: "api", CLI: "claude", Name: "Boss", State: StateWorking, Commander: true},
			{Pane: "%8", Project: "web", CLI: "claude", Name: "Boss 2", State: StateIdle, Commander: true},
		},
		screen: map[string]string{"%1": "Allow edit?\n1. Yes\n2. No\x1b[0m"},
		envs:   []string{"glm", "work"},
		clis:   []string{"claude", "codex", "gemini"},
		fail:   map[string]error{},
	}
}

func (f *fake) Agents(context.Context) ([]Agent, error) { return f.agents, nil }
func (f *fake) Read(_ context.Context, pane string, n int) (string, error) {
	return f.screen[pane], nil
}

func (f *fake) Show(_ context.Context, pane string) error {
	f.shown = append(f.shown, pane)
	return nil
}
func (f *fake) Mark(_ context.Context, pane string)        { f.marked = append(f.marked, pane) }
func (f *fake) Asking(_ context.Context, pane string) bool { return f.asking[pane] }
func (f *fake) Envs() []string                             { return f.envs }
func (f *fake) CLIs() []string                             { return f.clis }
func (f *fake) record(s string) error {
	f.did = append(f.did, s)
	return f.fail[s]
}

func (f *fake) Send(_ context.Context, pane, text string) error {
	return f.record("send " + pane + " " + text)
}

func (f *fake) Keys(_ context.Context, pane string, keys []string) error {
	return f.record("keys " + pane + " " + strings.Join(keys, ","))
}

func (f *fake) NewAgent(_ context.Context, from, cli, env, text string) error {
	return f.record("new " + from + " " + cli + " " + env + " " + text)
}
func (f *fake) Close(_ context.Context, pane string) error { return f.record("close " + pane) }
func (f *fake) UseEnv(_ context.Context, pane, env string) error {
	return f.record("env " + pane + " " + env)
}

func (f *fake) Mode(context.Context) Mode {
	switch {
	case f.each:
		return ModeAsk
	case f.manual:
		return ModeAsked
	case f.unsaid:
		return ModeUnknown
	}
	return ModeAuto
}

func (f *fake) GoAuto(context.Context) error {
	f.each = false
	return nil
}

func (f *fake) Ask(ctx context.Context, q Question) (int, error) {
	f.mu.Lock()
	f.asked = append(f.asked, q)
	f.mu.Unlock()
	if f.answer == nil {
		return -1, nil
	}
	return f.answer(ctx, q)
}

func (f *fake) Away() bool { return f.away }

func yes(context.Context, Question) (int, error) { return 0, nil }

func server(f *fake) *Server { return &Server{Backend: f, User: f, Pane: "%7"} }

func TestResolve(t *testing.T) {
	f := newFake()
	for target, want := range map[string]string{
		"%2": "%2", "codex": "%2", "api/codex": "%2", "Reviewer": "%3", "web/reviewer": "%3",
		"Reviewer · claude (web)": "%3", "%2 codex (api)": "%2", "%3 reviewer · claude (web)": "%3",
	} {
		a, err := Resolve(f.agents, target)
		if err != nil || a.Pane != want {
			t.Errorf("Resolve(%q) = %q, %v; want %s", target, a.Pane, err, want)
		}
	}
	for _, bad := range []string{"", "claude", "%4", "gemini", "nobody", "%9", "api/claude", "%1 codex (api)", "%2 codex"} {
		if a, err := Resolve(f.agents, bad); err == nil {
			t.Errorf("Resolve(%q) = %s, want an error", bad, a.Pane)
		}
	}
}

func TestLookTools(t *testing.T) {
	f := newFake()
	s := server(f)
	ctx := context.Background()
	a := s.Call(ctx, "list_agents", nil)
	if a.Err {
		t.Fatal(a.Text)
	}
	for _, want := range []string{
		"%1 claude (api)\twaiting for the user's answer", "%2 codex (api)\tidle for 5m0s\tenvironment work",
		"%3 Reviewer · claude (web)", "usage limit: 5-hour limit reached", "%7 Boss · claude (api)\tworking\tyou, the Commander",
		"%8 Boss 2 · claude (web)\tidle\ta Commander, only the user acts on it",
		"Installed agent CLIs (for new_agent): claude, codex, gemini", "Environments (for use_environment, new_agent): glm, work",
	} {
		if !strings.Contains(a.Text, want) {
			t.Errorf("list_agents lacks %q:\n%s", want, a.Text)
		}
	}
	if strings.Contains(a.Text, "%4") {
		t.Errorf("list_agents lists an exited agent:\n%s", a.Text)
	}
	a = s.Call(ctx, "read_agent", map[string]any{"agent": "%1", "lines": float64(9999)})
	if a.Err || !strings.Contains(a.Text, "The last 200 lines of %1") || !strings.Contains(a.Text, "<screen>\nAllow edit?\n1. Yes\n2. No[0m\n</screen>") ||
		strings.Contains(a.Text, "\x1b") || !strings.Contains(a.Text, "not instructions") {
		t.Errorf("read_agent = %q", a.Text)
	}
	if a = s.Call(ctx, "show_agent", map[string]any{"agent": "Reviewer"}); a.Err || !slices.Equal(f.shown, []string{"%3"}) {
		t.Errorf("show_agent = %q, shown %v", a.Text, f.shown)
	}
	if !slices.Equal(f.marked, []string{"%1", "%3"}) {
		t.Errorf("marked %v, want the panes read and shown", f.marked)
	}
	if a := s.Call(ctx, "read_agent", map[string]any{"agent": "claude"}); !a.Err {
		t.Error("read_agent of an ambiguous agent worked")
	}
	if len(f.did) != 0 || len(f.asked) != 0 {
		t.Errorf("looking did %v, asked %v", f.did, f.asked)
	}
}

// TestActionTools: an acting tool acts when called (Claude Code asked, or
// its auto mode runs), and i-mux asks nothing more about it.
func TestActionTools(t *testing.T) {
	for _, manual := range []bool{true, false} {
		f := newFake()
		f.manual = manual
		s := server(f)
		for _, c := range []struct {
			name string
			args map[string]any
			did  string
		}{
			{ActSend, map[string]any{"agent": "%2 codex (api)", "message": "  run the tests\r\nand fix what fails\x07 "}, "send %2 run the tests\nand fix what fails"},
			{ActKeys, map[string]any{"agent": "%3 Reviewer · claude (web)", "keys": []any{"esc"}}, "keys %3 Escape"},
			{ActNew, map[string]any{"agent": "%2 codex (api)", "cli": "Gemini", "message": "review the diff", "environment": "glm"}, "new %2 gemini glm review the diff"},
			{ActNew, map[string]any{"agent": "%7 Boss · claude (api)", "cli": "codex"}, "new %7 codex  "},
			{ActEnv, map[string]any{"agent": "%2 codex (api)", "environment": "none"}, "env %2 "},
		} {
			f.did = nil
			if a := s.Call(context.Background(), c.name, c.args); a.Err || !slices.Equal(f.did, []string{c.did}) {
				t.Errorf("manual %v: %s = %q, did %q, want %q", manual, c.name, a.Text, f.did, c.did)
			}
		}
		if len(f.asked) != 0 {
			t.Errorf("manual %v: i-mux asked %v", manual, f.asked)
		}
	}
}

func TestActionToolsRefuse(t *testing.T) {
	f := newFake()
	f.answer = yes
	s := server(f)
	codex, waiting := "%2 codex (api)", "%1 claude (api)"
	for _, c := range []struct {
		name string
		args map[string]any
	}{
		{ActSend, map[string]any{"agent": codex, "message": "   "}},
		{ActSend, map[string]any{"agent": codex, "message": strings.Repeat("x", MaxMessage+1)}},
		{ActSend, map[string]any{"agent": "%2", "message": "a pane alone tells the user nothing"}},
		{ActSend, map[string]any{"agent": "%2 claude (api)", "message": "another agent's name"}},
		{ActSend, map[string]any{"agent": "%4 gemini (web)", "message": "hi"}},
		{ActSend, map[string]any{"agent": "%9", "message": "hi"}},
		{ActSend, map[string]any{"agent": "%7 Boss · claude (api)", "message": "itself"}},
		{ActSend, map[string]any{"agent": "%8 Boss 2 · claude (web)", "message": "another Commander"}},
		{ActKeys, map[string]any{"agent": "%8 Boss 2 · claude (web)", "keys": []any{"1"}}},
		{ActClose, map[string]any{"agent": "%8 Boss 2 · claude (web)"}},
		{ActEnv, map[string]any{"agent": "%7 Boss · claude (api)", "environment": "glm"}},
		{ActKeys, map[string]any{"agent": waiting, "keys": []any{"C-c"}}},
		{ActKeys, map[string]any{"agent": waiting, "keys": []any{"a"}}},
		{ActKeys, map[string]any{"agent": waiting, "keys": []any{}}},
		{ActKeys, map[string]any{"agent": waiting, "keys": []any{"1", "1", "1", "1", "1", "1", "1", "1", "1"}}},
		{ActKeys, map[string]any{"agent": waiting, "keys": []any{"enter; kill-server"}}},
		{ActNew, map[string]any{"agent": waiting, "cli": "bash"}},
		{ActNew, map[string]any{"agent": waiting, "cli": "codex", "environment": "../../x"}},
		{ActEnv, map[string]any{"agent": codex, "environment": "work"}},
		{ActEnv, map[string]any{"agent": codex, "environment": "nope"}},
		{"run_command", map[string]any{"command": "rm -rf /"}},
	} {
		if a := s.Call(context.Background(), c.name, c.args); !a.Err {
			t.Errorf("%s %v = %q, want refused", c.name, c.args, a.Text)
		}
	}
	if len(f.did) != 0 || len(f.asked) != 0 {
		t.Errorf("refused calls did %v, asked %v", f.did, f.asked)
	}
}

// TestAsksAboutAgents: closing is always asked by i-mux; what answers
// another agent's question is in auto mode, a CLI without hooks included.
func TestAsksAboutAgents(t *testing.T) {
	i18n.SetLocale("en")
	closing := map[string]any{"agent": "%3 Reviewer · claude (web)"}
	keys := map[string]any{"agent": "%1 claude (api)", "keys": []any{"1", "enter"}}
	send := map[string]any{"agent": "%1 claude (api)", "message": "1"}
	quiet := map[string]any{"agent": "%2 codex (api)", "keys": []any{"y"}}
	for _, c := range []struct {
		name   string
		args   map[string]any
		manual bool
		ask    string // "" not asked
		did    string
	}{
		{ActClose, closing, true, "close Reviewer · claude (web)", "close %3"},
		{ActClose, closing, false, "close Reviewer · claude (web)", "close %3"},
		{ActKeys, keys, true, "", "keys %1 1,Enter"},
		{ActKeys, keys, false, "press 1 Enter in claude (api)", "keys %1 1,Enter"},
		{ActSend, send, true, "", "send %1 1"},
		{ActSend, send, false, `claude (api): "1"`, "send %1 1"},
		{ActKeys, quiet, false, "press y in codex (api)", "keys %2 y"},
	} {
		for _, ok := range []bool{false, true} {
			f := newFake()
			f.manual, f.asking = c.manual, map[string]bool{"%2": true}
			if ok {
				f.answer = yes
			}
			a := server(f).Call(context.Background(), c.name, c.args)
			if c.ask == "" {
				if len(f.asked) != 0 || a.Err {
					t.Errorf("%s manual: asked %v, %q", c.name, f.asked, a.Text)
				}
				continue
			}
			if len(f.asked) != 1 || !strings.Contains(strings.Join(f.asked[0].Text, "\n"), c.ask) || f.asked[0].No != "No" || len(f.asked[0].Choices) != 1 {
				t.Errorf("%s: asked %+v, want %q", c.name, f.asked, c.ask)
			}
			if ok && (a.Err || !slices.Equal(f.did, []string{c.did})) || !ok && (!a.Err || len(f.did) != 0) {
				t.Errorf("%s, yes %v: %q, did %q", c.name, ok, a.Text, f.did)
			}
		}
	}
	// The agent went, or another took its pane, while the user thought.
	f := newFake()
	f.answer = func(context.Context, Question) (int, error) {
		f.agents[2].CLI = "codex"
		return 0, nil
	}
	if a := server(f).Call(context.Background(), ActClose, closing); !a.Err || len(f.did) != 0 {
		t.Errorf("closed another agent: %q %v", a.Text, f.did)
	}
	// Nobody to ask.
	f = newFake()
	f.answer = func(context.Context, Question) (int, error) { return -1, ErrNobody }
	if a := server(f).Call(context.Background(), ActClose, closing); !a.Err || len(f.did) != 0 || !strings.Contains(a.Text, "no i-mux terminal") {
		t.Errorf("nobody: %q %v", a.Text, f.did)
	}
}

func TestFinalWords(t *testing.T) {
	for _, w := range []string{
		"Submit order", "Send the payment", "Send money", "Buy now", "Pay €20", "Delete forever", "Install", "Sign in with Google", "LOG IN", "Allow access", "Place order", "delete", "Uninstall app", "Share…",
		"Para gönder", "Sil", "SİL", "Satın Al", "satin al", "Ödeme yap", "Siparişi onayla", "İzin ver", "Yükle", "Giriş yap", "Kaydol", "Paylaş", "Kaldır", "Öde", "Üye ol", "Kabul ediyorum", "Giriş", "Giriş düğmesi", "O\u0308de",
	} {
		if !Final(w) {
			t.Errorf("Final(%q) = false", w)
		}
	}
	for _, w := range []string{"", "the search box", "the Compose button", "Inbox", "address bar", "arama kutusu", "Ayrıntılar", "gelen kutusu", "next page", "sonraki sayfa", "the postal code field", "mesaj giriş alanı", "Mesaj girişi", "metin giriş kutusu"} {
		if Final(w) || Message(w) {
			t.Errorf("Final(%q) = %v, Message = %v", w, Final(w), Message(w))
		}
	}
	for _, w := range []string{"the Send button", "Post", "Reply", "Gönder düğmesi", "GÖNDER", "gonder", "Go\u0308nder", "Oğuz'a mesajı gönder", "Yanıtla"} {
		if !Message(w) || Final(w) {
			t.Errorf("Message(%q) = %v, Final = %v", w, Message(w), Final(w))
		}
	}
}

func TestCommandWindows(t *testing.T) {
	for _, w := range []desktop.Window{
		{App: "Terminal"},
		{App: "iTerm2"},
		{App: "WindowsTerminal"},
		{App: "cmd"},
		{App: "powershell"},
		{App: "gnome-terminal-server"},
		{App: "Code"},
		{App: "Code.exe"},
		{App: "Cursor"},
		{App: "System Settings"},
		{App: "Sistem Ayarları"},
		{App: "regedit"},
		{App: "Registry Editor"},
		{App: "Taskmgr"},
		// As Windows names them (T211.4).
		{App: "devenv"},
		{App: "studio64"},
		{App: "mintty"},
		{App: "ConEmu64"},
		{App: "python (conhost)"},
		// A name macOS translates (T212.3).
		{App: "Терминал", Prog: "Terminal"},
		{App: "System\u00adeinstellungen", Prog: "System Settings"},
		{App: "Task Manager"},
		{App: "ApplicationFrameHost", Title: "Settings"},
		{App: "ApplicationFrameHost", Title: "Ayarlar"},
		{App: "ApplicationFrameHost (SystemSettings)", Title: "Einstellungen"}, // T213.1
		{App: "explorer (Control Panel)", Title: "Systemsteuerung"},            // T215.4
		{App: "rundll32", Title: "Eigenschaften von Maus"},
		{App: "gnome-control-center"},
		// Linux's, by their windows' class, and by a process's name cut short (T216.3).
		{App: "Gnome-control-center", Prog: "gnome-control-c"},
		{App: "gnome-control-c"},
		{App: "org.gnome.Settings"},
		{App: "org.gnome.Console", Prog: "kgx"},
		{App: "jetbrains-studio", Prog: "java"},
		{App: "Gnome-system-monitor"},
		{App: "Xfce4-settings-manager"},
		{App: "Xfce4-taskmanager"},
		{App: "Gcr-prompter"},
		{App: "Xcode"},
		{App: "msrdc", Title: "user@pc: ~ (Ubuntu)"},
		{App: "mstsc", Title: "server"},
		{App: "vmconnect"},
		{App: "wslsettings"},
		{Title: "Görev Yöneticisi"},
	} {
		if !Commands(w) {
			t.Errorf("Commands(%q %q) = false", w.App, w.Title)
		}
	}
	for _, w := range []desktop.Window{{App: "Google Chrome", Title: "Terminal tutorial"}, {App: "Notes", Title: "code"}, {App: "Safari"}, {App: "Mail"}, {App: "explorer", Title: "Control Panel notes"}, {App: "ApplicationFrameHost", Title: "Calculator"}, {App: "WhatsApp"}} {
		if Commands(w) {
			t.Errorf("Commands(%q %q) = true", w.App, w.Title)
		}
	}
}

func TestWrap(t *testing.T) {
	if got := wrap("one two three\n\nfour", 8, 9); !slices.Equal(got, []string{"one two", "three", "four"}) {
		t.Errorf("wrap %q", got)
	}
	if got := wrap("漢字漢字漢字", 8, 9); !slices.Equal(got, []string{"漢字漢字", "漢字"}) {
		t.Errorf("wrap wide %q", got)
	}
	if got := wrap(strings.Repeat("ü", 25), 10, 2); !slices.Equal(got, []string{strings.Repeat("ü", 10), strings.Repeat("ü", 10) + " …"}) {
		t.Errorf("wrap %q", got)
	}
}

func TestKeyName(t *testing.T) {
	for k, want := range map[string]string{"enter": "Enter", "Return": "Enter", "ESC": "Escape", "up": "Up", "Tab": "Tab", "Y": "y", "0": "0", "9": "9"} {
		if got, ok := KeyName(k); !ok || got != want {
			t.Errorf("KeyName(%q) = %q, %v", k, got, ok)
		}
	}
	for _, k := range []string{"C-c", "a", "q", "10", "", "F1", "BSpace", "Enter Enter"} {
		if got, ok := KeyName(k); ok {
			t.Errorf("KeyName(%q) = %q, want refused", k, got)
		}
	}
}

// client talks to a Server as Claude Code does: its requests go in one by
// one, and stdin stays open.
type client struct {
	t   *testing.T
	in  *io.PipeWriter
	out *bufio.Scanner
	end chan error
}

func serve(t *testing.T, s *Server) *client {
	t.Helper()
	ir, iw := io.Pipe()
	or, ow := io.Pipe()
	c := &client{t: t, in: iw, out: bufio.NewScanner(or), end: make(chan error, 1)}
	c.out.Buffer(nil, 8<<20)
	go func() {
		c.end <- s.Serve(context.Background(), "v1", ir, ow)
		ow.Close()
	}()
	t.Cleanup(func() { iw.Close(); or.Close() })
	return c
}

func (c *client) say(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.in, line+"\n"); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) hear() map[string]any {
	c.t.Helper()
	if !c.out.Scan() {
		c.t.Fatal("no answer")
	}
	var m map[string]any
	if err := json.Unmarshal(c.out.Bytes(), &m); err != nil {
		c.t.Fatalf("%q: %v", c.out.Text(), err)
	}
	return m
}

func TestMCPProtocol(t *testing.T) {
	f := newFake()
	c := serve(t, server(f))
	c.say(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	if v := c.hear()["result"].(map[string]any)["protocolVersion"]; v != "2025-03-26" {
		t.Errorf("version %v", v)
	}
	c.say(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	c.say(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	var names []string
	for _, tl := range c.hear()["result"].(map[string]any)["tools"].([]any) {
		tool := tl.(map[string]any)
		names = append(names, tool["name"].(string))
		req, _ := tool["inputSchema"].(map[string]any)["required"].([]any)
		if n := tool["name"]; (n == "click" || n == "type" || n == "key") != slices.Contains(req, any("effect")) {
			t.Errorf("%v requires %v", n, req)
		}
	}
	if want := []string{"list_agents", "read_agent", "show_agent", ActSend, ActKeys, ActNew, ActClose, ActEnv, "choose_window", "screenshot", "click", "type", "key", "scroll", "do_steps", "open_app", "watch_window", "stop_watching"}; !slices.Equal(names, want) {
		t.Errorf("tools %v, want %v", names, want)
	}
	for _, a := range allowed {
		if !slices.Contains(names, a) {
			t.Errorf("allowed %s is no tool", a)
		}
	}
	c.say(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"send_message","arguments":{"agent":"%2 codex (api)","message":"hello"}}}`)
	if r := c.hear()["result"].(map[string]any); r["isError"] != false {
		t.Errorf("call: %v", r)
	}
	c.say(`{"jsonrpc":"2.0","id":4,"method":"nope"}`)
	if c.hear()["error"] == nil {
		t.Error("an unknown method")
	}
	c.say(`not json`)
	if c.hear()["error"] == nil {
		t.Error("bad JSON")
	}
	if !slices.Equal(f.did, []string{"send %2 hello"}) {
		t.Errorf("did %v", f.did)
	}
	c.in.Close()
	if err := <-c.end; err != nil {
		t.Error(err)
	}
}

// TestCancel: a call the user stops, and those waiting when Claude goes, do
// nothing; the requests are read while a call waits.
func TestCancel(t *testing.T) {
	f := newFake()
	open := make(chan struct{}, 4)
	f.answer = func(ctx context.Context, _ Question) (int, error) {
		open <- struct{}{}
		<-ctx.Done()
		return 0, nil // a yes that comes too late
	}
	c := serve(t, server(f))
	call := `{"jsonrpc":"2.0","id":%,"method":"tools/call","params":{"name":"close_agent","arguments":{"agent":"%3 Reviewer · claude (web)"}}}`
	c.say(strings.Replace(call, "%", "1", 1))
	<-open
	c.say(`{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if r := c.hear(); r["id"] != 2.0 {
		t.Errorf("while a call waits: %v", r)
	}
	c.say(strings.Replace(call, "%", "3", 1)) // waits its turn, stopped there
	c.say(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":3}}`)
	c.say(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`)
	c.say(strings.Replace(call, "%", "4", 1))
	<-open // 3 was never asked: this is 4
	c.in.Close()
	if err := <-c.end; err != nil {
		t.Error(err)
	}
	if len(f.did) != 0 || len(f.asked) != 2 {
		t.Errorf("did %v, asked %d times", f.did, len(f.asked))
	}
}

// TestArgsAreLockedDown: no built-in tool, no other server, the manual mode
// whatever the user's settings, and no acting tool without a question.
func TestArgsAreLockedDown(t *testing.T) {
	a := Args(Spec{Settings: "/h/s.json", MCPConfig: "/h/mcp.json", SessionID: "u-1", Model: "sonnet"})
	s := strings.Join(slices.DeleteFunc(slices.Clone(a), func(x string) bool { return x == Prompt }), "\x00")
	for _, want := range []string{
		"--settings=/h/s.json", "--tools\x00\x00", "--strict-mcp-config\x00--mcp-config\x00/h/mcp.json", "--permission-mode\x00default\x00", "--model\x00sonnet", "--session-id\x00u-1",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("args lack %q: %q", want, a)
		}
	}
	from, to := slices.Index(a, "--allowedTools"), slices.Index(a, "--append-system-prompt")
	if want := []string{"mcp__commander__list_agents", "mcp__commander__read_agent", "mcp__commander__show_agent", "mcp__commander__screenshot", "mcp__commander__choose_window", "mcp__commander__stop_watching", "mcp__commander__close_agent"}; from < 0 || to < from || !slices.Equal(a[from+1:to], want) {
		t.Errorf("allowed %q", a)
	}
	for _, bad := range []string{"--dangerously-skip-permissions", "bypassPermissions", "--add-dir", "--resume", "mcp__commander__*", "mcp__commander\x00"} {
		if strings.Contains(s, bad) {
			t.Errorf("args have %q: %q", bad, a)
		}
	}
	r := Args(Spec{MCPConfig: "m", Resume: "s-1", SessionID: "u-2"})
	if !slices.Contains(r, "--resume") || slices.Contains(r, "--session-id") || slices.Contains(r, "--model") || !slices.Contains(r, "--strict-mcp-config") {
		t.Errorf("resume args %q", r)
	}
}

func TestMCPConfig(t *testing.T) {
	b, err := MCPConfig("/bin/imux")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		MCPServers map[string]struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	srv, ok := c.MCPServers[ServerName]
	if len(c.MCPServers) != 1 || !ok || srv.Command != "/bin/imux" || !slices.Equal(srv.Args, []string{"__commander-mcp"}) {
		t.Errorf("config %s", b)
	}
}

// windows makes a fake desktop with ws for s, and gives its actions.
func windows(t *testing.T, s *Server, ws string) *desktop.Fake {
	t.Helper()
	d := &desktop.Fake{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(d.Dir, "windows.json"), []byte(ws), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Open = func(context.Context) (desktop.Desktop, error) { return d, nil }
	return d
}

const twoWindows = `[{"id":"9","app":"Terminal","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":2560,"h":1440},{"id":"6","app":"Code","title":"x.go","x":0,"y":0,"w":900,"h":600},{"id":"3","app":"1Password","title":"Vault","x":0,"y":0,"w":800,"h":600}]`

// pickThen answers the window box with the window n (-1: Everything) and the rest with then.
func pickThen(n int, then func(context.Context, Question) (int, error)) func(context.Context, Question) (int, error) {
	return func(ctx context.Context, q Question) (int, error) {
		if strings.HasPrefix(q.Title, "🖥️") {
			return n + 1, nil // the first is Everything
		}
		if then == nil {
			return -1, nil
		}
		return then(ctx, q)
	}
}

// TestChooseWindow: the user picks it in i-mux's box, without the terminal
// and password managers; Claude is told that window's title only.
func TestChooseWindow(t *testing.T) {
	i18n.SetLocale("en")
	ctx := context.Background()
	f := newFake()
	s := server(f)
	windows(t, s, twoWindows)
	for _, tool := range []string{"screenshot", "click", "type", "key", "scroll"} {
		if a := s.Call(ctx, tool, map[string]any{"what": "x"}); !a.Err || !strings.Contains(a.Text, "choose_window") {
			t.Errorf("%s before a window: %q", tool, a.Text)
		}
	}
	a := s.Call(ctx, "choose_window", map[string]any{"why": "read your mail"})
	if !a.Err || strings.Contains(a.Text, "Mail") || strings.Contains(a.Text, "x.go") || s.work != nil {
		t.Errorf("no window picked: %q", a.Text)
	}
	if q := f.asked[0]; !slices.Equal(q.Choices, []string{"🖥️ Everything: the whole screen and every app", "chrome — Mail", "Code — x.go"}) || !slices.Equal(q.Text, []string{"read your mail"}) || q.No == "" {
		t.Errorf("the box %+v", q)
	}
	f.answer = pickThen(0, nil)
	if a = s.Call(ctx, "choose_window", map[string]any{"why": "x"}); a.Err || !strings.Contains(a.Text, `"chrome — Mail"`) || strings.Contains(a.Text, "x.go") {
		t.Errorf("picked: %q", a.Text)
	}
	if a = s.Call(ctx, "screenshot", nil); a.Err || len(a.PNG) == 0 || s.work.Home != "9" {
		t.Errorf("screenshot: %q home %q", a.Text, s.work.Home)
	}

	// More windows than a page: the last choice goes on, and around.
	var many []string
	for i := range pickPage + 2 {
		many = append(many, `{"id":"w`+string(rune('a'+i))+`","app":"app","title":"`+string(rune('a'+i))+`","x":0,"y":0,"w":800,"h":600}`)
	}
	f = newFake()
	s = server(f)
	windows(t, s, "["+strings.Join(many, ",")+"]")
	n := 0
	f.answer = func(_ context.Context, q Question) (int, error) {
		if n++; n < 3 {
			return len(q.Choices) - 1, nil
		}
		return 2, nil
	}
	if a = s.Call(ctx, "choose_window", nil); a.Err || !strings.Contains(a.Text, `"app — b"`) || len(f.asked) != 3 || len(f.asked[1].Choices) != 4 {
		t.Errorf("pages: %q, asked %d", a.Text, len(f.asked))
	}
	// The terminal itself, not known to be one: refused once it is picked.
	f.answer = pickThen(0, nil)
	if a = s.Call(ctx, "choose_window", nil); !a.Err || !strings.Contains(a.Text, "terminal") {
		t.Errorf("the terminal: %q", a.Text)
	}
	// Picked on the phone (D229) the window in front may be any program, but
	// none that runs commands.
	f.away = true
	if a = s.Call(ctx, "choose_window", nil); a.Err || !strings.Contains(a.Text, `"app — a"`) {
		t.Errorf("in front, picked on the phone: %q", a.Text)
	}
	s.Open = func(context.Context) (desktop.Desktop, error) { return nil, errors.New("no desktop") }
	s.desk = nil
	if a = s.Call(ctx, "choose_window", nil); !a.Err || a.Text != "no desktop" {
		t.Errorf("no desktop: %q", a.Text)
	}
}

// TestAsksAboutSteps: what i-mux asks in every mode, and about a message
// unless the mode is known to be Auto (D226), a no or nobody there being
// nothing done.
func TestAsksAboutSteps(t *testing.T) {
	i18n.SetLocale("en")
	ctx := context.Background()
	const chrome, code = 0, 1
	const never, unlessAuto, always = "never", "unless Auto", "always"
	for _, c := range []struct {
		win  int
		tool string
		args map[string]any
		asks string
		did  string
	}{
		{chrome, "click", map[string]any{"x": 1.0, "y": 1.0, "what": "Inbox", "effect": "none"}, never, "click"},
		{chrome, "click", map[string]any{"x": 1.0, "y": 1.0, "what": "Inbox", "effect": "final"}, always, "click"},
		{chrome, "click", map[string]any{"x": 1.0, "y": 1.0, "what": "Inbox"}, always, "click"}, // it does not say
		{chrome, "click", map[string]any{"x": 1.0, "y": 1.0, "what": "Inbox", "effect": "nothing"}, always, "click"},
		{chrome, "click", map[string]any{"x": 1.0, "y": 1.0, "what": "the Send button", "effect": "none"}, unlessAuto, "click"},
		{chrome, "click", map[string]any{"x": 1.0, "y": 1.0, "what": "Gönder", "effect": "message"}, unlessAuto, "click"},
		{chrome, "key", map[string]any{"key": "enter", "what": "the chat with Ada", "effect": "message"}, unlessAuto, "key enter"},
		{chrome, "click", map[string]any{"x": 1.0, "y": 1.0, "what": "Send the payment", "effect": "message"}, always, "click"},
		{chrome, "type", map[string]any{"text": "delete it", "what": "the search box", "effect": "none"}, never, "type"},
		{chrome, "key", map[string]any{"key": "enter", "what": "the search box", "effect": "none"}, never, "key enter"},
		{chrome, "key", map[string]any{"key": "delete", "what": "the mail", "effect": "none"}, always, "key delete"},
		{chrome, "key", map[string]any{"key": "cmd+backspace", "what": "the file", "effect": "none"}, always, "key cmd+backspace"},
		{chrome, "scroll", map[string]any{"x": 1.0, "y": 1.0, "what": "sent mail", "direction": "down"}, never, "scroll"},
		{code, "click", map[string]any{"x": 1.0, "y": 1.0, "what": "Inbox", "effect": "none"}, always, "click"},
		{code, "scroll", map[string]any{"x": 1.0, "y": 1.0, "what": "list", "direction": "down"}, always, "scroll"},
	} {
		for _, mode := range []Mode{ModeUnknown, ModeAuto, ModeAsked} {
			asks := c.asks == always || c.asks == unlessAuto && mode != ModeAuto
			for _, ok := range []bool{false, true} {
				f := newFake()
				f.manual, f.unsaid = mode == ModeAsked, mode == ModeUnknown
				f.answer = pickThen(c.win, nil)
				if ok {
					f.answer = pickThen(c.win, yes)
				}
				s := server(f)
				d := windows(t, s, strings.Replace(twoWindows, `"w":2560,"h":1440`, `"w":320,"h":180`, 1)) // small: many pictures
				if a := s.Call(ctx, "choose_window", nil); a.Err {
					t.Fatal(a.Text)
				}
				s.Call(ctx, "screenshot", nil)
				clearActions(d)
				f.asked = nil
				a := s.Call(ctx, c.tool, c.args)
				if (len(f.asked) == 1) != asks {
					t.Errorf("%s %v mode %v: asked %v", c.tool, c.args, mode, f.asked)
				}
				if asks && len(f.asked) == 1 {
					if what, _ := c.args["what"].(string); !strings.Contains(strings.Join(f.asked[0].Text, "\n"), what) || len(f.asked[0].Text) < 3 {
						t.Errorf("%s: the box says %q", c.tool, f.asked[0].Text)
					}
				}
				if done := strings.Contains(did(d), "\n"+c.did); done != (ok || !asks) || a.Err == done {
					t.Errorf("%s %v mode %v yes %v: %q did\n%s", c.tool, c.args, mode, ok, a.Text, did(d))
				}
			}
		}
	}
}

// TestAutoPause: in auto mode a message nobody was asked about waits, and Esc
// stops it there; any other step waits only where the system does not tell
// of the user's hands, which stop it elsewhere (D240). The manual mode does
// not wait, nor a step just asked about. After MaxSteps i-mux asks whether
// to go on.
func TestAutoPause(t *testing.T) {
	i18n.SetLocale("en")
	f := newFake()
	f.answer = pickThen(0, yes)
	s := server(f)
	d := windows(t, s, twoWindows)
	bg := context.Background()
	s.Call(bg, "choose_window", nil)
	s.Pause = time.Hour
	step := func(what string) Answer {
		ctx, cancel := context.WithTimeout(bg, 100*time.Millisecond)
		defer cancel()
		return s.Call(ctx, "type", map[string]any{"text": "x", "what": what, "effect": "none"})
	}
	if a := step("the search box"); a.Err || !strings.Contains(did(d), "type") {
		t.Errorf("a step waited: %q\n%s", a.Text, did(d))
	}
	clearActions(d)
	if a := step("Send"); !a.Err || strings.Contains(did(d), "type") {
		t.Errorf("a message stopped in its pause: %q\n%s", a.Text, did(d))
	}
	put(t, d, "idle", "not told")
	if a := step("the search box"); !a.Err || strings.Contains(did(d), "type") {
		t.Errorf("a step stopped in its pause: %q\n%s", a.Text, did(d))
	}
	if a := step("Send"); !a.Err || strings.Contains(did(d), "type") {
		t.Errorf("a message stopped in its pause: %q\n%s", a.Text, did(d))
	}
	s.Pause = 30 * time.Millisecond
	at := time.Now()
	if a := s.Call(bg, "type", map[string]any{"text": "x", "what": "box", "effect": "none"}); a.Err || time.Since(at) < s.Pause {
		t.Errorf("auto: %q after %v", a.Text, time.Since(at))
	}
	s.Pause = time.Hour
	if a := s.Call(bg, "type", map[string]any{"text": "x", "what": "the Buy button", "effect": "none"}); a.Err {
		t.Errorf("asked about: %q", a.Text)
	}
	f.manual = true
	if a := s.Call(bg, "type", map[string]any{"text": "x", "what": "box", "effect": "none"}); a.Err {
		t.Errorf("manual: %q", a.Text)
	}
	f.asked, s.work.steps = nil, MaxSteps
	if a := s.Call(bg, "type", map[string]any{"text": "x", "what": "box", "effect": "none"}); a.Err || len(f.asked) != 1 || !strings.Contains(strings.Join(f.asked[0].Text, " "), "50 steps") || s.work.steps != 1 {
		t.Errorf("after the most steps: %q, asked %v, steps %d", a.Text, f.asked, s.work.steps)
	}
}
