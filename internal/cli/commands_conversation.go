package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sources"
)

func init() {
	register(&command{
		Name:    "__conversation",
		Args:    "--pane %N",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runConversation,
	})
}

// ConvMax is the most entries __conversation gives, newest kept (D126).
const ConvMax = 80

// ConvText is the most characters of one entry's text (D126).
const ConvText = 8000

// ConvEntry is one turn of a conversation as the phone shows it.
type ConvEntry struct {
	Role  string   `json:"role"` // user, assistant or notice
	Text  string   `json:"text,omitempty"`
	At    int64    `json:"at,omitempty"` // unix seconds
	Tools []string `json:"tools,omitempty"`
	Cut   bool     `json:"cut,omitempty"`
}

// Conv is __conversation's JSON.
type Conv struct {
	Agent   string      `json:"agent"`
	Entries []ConvEntry `json:"entries"`
	Omitted int         `json:"omitted,omitempty"` // earlier entries not given
}

// runConversation prints the conversation of a pane's agent, read from its
// session file (D126): what the phone's Earlier messages shows.
func runConversation(e *Env, args []string) error {
	fs := newFlags(e, "__conversation")
	paneF := fs.String("pane", "", "the agent's pane")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}
	pane, err := targetPane(*paneF)
	if err != nil {
		return err
	}
	w, cfg, err := newWorkspace(e, false)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ps, err := w.Panes(ctx)
	if err != nil {
		return err
	}
	for _, p := range ps {
		if p.ID != pane {
			continue
		}
		f := sources.New(cfg)
		ref, err := w.Discover(ctx, f, p, ps)
		if err != nil {
			return err
		}
		s, err := f.Load(ctx, ref, time.Time{})
		if err != nil {
			return err
		}
		return json.NewEncoder(e.Stdout).Encode(ConvOf(s))
	}
	return fmt.Errorf("no pane %s", pane)
}

// ConvOf is s as the phone shows it: messages and the tools each turn ran,
// the last ConvMax, each text at most ConvText characters.
func ConvOf(s *session.Session) Conv {
	c := Conv{Agent: string(s.Agent), Entries: []ConvEntry{}, Omitted: s.Omitted}
	for _, en := range s.Entries {
		if en.Kind == session.KindHandoff {
			continue
		}
		ce := ConvEntry{Role: "notice"}
		switch en.Role {
		case session.RoleUser:
			ce.Role = "user"
		case session.RoleAssistant:
			ce.Role = "assistant"
		}
		if !en.At.IsZero() {
			ce.At = en.At.Unix()
		}
		ce.Text = en.Text
		if r := []rune(ce.Text); len(r) > ConvText {
			ce.Text, ce.Cut = string(r[:ConvText]), true
		}
		for _, t := range en.Tools {
			ce.Tools = append(ce.Tools, t.Name)
		}
		if ce.Text == "" && len(ce.Tools) == 0 {
			continue
		}
		c.Entries = append(c.Entries, ce)
	}
	if n := len(c.Entries) - ConvMax; n > 0 {
		c.Entries = c.Entries[n:]
		c.Omitted += n
	}
	return c
}
