package cli

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/mcpserver"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
)

// mcpPlugins gives the MCP server the plugins' agent commands (D202): the
// here commands of the installed plugins that run, run as `imux plugin run`.
type mcpPlugins struct {
	store func() *plugin.Store
	self  func() (string, error)
}

// Tools reads the plugins now: one installed or removed since shows.
func (m mcpPlugins) Tools() []mcpserver.PluginTool {
	ps, err := m.store().List()
	if err != nil {
		return nil
	}
	var out []mcpserver.PluginTool
	for _, p := range ps {
		if !p.Runs() || p.Manifest == nil {
			continue
		}
		for _, c := range p.Manifest.Commands {
			if c.In != plugin.InHere {
				continue
			}
			desc := plainText(c.Title)
			if d := plainText(p.Manifest.Description); d != "" {
				desc += ". " + p.Manifest.Name + ": " + d
			}
			desc += " (an i-mux plugin's command for agents; start with args [\"help\"])"
			out = append(out, mcpserver.PluginTool{Name: p.ID + "_" + c.ID, Description: desc, Plugin: p.ID, Command: c.ID})
		}
	}
	return out
}

// Run runs the command as the agent's shell would, through `imux plugin
// run`, which checks again that it is installed, on and a here command.
func (m mcpPlugins) Run(ctx context.Context, id, cmd, pane string, args []string) ([]byte, []byte, int, error) {
	self, err := m.self()
	if err != nil {
		return nil, nil, 0, err
	}
	argv := []string{"plugin", "run", id, cmd}
	if pane != "" {
		argv = append(argv, "--pane", pane)
	}
	c := exec.CommandContext(ctx, self, append(append(argv, "--"), args...)...)
	var stdout, stderr bytes.Buffer
	c.Stdin, c.Stdout, c.Stderr = nil, &stdout, &stderr // never the MCP stream
	// A child left holding the output does not keep the call waiting.
	c.WaitDelay = 2 * time.Second
	err = c.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ctx.Err() == nil {
		return stdout.Bytes(), stderr.Bytes(), ee.ExitCode(), nil
	}
	return stdout.Bytes(), stderr.Bytes(), 0, err
}

// plainText is s on one line, without control characters.
func plainText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || r == '\r':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s))
}
