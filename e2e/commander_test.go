//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// commander is an open Commander and the calls its CLI makes: the fake
// agent (A.commander) starts the server and passes it commander.calls.
type commander struct {
	h    *H
	c    *Client
	pane string
	id   int
}

// openCommander presses prefix Space, chooses Claude and opens it as the
// Commander on the right.
func openCommander(h *H, c *Client) *commander { return openCommanderWith(h, c, "claude", "c") }

// openCommanderWith is openCommander for the CLI with this key.
func openCommanderWith(h *H, c *Client, cli, key string) *commander {
	h.t.Helper()
	before := h.mustEngine("list-panes", "-a", "-F", "#{pane_id}")
	opened := c.openWith(h, keyPrefix+" ", "Commander: which agent?")
	mark := c.Mark()
	c.Write(key)
	c.waitScreenAfter(h, mark, "As the Commander: on", 10*time.Second)
	// A menu's icon is as wide as the engine counts it, or the menu leaves a
	// piece of its frame behind (T226.1).
	for _, text := range []string{"Commander: which agent?", "As the Commander: on"} {
		if strings.Contains(stripANSI(c.Output()[opened:]), "\uFE0F "+text) {
			h.t.Errorf("a variation selector before %q", text)
		}
	}
	runs := h.runs(cli)
	c.Write("r")
	h.run(cli, runs+1)
	for _, p := range strings.Fields(h.mustEngine("list-panes", "-a", "-F", "#{pane_id}")) {
		if !strings.Contains(before+"\n", p+"\n") {
			return &commander{h: h, c: c, pane: p}
		}
	}
	h.t.Fatal("no new pane")
	return nil
}

func (k *commander) line(s string) {
	k.h.t.Helper()
	f, err := os.OpenFile(filepath.Join(k.h.Log, "commander.calls"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.WriteString(s + "\n")
		f.Close()
	}
	if err != nil {
		k.h.t.Fatal(err)
	}
}

// call calls a tool; answer waits for what the last call gave.
func (k *commander) call(tool, args string) {
	k.id++
	k.line(`{"jsonrpc":"2.0","id":` + strconv.Itoa(k.id) + `,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`)
}

func (k *commander) answered() string {
	b, _ := os.ReadFile(filepath.Join(k.h.Log, "commander.mcp"))
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, `"id":`+strconv.Itoa(k.id)+`,`) || strings.Contains(l, `"id":`+strconv.Itoa(k.id)+`}`) {
			return l
		}
	}
	return ""
}

func (k *commander) answer(want string) {
	k.h.t.Helper()
	var got string
	k.h.waitFor("the tool's answer", 15*time.Second, func() bool { got = k.answered(); return got != "" })
	if !strings.Contains(got, want) {
		k.h.t.Errorf("the tool answered %q, want %q", got, want)
	}
}

// asked waits for i-mux's box after mark, with want in it, and answers it:
// letters and an Enter after them do nothing, Enter alone is No, a Down
// first the first choice.
func (k *commander) asked(mark int, want string, yes bool) {
	k.h.t.Helper()
	n := 0
	if yes {
		n = 1
	}
	k.pick(mark, want, n)
}

// pick is asked with the nth choice under No; 0 is No.
func (k *commander) pick(mark int, want string, n int) {
	k.h.t.Helper()
	k.c.waitScreenAfter(k.h, mark, want, 15*time.Second)
	time.Sleep(700 * time.Millisecond)
	k.c.Write("ok jk\r")
	time.Sleep(1300 * time.Millisecond)
	if a := k.answered(); a != "" {
		k.h.t.Fatalf("answered before the user did: %s", a)
	}
	for range n {
		k.c.Write("\x1b[B")
		time.Sleep(150 * time.Millisecond)
	}
	k.c.Write("\r")
}

