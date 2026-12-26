package commander

import (
	"fmt"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
)

// The bar in Computer mode (D221): pick a window, then each step of a
// request waits for Enter.

// keyComputer applies a key in the Computer mode's own phases; ok is false
// for a phase it does not have.
func (m *Model) keyComputer(k string) (cmd, bool) {
	switch m.phase {
	case phWait:
		if k == "ctrl-c" {
			return cmdQuit, true
		}
		return cmdNone, true
	case phPick:
		switch k {
		case "up":
			m.pick = max(m.pick-1, 0)
		case "down":
			m.pick = min(m.pick+1, len(m.wins)-1)
		case "pgup":
			m.pick = max(m.pick-5, 0)
		case "pgdown":
			m.pick = min(m.pick+5, len(m.wins)-1)
		case "enter":
			if len(m.wins) > 0 {
				return cmdPick, true
			}
		case "esc", "tab", "ctrl-c":
			return cmdAgents, true
		}
		return cmdNone, true
	case phApprove:
		switch k {
		case "enter":
			return cmdYes, true
		case "n", "N":
			return cmdNo, true
		case "esc", "ctrl-c":
			return cmdStop, true
		}
		return m.scrollKey(k), true
	}
	return cmdNone, false
}

// waiting shows the bar busy with why.
func (m *Model) waiting(why string) { m.phase, m.wait = phWait, why }

// picking offers the windows to choose from.
func (m *Model) picking(wins []desktop.Window) {
	m.wins, m.pick = wins, 0
	if len(wins) == 0 {
		m.log = append(m.log, entry{kFail, i18n.T("commander.no_windows")})
		m.toAgents()
		return
	}
	m.phase = phPick
}

// chose starts Computer mode in the window picked.
func (m *Model) chose() desktop.Window {
	w := m.wins[m.pick]
	m.computer, m.win, m.session, m.phase, m.scroll = true, &w, "", phAsk, 0
	m.log = append(m.log, entry{kNote, i18n.T("commander.computer_on", w.Name())})
	return w
}

// toAgents is the bar back in the agents' mode.
func (m *Model) toAgents() {
	if m.computer {
		m.log = append(m.log, entry{kNote, i18n.T("commander.agents_on")})
	}
	m.computer, m.win, m.wins, m.session, m.phase, m.scroll = false, nil, nil, "", phAsk, 0
}

// computerFailed is Computer mode that could not start: why.
func (m *Model) computerFailed(why string) {
	m.log = append(m.log, entry{kFail, why})
	m.toAgents()
}

// looked is a picture taken for the Commander.
func (m *Model) looked() {
	m.log = append(m.log, entry{kStep, "📸 " + i18n.T("commander.looked_window")})
}

// asking shows a step that waits for the user.
func (m *Model) asking(s Step) {
	m.ask, m.phase, m.scroll = &s, phApprove, 0
	m.log = append(m.log, entry{kPlan, describeStep(s)})
}

// answered is the user's answer to the step shown: the run goes on.
func (m *Model) answered(yes bool) {
	if !yes && m.ask != nil {
		m.log = append(m.log, entry{kNote, i18n.T("commander.step_refused")})
	}
	m.ask, m.phase = nil, phRun
}

// stepDone is an approved step's result.
func (m *Model) stepDone(s Step, a GateAns) {
	if a.OK {
		m.log = append(m.log, entry{kDone, describeStep(s)})
		return
	}
	m.log = append(m.log, entry{kFail, describeStep(s) + " — " + a.Text})
}

// refused is a call the bar refused before asking: why.
func (m *Model) refused(s Step, why string) {
	m.log = append(m.log, entry{kNote, fmt.Sprintf("%s: %s", s.Tool, why)})
}

// describeStep is a computer step as the user approves it.
func describeStep(s Step) string {
	switch s.Tool {
	case "click":
		k := "commander.step_click"
		switch {
		case s.Right:
			k = "commander.step_right_click"
		case s.Double:
			k = "commander.step_double_click"
		}
		return "🖱️ " + i18n.T(k, s.What, s.X, s.Y)
	case "type":
		return "⌨ " + i18n.T("commander.step_type", s.Text, s.What)
	case "key":
		return "⌨ " + i18n.T("commander.step_key", s.Combo.String(), s.What)
	case "scroll":
		k, n := "commander.step_scroll_down", s.N
		if n < 0 {
			k, n = "commander.step_scroll_up", -n
		}
		return "🖱️ " + i18n.T(k, s.What, n)
	}
	return s.Tool
}

// pickLines is the window list, room rows, the chosen one in sight.
func (m *Model) pickLines(w, room int) []string {
	start := 0
	if m.pick >= room {
		start = m.pick - room + 1
	}
	var out []string
	for i := start; i < len(m.wins) && len(out) < room; i++ {
		away := ""
		if m.wins[i].Away {
			away = " · " + i18n.T("commander.away")
		}
		name := sidebar.Fit(clean(m.wins[i].Name(), false), max(w-5-sidebar.DisplayWidth(away), 1))
		if away != "" {
			name = strings.TrimRight(name, " ") // the mark beside the name
		}
		if i == m.pick {
			out = append(out, " "+accent+"▶ "+reset+bold+name+reset+muted+away+reset)
		} else {
			out = append(out, "   "+muted+name+away+reset)
		}
	}
	return out
}

// modeTitle is the title's mode: which one, and Tab to switch.
func (m *Model) modeTitle() string {
	if m.computer && m.win != nil {
		return "🖥️ " + i18n.T("commander.computer_title", clean(m.win.Name(), false))
	}
	if m.phase == phPick {
		return "🖥️ " + i18n.T("commander.pick_title")
	}
	return "🎙️ " + i18n.T("commander.title")
}

func (m *Model) modeHint() string {
	if m.computer {
		return strings.TrimSpace(i18n.T("commander.hint_computer"))
	}
	return i18n.T("commander.hint_ask")
}
