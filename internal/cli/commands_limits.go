package cli

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/pager"
	"github.com/hamzayogurtcuoglu/i-mux/internal/panel"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
)

func init() {
	register(&command{
		Name:    "limits",
		Args:    "[--json] [--pager] | clear [<agent>]",
		Summary: "cmd.limits",
		Run:     runLimits,
	})
}

func runLimits(e *Env, args []string) error {
	fs := newFlags(e, "limits")
	asJSON := fs.Bool("json", false, "print JSON (schema: docs/LIMITS.md)")
	paged := fs.Bool("pager", false, "show in a pager (used by the engine popup)")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 && pos[0] == "clear" {
		return clearLimits(e, pos[1:])
	}
	w, cfg, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	rep := panel.Collect(context.Background(), cfg, w.State(), func(id session.AgentID) bool { return w.Installed(id) }, now())
	if *asJSON {
		return rep.JSON(e.Stdout)
	}
	if !*paged {
		return rep.Table(e.Stdout)
	}
	var buf bytes.Buffer
	if err := rep.Table(&buf); err != nil {
		return err
	}
	return page(e, nil, pager.Text(buf.String()), 0)
}

// clearLimits forgets the recorded limits (of one agent and its accounts, or all): the
// agents' rows lose their red until a limit is seen again.
func clearLimits(e *Env, agents []string) error {
	err := state.Update(func(s *state.State) error {
		if len(agents) == 0 {
			s.Limits = nil
			return nil
		}
		for _, a := range agents {
			// An agent's name clears its accounts too ("claude" and
			// "claude@glm", D214); "claude@glm" clears that one.
			for k := range s.Limits {
				if k == a || strings.HasPrefix(k, a+"@") {
					delete(s.Limits, k)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if w, _, err := newWorkspace(e, false); err == nil {
		w.RefreshSidebars(context.Background())
	}
	fmt.Fprintln(e.Stdout, i18n.T("limits.cleared"))
	return nil
}