// TestCommander (T198.1, T198.2, T198.4, T199.3): prefix Space asks which
// CLI, then the place with the 🎙️ row on; the pane that opens is Claude locked to i-mux's
// tools, an ordinary Claude opens beside it as always, and prefix Space
// goes back to it. Its message reaches an agent; closing one is asked by
// i-mux, and a no, or a call stopped, does nothing.
func TestCommander(t *testing.T) {
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.commander"), nil)
	agent := h.startSession("codex")
	h.run("codex", 1)
	name := agent + " codex (" + filepath.Base(h.Homes.Project) + ")"

	c, _ := h.attach(140, 40)
	time.Sleep(500 * time.Millisecond)
	k := openCommander(h, c)
	argv := strings.Join(h.run("claude", 1), "\x00")
	dir := filepath.Join(h.Homes.Imux, "commander")
	for _, want := range []string{
		"--tools\x00\x00--strict-mcp-config\x00--mcp-config\x00" + filepath.Join(dir, "mcp.json"), "--permission-mode\x00default\x00",
		"--allowedTools\x00mcp__commander__list_agents\x00", "--session-id\x00", "--settings=" + filepath.Join(dir, "claude-settings.json"),
	} {
		if !strings.Contains(argv, want) {
			t.Errorf("argv lacks %q: %q", want, argv)
		}
	}
	if got := h.paneOpt(k.pane, "#{@imux_commander} #{@imux_label} #{@imux_cwd}"); got != "1 🎙️ Commander · Claude "+h.Homes.Project {
		t.Errorf("the pane's options %q", got)
	}

	k.line(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	k.call("list_agents", `{}`)
	k.answer(name)
	k.call("send_message", `{"agent":"`+name+`","message":"run the tests now"}`)
	k.answer("Sent to codex")
	h.waitFor("the message in codex", 10*time.Second, func() bool {
		return strings.Contains(h.stdinOf("codex", 1), "run the tests now")
	})
	if strings.Contains(h.stdinOf("codex", 1), "[from") {
		t.Errorf("the message carries a sender tag: %q", h.stdinOf("codex", 1))
	}

	// An ordinary Claude beside it, as the menu opens one with the row off.
	if o, e, err := h.imuxEnv(h.inside(agent), "split", "claude", "-v", "--pane", agent); err != nil {
		t.Fatalf("split: %v %s%s", err, o, e)
	}
	if a := strings.Join(h.run("claude", 2), "\x00"); strings.Contains(a, "--tools") || strings.Contains(a, "commander") {
		t.Errorf("an ordinary Claude is locked: %q", a)
	}
	if h.runEnv("claude", 2)["PWD"] != h.Homes.Project {
		t.Errorf("an ordinary Claude runs in %q", h.runEnv("claude", 2)["PWD"])
	}

	// prefix Space goes to the open one, whatever pane is active.
	h.mustEngine("select-pane", "-t", agent)
	c.Write(keyPrefix + " ")
	h.waitFor("the Commander in front", 10*time.Second, func() bool { return h.paneOpt(k.pane, "#{pane_active}") == "1" })
	if n := h.runs("claude"); n != 2 {
		t.Errorf("%d Claudes after prefix Space, want 2", n)
	}

	closing := `{"agent":"` + name + `"}`
	mark := c.Mark()
	k.call("close_agent", closing)
	k.asked(mark, "close codex", false)
	k.answer("said no")
	mark = c.Mark()
	k.call("close_agent", closing) // stopped with Esc in Claude Code
	c.waitScreenAfter(h, mark, "close codex", 15*time.Second)
	k.line(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":` + strconv.Itoa(k.id) + `}}`)
	time.Sleep(time.Second)
	c.Write("\x1b[B\r") // a yes too late: the box is gone
	time.Sleep(500 * time.Millisecond)
	if o := h.mustEngine("list-panes", "-a", "-F", "#{pane_id}"); !strings.Contains(o, agent+"\n") {
		t.Fatal("codex was closed without a yes")
	}
	mark = c.Mark()
	k.call("close_agent", closing)
	k.asked(mark, "close codex", true)
	k.answer(`"isError":false`)
	h.waitFor("codex closed", 10*time.Second, func() bool {
		return !strings.Contains(h.mustEngine("list-panes", "-a", "-F", "#{pane_id}"), agent+"\n")
	})
}

// TestCommanderComputer (T198.2, T198.3): the user picks the window in
// i-mux's box; a click goes on by itself, "the Send button" is asked but in
// Claude Code's auto mode (T200.1), and in the manual mode the message is.
func TestCommanderComputer(t *testing.T) {
	deskDir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(deskDir, "windows.json"), []byte(`[`+
		`{"id":"9","app":"Terminal","title":"imux","x":0,"y":0,"w":800,"h":600},`+
		`{"id":"3","app":"1Password","title":"Vault","x":0,"y":0,"w":800,"h":600},`+
		`{"id":"4","app":"notes","title":"todo","x":0,"y":0,"w":800,"h":600,"away":true},`+
		`{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":2560,"h":1440}]`))
	t.Setenv("IMUX_DESKTOP_FAKE", deskDir)
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.commander"), nil)
	h.startSession("codex")
	h.run("codex", 1)
	actions := func() string {
		b, _ := os.ReadFile(filepath.Join(deskDir, "actions.log"))
		return string(b)
	}
	c, _ := h.attach(140, 40)
	time.Sleep(500 * time.Millisecond)
	k := openCommander(h, c)

	mark := c.Mark()
	k.call("choose_window", `{"why":"write a mail"}`)
	k.pick(mark, "chrome — Mail", 2) // under Everything
	k.answer("chrome — Mail")
	if scr := stripANSI(c.Output()[mark:]); strings.Contains(scr, "Vault") || strings.Contains(scr, "Terminal — imux") || !strings.Contains(scr, "notes — todo · not on screen") || !strings.Contains(scr, "write a mail") {
		t.Errorf("the window box:\n%s", scr)
	}
	if strings.Contains(k.answered(), "todo") {
		t.Errorf("Claude was told of the other windows: %s", k.answered())
	}
	k.call("screenshot", `{}`)
	k.answer(`"type":"image"`)

	// Nothing said the mode: a step goes on, a message is asked.
	k.call("click", `{"x":640,"y":360,"what":"the Compose button","effect":"none"}`)
	k.answer(`"isError":false`)
	if !strings.Contains(actions(), "click 1380 770 right=false double=false\n") {
		t.Errorf("the click:\n%s", actions())
	}
	mark = c.Mark()
	k.call("click", `{"x":10,"y":10,"what":"the Send button","effect":"none"}`)
	k.asked(mark, "click the Send button (10, 10)", false)
	k.answer("said no")
	if n := strings.Count(actions(), "click"); n != 1 {
		t.Errorf("a refused click was done:\n%s", actions())
	}

	// The mode, as the Commander's hook tells it.
	hook := func(mode string) {
		t.Helper()
		cmd := exec.Command(h.Bin, "__hook", "claude")
		cmd.Env = append(os.Environ(), "IMUX_PANE="+k.pane)
		cmd.Stdin = strings.NewReader(`{"hook_event_name":"PreToolUse","permission_mode":"` + mode + `","tool_name":"mcp__commander__type"}`)
		if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("__hook: %v %s", err, out)
		}
	}
	hook("auto") // Auto: a message goes on, a payment does not (D226)
	k.call("click", `{"x":20,"y":10,"what":"the Send button","effect":"message"}`)
	k.answer(`"isError":false`)
	if n := strings.Count(actions(), "click"); n != 2 {
		t.Errorf("in Auto the message was not sent:\n%s", actions())
	}
	hook("auto")
	mark = c.Mark()
	k.call("click", `{"x":20,"y":10,"what":"Send the payment","effect":"message"}`)
	k.asked(mark, "click Send the payment", false)
	k.answer("said no")
	// Three steps in one call (T214.3), the message among them.
	hook("auto")
	k.call("do_steps", `{"steps":[{"tool":"click","x":30,"y":10,"what":"the message box","effect":"none"},`+
		`{"tool":"type","text":"in one go","what":"the message box","effect":"none"},{"tool":"key","key":"enter","what":"the message box","effect":"message"}]}`)
	k.answer("All 3 steps were done")
	if a := actions(); !strings.Contains(a, `type "in one go"`) || !strings.Contains(a, "key enter\n") || strings.Contains(a[strings.LastIndex(a, "click"):], "focus") {
		t.Errorf("three steps in one:\n%s", a)
	}
	hook("default")
	k.call("type", `{"text":"hello there","what":"the To field","effect":"none"}`)
	k.answer(`"isError":false`)
	if !strings.Contains(actions(), `type "hello there"`) {
		t.Errorf("the text:\n%s", actions())
	}
	hook("default")
	mark = c.Mark()
	k.call("key", `{"key":"enter","what":"send the mail","effect":"message"}`)
	k.asked(mark, "press enter", true)
	k.answer(`"isError":false`)
	if a := actions(); strings.Count(a, "key enter") != 2 || !strings.HasSuffix(a, "focus 9\n") {
		t.Errorf("the approved key, and the terminal in front again:\n%s", a)
	}
}

