package cli

import (
	"context"
	"os"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpserver"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

func init() {
	register(&command{
		Name:    "mcp",
		Args:    "serve | ls [--json] | add|copy|rm|self …",
		Summary: "cmd.mcp",
		Run:     runMCP,
	})
}

func runMCP(e *Env, args []string) error {
	if len(args) == 0 {
		return &UsageError{Msg: i18n.T("cli.usage", "mcp serve | ls | add | copy | rm | self")}
	}
	switch args[0] {
	case "serve":
		return runMCPServe(e)
	}
	return runMCPManage(e, args)
}

// runMCPServe is i-mux's MCP server on stdin and stdout (D122): a CLI
// starts it in its agent's pane.
func runMCPServe(e *Env) error {
	b, err := newBus(e)
	if err != nil {
		return err
	}
	s := &mcpserver.Server{
		Backend: busBackend{b}, Caller: os.Getenv("TMUX_PANE"), CallerApp: os.Getenv("IMUX_AGENT"),
		Version: version.Version,
	}
	return s.Serve(context.Background(), e.Stdin, e.Stdout)
}

// busBackend is the MCP server's tools on the agent bus.
type busBackend struct{ b *bus.Bus }

func (k busBackend) Agents(ctx context.Context) ([]bus.Info, error) { return k.b.Panes(ctx) }

func (k busBackend) Ask(ctx context.Context, req bus.AskReq) (mcpserver.Request, error) {
	r, err := k.b.Ask(ctx, req)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (k busBackend) Now() time.Time { return k.b.W.Now() }

// runMCPManage is the MCP servers of every CLI (D123): T107.4.
func runMCPManage(e *Env, args []string) error {
	return &UsageError{Msg: i18n.T("cli.usage", "mcp serve")}
}
