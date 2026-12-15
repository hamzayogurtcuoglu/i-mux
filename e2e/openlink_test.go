//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestCtrlClickOpensLink (D206, T180.1): a real client's Ctrl+click on a URL
// a pane printed opens it in the browser (a fake that writes it down), one
// an agent's screen broke over two lines whole; a Ctrl+click beside a link
// opens nothing and says so; a plain click opens nothing.
func TestCtrlClickOpensLink(t *testing.T) {
	opened := filepath.Join(t.TempDir(), "opened")
	h := newH(t, sidebarConfig)
	t.Setenv("IMUX_BROWSE_COMMAND", fakeBrowser(opened))
	agentPane, _ := h.startWithSidebar()
	h.run("claude", 1)
	// 40 columns (the script waits for them): the second URL fills its line and goes on, indented, on the next.
	script := `while [ "$(stty size | cut -d' ' -f2)" != 40 ]; do sleep 0.1; done; printf 'see https://example.com/e2e?a=1 ok\n'; ` +
		`printf '  https://example.com/broken/abcdefghi\n  jklmnop/end tail\n'; exec sleep 600`
	pane := strings.TrimSpace(h.mustEngine("split-window", "-h", "-l", "40", "-t", agentPane, "-P", "-F", "#{pane_id}", "sh", "-c", script))
	c, _ := h.attach(160, 40)
	h.mustEngine("resize-pane", "-t", pane, "-x", "40")
	h.waitFor("the URLs printed", 10*time.Second, func() bool { return strings.Contains(h.screen(pane), "mnop/end") })
	if w := strings.TrimSpace(h.paneOpt(pane, "#{pane_width}")); w != "40" {
		t.Fatalf("pane width %s", w)
	}

	// Where text is on the client's screen (1-based).
	at := func(text string, plus int) (int, int) {
		t.Helper()
		pos := strings.Fields(h.mustEngine("display-message", "-p", "-t", pane, "#{pane_left} #{pane_top} #{status-position} #{status}"))
		left, _ := strconv.Atoi(pos[0])
		top, _ := strconv.Atoi(pos[1])
		if pos[2] == "top" && pos[3] != "off" {
			top++
		}
		for i, l := range strings.Split(h.screen(pane), "\n") {
			if j := strings.Index(l, text); j >= 0 {
				return left + j + plus + 1, top + i + 1
			}
		}
		t.Fatalf("no %q in the pane:\n%s", text, h.screen(pane))
		return 0, 0
	}
	read := func() string {
		b, _ := os.ReadFile(opened)
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	// A click within double-click-time of the last is a second click, not a
	// press: a Ctrl+double-click opens the link once.
	ctrlClick := func(x, y int) {
		time.Sleep(500 * time.Millisecond)
		c.Write(sgrMouse(16, x, y, 'M'))
		time.Sleep(30 * time.Millisecond)
		c.Write(sgrMouse(16, x, y, 'm'))
	}

	x, y := at("https://example.com/e2e", 10)
	c.Click(0, x, y) // a plain click: no link opens
	time.Sleep(500 * time.Millisecond)
	if got := read(); got != "" {
		t.Fatalf("a plain click opened %q", got)
	}
	ctrlClick(x, y)
	h.waitFor("the link opened", 10*time.Second, func() bool { return strings.Contains(read(), "https://example.com/e2e?a=1\n") })

	x, y = at("mnop/end", 2) // on the second line of the broken one
	ctrlClick(x, y)
	h.waitFor("the broken link opened whole", 10*time.Second, func() bool {
		return strings.Contains(read(), "https://example.com/broken/abcdefghijklmnop/end\n")
	})

	// The status line says there is no link. Read from the engine's calls:
	// the client's screen redraws only the cells that differ from a message
	// still shown, so the words may not reach it whole.
	before := read()
	x, y = at("see", 1)
	ctrlClick(x, y)
	h.waitFor("no link said", 10*time.Second, func() bool {
		for _, r := range h.records() {
			if len(r.Args) > 0 && r.Args[len(r.Args)-1] == "No link here (Ctrl+click opens http and https links)" {
				return true
			}
		}
		return false
	})
	time.Sleep(300 * time.Millisecond)
	if got := read(); got != before {
		t.Errorf("a click beside a link opened %q", strings.TrimPrefix(got, before))
	}
}
