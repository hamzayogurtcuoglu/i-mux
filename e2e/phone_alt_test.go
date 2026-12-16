//go:build e2e

package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// TestPhoneAltScreen (D209, T183.1): the phone's screen says when a pane is
// on the alternate screen, where a swipe scrolls the program itself, and
// the keys a swipe sends (PgUp, PgDn, Ctrl+End) reach it.
func TestPhoneAltScreen(t *testing.T) {
	h := newH(t, sidebarConfig)
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	ctx := context.Background()
	eng := &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin}
	got := filepath.Join(t.TempDir(), "keys")
	pane := strings.TrimSpace(h.mustEngine("split-window", "-h", "-t", agent, "-P", "-F", "#{pane_id}",
		"sh", "-c", "printf '\\033[?1049hfull screen'; stty raw -echo; exec dd bs=1 of='"+got+"' 2>/dev/null"))
	h.waitFor("the alternate screen", 10*time.Second, func() bool {
		sc, err := eng.Screen(ctx, pane, 0)
		return err == nil && sc.Alt && strings.Contains(sc.Text, "full screen")
	})
	if sc, err := eng.Screen(ctx, agent, 200); err != nil || sc.Alt {
		t.Fatalf("the normal screen said alt: %+v %v", sc, err)
	}
	h.waitFor("the pane reading raw", 10*time.Second, func() bool {
		out, _ := h.engine("display-message", "-p", "-t", pane, "#{pane_current_command}")
		return strings.TrimSpace(out) == "dd"
	})
	var keys []string
	for _, k := range []string{"PPage", "NPage", "C-End"} {
		if phone.Keys[k] == "" {
			t.Fatalf("the phone may not send %s", k)
		}
		keys = append(keys, phone.Keys[k])
	}
	if err := eng.Send(ctx, pane, "", keys); err != nil {
		t.Fatal(err)
	}
	want := "\x1b[5~\x1b[6~\x1b[1;5F"
	h.waitFor("the keys", 10*time.Second, func() bool {
		b, _ := os.ReadFile(got)
		return string(b) == want
	})
}
