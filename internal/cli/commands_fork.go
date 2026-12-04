package cli

import (
	"context"
	"fmt"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:    "fork",
		Args:    "[--place right|left|down|up|tab] [--from-session <agent>:<id>] [--pane %N]",
		Summary: "cmd.fork",
		Run:     runFork,
	})
}

// runFork opens a second conversation from the pane's (or a picked one),
// beside the pane or in a new tab (D154). It prints the fork's pane.
func runFork(e *Env, args []string) error {
	fs := newFlags(e, "fork")
	placeF := fs.String("place", workspace.PlaceRight, "where the fork opens: right, left, down, up or tab")
	fromF := fs.String("from-session", "", "fork this conversation (<agent>:<id>) instead of the pane's")
	paneF := fs.String("pane", "", "pane whose conversation is forked (default: this pane)")
	clientF := fs.String("client", "", "engine client to show messages on")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 || !workspace.ValidPlace(*placeF) {
		return &UsageError{Msg: i18n.T("cli.usage", "fork [--place right|left|down|up|tab] [--from-session <agent>:<id>]")}
	}
	pane, err := targetPane(*paneF)
	if err != nil {
		return err
	}
	w, cfg, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx := context.Background()
	p, err := w.PaneTarget(ctx, pane)
	if err != nil {
		return err
	}
	pane = p.ID // a sidebar's commands act on its target pane
	f := sources.New(cfg)
	req := workspace.ForkReq{Pane: pane, Place: *placeF, Client: *clientF}
	id := p.Agent
	if *fromF != "" {
		ref, err := f.Resolve(ctx, "", *fromF, p.CWD)
		if err != nil {
			w.Message(ctx, *clientF, pane, workspace.ForkError(session.AgentID(""), err))
			return err
		}
		req.From, id = &ref, ref.Agent
	}
	res, err := w.Fork(ctx, f, req)
	if res != nil {
		// Opened: what failed after (the fork command, the summary's
		// paste) is told with it.
		msg := workspace.ForkMessage(res)
		if err != nil {
			msg += " · " + workspace.ForkError(id, err)
		}
		w.Message(ctx, *clientF, res.Pane, msg)
		fmt.Fprintln(e.Stdout, res.Pane)
		return err
	}
	if err != nil {
		w.Message(ctx, *clientF, pane, workspace.ForkError(id, err))
		return err
	}
	return nil
}
