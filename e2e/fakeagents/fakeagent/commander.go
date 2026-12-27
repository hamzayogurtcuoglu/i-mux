package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// codexKeeps are the variables Codex passes on to an MCP server by itself,
// those of macOS and Linux that the tests need and Windows'.
var codexKeeps = []string{
	"HOME", "PATH",
	"PATHEXT", "COMSPEC", "SYSTEMROOT", "SYSTEMDRIVE", "USERNAME", "USERDOMAIN", "USERPROFILE",
	"HOMEDRIVE", "HOMEPATH", "PROGRAMFILES", "PROGRAMDATA", "LOCALAPPDATA", "APPDATA", "TEMP", "TMP",
}

// commanderServer is fake.sh's commander_server: a run opened as the
// Commander starts the server its arguments name and passes it each line
// added to commander.calls until this program ends; the answers go to
// commander.mcp. Any other run does nothing.
func commanderServer(log, agent string, args []string) error {
	server, env, err := serverOf(agent, args)
	if err != nil || server == "" {
		return err
	}
	calls, err := os.OpenFile(filepath.Join(log, "commander.calls"), os.O_CREATE|os.O_RDONLY, 0o644)
	if err != nil {
		return err
	}
	out, err := os.Create(filepath.Join(log, "commander.mcp"))
	if err != nil {
		calls.Close()
		return err
	}
	cmd := exec.Command(server, "__commander-mcp")
	cmd.Env, cmd.Stdout, cmd.Stderr = env, out, out
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	out.Close()
	if err != nil {
		calls.Close()
		return err
	}
	gone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(gone)
	}()
	go func() {
		defer calls.Close()
		for {
			if _, err := io.Copy(in, calls); err != nil {
				return
			}
			select {
			case <-gone:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	return nil
}

// serverOf is the server a Commander's arguments name, "" for any other
// run, and its environment (nil: this program's).
func serverOf(agent string, args []string) (server string, env []string, err error) {
	switch agent {
	case "claude":
		file, _ := opt("--mcp-config", args)
		if filepath.Base(file) != "mcp.json" || filepath.Base(filepath.Dir(file)) != "commander" {
			return "", nil, nil
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return "", nil, err
		}
		var conf struct {
			MCPServers map[string]struct{ Command string } `json:"mcpServers"`
		}
		if err := json.Unmarshal(b, &conf); err != nil {
			return "", nil, err
		}
		return conf.MCPServers["commander"].Command, nil, nil
	case "codex":
		for _, k := range codexKeeps {
			if v, ok := os.LookupEnv(k); ok {
				env = append(env, k+"="+v)
			}
		}
		for _, a := range args {
			if v, ok := strings.CutPrefix(a, "mcp_servers.commander.command="); ok {
				if err := json.Unmarshal([]byte(v), &server); err != nil {
					return "", nil, fmt.Errorf("%s: %w", a, err)
				}
			}
			if v, ok := strings.CutPrefix(a, "mcp_servers.commander.env="); ok {
				vars, err := tomlTable(v)
				if err != nil {
					return "", nil, fmt.Errorf("%s: %w", a, err)
				}
				env = append(env, vars...)
			}
		}
		return server, env, nil
	}
	return "", nil, nil
}

// tomlTable reads {A="x",B="y"}, a TOML inline table of strings, as A=x, B=y.
func tomlTable(s string) (vars []string, err error) {
	s, ok := strings.CutPrefix(s, "{")
	s, ok2 := strings.CutSuffix(s, "}")
	if !ok || !ok2 {
		return nil, errors.New("not a table")
	}
	for s != "" {
		k, rest, ok := strings.Cut(s, "=")
		if !ok {
			return nil, errors.New("a key without a value")
		}
		dec := json.NewDecoder(strings.NewReader(rest))
		var v string
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		vars = append(vars, k+"="+v)
		s = strings.TrimPrefix(rest[dec.InputOffset():], ",")
	}
	return vars, nil
}
