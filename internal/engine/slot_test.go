package engine

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestSlot (D124): a slot's names, its flag, valid ids, and two slots
// apart; no slot is the global option.
func TestSlot(t *testing.T) {
	a, b := NewSlot(), NewSlot()
	if a == b || !ValidSlot(string(a)) {
		t.Fatalf("slots %q %q", a, b)
	}
	if got := a.Name("@imux_file"); got != "@imux_slot_"+string(a)+"_imux_file" {
		t.Fatalf("name %q", got)
	}
	if Slot("").Name("@imux_file") != "@imux_file" || Slot("").Flag() != nil {
		t.Fatal("no slot is not the global option")
	}
	if f := a.Flag(); len(f) != 2 || f[0] != "--slot" || f[1] != string(a) {
		t.Fatalf("flag %v", f)
	}
	for _, bad := range []string{"", "ABC", "12 34", "1;rm", "%1", strings.Repeat("a", 33)} {
		if ValidSlot(bad) {
			t.Errorf("%q taken as a slot", bad)
		}
	}
}

// TestPruneSlots: the options of slots made over SlotFor ago, or with no
// time, go; a fresh slot's and other options stay.
func TestPruneSlots(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	f := &fakeRunner{out: strings.Join([]string{
		`@imux_slot_aaa_imux_at 1799990000`, // ~2.7 h ago
		`@imux_slot_aaa_imux_file /x/a.go`,
		`@imux_slot_bbb_imux_at 1799999000`, // 1000 s ago
		`@imux_slot_bbb_imux_file /x/b.go`,
		`@imux_slot_ccc_imux_file /x/c.go`, // no time
		`@imux_file /x/global`,
		`status on`,
	}, "\n")}
	c := &Client{Bin: "imux-core", Socket: "s", Runner: f}
	PruneSlots(context.Background(), c, now)
	if len(f.calls) != 2 {
		t.Fatalf("calls %q", f.calls)
	}
	got := strings.Join(f.calls[1], " ")
	for _, gone := range []string{"@imux_slot_aaa_imux_at", "@imux_slot_aaa_imux_file", "@imux_slot_ccc_imux_file"} {
		if !strings.Contains(got, "-gu "+gone) {
			t.Errorf("%s kept: %s", gone, got)
		}
	}
	if strings.Contains(got, "bbb") || strings.Contains(got, " @imux_file") || strings.Contains(got, "status") {
		t.Errorf("removed too much: %s", got)
	}
}
