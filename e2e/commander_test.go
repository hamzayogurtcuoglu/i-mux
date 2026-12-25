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
