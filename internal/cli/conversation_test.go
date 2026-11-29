package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

func TestConvOf(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	s := &session.Session{Ref: session.Ref{Agent: session.Claude}, Omitted: 2}
	s.Entries = append(s.Entries,
		session.Entry{Role: session.RoleUser, Kind: session.KindHandoff, Text: "# handoff"},
		session.Entry{Role: session.RoleUser, At: at, Text: "fix the bug"},
		session.Entry{Role: session.RoleAssistant, Tools: []session.ToolCall{{Name: "Read"}, {Name: "Edit"}}},
		session.Entry{Role: session.RoleAssistant, Text: strings.Repeat("ş", ConvText+5)},
		session.Entry{Role: session.RoleAssistant},
		session.Entry{Role: session.RoleNotice, Text: "compacted"},
	)
	c := ConvOf(s)
	if c.Agent != "claude" || c.Omitted != 2 || len(c.Entries) != 4 {
		t.Fatalf("conv: %+v", c)
	}
	if e := c.Entries[0]; e.Role != "user" || e.Text != "fix the bug" || e.At != at.Unix() {
		t.Fatalf("user entry: %+v", e)
	}
	if e := c.Entries[1]; e.Role != "assistant" || strings.Join(e.Tools, ",") != "Read,Edit" {
		t.Fatalf("tools entry: %+v", e)
	}
	if e := c.Entries[2]; !e.Cut || len([]rune(e.Text)) != ConvText {
		t.Fatalf("long entry: cut=%v len=%d", e.Cut, len([]rune(e.Text)))
	}
	if c.Entries[3].Role != "notice" {
		t.Fatalf("notice: %+v", c.Entries[3])
	}

	s.Entries = nil
	for range ConvMax + 10 {
		s.Entries = append(s.Entries, session.Entry{Role: session.RoleUser, Text: "x"})
	}
	if c := ConvOf(s); len(c.Entries) != ConvMax || c.Omitted != 12 {
		t.Fatalf("capped: %d entries, %d omitted", len(c.Entries), c.Omitted)
	}
}
