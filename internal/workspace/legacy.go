package workspace

import (
	"context"
	"os/exec"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/oldnames"
)

// LegacyServer is the multiplexer an earlier i-mux ran on (D87, its name in
// oldnames): a client for its server on imux's socket, or nil without that
// program. Tests replace it.
var LegacyServer = func() *engine.Client {
	bin, err := exec.LookPath(oldnames.Multiplexer)
	if err != nil {
		return nil
	}
	return &engine.Client{Bin: bin, Socket: engine.Socket(), Runner: engine.ExecRunner{}}
}

// MoveFromLegacy moves the projects an earlier i-mux left open on the old
// multiplexer to the
// engine (D87, T92.3): they are recorded as interrupted snapshots, so
// Restore last session brings them back on i-mux-core with their agents
// resuming their conversations, and that one old server is closed. The
// old program itself and its other servers are never touched. It returns how many
// projects moved: none without that program or that server.
func (w *WS) MoveFromLegacy(ctx context.Context) int {
	old := LegacyServer()
	if old == nil {
		return 0
	}
	lw := *w
	lw.T = old
	if lw.ServerID(ctx) == "" {
		return 0 // no server of an earlier i-mux
	}
	open, err := lw.Capture(ctx)
	if err != nil {
		return 0
	}
	if err := lw.SaveSnapshot(ctx); err != nil {
		return 0 // its projects could not be kept: leave the server running
	}
	_, _ = old.Run(ctx, engine.Cmd{"kill-server"})
	return len(open)
}
