package cli

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/notify"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/quickpick"
)

// clientsEngine lists two terminal clients and a control-mode one, and
// keeps the commands it ran.
type clientsEngine struct{ calls []string }

func (f *clientsEngine) Run(_ context.Context, _ string, args []string) ([]byte, []byte, error) {
	j := strings.Join(args, " ")
	f.calls = append(f.calls, j)
	if strings.Contains(j, "list-clients") {
		return []byte("\t\timux:clients\n/dev/pts/1\tc1\t0\n/dev/pts/2\tc2\t0\n\tphone\t1\n\t\timux:term\nWezTerm\n"), nil, nil
	}
	return nil, nil, nil
}

// TestNotify (D190): the text on the status line of the clients with one,
// and as i-mux's notification (titled i-mux unless given one) only when
// notifications are on; no text is a usage error.
func TestNotify(t *testing.T) {
	var sent []notify.Message
	var to []notify.Client
	old := notifySystem
	notifySystem = func(_ context.Context, _ config.Notify, m notify.Message, clients []notify.Client) {
		sent, to = append(sent, m), clients
	}
	t.Cleanup(func() { notifySystem = old })
	ctx := context.Background()
	f := &clientsEngine{}
	c := &engine.Client{Bin: "imux-core", Socket: "test", Runner: f}
	notifyAll(ctx, c, config.Notify{Enabled: false}, notify.Message{Body: "review ready"})
	if len(sent) != 0 {
		t.Errorf("a system notification with notifications off: %+v", sent)
	}
	said := strings.Join(f.calls, "\n")
	for _, want := range []string{"display-message -c c1 🔔 review ready", "display-message -c c2 🔔 review ready"} {
		if !strings.Contains(said, want) {
			t.Errorf("status line lacks %q:\n%s", want, said)
		}
	}
	if strings.Contains(said, "-c phone") {
		t.Errorf("a control-mode client got a message:\n%s", said)
	}
	f.calls = nil
	notifyAll(ctx, c, config.Notify{Enabled: true, Sound: true}, notify.Message{Title: "Reviewr", Body: "3 comments", Sound: true})
	notifyAll(ctx, c, config.Notify{Enabled: true}, notify.Message{Body: "done"})
	if len(sent) != 2 || sent[0].Title != "Reviewr" || sent[0].Body != "3 comments" || !sent[0].Sound || sent[1].Title != "i-mux" {
		t.Errorf("system notifications: %+v", sent)
	}
	if len(to) != 2 || to[0].TTY != "/dev/pts/1" || to[0].Program != "WezTerm" {
		t.Errorf("the terminals: %+v", to)
	}
	if !strings.Contains(strings.Join(f.calls, "\n"), "display-message -c c1 🔔 Reviewr: 3 comments") {
		t.Errorf("titled status line:\n%s", strings.Join(f.calls, "\n"))
	}
	if _, _, code := runCLI(t, "notify"); code != ExitUsage {
		t.Errorf("no text: exit %d", code)
	}
	if _, _, code := runCLI(t, "notify", "--title", "x", " \n "); code != ExitUsage {
		t.Errorf("blank text: exit %d", code)
	}
	if got := plainLine("a\tb\x1b[31m\nc", 100); got != "a b [31m c" {
		t.Errorf("plainLine = %q", got)
	}
}

