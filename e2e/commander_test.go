//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

// commanderClaude is the Commander's Claude (D220) as fake-claude's print
// mode runs it ($log/claude.headless.sh, after logging its argv and stdin):
// it starts the MCP server its --mcp-config names and sends it the JSON-RPC
// lines of $log/commander.calls, then prints $log/commander.stream, SID
// being the conversation's id. With $log/commander.pause it waits first (a
// run to stop).
const commanderClaude = `cfg="" sid="fake" prev=""
for a in "$@"; do
	case "$prev" in
	--mcp-config) cfg="$a" ;;
	--session-id | --resume) sid="$a" ;;
	esac
	prev="$a"
done
[ -f "$log/commander.pause" ] && sleep 30
cmd=$(sed -n 's/^ *"command": "\(.*\)",*$/\1/p' "$cfg")
# shellcheck disable=SC2046
set -- $(awk '/"args": \[/ { f = 1; next } f && /\]/ { f = 0 } f { gsub(/^ *"|",? *$/, ""); print }' "$cfg")
"$cmd" "$@" <"$log/commander.calls" >"$log/commander-$n.mcp" 2>&1
sed "s/SID/$sid/g" "$log/commander.stream"
`

// TestCommander (T194.1, T194.2): prefix Space opens the bar at the bottom;
// a request runs Claude locked to the commander's tools, with the request on
// stdin; what it looks at shows as it goes, and the message it plans reaches
// the agent only after Enter. A follow-up continues the conversation and its
// plan, dropped with Esc, does nothing; Esc stops a run.
func TestCommander(t *testing.T) {
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.headless.sh"), []byte(commanderClaude))
	agent := h.startSession("codex")
	h.run("codex", 1)
	project := filepath.Base(h.Homes.Project)
	calls := func(msg string) {
		testutil.WriteFile(t, filepath.Join(h.Log, "commander.calls"), []byte(strings.Join([]string{
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_agents","arguments":{}}}`,
			`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read_agent","arguments":{"agent":"` + agent + `"}}}`,
			`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"send_message","arguments":{"agent":"` + agent + `","message":"` + msg + `"}}}`,
		}, "\n")+"\n"))
	}
	testutil.WriteFile(t, filepath.Join(h.Log, "commander.stream"), []byte(strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"SID","model":"fake"}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"mcp__imux__read_agent","input":{"agent":"` + agent + `"}}]},"session_id":"SID"}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"screen","is_error":false}]},"session_id":"SID"}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"codex is idle: I will ask it to run the tests."}]},"session_id":"SID"}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"ok","session_id":"SID"}`,
	}, "\n")+"\n"))
	calls("run the tests now")

	c, _ := h.attach(120, 30)
	time.Sleep(500 * time.Millisecond)
	c.openWith(h, keyPrefix+" ", "What should I do?")
	c.Write("are my agents ok")
	time.Sleep(200 * time.Millisecond)
	c.Write("\r")
	c.waitScreen(h, "Enter does these 1 step(s)", 15*time.Second)
	scr := c.Text()
	for _, want := range []string{
		"› are my agents ok", "👀 read codex (" + project + ")", "codex is idle: I will ask it to run the tests.",
		`1. → codex (` + project + `): "run the tests now"`,
	} {
		if !strings.Contains(scr, want) {
			t.Errorf("the bar lacks %q:\n%s", want, scr)
		}
	}
	argv := splitNUL([]byte(h.readFile(filepath.Join(h.Log, "claude-headless-1.argv"))))
	joined := strings.Join(argv, "\x00")
	for _, want := range []string{
		"-p\x00--output-format\x00stream-json", "--tools\x00\x00--strict-mcp-config\x00--mcp-config",
		"--permission-mode\x00dontAsk", "--allowedTools\x00mcp__imux\x00mcp__imux__*", "--session-id\x00",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv lacks %q: %q", want, argv)
		}
	}
	if strings.Contains(joined, "are my agents ok") {
		t.Errorf("the request is in argv: %q", argv)
	}
	if got := h.readFile(filepath.Join(h.Log, "claude-headless-1.stdin")); got != "are my agents ok" {
		t.Errorf("stdin %q", got)
	}
	mcp := h.readFile(filepath.Join(h.Log, "commander-1.mcp"))
	for _, want := range []string{agent + `\tcodex\tproject ` + project, "Added as step 1 of the plan"} {
		if !strings.Contains(mcp, want) {
			t.Errorf("the MCP server's answers lack %q:\n%s", want, mcp)
		}
	}
	time.Sleep(500 * time.Millisecond)
	if strings.Contains(h.stdinOf("codex", 1), "run the tests now") {
		t.Fatal("the message reached the agent before Enter")
	}
	mark := c.Mark()
	c.Write("\r")
	h.waitFor("the approved message in codex", 10*time.Second, func() bool {
		return strings.Contains(h.stdinOf("codex", 1), "run the tests now")
	})
	c.waitScreenAfter(h, mark, `✓ → codex (`+project+`): "run the tests now"`, 10*time.Second)
	if strings.Contains(h.stdinOf("codex", 1), "[from") {
		t.Errorf("the approved message carries a sender tag: %q", h.stdinOf("codex", 1))
	}
	sid := ""
	for i, a := range argv {
		if a == "--session-id" && i+1 < len(argv) {
			sid = argv[i+1]
		}
	}

	// A follow-up continues the conversation; Esc drops its plan.
	calls("second message")
	mark = c.Mark()
	c.Write("and again\r")
	c.waitScreenAfter(h, mark, "Enter does these 1 step(s)", 15*time.Second)
	argv2 := splitNUL([]byte(h.readFile(filepath.Join(h.Log, "claude-headless-2.argv"))))
	if s := strings.Join(argv2, " "); !strings.Contains(s, "--resume "+sid) || strings.Contains(s, "--session-id") {
		t.Errorf("follow-up argv %q, want --resume %s", argv2, sid)
	}
	mark = c.Mark()
	c.Write("\x1b")
	c.waitScreenAfter(h, mark, "Plan dropped", 5*time.Second)
	time.Sleep(time.Second)
	if strings.Contains(h.stdinOf("codex", 1), "second message") {
		t.Error("a dropped plan reached the agent")
	}

	// Esc stops a run: nothing planned is offered.
	testutil.WriteFile(t, filepath.Join(h.Log, "commander.pause"), nil)
	mark = c.Mark()
	c.Write("slow one\r")
	c.waitScreenAfter(h, mark, "Esc stops", 10*time.Second)
	h.waitFor("the third run", 10*time.Second, func() bool {
		_, err := os.Stat(filepath.Join(h.Log, "claude-headless-3.stdin"))
		return err == nil
	})
	mark = c.Mark()
	c.Write("\x1b")
	c.waitScreenAfter(h, mark, "Stopped: nothing was done.", 10*time.Second)
	plans, _ := filepath.Glob(filepath.Join(h.Homes.Imux, "commander", "plan-*"))
	if len(plans) != 0 {
		t.Errorf("plan files left: %v", plans)
	}
}

// TestCommanderComputer (T195.1, T195.2): Tab in the bar offers the
// desktop's windows, one not on screen last and marked so (T197.1), the
// terminal and password managers left out; in the
// window chosen a picture goes to Claude at once, but a click happens only
// after Enter and a step refused with n never happens.
func TestCommanderComputer(t *testing.T) {
	deskDir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(deskDir, "windows.json"), []byte(`[`+
		`{"id":"9","app":"term","title":"imux","x":0,"y":0,"w":800,"h":600},`+
		`{"id":"3","app":"1Password","title":"Vault","x":0,"y":0,"w":800,"h":600},`+
		`{"id":"4","app":"notes","title":"todo","x":0,"y":0,"w":800,"h":600,"away":true},`+
		`{"id":"5","app":"chrome","title":"Mail","x":100,"y":50,"w":2560,"h":1440}]`))
	t.Setenv("IMUX_DESKTOP_FAKE", deskDir)
	h := newH(t, "[workspace]\nsidebar = false\nagent_bar = false\ntabs = false\n")
	testutil.WriteFile(t, filepath.Join(h.Log, "claude.headless.sh"), []byte(commanderClaude))
	h.startSession("codex")
	h.run("codex", 1)
	testutil.WriteFile(t, filepath.Join(h.Log, "commander.calls"), []byte(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"screenshot","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"click","arguments":{"x":640,"y":360,"what":"the Compose button"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"type","arguments":{"text":"hello there","what":"the To field"}}}`,
	}, "\n")+"\n"))
	testutil.WriteFile(t, filepath.Join(h.Log, "commander.stream"), []byte(strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"SID","model":"fake"}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"I opened a new mail; you did not want the text."}]},"session_id":"SID"}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"ok","session_id":"SID"}`,
	}, "\n")+"\n"))
	actions := func() string { return h.readFile(filepath.Join(deskDir, "actions.log")) }

	c, _ := h.attach(120, 30)
	time.Sleep(500 * time.Millisecond)
	c.openWith(h, keyPrefix+" ", "What should I do?")
	mark := c.Mark()
	c.Write("\t")
	c.waitScreenAfter(h, mark, "Which window should I work in?", 15*time.Second)
	h.waitFor("the window list", 5*time.Second, func() bool { return strings.Contains(c.Text(), "▶ chrome — Mail") })
	if scr := c.Text(); strings.Contains(scr, "Vault") || strings.Contains(scr, "term — imux") || !strings.Contains(scr, "notes — todo · not on screen") {
		t.Errorf("the window list:\n%s", scr)
	}
	mark = c.Mark()
	c.Write("\r")
	c.waitScreenAfter(h, mark, "Computer mode in", 5*time.Second)
	c.Write("write a mail")
	time.Sleep(200 * time.Millisecond)
	mark = c.Mark()
	c.Write("\r")
	c.waitScreenAfter(h, mark, "Enter does this step", 15*time.Second)
	if scr := c.Text(); !strings.Contains(scr, "click the Compose button (640, 360)") || !strings.Contains(scr, "looked at the window") {
		t.Errorf("the step to approve:\n%s", scr)
	}
	time.Sleep(500 * time.Millisecond)
	if strings.Contains(actions(), "click") {
		t.Fatalf("clicked before Enter:\n%s", actions())
	}
	argv := strings.Join(splitNUL([]byte(h.readFile(filepath.Join(h.Log, "claude-headless-1.argv")))), " ")
	if !strings.Contains(argv, "Commander in Computer mode") || strings.Contains(argv, "write a mail") {
		t.Errorf("argv %q", argv)
	}
	mark = c.Mark()
	c.Write("\r")
	c.waitScreenAfter(h, mark, `type "hello there" into the To field`, 15*time.Second)
	if !strings.Contains(actions(), "focus 5\nshot 5\nclick 1380 770 right=false double=false\nshot 5\nfocus 9\n") {
		t.Errorf("the approved click:\n%s", actions())
	}
	mark = c.Mark()
	c.Write("n")
	c.waitScreenAfter(h, mark, "I opened a new mail", 15*time.Second)
	if strings.Contains(actions(), "type") {
		t.Errorf("a refused step was done:\n%s", actions())
	}
	mcp := h.readFile(filepath.Join(h.Log, "commander-1.mcp"))
	for _, want := range []string{`"name":"screenshot"`, `"type":"image"`, "Done.", "said no to this step"} {
		if !strings.Contains(mcp, want) {
			t.Errorf("the MCP server's answers lack %q:\n%s", want, mcp)
		}
	}
	if strings.Contains(mcp, `"name":"send_message"`) {
		t.Errorf("the agents' tools in Computer mode:\n%s", mcp)
	}

	// Esc on a step stops the whole request: nothing is done.
	testutil.WriteFile(t, filepath.Join(h.Log, "commander.calls"), []byte(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"screenshot","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"key","arguments":{"key":"ctrl+w","what":"close the tab"}}}`,
	}, "\n")+"\n"))
	before := actions()
	mark = c.Mark()
	c.Write("close it\r")
	c.waitScreenAfter(h, mark, "press ctrl+w · close the tab", 15*time.Second)
	if argv2 := strings.Join(splitNUL([]byte(h.readFile(filepath.Join(h.Log, "claude-headless-2.argv")))), " "); !strings.Contains(argv2, "--resume ") {
		t.Errorf("a follow-up in the same window starts afresh: %q", argv2)
	}
	mark = c.Mark()
	c.Write("\x1b")
	c.waitScreenAfter(h, mark, "Stopped: nothing was done.", 10*time.Second)
	time.Sleep(300 * time.Millisecond)
	if after := actions(); strings.Contains(after[len(before):], "key") {
		t.Errorf("a stopped step was done:\n%s", after)
	}
	gates, _ := filepath.Glob(filepath.Join(h.Homes.Imux, "commander", "gate-*"))
	if len(gates) != 0 {
		t.Errorf("gate folders left: %v", gates)
	}
	if _, err := os.Stat(filepath.Join(h.Homes.Imux, "commander", "last.json")); err == nil {
		t.Error("Computer mode saved its conversation")
	}
}
