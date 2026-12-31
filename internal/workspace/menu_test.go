package workspace

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/testutil"
)

func TestPaneMenuDisplayMenuArgs(t *testing.T) {
	w, f, _ := testWS(t)
	now := testutil.FrozenTime
	reset := time.Date(now.Year(), now.Month(), now.Day(), 15, 0, 0, 0, time.Local)
	if reset.Before(now) {
		reset = now.Add(30 * time.Minute)
	}
	w.st = &state.State{Limits: map[string]*state.Limit{
		"antigravity": {At: now, ResetAt: reset, ExpiresAt: reset, Severity: "limit"},
		"claude":      {At: now.Add(-6 * time.Hour), ExpiresAt: now.Add(-time.Hour)}, // expired
	}}
	p := &Pane{ID: "%3", Agent: "claude", CWD: "/home/test/proj", Trail: Trail{{Agent: "claude"}}}
	if err := w.Show(context.Background(), w.PaneMenu(p, "/dev/pts/4"), "/dev/pts/4", "%3"); err != nil {
		t.Fatal(err)
	}
	args := f.calls[len(f.calls)-1]
	if args[3] != "display-menu" { // after -L <socket> -u
		t.Fatalf("not a display-menu: %q", args)
	}
	got := strings.Join(args, "\x00")
	until := reset.Local().Format("15:04")
	wantSeq := []string{
		"-c\x00/dev/pts/4\x00-t\x00%3\x00-T\x00i-mux · Claude\x00-x\x00C\x00-y\x00C",
		"Switch to Antigravity (with context) (limited until " + until + ")\x00a\x00run-shell -b '/opt/imux/bin/imux switch antigravity --pane %3 --client /dev/pts/4 --ui >/dev/null 2>&1 || true'",
		"-Switch to Copilot (with context) (not installed)\x00p\x00",
		"-Switch to Codex (with context) (not installed)\x00x\x00",
		"Sessions…\x00s\x00run-shell -b '/opt/imux/bin/imux __menu --sessions --pane %3 --client /dev/pts/4",
		"New pane → Claude\x00C\x00run-shell -b '/opt/imux/bin/imux split claude -h --pane %3",
		"New pane → Antigravity\x00A\x00",
		"Preview handoff\x00v\x00display-popup -E -w 90% -h 90% -d /home/test/proj '/opt/imux/bin/imux handoff --pane %3 --print 2>&1 | LESSCHARSET=utf-8 less -R'",
		"Limits\x00l\x00display-popup -E -w 80% -h 60% '/opt/imux/bin/imux limits --pager'",
		"Close pane\x00k\x00kill-pane -t %3",
	}
	pos := 0
	for _, w := range wantSeq {
		i := strings.Index(got[pos:], w)
		if i < 0 {
			t.Fatalf("display-menu args lack (in order) %q\nargs: %q", w, args)
		}
		pos += i + len(w)
	}
	for _, bad := range []string{"Switch to Claude", "New pane → Codex", "Claude: limited"} {
		if strings.Contains(got, bad) {
			t.Errorf("unexpected %q", bad)
		}
	}
	// Separators are single empty arguments, never doubled or at the edges.
	for i := 1; i < len(args); i++ {
		if args[i] == "" && args[i-1] == "" {
			t.Fatalf("double separator at %d: %q", i, args)
		}
	}
	if args[len(args)-1] == "" {
		t.Fatal("trailing separator")
	}
}

// TestMenuTextWidth (T226.1): the title and the rows lose the variation
// selector that leaves a piece of the frame behind; a row's command, which may
// name a file, keeps it.
func TestMenuTextWidth(t *testing.T) {
	m := &Menu{Title: "🎙️ Commander", Items: []MenuItem{{Name: "🎙️ On", Key: "r", Cmd: "open '❤️.md'"}, {Name: "🎙️ Off", Disabled: true}}}
	got := strings.Join(m.Cmd("", "%1"), "\x00")
	want := "display-menu\x00-t\x00%1\x00-T\x00🎙 Commander\x00-x\x00C\x00-y\x00C\x00--\x00🎙 On\x00r\x00open '❤️.md'\x00-🎙 Off\x00\x00"
	if got != want {
		t.Errorf("menu\n got %q\nwant %q", got, want)
	}
}

func TestPaneMenuLimitedCurrentAndShell(t *testing.T) {
	w, _, _ := testWS(t)
	now := testutil.FrozenTime
	w.st = &state.State{Limits: map[string]*state.Limit{"claude": {At: now, ExpiresAt: now.Add(time.Hour)}}}
	m := w.PaneMenu(&Pane{ID: "%1", Agent: "claude"}, "")
	if !m.Items[0].Disabled || !strings.HasPrefix(m.Items[0].Name, "Claude: limited until ") {
		t.Fatalf("first item %+v", m.Items[0])
	}
	// A plain shell pane offers to start agents; preview needs a trail.
	m = w.PaneMenu(&Pane{ID: "%2"}, "")
	if m.Title != "i-mux · shell" || !strings.HasPrefix(m.Items[0].Name, "Start Claude here") {
		t.Fatalf("shell menu %+v", m)
	}
	for _, it := range m.Items {
		if it.Name == "Preview handoff" && !it.Disabled {
			t.Fatal("preview should be disabled without a trail")
		}
	}
	// Names are escaped for engine formats.
	cmd := (&Menu{Title: "a#b", Items: []MenuItem{{Name: "x#{y}", Key: "1", Cmd: "c"}}}).Cmd("", "")
	if strings.Join(cmd, " ") != "display-menu -T a##b -x C -y C -- x##{y} 1 c" {
		t.Fatalf("escaping: %q", cmd)
	}
}

// Without a POSIX shell (§9.2a) the pane menu's commands take i-mux-core's
// argv form, popups their program as separate words, and the handoff
// preview pages itself.
func TestPaneMenuArgvForm(t *testing.T) {
	old := engine.ArgvForm
	engine.ArgvForm = true
	t.Cleanup(func() { engine.ArgvForm = old })
	w, f, _ := testWS(t)
	p := &Pane{ID: "%3", Agent: "claude", CWD: "/home/test/proj", Trail: Trail{{Agent: "claude"}}}
	if err := w.Show(context.Background(), w.PaneMenu(p, "/dev/pts/4"), "/dev/pts/4", "%3"); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(f.calls[len(f.calls)-1], "\x00")
	for _, want := range []string{
		`run-shell -b '{"argv":["/opt/imux/bin/imux","__menu","--sessions","--pane","%3","--client","/dev/pts/4"`,
		"display-popup -E -w 90% -h 90% -d /home/test/proj /opt/imux/bin/imux handoff --pane %3 --print --pager",
		"display-popup -E -w 80% -h 60% /opt/imux/bin/imux limits --pager",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("display-menu args lack %q\nargs: %q", want, got)
		}
	}
	if strings.Contains(got, "/dev/null") || strings.Contains(got, "less") {
		t.Errorf("a shell line is left: %q", got)
	}
}
