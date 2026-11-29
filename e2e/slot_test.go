//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSlotsKeepTargets (D124): two menus are open at once, each with its
// own slot, and the global option names yet another file (an older menu):
// the first menu's Move to Trash moves its own file and nothing else.
func TestSlotsKeepTargets(t *testing.T) {
	h := newH(t, "")
	h.startSession("claude")
	p := h.Homes.Project
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(p, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.mustEngine("set-option", "-g", "@imux_slot_aaa111_imux_file", filepath.Join(p, "a.txt"))
	h.mustEngine("set-option", "-g", "@imux_slot_aaa111_imux_file_root", p)
	h.mustEngine("set-option", "-g", "@imux_slot_bbb222_imux_file", filepath.Join(p, "b.txt"))
	h.mustEngine("set-option", "-g", "@imux_slot_bbb222_imux_file_root", p)
	h.mustEngine("set-option", "-g", "@imux_file", filepath.Join(p, "c.txt"))
	h.mustEngine("set-option", "-g", "@imux_file_root", p)

	h.mustImux("__file", "trash", "--slot", "aaa111")
	h.waitFor("a.txt in the Trash", 10*time.Second, func() bool {
		_, err := os.Stat(filepath.Join(p, "a.txt"))
		return os.IsNotExist(err)
	})
	for _, kept := range []string{"b.txt", "c.txt"} {
		if _, err := os.Stat(filepath.Join(p, kept)); err != nil {
			t.Fatalf("%s went with a.txt: %v", kept, err)
		}
	}
}

// TestUIFailureShows (D124): a menu's command that fails says so on its
// client and in ui.log, though its own output goes nowhere; one that said
// something itself is not reported twice on screen.
func TestUIFailureShows(t *testing.T) {
	h := newH(t, "")
	h.startSession("claude")
	c, client := h.attach(120, 30)
	// No file chosen: __file fails without a word of its own.
	_, _, err := h.imux("__file", "open", "--client", client, "--ui")
	if err == nil {
		t.Fatal("a file command with no file worked")
	}
	c.waitScreen(h, "did not work: no file chosen", 10*time.Second)
	log := h.readFile(filepath.Join(os.Getenv("IMUX_HOME"), "logs", "ui.log"))
	if !strings.Contains(log, "imux __file open --client "+client+": no file chosen") {
		t.Fatalf("ui.log: %q", log)
	}
	if out, _, _ := h.imux("doctor", "--ci"); !strings.Contains(out, "no file chosen") {
		t.Fatalf("doctor does not list it:\n%s", out)
	}
}
