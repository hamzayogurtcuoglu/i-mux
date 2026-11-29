package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

func init() {
	register(&command{
		Name:    "ask",
		Args:    "<target> <question|-> [--timeout 10m] [--json]",
		Summary: "cmd.ask",
		Run:     func(e *Env, args []string) error { return runAsk(e, args, bus.KindAsk) },
	})
	register(&command{
		Name:    "task",
		Args:    "<target> <task|-> [--timeout 30m] [--json]",
		Summary: "cmd.task",
		Run:     func(e *Env, args []string) error { return runAsk(e, args, bus.KindTask) },
	})
}

// runAsk asks another agent a question or gives it a task and prints its
// reply (D122): the target is <project>/<agent>, a pane's name, an agent
// name or %N; "-" reads the text from stdin.
func runAsk(e *Env, args []string, kind string) error {
	fs := newFlags(e, kind)
	def := 10 * time.Minute
	if kind == bus.KindTask {
		def = 30 * time.Minute
	}
	timeout := fs.Duration("timeout", def, "how long to wait for the reply")
	asJSON := fs.Bool("json", false, "print the reply as JSON")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return &UsageError{Msg: i18n.T("cli.usage", kind+" <target> <text|->")}
	}
	text := strings.Join(pos[1:], " ")
	if text == "-" {
		b, err := io.ReadAll(io.LimitReader(e.Stdin, 1<<20))
		if err != nil {
			return err
		}
		text = string(b)
	}
	b, err := newBus(e)
	if err != nil {
		return err
	}
	ctx := context.Background()
	r, err := b.Ask(ctx, bus.AskReq{
		From: engine.PaneOfEnv(), FromAgent: session.AgentID(os.Getenv("IMUX_AGENT")),
		Target: pos[0], Text: text, Kind: kind,
	})
	if err != nil {
		return err
	}
	until := b.W.Now().Add(*timeout)
	rep := r.Wait(ctx, until)
	for rep.Status == bus.StatusPermission && b.W.Now().Before(until) {
		fmt.Fprintln(e.Stderr, rep.Note)
		b.Sleep(5 * time.Second)
		rep = r.Wait(ctx, until)
	}
	if rep.Status == bus.StatusPending {
		r.Cancel(ctx)
		rep.Status, rep.Note = bus.StatusTimeout, i18n.T("ask.timeout", r.ID)
	}
	if *asJSON {
		enc := json.NewEncoder(e.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return err
		}
	} else {
		if rep.Text != "" {
			fmt.Fprintln(e.Stdout, rep.Text)
		}
		if rep.Diff != "" {
			fmt.Fprintln(e.Stdout, "\n"+rep.Diff)
		}
		if rep.Note != "" {
			fmt.Fprintln(e.Stderr, rep.Note)
		}
	}
	switch rep.Status {
	case bus.StatusDone:
		return nil
	case bus.StatusTimeout:
		return &ExitCodeError{Code: ExitTimeout}
	}
	return &ExitCodeError{Code: 1}
}
