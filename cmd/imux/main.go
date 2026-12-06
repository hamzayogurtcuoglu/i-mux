// Command imux is a lightweight the engine workspace that moves a conversation
// between AI coding CLIs (Claude Code, Antigravity CLI, Copilot CLI, Codex CLI, OpenCode).
//
// It carries its engine, i-mux-core (D88): run under the name imux-core (a
// link or copy of it), it is the engine, so `go install …/cmd/imux` alone
// gives a working i-mux.
package main

import (
	"context"
	"io"
	"os"

	core "github.com/hamzayogurtcuoglu/i-mux-core/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/cli"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
)

func main() {
	if engine.RunsAsEngine(os.Args[0]) {
		os.Exit(core.Main(os.Args[1:], os.Stdout, os.Stderr))
	}
	engine.CarriesEngine = true
	engine.EngineCommand = core.Command // engine queries inside this process (D92)
	engine.EngineAttach = attach        // a linked computer's window (D168)
	os.Exit(cli.Main(os.Args))
}

// attach is a stream client of the engine (i-mux-core's E19, D168).
func attach(ctx context.Context, args []string, name string, cols, rows int, out io.Writer) (engine.Stream, error) {
	c, err := core.Attach(ctx, args, core.Terminal{Name: name, Cols: cols, Rows: rows}, out)
	if err != nil {
		return nil, err
	}
	return c, nil
}
