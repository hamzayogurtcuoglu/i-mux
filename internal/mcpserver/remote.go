package mcpserver

// The remote tools (D170): an agent here, working on a linked computer's
// project, lists, reads and writes its files and runs commands there.

import (
	"context"
	"strings"
)

// Remote is a linked computer's project the agent works on (D170).
type Remote interface {
	// Where says it, for the instructions: "api on ahmet-pc".
	Where() string
	List(ctx context.Context, path string) (string, error)
	Read(ctx context.Context, path string, from int) (string, error)
	Write(ctx context.Context, path, text string) (string, error)
	Run(ctx context.Context, command string, timeout int) (string, bool, error)
}

var remoteTools = []map[string]any{
	{
		"name": "remote_list",
		"description": "List a folder of the project on the other computer: its files and folders. " +
			"path is relative to the project's folder (\"\" or \".\" for it).",
		"inputSchema": object(map[string]any{"path": str("The folder, relative to the project.")}),
	},
	{
		"name": "remote_read",
		"description": "Read a text file of the project on the other computer, from a line (1 by default), at most 256 KiB at once; " +
			"the answer says how many lines the file has and whether it was cut (then read again from a later line).",
		"inputSchema": object(map[string]any{
			"path": str("The file, relative to the project."),
			"from": map[string]any{"type": "integer", "description": "The first line to read (1-based).", "minimum": 1},
		}, "path"),
	},
	{
		"name": "remote_write",
		"description": "Write a text file of the project on the other computer: created (its folders too) or replaced whole with content. " +
			"Read it first when you change part of it.",
		"inputSchema": object(map[string]any{
			"path":    str("The file, relative to the project."),
			"content": str("Its whole new text."),
		}, "path", "content"),
	},
	{
		"name": "remote_run",
		"description": "Run a shell command in the project's folder on the other computer (sh -c there, or cmd /C on Windows) " +
			"and get its output and exit code: build, test, git, search (grep, rg) …. Output past 64 KiB is cut in the middle.",
		"inputSchema": object(map[string]any{
			"command": str("The command line."),
			"timeout": map[string]any{"type": "integer", "description": "Seconds to wait, 120 by default, at most 600.", "minimum": 1, "maximum": 600},
		}, "command"),
	},
}

func object(props map[string]any, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

// remoteInstructions are the instructions when the agent works on a linked
// computer's project.
func remoteInstructions(where string) string {
	return "You work on the project " + where + ", another computer: its files and commands are there. " +
		"Use remote_list, remote_read, remote_write and remote_run for everything in the project. " +
		"Your own folder is empty and is not the project: do not read, write or run anything in it."
}

// callRemote runs a remote tool: its text, whether it is an error, and
// whether name was one.
func (s *Server) callRemote(ctx context.Context, name string, args map[string]any) (string, bool, bool) {
	if s.Remote == nil || !strings.HasPrefix(name, "remote_") {
		return "", false, false
	}
	text := func(k string) string { v, _ := args[k].(string); return v }
	num := func(k string) int { n, _ := args[k].(float64); return int(n) }
	var out string
	var err error
	switch name {
	case "remote_list":
		out, err = s.Remote.List(ctx, strings.TrimSpace(text("path")))
	case "remote_read":
		if strings.TrimSpace(text("path")) == "" {
			return "path is needed", true, true
		}
		out, err = s.Remote.Read(ctx, strings.TrimSpace(text("path")), num("from"))
	case "remote_write":
		if strings.TrimSpace(text("path")) == "" {
			return "path is needed", true, true
		}
		out, err = s.Remote.Write(ctx, strings.TrimSpace(text("path")), text("content"))
	case "remote_run":
		if strings.TrimSpace(text("command")) == "" {
			return "command is needed", true, true
		}
		var failed bool
		out, failed, err = s.Remote.Run(ctx, text("command"), num("timeout"))
		if err == nil {
			return out, failed, true
		}
	default:
		return "no tool " + name, true, true
	}
	if err != nil {
		return err.Error(), true, true
	}
	return out, false, true
}
