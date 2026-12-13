package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/quickpick"
)

// popupEngine plays the client's side of Choose's popup: its __choose
// keeps choose (-2: the popup does not show, another being open).
type popupEngine struct {
	choose int
	calls  []string
	limit  time.Duration
	fail   bool
}

var chooseID = regexp.MustCompile(`__choose\W+(\w+)`)

func (p *popupEngine) Run(ctx context.Context, _ string, args []string) ([]byte, []byte, error) {
	j := strings.Join(args, " ")
	p.calls = append(p.calls, j)
	if strings.Contains(j, "client_width") {
		return []byte("120\t40\n"), nil, nil
	}
	if !strings.Contains(j, "display-popup") {
		return nil, nil, nil
	}
	if p.fail {
		return nil, []byte("no server running"), errors.New("exit status 1")
	}
	dl, _ := ctx.Deadline()
	p.limit = time.Until(dl)
	m := chooseID.FindStringSubmatch(j)
	if m == nil {
		return nil, []byte("no __choose"), errors.New("exit status 1")
	}
	if _, err := quickpick.Load(m[1]); err != nil {
		return nil, []byte(err.Error()), err
	}
	if p.choose > -2 {
		_ = quickpick.SetChosen(m[1], -1)
		if p.choose >= 0 {
			_ = quickpick.SetChosen(m[1], p.choose)
		}
	}
	return nil, nil, nil
}

// TestChoose (D190): imux choose's popup on the client over the pane, waited
// on for as long as the user takes: the index chosen; -1 when closed with
// none; ErrPopupOpen when it never showed; nothing left in the menus folder.
func TestChoose(t *testing.T) {
	w, _, _ := testWS(t)
	ctx := context.Background()
	pick := &quickpick.Pick{Title: "Pick one", Items: []quickpick.Item{{Label: "alpha"}, {Label: "beta"}}, Client: "c1", Pane: "%1"}
	for _, c := range []struct {
		choose int
		want   int
		err    error
	}{{1, 1, nil}, {-1, -1, nil}, {-2, -1, ErrPopupOpen}} {
		p := &popupEngine{choose: c.choose}
		w.T = &engine.Client{Bin: "imux-core", Socket: "test", Runner: p}
		i, err := w.Choose(ctx, pick)
		if i != c.want || !errors.Is(err, c.err) {
			t.Errorf("choose %d: %d, %v", c.choose, i, err)
		}
		pop := ""
		for _, call := range p.calls {
			if strings.Contains(call, "display-popup") {
				pop = call
			}
		}
		if !strings.Contains(pop, "display-message -d 1 -c c1  ; display-popup -c c1 -t %1 -E -w 48 -h 8 -x C -y C") || !strings.Contains(pop, "/opt/imux/bin/imux") {
			t.Errorf("popup: %s", pop)
		}
		if p.limit < ChooseWait-time.Minute {
			t.Errorf("waited at most %v", p.limit)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(paths.Menus(), "*")); len(left) != 0 {
		t.Errorf("left in the menus folder: %q", left)
	}
	w.T = &engine.Client{Bin: "imux-core", Socket: "test", Runner: &popupEngine{fail: true}}
	if i, err := w.Choose(ctx, pick); err == nil || i != -1 {
		t.Errorf("an engine that fails: %d, %v", i, err)
	}
}
