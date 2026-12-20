package sidebar

import (
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// foldMachine is a machine's name in @imux_fold (D74).
const foldMachine = "machine:"

// machineStatus is a machine's state on its row: its glyph, words and
// color (D73).
func machineStatus(st machine.State) (string, string) {
	switch st.Status {
	case machine.StatusOK:
		return "● " + i18n.T("machine.connected"), green
	case machine.StatusAuth:
		return "✕ " + i18n.T("machine.auth"), red
	case machine.StatusNoImux:
		return "✕ " + i18n.T("machine.no_imux"), red
	case machine.StatusOffline:
		return "✕ " + i18n.T("machine.offline"), red
	case peer.StatusRefused:
		return "✕ " + i18n.T("peer.refused_short"), red
	case peer.StatusOff:
		return "○ " + i18n.T("peer.off"), muted
	}
	return "○ " + i18n.T("machine.connecting"), muted
}

// peerMark is what a linked computer's actions carry (Action.Status, D161):
// its commands are `imux peer`'s.
const peerMark = "peer"

// peerNewAgent is the Section of a linked project's + (D171): New agent….
const peerNewAgent = "new-agent"

// machineTree is a machine's row and, unless it is folded, its projects
// and their agents; a machine that is not connected is dimmed as it was
// last.
func machineTree(mv MachineView, folded bool, w int, now time.Time, tick int, ic Icons) []Line {
	out := []Line{machineRow(mv, folded, w, ic)}
	if folded || mv.Peer && mv.State.Status == peer.StatusOff {
		return out // a disconnected linked computer: its title alone (D165)
	}
	ok := mv.State.Status == machine.StatusOK
	mark := ""
	if mv.Peer {
		mark = peerMark
	}
	if ok && len(mv.State.Projects) == 0 {
		out = append(out, Line{Text: muted + fit("     "+i18n.T("machine.no_projects"), w) + reset, Action: Action{Kind: ActMachineMenu, Path: mv.Name, Status: mark}})
	}
	for _, p := range mv.State.Projects {
		pr := remoteProjectRow(mv.Name, p, w)
		pr.Action.Status = mark
		if mv.Peer {
			// A linked computer's project: a click opens its whole window
			// (D168), a right-click its menu (D165); its + is New agent…
			// when this i-mux may start one there (D171).
			open := Action{Kind: ActMachineOpen, Path: mv.Name, Session: p.Session, Status: mark}
			pr.Action = open
			if ok && mv.CanAct && p.NewIn != "" {
				add := button(ic.Add, muted, Action{Kind: ActMachineMenu, Path: mv.Name, Session: p.Session, Status: mark, Section: peerNewAgent})
				add.Tip = i18n.T("peer.new_agent")
				row := remoteProjectRow(mv.Name, p, w-add.W)
				pr = buttons(w, Cell{Text: row.Text, Action: open}, add)
			}
		}
		out = append(out, dimmed(pr, ok))
		for _, r := range remotePanes(p) {
			l := agentRow(r, w-4, now, tick, "")
			l.Text = "    " + l.Text
			l.Cells, l.Hot = nil, Cell{}
			l.Action = Action{Kind: ActMachineOpen, Path: mv.Name, Session: p.Session, Pane: r.ID, Status: mark}
			out = append(out, dimmed(l, ok))
		}
	}
	return out
}

// machineRow is a machine's row: its arrow, 💻 and name, its state on the
// right. A click folds it; a right-click opens its menu.
func machineRow(mv MachineView, folded bool, w int, ic Icons) Line {
	st, color := machineStatus(mv.State)
	sw := runes(st)
	if sw > w/2 {
		st, sw = string([]rune(st)[:1]), 1 // the glyph alone in a narrow sidebar
	}
	arrow := ic.fold(folded)
	lead := 1 + DisplayWidth(arrow) + 1 + 2 + 1 // " ▾ 💻 "
	nw := max(w-sw-1-lead, 1)
	icon := " 💻 "
	a := Action{Kind: ActFold, Section: foldMachine + mv.Name}
	if mv.Peer {
		icon, a.Status = " 🔗 ", peerMark
	}
	left := " " + muted + arrow + reset + icon + bold + fit(mv.Name, nw) + reset
	return Line{Text: spread(left, lead+nw, color+st+reset+" ", sw+1, w), Action: a}
}

// remoteProjectRow is one of a machine's projects: 📁 and its name, its
// branch on the right; a click opens it here.
func remoteProjectRow(name string, p machine.Project, w int) Line {
	br, bw := "", 0
	if p.Branch != "" && w >= 24 {
		b := fit(p.Branch, min(runes(p.Branch), w/3))
		br, bw = muted+b+reset+" ", runes(b)+1
	}
	const lead = 3 + 2 + 1 // "   📁 "
	nw := max(w-lead-bw, 1)
	left := "   📁 " + fit(p.Name, min(runes(p.Name), nw))
	return Line{Text: spread(left, lead+min(runes(p.Name), nw), br, bw, w), Action: Action{Kind: ActMachineOpen, Path: name, Session: p.Session}}
}

// remotePanes are a machine's project's agents as the sidebar's rows
// (the machine sent them: checked and cleaned, machine.Parse).
func remotePanes(p machine.Project) []PaneRow {
	var out []PaneRow
	for _, x := range p.Panes {
		r := PaneRow{ID: x.ID, Agent: session.AgentID(x.Agent), Name: x.Name, State: x.State}
		if x.Shell {
			r.Agent, r.State = "", StateShell // a linked computer's terminal (D165)
		}
		if r.State == "" {
			r.State = StateIdle
		}
		if x.Since > 0 {
			r.Since = time.Unix(x.Since, 0)
		}
		out = append(out, r)
	}
	return out
}

// dimmed is a row of a machine that is not connected: its text in the
// muted color, as it was last.
func dimmed(l Line, connected bool) Line {
	if connected {
		return l
	}
	l.Text = muted + Plain(l.Text) + reset
	return l
}

// remoteCounts are the machines' agents that work, and whether one needs
// the user (the rail's Remote icon).
func remoteCounts(m Model) (working int, blocked bool) {
	for _, mv := range m.Machines {
		if mv.Peer || mv.State.Status != machine.StatusOK {
			// A linked computer's agents are in the Agents view (D165).
			continue
		}
		for _, p := range mv.State.Projects {
			for _, x := range p.Panes {
				switch x.State {
				case StateWorking:
					working++
				case StateBlocked:
					blocked = true
				}
			}
		}
	}
	return working, blocked
}

// wrapWords breaks text into lines of at most w columns, between words.
func wrapWords(text string, w int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case DisplayWidth(line+" "+word) <= w:
			line += " " + word
		default:
			out = append(out, line)
			line = word
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

// linkedSections are the linked computers in the Agents view (D165): each
// one's title with its state, then its projects, agents and terminals.
func linkedSections(m Model, w int, out []Line) []Line {
	for _, mv := range m.Machines {
		if !mv.Peer {
			continue
		}
		if len(out) > 0 {
			out = append(out, Line{Text: strings.Repeat(" ", w)})
		}
		out = append(out, machineTree(mv, m.Fold[foldMachine+mv.Name], w, m.Now, m.Tick, m.icons())...)
	}
	return out
}

// peerRow is a linked computer's one row in Remote's OTHER COMPUTERS
// (D165): 🔗, its name, its state; a click is its menu.
func peerRow(mv MachineView, w int) Line {
	st, color := machineStatus(mv.State)
	sw := runes(st)
	if sw > w/2 {
		st, sw = string([]rune(st)[:1]), 1
	}
	const lead = 3 + 2 + 1 // "   🔗 "
	nw := max(w-sw-1-lead, 1)
	left := "   🔗 " + bold + fit(mv.Name, nw) + reset
	return Line{Text: spread(left, lead+nw, color+st+reset+" ", sw+1, w), Action: Action{Kind: ActMachineMenu, Path: mv.Name, Status: peerMark}}
}
