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

// commanderClaude is the Commander's Claude (D224), sourced by fake-claude
// once it runs ($log/claude.sh): started with the Commander's --mcp-config
// it starts the server that names and passes it each line added to
// $log/commander.calls, stdin staying open as Claude Code keeps it. An
// ordinary Claude does nothing here.
const commanderClaude = `cfg="" prev=""
for a in "$@"; do
	[ "$prev" = --mcp-config ] && cfg="$a"
	prev="$a"
done
case "$cfg" in
*/commander/mcp.json)
	cmd=$(sed -n 's/^ *"command": "\(.*\)",*$/\1/p' "$cfg")
	: >>"$log/commander.calls"
	tail -n +1 -f "$log/commander.calls" | "$cmd" __commander-mcp >"$log/commander.mcp" 2>&1 &
	;;
esac
`

// commander is an open Commander and the calls its Claude makes.
type commander struct {
	h    *H
	c    *Client
	pane string
	id   int
}

// openCommander presses prefix Space and opens the Commander on the right.
func openCommander(h *H, c *Client) *commander {
	h.t.Helper()
	before := h.mustEngine("list-panes", "-a", "-F", "#{pane_id}")
	c.openWith(h, keyPrefix+" ", "As the Commander: on")
	c.Write("r")
	h.run("claude", h.runs("claude")+1)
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
	k.c.waitScreenAfter(k.h, mark, want, 15*time.Second)
	time.Sleep(700 * time.Millisecond)
	k.c.Write("ok jk\r")
	time.Sleep(1300 * time.Millisecond)
	if a := k.answered(); a != "" {
		k.h.t.Fatalf("answered before the user did: %s", a)
	}
	if yes {
		k.c.Write("\x1b[B")
		time.Sleep(150 * time.Millisecond)
	}
	k.c.Write("\r")
}

// TestCommander (T198.1, T198.2, T198.4): prefix Space offers the places
// with the 🎙️ row on; the pane that opens is Claude locked to i-mux's
// tools, an ordinary Claude opens beside it as always, and prefix Space
// goes back to it. Its message reaches an agent; closing one is asked by
// i-mux, and a no, or a call stopped, does nothing.
func TestCommander(t *testing.T) {
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.sh"), []byte(commanderClaude))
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
	if got := h.paneOpt(k.pane, "#{@imux_commander} #{@imux_label} #{@imux_cwd}"); got != "1 🎙️ Commander "+h.Homes.Project {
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
// i-mux's box; in auto mode a click goes on by itself, "the Send button"
// is asked, and in the manual mode only the final step is.
func TestCommanderComputer(t *testing.T) {
	deskDir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(deskDir, "windows.json"), []byte(`[`+
		`{"id":"9","app":"Terminal","title":"imux","x":0,"y":0,"w":800,"h":600},`+
		`{"id":"3","app":"1Password","title":"Vault","x":0,"y":0,"w":800,"h":600},`+
		`{"id":"4","app":"notes","title":"todo","x":0,"y":0,"w":800,"h":600,"away":true},`+
		`{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":2560,"h":1440}]`))
	t.Setenv("IMUX_DESKTOP_FAKE", deskDir)
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.sh"), []byte(commanderClaude))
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
	k.asked(mark, "chrome — Mail", true)
	k.answer("chrome — Mail")
	if scr := stripANSI(c.Output()[mark:]); strings.Contains(scr, "Vault") || strings.Contains(scr, "Terminal — imux") || !strings.Contains(scr, "notes — todo · not on screen") || !strings.Contains(scr, "write a mail") {
		t.Errorf("the window box:\n%s", scr)
	}
	if strings.Contains(k.answered(), "todo") {
		t.Errorf("Claude was told of the other windows: %s", k.answered())
	}
	k.call("screenshot", `{}`)
	k.answer(`"type":"image"`)

	// Auto: nothing said the mode.
	k.call("click", `{"x":640,"y":360,"what":"the Compose button","final":false}`)
	k.answer(`"isError":false`)
	if !strings.Contains(actions(), "click 1380 770 right=false double=false\n") {
		t.Errorf("the click:\n%s", actions())
	}
	mark = c.Mark()
	k.call("click", `{"x":10,"y":10,"what":"the Send button","final":false}`)
	k.asked(mark, "click the Send button (10, 10)", false)
	k.answer("said no")
	if n := strings.Count(actions(), "click"); n != 1 {
		t.Errorf("a refused click was done:\n%s", actions())
	}

	// Manual, as the Commander's hook tells it.
	manual := func() {
		t.Helper()
		cmd := exec.Command(h.Bin, "__hook", "claude")
		cmd.Env = append(os.Environ(), "IMUX_PANE="+k.pane)
		cmd.Stdin = strings.NewReader(`{"hook_event_name":"PreToolUse","permission_mode":"default","tool_name":"mcp__commander__type"}`)
		if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("__hook: %v %s", err, out)
		}
	}
	manual()
	k.call("type", `{"text":"hello there","what":"the To field","final":false}`)
	k.answer(`"isError":false`)
	if !strings.Contains(actions(), "type") {
		t.Errorf("the text:\n%s", actions())
	}
	manual()
	mark = c.Mark()
	k.call("key", `{"key":"enter","what":"send the mail","final":true}`)
	k.asked(mark, "press enter", true)
	k.answer(`"isError":false`)
	if a := actions(); !strings.Contains(a, "key enter") || !strings.HasSuffix(a, "focus 9\n") {
		t.Errorf("the approved key, and the terminal in front again:\n%s", a)
	}
}
