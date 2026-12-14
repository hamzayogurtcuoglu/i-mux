package mcpserver

// The plugins' agent commands (D202): each `here` command of an installed
// plugin that runs is a tool, so an agent finds Browse's commands among its
// tools without being told about them.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// PluginTool is a plugin's here command as a tool.
type PluginTool struct {
	Name            string // <plugin>_<command>
	Description     string
	Plugin, Command string
}

// Plugins gives the plugins' agent commands and runs one (tests replace it).
type Plugins interface {
	// Tools are the here commands of the plugins that run, read now.
	Tools() []PluginTool
	// Run runs plugin's command for pane with args: its standard output,
	// then its standard error, and its exit status.
	Run(ctx context.Context, plugin, command, pane string, args []string) (stdout, stderr []byte, code int, err error)
}

// A plugin tool's limits: its output, and how long it may take (under every
// CLI's tool timeout, 60 s at least).
var (
	PluginOutput  = 64 << 10
	PluginTimeout = 50 * time.Second
)

// pluginTools are the plugins' tools as tools/list gives them.
func (s *Server) pluginTools() []map[string]any {
	if s.Plugins == nil {
		return nil
	}
	var out []map[string]any
	for _, t := range s.Plugins.Tools() {
		out = append(out, map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"inputSchema": object(map[string]any{
				"args": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "The command's words, each one an item (no shell): [\"help\"] says what it does.",
				},
			}),
		})
	}
	return out
}

// callPlugin runs a plugin tool; ok is false when name is not one.
func (s *Server) callPlugin(ctx context.Context, name string, args map[string]any) (text string, isErr, ok bool) {
	if s.Plugins == nil {
		return "", false, false
	}
	var tool *PluginTool
	for _, t := range s.Plugins.Tools() {
		if t.Name == name {
			tool = &t
			break
		}
	}
	if tool == nil {
		return "", false, false
	}
	var words []string
	switch v := args["args"].(type) {
	case nil:
	case []any:
		for _, w := range v {
			s, isStr := w.(string)
			if !isStr {
				return "args is a list of words (strings)", true, true
			}
			words = append(words, s)
		}
	default:
		return "args is a list of words (strings)", true, true
	}
	ctx, cancel := context.WithTimeout(ctx, PluginTimeout)
	defer cancel()
	stdout, stderr, code, err := s.Plugins.Run(ctx, tool.Plugin, tool.Command, s.Caller, words)
	text = pluginOutput(stdout, stderr)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return strings.TrimSpace(text + fmt.Sprintf("\n(stopped after %d s)", int(PluginTimeout.Seconds()))), true, true
	case err != nil:
		return strings.TrimSpace(text + "\n" + err.Error()), true, true
	case code != 0:
		return strings.TrimSpace(text + fmt.Sprintf("\n(exit status %d)", code)), true, true
	}
	return text, false, true
}

// pluginOutput is a run's output, its standard error after, cut to
// PluginOutput with the cut said.
func pluginOutput(stdout, stderr []byte) string {
	text := string(stdout)
	if e := strings.TrimSpace(string(stderr)); e != "" {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += e
	}
	if len(text) > PluginOutput {
		end := PluginOutput
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		text = text[:end] + fmt.Sprintf("\n… (%d more bytes cut)", len(text)-end)
	}
	return text
}