// TestChooseCommand (D190): stdin's lines, blank ones left out, in the
// plugin's own terminal: the one chosen printed as it came; exit 1 with no
// word when none is chosen or there is nothing to choose; with no terminal
// of its own and no i-mux window, it says so.
func TestChooseCommand(t *testing.T) {
	var got *quickpick.Pick
	choice := 1
	old := chooseTerminal
	chooseTerminal = func(p *quickpick.Pick) (int, error) {
		got = p
		return choice, nil
	}
	t.Cleanup(func() { chooseTerminal = old })
	t.Setenv(plugin.EnvTerm, "1")
	out, errOut, code := runCLIIn(t, "alpha\n\n  \nbeta\twith a tab\r\ngamma\n", "choose", "--title", "Pick one")
	if code != ExitOK || out != "beta\twith a tab\n" || errOut != "" {
		t.Fatalf("chose: %d %q %q", code, out, errOut)
	}
	if got.Title != "Pick one" || len(got.Items) != 3 || got.Items[1].Label != "beta with a tab" || got.Placeholder == "" {
		t.Errorf("the Quick Pick: %+v", got)
	}
	if _, _, code := runCLIIn(t, "alpha\nbeta\n", "choose"); code != ExitOK || got.Title != "Choose one" {
		t.Errorf("no title: %d %q", code, got.Title)
	}
	choice = -1
	if out, errOut, code := runCLIIn(t, "alpha\n", "choose"); code != ExitError || out != "" || errOut != "" {
		t.Errorf("none chosen: %d %q %q", code, out, errOut)
	}
	got = nil
	if out, errOut, code := runCLIIn(t, "\n \n", "choose"); code != ExitError || out != "" || errOut != "" || got != nil {
		t.Errorf("nothing to choose: %d %q %q %v", code, out, errOut, got)
	}
	if _, _, code := runCLIIn(t, "a\n", "choose", "extra"); code != ExitUsage {
		t.Errorf("an argument: exit %d", code)
	}
	chooseTerminal = func(*quickpick.Pick) (int, error) { return -1, errors.New("no terminal") }
	if _, errOut, code := runCLIIn(t, "a\n", "choose"); code != ExitError || !strings.Contains(errOut, "no terminal") {
		t.Errorf("no terminal: %d %q", code, errOut)
	}

	// A popup on a window: none here (an engine with no server).
	t.Setenv(plugin.EnvTerm, "")
	t.Setenv("IMUX_PANE", "")
	t.Setenv("TMUX_PANE", "")
	t.Setenv("IMUX_ENGINE_SOCKET", "imux-test-choose-none")
	if _, errOut, code := runCLIIn(t, "a\n", "choose"); code != ExitError || !strings.Contains(errOut, "No i-mux window") {
		t.Errorf("no window: %d %q", code, errOut)
	}
}

// TestReadChoices: at most maxChoices lines; a line longer than the
// scanner takes is an error.
func TestReadChoices(t *testing.T) {
	lines, err := readChoices(strings.NewReader(strings.Repeat("x\n", maxChoices+5)))
	if err != nil || len(lines) != maxChoices {
		t.Errorf("%d lines, %v", len(lines), err)
	}
	if _, err := readChoices(strings.NewReader(strings.Repeat("x", 2<<20))); err == nil {
		t.Error("a 2 MB line read")
	}
}

// TestEditFile (D190): a file that is not there, a folder or no file are
// refused; another editor's popup is Files': 90% in the project's folder,
// imux __edit at the line.
func TestEditFile(t *testing.T) {
	dir := t.TempDir()
	if _, _, code := runCLI(t, "edit"); code != ExitUsage {
		t.Errorf("no file: exit %d", code)
	}
	if _, errOut, code := runCLI(t, "edit", dir); code != ExitError || !strings.Contains(errOut, "is a folder") {
		t.Errorf("a folder: %d %q", code, errOut)
	}
	if _, _, code := runCLI(t, "edit", filepath.Join(dir, "missing.go")); code != ExitError {
		t.Errorf("a missing file: exit %d", code)
	}
	got := editPopup("/opt/imux", "c1", "/w/p#1", []string{"__edit", "--line", "7", "/w/p#1/a.go"})
	want := []string{"display-popup", "-c", "c1", "-E", "-w", "90%", "-h", "90%", "-d", "/w/p##1"}
	if !slices.Equal(got[:len(want)], want) || !strings.Contains(strings.Join(got[len(want):], " "), "__edit") {
		t.Errorf("popup %q", got)
	}
	if got := editPopup("/opt/imux", "", "/w", []string{"__edit", "/w/a"}); slices.Contains(got, "-c") {
		t.Errorf("no client: %q", got)
	}
}
