package workspace

import (
	"regexp"
	"strings"
	"testing"
)

var (
	slotStamp = regexp.MustCompile(`set-option -g @imux_slot_[0-9a-f]+_imux_at \d+ ; `)
	slotName  = regexp.MustCompile(`@imux_slot_[0-9a-f]+_imux_`)
	slotFlag  = regexp.MustCompile(` --slot [0-9a-f]+`)
)

// unslot is a prompt's command line as it was before slots (D124): its own
// options named as the global ones, no stamp, no --slot; the tests of what
// a prompt asks and runs read it so.
func unslot(s string) string {
	s = slotStamp.ReplaceAllString(s, "")
	s = slotName.ReplaceAllString(s, "@imux_")
	return slotFlag.ReplaceAllString(s, "")
}

// TestPromptsHaveSlots (D124): each prompt keeps its target and answer in
// options of its own, one slot per prompt, which its command names.
func TestPromptsHaveSlots(t *testing.T) {
	w, _, _ := testWS(t)
	for name, c := range map[string]string{
		"web":      w.WebPrompt("%1", "c1"),
		"worktree": w.WorktreePrompt("%1", "c1", "codex", ""),
		"name":     w.NamePrompt("claude:x", "", "%1", "c1"),
	} {
		ids := regexp.MustCompile(`@imux_slot_([0-9a-f]+)_`).FindAllStringSubmatch(c, -1)
		if len(ids) < 3 {
			t.Fatalf("%s: no slot: %s", name, c)
		}
		for _, m := range ids {
			if m[1] != ids[0][1] {
				t.Fatalf("%s: two slots in one prompt: %s", name, c)
			}
		}
		if !strings.Contains(c, "--slot "+ids[0][1]) || !strings.Contains(c, "@imux_slot_"+ids[0][1]+"_imux_at ") {
			t.Fatalf("%s: the command does not name its slot, or no stamp: %s", name, c)
		}
	}
	if a, b := w.WebPrompt("%1", "c1"), w.WebPrompt("%1", "c1"); slotName.FindString(a) == slotName.FindString(b) {
		t.Fatal("two prompts share a slot")
	}
}
