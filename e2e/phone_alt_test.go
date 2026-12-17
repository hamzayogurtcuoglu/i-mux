//go:build e2e

package e2e

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/phone"
)

// TestPhoneAltScreen (D209, T183.1, T183.3): the phone's screen says when a
// pane is on the alternate screen, where the phone draws the agent's
// conversation above it, and not for a pane on the normal screen.
func TestPhoneAltScreen(t *testing.T) {
	h := newH(t, sidebarConfig)
	agent, _ := h.startWithSidebar()
	h.run("claude", 1)
	ctx := context.Background()
	eng := &phone.CoreEngine{T: engine.New(paths.EngineConf()), Self: h.Bin}
	pane := strings.TrimSpace(h.mustEngine("split-window", "-h", "-t", agent, "-P", "-F", "#{pane_id}",
		"sh", "-c", "printf '\\033[?1049hfull screen'; exec sleep 600"))
	h.waitFor("the alternate screen", 10*time.Second, func() bool {
		sc, err := eng.Screen(ctx, pane, 0)
		return err == nil && sc.Alt && strings.Contains(sc.Text, "full screen")
	})
	if sc, err := eng.Screen(ctx, agent, 200); err != nil || sc.Alt {
		t.Fatalf("the normal screen said alt: %+v %v", sc, err)
	}
	if phone.Keys["C-End"] != "" {
		t.Error("the phone pages no program any more: no C-End")
	}
}
