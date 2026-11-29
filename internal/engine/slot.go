package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// Slots (D124): what one menu or prompt is about is kept under options of
// its own, @imux_slot_<id>_<option>, and every command it runs names the
// slot (--slot <id>), so two menus or prompts at once, in one sidebar or
// another, on one client or another, never take each other's target.

// SlotPrefix starts every slot's options.
const SlotPrefix = "@imux_slot_"

// SlotFor is how long an unused slot is kept.
const SlotFor = time.Hour

// Slot is a menu's or a prompt's own options; "" is none: the global
// options, as before slots.
type Slot string

// NewSlot is a new slot's id.
func NewSlot() Slot {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return Slot(hex.EncodeToString(b[:]))
}

// ValidSlot reports an id NewSlot makes: hex only, so it is safe in a
// format, a prompt's template and a sh word.
func ValidSlot(id string) bool {
	if id == "" || len(id) > 32 {
		return false
	}
	for _, r := range id {
		hex := r >= '0' && r <= '9' || r >= 'a' && r <= 'f'
		if !hex {
			return false
		}
	}
	return true
}

// Name is option's name in the slot, or option itself without one.
func (s Slot) Name(option string) string {
	if s == "" {
		return option
	}
	return SlotPrefix + string(s) + "_" + strings.TrimPrefix(option, "@")
}

// Flag is the --slot flag naming s for a command's arguments (none without
// a slot).
func (s Slot) Flag() []string {
	if s == "" {
		return nil
	}
	return []string{"--slot", string(s)}
}

// Stamp is the command that records the slot's making, for SlotPrune.
func (s Slot) Stamp(now time.Time) Cmd {
	return Cmd{"set-option", "-g", s.Name("@imux_at"), strconv.FormatInt(now.Unix(), 10)}
}

// StampLine is Stamp as a command line (a prompt's leading commands).
func (s Slot) StampLine(now time.Time) string {
	return "set-option -g " + s.Name("@imux_at") + " " + strconv.FormatInt(now.Unix(), 10)
}

// PruneSlots removes the options of slots made over SlotFor ago (or with no
// time): menus closed with nothing chosen leave theirs.
func PruneSlots(ctx context.Context, t *Client, now time.Time) {
	out, err := t.Run(ctx, Cmd{"show-options", "-g"})
	if err != nil {
		return
	}
	at := map[string]int64{}
	opts := map[string][]string{}
	for _, line := range strings.Split(out, "\n") {
		name, val, _ := strings.Cut(strings.TrimSpace(line), " ")
		rest, ok := strings.CutPrefix(name, SlotPrefix)
		if !ok {
			continue
		}
		id, key, _ := strings.Cut(rest, "_")
		opts[id] = append(opts[id], name)
		if key == "imux_at" {
			at[id], _ = strconv.ParseInt(strings.Trim(val, `"`), 10, 64)
		}
	}
	var cmds []Cmd
	for id, names := range opts {
		if now.Sub(time.Unix(at[id], 0)) < SlotFor {
			continue
		}
		for _, n := range names {
			cmds = append(cmds, Cmd{"set-option", "-gu", n})
		}
	}
	if len(cmds) > 0 {
		_, _ = t.Run(ctx, cmds...)
	}
}
