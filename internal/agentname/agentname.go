// Package agentname is how i-mux names an agent's pane (D208, D210): the
// name the user gave it, else the title the agent gives its conversation,
// else the agent. The sidebar and the phone both name agents with it.
package agentname

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/hamzayogurtcuoglu/i-mux/internal/agent"
	"github.com/hamzayogurtcuoglu/i-mux/internal/oldnames"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// ForkMark marks a fork's name (D154), as workspace.ForkMark.
const ForkMark = "⑂"

// MaxTitle is the most characters of an agent's title the phone gets (D210).
const MaxTitle = 80

// CleanTitle turns a terminal title into a pane name: spinner and status
// glyphs in front are dropped; the host name, a program or agent name and
// paths are not names ("").
func CleanTitle(title, host string, agentID session.AgentID) string {
	if t := strings.TrimSpace(title); strings.HasPrefix(t, "/") || strings.HasPrefix(t, "~") || filepath.IsAbs(t) {
		return ""
	}
	t := strings.TrimLeftFunc(title, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	t = strings.TrimSpace(t)
	if t == "" {
		return ""
	}
	low := strings.ToLower(t)
	short := strings.ToLower(strings.SplitN(host, ".", 2)[0])
	if low == strings.ToLower(host) || low == short || strings.HasPrefix(low, short+".") {
		return ""
	}
	for _, n := range []string{"node", "bash", "zsh", "sh", "fish", oldnames.Multiplexer, "imux", "i-mux"} {
		if low == n {
			return ""
		}
	}
	if agentID != "" {
		a := agent.MustGet(agentID)
		for _, n := range []string{a.Bin, a.Name, a.Short, string(agentID)} {
			if low == strings.ToLower(n) {
				return ""
			}
		}
	}
	return t
}

// DefaultName reports whether name is one i-mux gives a fork of an agent
// the user never named (D154, D208): agent's name followed by ⑂ marks and
// the number D149 adds ("Claude ⑂", "Claude ⑂ 2", "Claude ⑂ ⑂"), never a
// name the user typed otherwise.
func DefaultName(name string, agentID session.AgentID) bool {
	if agentID == "" {
		return false
	}
	f := strings.Fields(name)
	marks := 0
	for len(f) > 1 {
		last := f[len(f)-1]
		if last == ForkMark {
			marks++
		} else if _, err := strconv.Atoi(last); err != nil {
			break
		}
		f = f[:len(f)-1]
	}
	return marks > 0 && len(f) == 1 && strings.EqualFold(f[0], session.ShortName(agentID))
}

// Name is the name an agent's pane goes by, or "" for none (the caller
// shows the agent's own name): the user's name, else the agent's cleaned
// title (followed by ⑂ in place of a fork's default name).
func Name(name, title string, agentID session.AgentID) string {
	switch {
	case name != "" && title != "" && DefaultName(name, agentID):
		return title + " " + ForkMark
	case name != "":
		return name
	}
	return title
}

// Cut shortens s to at most n characters, ending with … when cut.
func Cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
