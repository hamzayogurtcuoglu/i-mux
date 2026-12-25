// Package commander is i-mux's Commander (D220): the user says what they
// want in a bar at the bottom of the window, a Claude locked to i-mux's
// commander tools looks at the agents and plans what to do with them, and
// nothing changes in any agent before the user approves the plan.
//
// The tools are an MCP server (`imux __commander-mcp`): the ones that look
// (list_agents, read_agent) and show (show_agent) run at once; the ones
// that act only add a step to the request's plan file. The bar (Run) runs
// Claude, streams what it says and does, lists the plan in full and does
// it on Enter (Execute).
package commander

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// The steps a plan can hold: the action tools' names.
const (
	ActSend  = "send_message"
	ActKeys  = "press_keys"
	ActNew   = "new_agent"
	ActClose = "close_agent"
	ActEnv   = "use_environment"
)

// MaxPlan is how many steps one request may plan.
const MaxPlan = 10

// Action is one step of a plan.
type Action struct {
	Kind string `json:"kind"`
	// Pane is the agent it acts on; for new_agent the one whose project
	// the new agent opens in.
	Pane string `json:"pane"`
	// Who is how the user knows that agent ("claude (api)").
	Who string `json:"who"`
	// CLI is the agent's CLI when the step was planned (a pane that runs
	// another one by then is not acted on); new_agent's: the new one's.
	CLI  string   `json:"cli,omitempty"`
	Text string   `json:"text,omitempty"` // the message; new_agent's first one
	Keys []string `json:"keys,omitempty"` // press_keys: the engine's names
	Env  string   `json:"env,omitempty"`  // use_environment ("" none); new_agent's
	// Project is new_agent's project's name, to say where it opens.
	Project string `json:"project,omitempty"`
}

// ReadPlan reads a plan file: no file is no plan.
func ReadPlan(file string) ([]Action, error) {
	f, err := os.Open(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Action
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var a Action
		if err := json.Unmarshal([]byte(line), &a); err != nil {
			return nil, err
		}
		out = append(out, a)
		if len(out) == MaxPlan {
			break
		}
	}
	return out, sc.Err()
}

// appendPlan adds a step to the plan file (made private to the user).
func appendPlan(file string, a Action) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, paths.FileMode)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Doer does an approved plan's steps (the agent bus, in i-mux).
type Doer interface {
	Agents(ctx context.Context) ([]Agent, error)
	Send(ctx context.Context, pane, text string) error
	Keys(ctx context.Context, pane string, keys []string) error
	// NewAgent opens a new tab of cli in fromPane's project, with env
	// ("" none), and types text into it once it is ready ("" nothing).
	NewAgent(ctx context.Context, fromPane, cli, env, text string) error
	Close(ctx context.Context, pane string) error
	UseEnv(ctx context.Context, pane, env string) error
	Mark(ctx context.Context, pane string)
}

// Result is how a step went: Err nil is done.
type Result struct {
	Action Action
	Err    error
}

// ErrGone is a step whose agent is not there any more, or runs another
// CLI than when the step was planned.
var ErrGone = errors.New("the agent is not there any more")

// Execute does the plan's steps in order, each after checking its agent is
// still the one it was planned on; a step that fails does not stop the
// others. step is told each result as it comes.
func Execute(ctx context.Context, d Doer, plan []Action, step func(Result)) []Result {
	var out []Result
	for _, a := range plan {
		r := Result{Action: a, Err: do(ctx, d, a)}
		out = append(out, r)
		if step != nil {
			step(r)
		}
	}
	return out
}

func do(ctx context.Context, d Doer, a Action) error {
	agents, err := d.Agents(ctx)
	if err != nil {
		return err
	}
	var cur *Agent
	for i := range agents {
		if agents[i].Pane == a.Pane {
			cur = &agents[i]
		}
	}
	if cur == nil || cur.State == StateExited || a.Kind != ActNew && cur.CLI != a.CLI {
		return ErrGone
	}
	d.Mark(ctx, a.Pane)
	switch a.Kind {
	case ActSend:
		return d.Send(ctx, a.Pane, a.Text)
	case ActKeys:
		for _, k := range a.Keys {
			if _, ok := KeyName(k); !ok {
				return errors.New("key not allowed: " + k)
			}
		}
		return d.Keys(ctx, a.Pane, a.Keys)
	case ActNew:
		return d.NewAgent(ctx, a.Pane, a.CLI, a.Env, a.Text)
	case ActClose:
		return d.Close(ctx, a.Pane)
	case ActEnv:
		return d.UseEnv(ctx, a.Pane, a.Env)
	}
	return errors.New("unknown step " + a.Kind)
}
