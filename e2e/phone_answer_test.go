//go:build e2e

package e2e

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// TestPhoneAnswer (D137): what a notification's Allow and Deny run, on the
// real engine: the prompt at the bottom of the agent's screen is found and
// hashed; an answer for another hash presses nothing; Allow presses the key
// Auto-approve would (Claude Code's "1"), Deny presses Escape.
func TestPhoneAnswer(t *testing.T) {
	h := newH(t, "")
	raw := "stty -icanon -echo min 1 time 0\n"
	prompt := func(q string) string {
		return "printf '" + q + "\\n" +
			"❯ 1. Yes\\n" +
			"  2. Yes, and do not ask again for this session\\n" +
			"  3. No, and tell Claude what to do differently (esc)\\n'\n"
	}
	// The second prompt's question is its own, so that the test hashes it
	// and not what is left of the first before the screen is cleared.
	h.control("claude", raw+prompt("Do you want to proceed?")+
		"ch=$(head -c 1); printf '%s' \"$ch\" >\"$log/$agent-$n.first\"; clear\n"+
		prompt("Do you want to make this second edit?")+
		"ch=$(head -c 1); printf '%s' \"$ch\" >\"$log/$agent-$n.second\"; clear\n"+
		"sleep 60\n")
	pane := h.startSession("claude")
	h.run("claude", 1)
	eng := &phone.CoreEngine{T: engine.New(paths.EngineConf())}
	ctx := context.Background()
	key := func(n string) string { return h.readFile(filepath.Join(h.Log, "claude-1."+n)) }

	hash := ""
	h.waitFor("the prompt on the screen", 10*time.Second, func() bool {
		hash, _ = eng.PromptHash(ctx, pane)
		return hash != ""
	})
	if err := eng.Answer(ctx, pane, "claude", true, hash+"0"); !errors.Is(err, phone.ErrPromptChanged) {
		t.Fatalf("another hash: %v", err)
	}
	if err := eng.Answer(ctx, pane, "claude", true, hash); err != nil {
		t.Fatal(err)
	}
	h.waitFor("Allow pressed 1", 10*time.Second, func() bool { return key("first") == "1" })

	h.waitFor("the second prompt", 10*time.Second, func() bool {
		if !strings.Contains(h.capture(pane), "second edit") {
			return false
		}
		hash, _ = eng.PromptHash(ctx, pane)
		return hash != ""
	})
	if err := eng.Answer(ctx, pane, "claude", false, hash); err != nil {
		t.Fatal(err)
	}
	h.waitFor("Deny pressed Escape", 10*time.Second, func() bool { return key("second") == "\x1b" })
	h.waitFor("no prompt left", 10*time.Second, func() bool {
		hash, _ = eng.PromptHash(ctx, pane)
		return hash == ""
	})
}
