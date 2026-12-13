package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

func init() {
	register(&command{
		Name:    "keys",
		Args:    "<target> <key>...",
		Summary: "cmd.keys",
		Run:     runKeys,
	})
}

// runKeys presses keys in another agent's pane (D199): 1-9, y, n, a, Enter,
// Escape, for the user and plugins (an agent is refused).
func runKeys(e *Env, args []string) error {
	fs := newFlags(e, "keys")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return &UsageError{Msg: i18n.T("cli.usage", "keys <target> <key>...  (1-9 y n a Enter Escape)")}
	}
	b, err := newBus(e)
	if err != nil {
		return err
	}
	pane, err := b.Keys(context.Background(), bus.KeysReq{
		From: engine.PaneOfEnv(), FromAgent: session.AgentID(os.Getenv("IMUX_AGENT")), Target: pos[0], Keys: pos[1:],
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(e.Stdout, i18n.T("keys.sent", pane))
	return nil
}
