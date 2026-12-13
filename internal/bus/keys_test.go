package bus

import (
	"context"
	"errors"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

func TestKeyName(t *testing.T) {
	allowed := map[string]string{
		"1": "1", "9": "9", "y": "y", "N": "n", "a": "a",
		"enter": "Enter", "ENTER": "Enter", "esc": "Escape", "Escape": "Escape",
	}
	for in, want := range allowed {
		if got, ok := KeyName(in); !ok || got != want {
			t.Errorf("KeyName(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"0", "10", "C-c", "Up", "x", "", "Enter Enter", "send-keys", "-l"} {
		if _, ok := KeyName(in); ok {
			t.Errorf("KeyName(%q) allowed", in)
		}
	}
}

func TestKeys(t *testing.T) {
	now := testutil.FrozenTime
	f := &fakeEngine{panes: row("%1", "claude", "proj", false, now) + row("%2", "codex", "proj", false, now)}
	b, _ := newBus(t, f)
	ctx := context.Background()
	pane, err := b.Keys(ctx, KeysReq{Target: "codex", Keys: []string{"2", "enter"}})
	if err != nil || pane != "%2" {
		t.Fatalf("keys: %q %v", pane, err)
	}
	if !f.has("send-keys -t %2 2") || !f.has("send-keys -t %2 Enter") || f.has("paste-buffer") || f.has("[from") {
		t.Fatalf("commands: %q", f.calls)
	}
	n := len(f.calls)
	// Nothing is pressed when one key is not allowed, by an agent, or to oneself.
	if _, err := b.Keys(ctx, KeysReq{Target: "%2", Keys: []string{"1", "C-c"}}); !errors.Is(err, ErrKeyNotAllowed) {
		t.Fatalf("C-c: %v", err)
	}
	if _, err := b.Keys(ctx, KeysReq{Target: "%2", Keys: []string{"1", "1", "1", "1", "1", "1", "1", "1", "1"}}); !errors.Is(err, ErrKeyNotAllowed) {
		t.Fatalf("nine keys: %v", err)
	}
	if _, err := b.Keys(ctx, KeysReq{From: "%1", FromAgent: "claude", Target: "%2", Keys: []string{"1"}}); !errors.Is(err, ErrKeysByAgent) {
		t.Fatalf("agent: %v", err)
	}
	if _, err := b.Keys(ctx, KeysReq{From: "%2", Target: "%2", Keys: []string{"1"}}); !errors.Is(err, ErrSelf) {
		t.Fatalf("self: %v", err)
	}
	for _, c := range f.calls[n:] {
		for _, a := range c {
			if a == "send-keys" {
				t.Fatalf("a key was pressed: %q", f.calls[n:])
			}
		}
	}
}