// TestCommanderEverything (T206.2): Everything is the first in the box; the
// Commander opens a program that is not open and types into it, and cannot
// click the terminal i-mux runs in.
func TestCommanderEverything(t *testing.T) {
	deskDir := t.TempDir()
	put := func(name, s string) { testutil.WriteFile(t, filepath.Join(deskDir, name), []byte(s)) }
	put("windows.json", `[{"id":"9","app":"Terminal","title":"imux","x":0,"y":0,"w":800,"h":600}]`)
	put("apps.json", `[{"id":"/a/Notes.app","name":"Notes"}]`)
	t.Setenv("IMUX_DESKTOP_FAKE", deskDir)
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.commander"), nil)
	h.startSession("codex")
	h.run("codex", 1)
	c, _ := h.attach(140, 40)
	time.Sleep(500 * time.Millisecond)
	k := openCommander(h, c)
	mark := c.Mark()
	k.call("choose_window", `{"why":"write a note"}`)
	k.pick(mark, "Everything: the whole screen", 1)
	k.answer("picked Everything")
	k.call("screenshot", `{}`)
	k.answer(`"type":"image"`)
	k.call("click", `{"x":100,"y":100,"what":"Yes, do it","effect":"none"}`)
	k.answer("terminal i-mux runs in")
	k.call("open_app", `{"name":"notes"}`)
	k.answer("in front is")
	k.call("type", `{"text":"milk","what":"the note","effect":"none"}`)
	k.answer(`"isError":false`)
	b, _ := os.ReadFile(filepath.Join(deskDir, "actions.log"))
	if a := string(b); strings.Contains(a, "click") || !strings.Contains(a, "launch /a/Notes.app\n") || !strings.Contains(a, `type "milk"`) || !strings.HasSuffix(a, "focus 9\n") {
		t.Errorf("what was done:\n%s", a)
	}
}

