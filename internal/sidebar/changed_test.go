package sidebar

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// TestSpinnerWritesItsRows (D246): a turn of the spinner writes the rows it
// is on and no other; the same frame nothing; a resize and the first change
// after a Safety tick the whole.
func TestSpinnerWritesItsRows(t *testing.T) {
	i18n.SetLocale("en")
	var out bytes.Buffer
	s := &sidebar{o: Options{Out: &out}, model: model(), win: Window{Width: 43, Height: 40}, sel: NoItem, noTip: NoItem}
	turn := func() string {
		out.Reset()
		s.model.Tick++
		s.draw()
		return out.String()
	}
	whole := func(o string) bool { return strings.HasPrefix(o, "\x1b[H") && strings.HasSuffix(o, "\x1b[J") }
	if o := turn(); !whole(o) {
		t.Fatalf("the first frame %q", o)
	}
	size := out.Len()
	o := turn()
	if n := strings.Count(o, "\x1b[K"); n != 2 || strings.Contains(o, "\x1b[J") || !strings.Contains(o, "backend fix") || !strings.Contains(o, "1 working") {
		t.Fatalf("a turn wrote %d rows: %q", n, o)
	}
	if len(o)*5 > size {
		t.Errorf("a turn is %d bytes, the frame %d", len(o), size)
	}
	out.Reset()
	if s.draw(); out.Len() != 0 {
		t.Errorf("the same frame wrote %q", out.String())
	}
	s.mend = true
	if s.draw(); out.Len() != 0 {
		t.Errorf("the same frame after a Safety tick wrote %q", out.String())
	}
	if o := turn(); !whole(o) {
		t.Errorf("the first change after a Safety tick wrote %q", o)
	}
	if o := turn(); whole(o) {
		t.Error("and the next one the whole again")
	}
	s.win.Height = 30
	if o := turn(); !whole(o) {
		t.Errorf("a shorter panel wrote %q", o)
	}
	s.win.Height = 40
	if o := turn(); !whole(o) {
		t.Errorf("a taller panel wrote %q", o)
	}
}

// TestChangedRowsOnEngine (D246): in a real engine, a panel drawn by its
// changes looks as one drawn whole each time, its colors too.
func TestChangedRowsOnEngine(t *testing.T) {
	i18n.SetLocale("en")
	defer theme.Set(theme.Builtin(theme.Default))
	c := realEngine(t)
	ctx := context.Background()
	const w, h = 43, 36
	pane := func() (string, *os.File) {
		fifo := filepath.Join(t.TempDir(), "out")
		if err := exec.Command("mkfifo", fifo).Run(); err != nil {
			t.Fatal(err)
		}
		out, err := c.Run(ctx, engine.Cmd{"new-session", "-d", "-x", strconv.Itoa(w), "-y", strconv.Itoa(h), "-P", "-F", "#{pane_id}", "stty raw -echo; exec cat " + fifo})
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(fifo, os.O_RDWR, 0) // both ways: it does not wait for cat
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return strings.TrimSpace(out), f
	}
	p1, f1 := pane()
	p2, f2 := pane()
	if _, err := c.Run(ctx, engine.Cmd{"set-option", "-g", "status", "off"}); err != nil {
		t.Fatal(err)
	}
	seen := func(p, step string) string {
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			out, err := c.Run(ctx, engine.Cmd{"display-message", "-p", "-t", p, "#{pane_title} #{pane_width}x#{pane_height}"}, engine.Cmd{"capture-pane", "-p", "-e", "-t", p})
			if err != nil {
				t.Fatal(err)
			}
			if first, rest, _ := strings.Cut(out, "\n"); first == step+fmt.Sprintf(" %dx%d", w, h) {
				return rest
			} else if time.Now().After(end) {
				t.Fatalf("pane %s at %q, want %s", p, first, step)
			}
		}
	}

	var changes, drawn bytes.Buffer
	s := &sidebar{o: Options{Out: &changes}, model: model(), win: Window{Width: w, Height: h}, sel: NoItem, noTip: NoItem}
	r := rand.New(rand.NewSource(1))
	views := []string{ViewAgents, ViewExplorer, ViewChanges}
	states := []string{StateWorking, StateIdle, StateBlocked, StateDone}
	names := []string{"backend fix", "日本語のファイル", "çok uzun bir isim, sığmayacak kadar uzun", "x", "👩‍💻 emoji"}
	for i := range 120 {
		step := "step" + strconv.Itoa(i)
		s.model.Tick++
		cur := s.model.Projects[0].Panes
		switch r.Intn(8) {
		case 0:
			s.model.View = views[r.Intn(len(views))]
		case 1:
			cur[r.Intn(3)].State = states[r.Intn(len(states))]
		case 2:
			cur[r.Intn(3)].Name = names[r.Intn(len(names))]
		case 3:
			s.model.Projects = append(s.model.Projects, ProjectRow{Session: step, Name: step, Panes: []PaneRow{{ID: "%9", Agent: "codex", State: StateWorking}}})
		case 4:
			s.model.Projects = s.model.Projects[:max(1, len(s.model.Projects)-1)]
		case 5:
			if items := s.screen.Items(); len(items) > 0 {
				s.sel = items[r.Intn(len(items))]
			}
		case 6:
			s.hx, s.hy = 1+r.Intn(w), 1+r.Intn(h)
		}
		if i%40 == 39 { // as applyTheme does
			theme.Set(theme.Builtin([]string{"catppuccin", theme.Default}[i/40%2]))
			s.last = nil
		}
		s.draw()
		title := "\x1b]2;" + step + "\x1b\\"
		_, _ = f1.WriteString(changes.String() + title)
		drawn.WriteString(Frame(s.screen, w, h))
		_, _ = f2.WriteString(drawn.String() + title)
		changes.Reset()
		drawn.Reset()
		if a, b := seen(p1, step), seen(p2, step); a != b {
			la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
			for i := range min(len(la), len(lb)) {
				if la[i] != lb[i] {
					t.Errorf("%s, row %d: by its changes\n%q\nwhole\n%q", step, i, la[i], lb[i])
				}
			}
			t.Fatalf("%s: %d and %d rows", step, len(la), len(lb))
		}
	}
}