// TestCommanderWatches (T201.1): the Commander watches a chat; a message
// comes, i-mux types a line into its pane, and in Auto it answers; the
// menu's row ends the watch. With a half-typed line there i-mux waits.
func TestCommanderWatches(t *testing.T) {
	deskDir := t.TempDir()
	put := func(name, s string) { testutil.WriteFile(t, filepath.Join(deskDir, name), []byte(s)) }
	put("windows.json", `[{"id":"9","app":"Terminal","title":"imux","x":0,"y":0,"w":800,"h":600},{"id":"5","app":"WhatsApp","title":"Ada","x":0,"y":0,"w":640,"h":480}]`)
	put("lines", "2")
	t.Setenv("IMUX_DESKTOP_FAKE", deskDir)
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.commander"), nil)
	h.startSession("codex")
	h.run("codex", 1)
	c, _ := h.attach(140, 40)
	time.Sleep(500 * time.Millisecond)
	k := openCommander(h, c)
	mark := c.Mark()
	k.call("choose_window", `{"why":"answer Ada"}`)
	k.pick(mark, "WhatsApp — Ada", 2) // under Everything
	k.answer("WhatsApp — Ada")
	k.call("screenshot", `{}`)
	k.answer(`"type":"image"`)
	k.call("watch_window", `{"x":0,"y":0,"width":600,"height":400}`)
	k.answer(`"isError":false`)
	if got := h.paneOpt(k.pane, "#{@imux_label}"); got != "🎙️ Commander · Claude · 👁 WhatsApp" {
		t.Errorf("the label %q", got)
	}
	woken := func() int {
		return strings.Count(h.stdinOf("claude", 1), "[i-mux] The part of WhatsApp you watch changed")
	}
	time.Sleep(4 * time.Second)
	if woken() != 0 {
		t.Fatalf("woken by nothing: %q", h.stdinOf("claude", 1))
	}
	// A line the user has half typed there is left alone.
	c.Write("half")
	time.Sleep(time.Second)
	put("lines", "3")
	time.Sleep(6 * time.Second)
	if woken() != 0 {
		t.Fatalf("typed over the user's line: %q", h.stdinOf("claude", 1))
	}
	c.Write("\x7f\x7f\x7f\x7f")
	h.waitFor("the Commander woken", 40*time.Second, func() bool { return woken() == 1 })
	k.call("screenshot", `{}`)
	k.answer(`"type":"image"`)
	cmd := exec.Command(h.Bin, "__hook", "claude")
	cmd.Env = append(os.Environ(), "IMUX_PANE="+k.pane)
	cmd.Stdin = strings.NewReader(`{"hook_event_name":"PreToolUse","permission_mode":"auto","tool_name":"mcp__commander__type"}`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("__hook: %v %s", err, out)
	}
	k.call("type", `{"text":"hi Ada\n","what":"the message box","effect":"message"}`)
	k.answer(`"isError":false`)
	if b, _ := os.ReadFile(filepath.Join(deskDir, "actions.log")); !strings.Contains(string(b), `type "hi Ada\n"`) {
		t.Errorf("the answer:\n%s", b)
	}
	if o, e, err := h.imuxEnv(h.inside(k.pane), "__commander-watch", "off", "--pane", k.pane); err != nil {
		t.Fatalf("__commander-watch: %v %s%s", err, o, e)
	}
	if got := h.paneOpt(k.pane, "#{@imux_label}"); got != "🎙️ Commander · Claude" {
		t.Errorf("not watching, the label is %q", got)
	}
	put("lines", "5")
	time.Sleep(6 * time.Second)
	if woken() != 1 {
		t.Errorf("woken %d times after the watch ended", woken())
	}
}

// TestCommanderCodex (T199.1, T199.2): Codex as the Commander: locked, its
// tools' server in its pane though Codex gives it little of the
// environment; i-mux asks before each step until Auto is chosen, still asks
// what it always does, and the menu's row turns Auto off again.
func TestCommanderCodex(t *testing.T) {
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "codex.commander"), nil)
	agent := h.startSession("claude")
	h.run("claude", 1)
	name := agent + " claude (" + filepath.Base(h.Homes.Project) + ")"
	c, _ := h.attach(140, 40)
	time.Sleep(500 * time.Millisecond)
	k := openCommanderWith(h, c, "codex", "x")
	argv := strings.Join(h.run("codex", 1), "\x00")
	for _, want := range []string{"features.shell_tool=false", "-s\x00read-only\x00-a\x00never", `mcp_servers.commander.default_tools_approval_mode="approve"`, `TMUX_PANE="` + k.pane + `"`} {
		if !strings.Contains(argv, want) {
			t.Errorf("argv lacks %q: %q", want, argv)
		}
	}
	dir := filepath.Join(h.Homes.Imux, "commander")
	if d := h.runEnv("codex", 1)["PWD"]; d != dir {
		t.Errorf("it runs in %q, want %q", d, dir)
	}
	state := func() string { return h.paneOpt(k.pane, "#{@imux_commander} #{@imux_commander_auto} #{@imux_label}") }
	if got := state(); got != "1  🎙️ Commander · Codex" {
		t.Errorf("the pane's options %q", got)
	}

	k.line(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	k.call("list_agents", `{}`) // looking is not asked
	k.answer(name)
	send := func(text string) int {
		mark := c.Mark()
		k.call("send_message", `{"agent":"`+name+`","message":"`+text+`"}`)
		return mark
	}
	got := func(text string) bool { return strings.Contains(h.stdinOf("claude", 1), text) }
	k.asked(send("first try"), "first try", false)
	k.answer("said no")
	k.asked(send("second try"), "second try", true)
	k.answer("Sent to claude")
	h.waitFor("the message", 10*time.Second, func() bool { return got("second try") })
	if got("first try") {
		t.Error("a refused message was sent")
	}

	// The third choice: from here on by itself.
	mark := send("third try")
	c.waitScreenAfter(h, mark, "go on by itself (Auto)", 15*time.Second)
	time.Sleep(700 * time.Millisecond)
	c.Write("\x1b[B")
	time.Sleep(150 * time.Millisecond)
	c.Write("\x1b[B")
	time.Sleep(150 * time.Millisecond)
	c.Write("\r")
	k.answer("Sent to claude")
	if got := state(); got != "1 1 🎙️ Commander · Codex · Auto" {
		t.Errorf("in Auto the pane's options are %q", got)
	}
	send("fourth try")
	k.answer("Sent to claude")
	mark = c.Mark()
	k.call("close_agent", `{"agent":"`+name+`"}`)
	k.asked(mark, "close claude", false)
	k.answer("said no")

	// Off again, as the menu's row does it.
	if o, e, err := h.imuxEnv(h.inside(agent), "__commander-auto", "off", "--pane", k.pane); err != nil {
		t.Fatalf("__commander-auto: %v %s%s", err, o, e)
	}
	if got := state(); got != "1  🎙️ Commander · Codex" {
		t.Errorf("Auto off, the pane's options are %q", got)
	}
	k.asked(send("fifth try"), "fifth try", false)
	k.answer("said no")
}
