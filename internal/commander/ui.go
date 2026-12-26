package commander

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hamzayogurtcuoglu/i-mux/internal/auto"
	"github.com/hamzayogurtcuoglu/i-mux/internal/desktop"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
	"github.com/hamzayogurtcuoglu/i-mux/internal/theme"
)

// Colors from the theme (D68), set again when it changes.
var bold, muted, faint, accent, green, yellow, red string

func init() {
	theme.Watch(func(p theme.Palette) {
		s := theme.StylesOf(p)
		bold, muted, faint, accent, green, yellow, red = s.Title, s.Muted, s.Faint, s.Accent, s.Green, s.Yellow, s.Red
	})
}

const (
	reset    = "\x1b[0m"
	cursorOn = "\x1b[7m"
	cursorNo = "\x1b[27m"
)

// What a line of the bar's log is.
type kind int

const (
	kYou  kind = iota // what the user asked
	kSaid             // what the Commander said
	kStep             // a look or a planned step
	kPlan             // a step of the plan to approve
	kDone             // a step done
	kFail             // a step or a run that failed
	kNote             // the bar's own word
)

type entry struct {
	kind kind
	text string
}

// The bar's phases.
type phase int

const (
	phAsk     phase = iota // typing a request
	phRun                  // the Commander works on it
	phPlan                 // its plan waits for Enter or Esc
	phDo                   // the plan is being done
	phWait                 // Computer mode: the desktop opens
	phPick                 // Computer mode: a window to choose
	phApprove              // Computer mode: a step waits for Enter
)

// What a key asks the bar's loop to do.
type cmd int

const (
	cmdNone cmd = iota
	cmdQuit
	cmdAsk  // run the request typed (Model.Request)
	cmdStop // stop the run
	cmdDo   // do the plan
	cmdNew  // start a new conversation
	cmdComputer
	cmdAgents
	cmdPick // the window chosen
	cmdYes  // do the step
	cmdNo   // refuse the step
)

// Model is the bar's state.
type Model struct {
	phase   phase
	in      []rune
	cur     int
	log     []entry
	plan    []Action
	scroll  int    // lines scrolled up from the end of the log
	session string // the conversation continued, "" a new one
	missing string // why the Commander cannot run (no Claude)
	who     map[string]string
	out     *auto.Output
	seen    int // items of out already in the log
	tick    int

	// Computer mode (D221).
	computer bool
	win      *desktop.Window
	wins     []desktop.Window
	pick     int
	wait     string
	ask      *Step
}

// NewModel is the bar with session the conversation to continue ("" a
// new one) and missing why it cannot run ("" it can).
func NewModel(session, missing string) *Model {
	m := &Model{session: session, missing: missing}
	if missing != "" {
		m.log = append(m.log, entry{kNote, missing})
	}
	return m
}

// Request is what is typed.
func (m *Model) Request() string { return strings.TrimSpace(string(m.in)) }

// Key applies a key (sidebar.Parse's names).
func (m *Model) Key(k string) cmd {
	if c, ok := m.keyComputer(k); ok {
		return c
	}
	switch m.phase {
	case phRun:
		if k == "esc" || k == "ctrl-c" {
			return cmdStop
		}
		return m.scrollKey(k)
	case phPlan:
		switch k {
		case "enter":
			return cmdDo
		case "esc", "ctrl-c", "n":
			m.log = append(m.log, entry{kNote, i18n.T("commander.dropped")})
			m.plan, m.phase, m.scroll = nil, phAsk, 0
		}
		return m.scrollKey(k)
	case phDo:
		return m.scrollKey(k)
	}
	switch k {
	case "enter":
		if m.Request() == "" || m.missing != "" {
			return cmdNone
		}
		return cmdAsk
	case "esc", "ctrl-c":
		return cmdQuit
	case "tab":
		if m.computer {
			return cmdAgents
		}
		if m.missing != "" {
			return cmdNone
		}
		return cmdComputer
	case "ctrl-n":
		m.session = ""
		m.log = append(m.log, entry{kNote, i18n.T("commander.new_conversation")})
		return cmdNew
	case "backspace":
		if m.cur > 0 {
			m.in = append(m.in[:m.cur-1], m.in[m.cur:]...)
			m.cur--
		}
	case "delete":
		if m.cur < len(m.in) {
			m.in = append(m.in[:m.cur], m.in[m.cur+1:]...)
		}
	case "left":
		m.cur = max(m.cur-1, 0)
	case "right":
		m.cur = min(m.cur+1, len(m.in))
	case "home", "ctrl-a":
		m.cur = 0
	case "end", "ctrl-e":
		m.cur = len(m.in)
	case "ctrl-u":
		m.in, m.cur = nil, 0
	case "ctrl-w":
		i := m.cur
		for i > 0 && unicode.IsSpace(m.in[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(m.in[i-1]) {
			i--
		}
		m.in = append(m.in[:i], m.in[m.cur:]...)
		m.cur = i
	default:
		if utf8.RuneCountInString(k) == 1 {
			m.Paste(k)
			return cmdNone
		}
		return m.scrollKey(k)
	}
	return cmdNone
}

func (m *Model) scrollKey(k string) cmd {
	switch k {
	case "up", "pgup":
		m.scroll += map[string]int{"up": 1, "pgup": 5}[k]
	case "down", "pgdown":
		m.scroll = max(m.scroll-map[string]int{"down": 1, "pgdown": 5}[k], 0)
	}
	return cmdNone
}

// Paste inserts text at the cursor: line breaks as spaces, other control
// characters dropped.
func (m *Model) Paste(s string) {
	if m.phase != phAsk {
		return
	}
	var ins []rune
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			ins = append(ins, ' ')
		case unicode.IsPrint(r):
			ins = append(ins, r)
		}
	}
	m.in = append(m.in[:m.cur], append(ins, m.in[m.cur:]...)...)
	m.cur += len(ins)
}

// started is a run of the request typed beginning: who maps panes to how
// the user knows them, for the steps shown.
func (m *Model) started(who map[string]string) {
	m.log = append(m.log, entry{kYou, m.Request()})
	m.in, m.cur, m.scroll = nil, 0, 0
	m.phase, m.who, m.out, m.seen = phRun, who, &auto.Output{}, 0
}

// feed reads more of the run's output.
func (m *Model) feed(b []byte) {
	m.out.Feed(b)
	m.items()
}

func (m *Model) items() {
	for ; m.seen < len(m.out.Items); m.seen++ {
		it := m.out.Items[m.seen]
		switch it.Kind {
		case auto.ItemText:
			m.log = append(m.log, entry{kSaid, it.Text})
		case auto.ItemTool:
			if t := m.step(it); t != "" {
				m.log = append(m.log, entry{kStep, t})
			}
		case auto.ItemResult:
			if it.Failed {
				m.log = append(m.log, entry{kFail, it.Text})
			}
		case auto.ItemError:
			m.log = append(m.log, entry{kFail, it.Text})
		case auto.ItemPlain:
			if t := strings.TrimSpace(it.Text); t != "" {
				m.log = append(m.log, entry{kNote, t})
			}
		}
	}
}

// step is a tool call as the bar shows it.
func (m *Model) step(it auto.Item) string {
	name := strings.TrimPrefix(it.Name, "mcp__"+ServerName+"__")
	if m.computer {
		return "" // the gate shows each step
	}
	who := it.Text
	if w, ok := m.who[who]; ok {
		who = w
	}
	switch name {
	case "list_agents":
		return "👀 " + i18n.T("commander.looked_all")
	case "read_agent":
		return "👀 " + i18n.T("commander.read", who)
	case "show_agent":
		return "🪟 " + i18n.T("commander.showed", who)
	case ActSend, ActKeys, ActNew, ActClose, ActEnv:
		return "📝 " + i18n.T("commander.planned", who)
	}
	return "⚙ " + it.Name
}

// finished is the run's end: stopped by the user, failed (why), or done
// with a plan to approve.
func (m *Model) finished(plan []Action, stopped bool, why string) {
	m.out.Flush()
	m.items()
	// The conversation to continue: the one this run had, none when it
	// did not even start one (a resume that failed starts afresh).
	m.session = m.out.Session
	switch {
	case stopped:
		m.log = append(m.log, entry{kNote, i18n.T("commander.stopped")})
		plan = nil
	case m.out.Failed && m.out.Error != "":
		m.log = append(m.log, entry{kFail, m.out.Error})
	case !m.out.Done && why != "":
		m.log = append(m.log, entry{kFail, why})
	}
	m.phase, m.scroll = phAsk, 0
	if len(plan) == 0 {
		return
	}
	m.plan, m.phase = plan, phPlan
	m.log = append(m.log, entry{kNote, i18n.T("commander.plan_title", len(plan))})
	for i, a := range plan {
		m.log = append(m.log, entry{kPlan, fmt.Sprintf("%d. %s", i+1, describe(a))})
	}
}

// describe is a step in the user's language.
func describe(a Action) string {
	switch a.Kind {
	case ActSend:
		return i18n.T("commander.do_send", a.Who, a.Text)
	case ActKeys:
		return i18n.T("commander.do_keys", strings.Join(a.Keys, " "), a.Who)
	case ActNew:
		s := i18n.T("commander.do_new", a.CLI, a.Project)
		if a.Env != "" {
			s += " · 🔑 " + a.Env
		}
		if a.Text != "" {
			s += ": " + fmt.Sprintf("%q", a.Text)
		}
		return s
	case ActClose:
		return i18n.T("commander.do_close", a.Who)
	case ActEnv:
		if a.Env == "" {
			return i18n.T("commander.do_env_none", a.Who)
		}
		return i18n.T("commander.do_env", a.Who, a.Env)
	}
	return a.Kind
}

// doing is the plan being done.
func (m *Model) doing() { m.phase, m.scroll = phDo, 0 }

// did is one step's result.
func (m *Model) did(r Result) {
	if r.Err != nil {
		m.log = append(m.log, entry{kFail, describe(r.Action) + " — " + r.Err.Error()})
		return
	}
	m.log = append(m.log, entry{kDone, describe(r.Action)})
}

// done is the plan's end.
func (m *Model) done() { m.plan, m.phase = nil, phAsk }

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Render draws the bar for w columns and h rows.
func (m *Model) Render(w, h int) []string {
	w, h = max(w, 20), max(h, 4)
	title := " " + bold + m.modeTitle() + reset
	if m.session != "" && m.phase == phAsk {
		title += "  " + faint + i18n.T("commander.continuing") + reset
	}
	out := []string{sidebar.Fit(title, w)}
	var lines []string
	for _, e := range m.log {
		lines = append(lines, m.lines(e, w)...)
	}
	room := h - 3
	end := max(len(lines)-min(m.scroll, max(len(lines)-room, 0)), 0)
	start := max(end-room, 0)
	shown := lines[start:end]
	if m.phase == phPick {
		shown = m.pickLines(w, room)
	}
	for len(shown) < room {
		shown = append([]string{""}, shown...)
	}
	out = append(out, shown...)
	out = append(out, m.inputLine(w), " "+faint+sidebar.Fit(m.hint(), w-2)+reset)
	return out
}

// lines is a log entry wrapped to w columns, in its color.
func (m *Model) lines(e entry, w int) []string {
	lead, color := "  ", ""
	switch e.kind {
	case kYou:
		lead, color = accent+"› "+reset, bold
	case kSaid:
		lead = "🎙️ "
	case kStep:
		color = muted
	case kPlan:
		lead, color = "  ", yellow
	case kDone:
		lead, color = green+"✓ "+reset, ""
	case kFail:
		lead, color = red+"✗ "+reset, red
	case kNote:
		color = faint
	}
	var out []string
	// No control character reaches the terminal: names and screens are
	// not the bar's to send escapes with.
	for i, l := range strings.Split(clean(e.text, true), "\n") {
		for j, part := range sidebar.WrapWords(l, w-4) {
			p := "   "
			if i == 0 && j == 0 {
				p = " " + lead
			}
			out = append(out, p+color+sidebar.Fit(part, w-4)+reset)
		}
	}
	return out
}

func (m *Model) inputLine(w int) string {
	switch m.phase {
	case phRun:
		return " " + accent + spinner[m.tick%len(spinner)] + reset + " " + muted + sidebar.Fit(i18n.T("commander.working"), w-4) + reset
	case phPlan:
		return " " + yellow + bold + sidebar.Fit("⏎ "+i18n.T("commander.approve", len(m.plan)), w-2) + reset
	case phDo:
		return " " + accent + spinner[m.tick%len(spinner)] + reset + " " + muted + sidebar.Fit(i18n.T("commander.doing"), w-4) + reset
	case phWait:
		return " " + accent + spinner[m.tick%len(spinner)] + reset + " " + muted + sidebar.Fit(m.wait, w-4) + reset
	case phPick:
		return " " + yellow + bold + sidebar.Fit(i18n.T("commander.pick"), w-2) + reset
	case phApprove:
		return " " + yellow + bold + sidebar.Fit("⏎ "+i18n.T("commander.approve_step"), w-2) + reset
	}
	return " " + accent + "› " + reset + m.field(w-4)
}

func (m *Model) hint() string {
	switch m.phase {
	case phRun:
		return i18n.T("commander.hint_run")
	case phPlan:
		return i18n.T("commander.hint_plan")
	case phDo, phWait:
		return ""
	case phPick:
		return i18n.T("commander.hint_pick")
	case phApprove:
		return i18n.T("commander.hint_step")
	}
	if m.missing != "" {
		return i18n.T("commander.hint_close")
	}
	return m.modeHint()
}

// field is the input's text, bw columns: the part around the cursor, the
// cursor shown; empty, the placeholder.
func (m *Model) field(bw int) string {
	if len(m.in) == 0 {
		ph := i18n.T("commander.placeholder")
		if m.computer {
			ph = i18n.T("commander.placeholder_computer")
		}
		return cursorOn + " " + cursorNo + faint + sidebar.Fit(ph, bw-1) + reset
	}
	start := 0
	for start < m.cur && sidebar.DisplayWidth(string(m.in[start:m.cur]))+1 > bw {
		start++
	}
	var b strings.Builder
	used := 0
	for i := start; i < len(m.in); i++ {
		cw := sidebar.DisplayWidth(string(m.in[i]))
		if used+cw > bw {
			break
		}
		if i == m.cur {
			b.WriteString(cursorOn + string(m.in[i]) + cursorNo)
		} else {
			b.WriteRune(m.in[i])
		}
		used += cw
	}
	if m.cur == len(m.in) && used < bw {
		b.WriteString(cursorOn + " " + cursorNo)
	}
	return b.String()
}

// Options are the bar's terminal and what it runs.
type Options struct {
	In, Out *os.File
	Doer    Doer
	// Who is the agents by pane, for the steps shown ("%3" → "claude (api)").
	Who func(ctx context.Context) map[string]string
	// Command is a request's Claude process (its stdin is the request). It
	// is started with ctx, so canceling it stops the run.
	Command func(ctx context.Context, r RunArgs) (*exec.Cmd, error)
	// Unmark takes the agents' tints away when a run ends.
	Unmark func(ctx context.Context)
	// Desktop opens the desktop for Computer mode (D221); nil: none.
	Desktop func(ctx context.Context) (desktop.Desktop, error)
	Session string // the conversation to continue
	Missing string // why the Commander cannot run, "" it can
	Now     func() time.Time
}

// RunArgs are one request's run.
type RunArgs struct {
	Plan    string // its plan file
	Resume  string // the conversation it continues, "" a new one …
	Session string // … with this id
	Gate    string // Computer mode's gate folder, "" the agents' tools
}

// event is something the bar's work says to its loop.
type event struct {
	out    []byte
	ended  bool
	err    error
	stderr string
	result *Result
	did    bool
	// Computer mode.
	desk     desktop.Desktop
	wins     []desktop.Window
	home     string
	deskErr  error
	opened   bool
	stepDone bool
	step     Step
	ans      GateAns
}

// Run shows the bar on the terminal until the user closes it.
func Run(o Options) error {
	if o.Now == nil {
		o.Now = time.Now
	}
	fd := int(o.In.Fd())
	restore, err := sidebar.RawMode(fd)
	if err != nil {
		return err
	}
	defer restore()
	_, _ = io.WriteString(o.Out, "\x1b[?1049h\x1b[?25l\x1b[?2004h")
	defer func() { _, _ = io.WriteString(o.Out, "\x1b[?2004l\x1b[?25h\x1b[?1049l") }()
	winch := make(chan os.Signal, 1)
	sysx.Notify(winch, sysx.SIGWINCH)
	defer sysx.Stop(winch)

	m := NewModel(o.Session, o.Missing)
	events := make(chan event, 64)
	var stop context.CancelFunc
	stopped := false
	plan, gate := "", ""
	var desk desktop.Desktop
	var worker *Worker
	seen, busy := 0, false // the gate's last call taken, and one being done
	var pending *GateReq
	defer func() {
		if stop != nil {
			stop()
		}
		if desk != nil {
			_ = desk.Close()
		}
		if gate != "" {
			_ = os.RemoveAll(gate)
		}
	}()
	draw := func() {
		w, h := sidebar.Size(int(o.Out.Fd()))
		var sc sidebar.Screen
		for _, l := range m.Render(w, h) {
			sc.Lines = append(sc.Lines, sidebar.Line{Text: l})
		}
		_, _ = io.WriteString(o.Out, sidebar.Frame(sc, w, h))
	}
	ask := func() {
		ctx, cancel := context.WithCancel(context.Background())
		stop, stopped = cancel, false
		who := map[string]string{}
		if o.Who != nil && !m.computer {
			who = o.Who(ctx)
		}
		req := m.Request()
		m.started(who)
		var err error
		plan, err = planFile()
		if err != nil {
			m.finished(nil, false, err.Error())
			return
		}
		if m.computer {
			if gate, err = NewGate(); err != nil {
				m.finished(nil, false, err.Error())
				return
			}
			seen, busy, pending = 0, false, nil
			worker.last, worker.steps = nil, 0 // a fresh picture first, and its own steps
		}
		sid := ""
		if m.session == "" {
			sid = newUUID()
		}
		c, err := o.Command(ctx, RunArgs{Plan: plan, Resume: m.session, Session: sid, Gate: gate})
		if err != nil {
			m.finished(nil, false, err.Error())
			return
		}
		c.Stdin = strings.NewReader(req)
		go run(c, events)
	}
	// doStep does a gate call's step away from the loop.
	doStep := func(r GateReq, s Step) {
		busy = true
		go func() {
			a, img := worker.Do(context.Background(), s)
			_ = AnswerGate(gate, r.N, a, img)
			events <- event{stepDone: true, step: s, ans: a}
		}()
	}
	var pending2 []byte
	draw()
	for {
		b, err := sidebar.ReadInput(fd, 80*time.Millisecond)
		if err != nil {
			return nil // the popup went away
		}
		redraw := false
		select {
		case <-winch:
			redraw = true
		default:
		}
	drain:
		for {
			select {
			case ev := <-events:
				redraw = true
				switch {
				case ev.out != nil:
					m.feed(ev.out)
				case ev.ended:
					steps, perr := ReadPlan(plan)
					_ = os.Remove(plan)
					_ = os.Remove(MCPFile(plan))
					if gate != "" {
						_ = os.RemoveAll(gate)
						gate, pending, busy = "", nil, false
						m.ask = nil
					}
					why := lastLine(ev.stderr)
					if why == "" && ev.err != nil {
						why = ev.err.Error()
					}
					if perr != nil {
						why, steps = perr.Error(), nil
					}
					if m.computer {
						steps = nil
					}
					m.finished(steps, stopped, why)
					if !m.computer {
						_ = SaveSession(m.session, o.Now())
					}
					if o.Unmark != nil && !m.computer {
						o.Unmark(context.Background())
					}
					stop = nil
				case ev.result != nil:
					m.did(*ev.result)
				case ev.did:
					m.done()
				case ev.opened:
					if ev.deskErr != nil {
						m.computerFailed(ev.deskErr.Error())
						break
					}
					desk = ev.desk
					worker = &Worker{Desk: desk, Home: ev.home, Settle: 500 * time.Millisecond, FrontWait: 2 * time.Second}
					m.picking(desktop.Choosable(ev.wins, ev.home))
				case ev.stepDone:
					busy = false
					if ev.step.Look() {
						m.looked()
					} else {
						m.stepDone(ev.step, ev.ans)
					}
				}
			default:
				break drain
			}
		}
		// A call in the gate: a picture at once, a step after Enter.
		if gate != "" && m.phase == phRun && !busy && pending == nil {
			if r, _ := NextGate(gate, seen); r != nil {
				seen = r.N
				redraw = true
				s, err := worker.Check(*r)
				switch {
				case err != nil:
					_ = AnswerGate(gate, r.N, GateAns{Text: err.Error()}, nil)
					m.refused(s, err.Error())
				case s.Look():
					doStep(*r, s)
				default:
					pending = r
					m.asking(s)
				}
			}
		}
		if m.phase == phRun || m.phase == phDo || m.phase == phWait {
			m.tick++
			redraw = true
		}
		if b != nil {
			var evs []sidebar.Event
			evs, pending2 = sidebar.Parse(append(pending2, b...), true)
			for _, ev := range evs {
				switch ev.Kind {
				case sidebar.EvKey:
					switch m.Key(ev.Key) {
					case cmdQuit:
						return nil
					case cmdAsk:
						ask()
					case cmdStop:
						if stop != nil {
							stopped = true
							stop()
						}
					case cmdNew:
						if !m.computer {
							_ = SaveSession("", o.Now())
						}
					case cmdDo:
						steps := m.plan
						m.doing()
						go func() {
							Execute(context.Background(), o.Doer, steps, func(r Result) { events <- event{result: &r} })
							events <- event{did: true}
						}()
					case cmdComputer:
						if o.Desktop == nil {
							m.computerFailed(desktop.ErrNoDesktop.Error())
							break
						}
						m.waiting(i18n.T("commander.opening_desktop"))
						go func(d desktop.Desktop) {
							ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
							defer cancel()
							var err error
							if d == nil {
								if d, err = o.Desktop(ctx); err != nil {
									events <- event{opened: true, deskErr: err}
									return
								}
							}
							home, _ := d.Front(ctx) // the terminal the bar is in
							wins, err := d.Windows(ctx)
							events <- event{opened: true, desk: d, wins: wins, home: home, deskErr: err}
						}(desk)
					case cmdAgents:
						m.toAgents()
					case cmdPick:
						worker.Win, worker.last, worker.steps = m.chose(), nil, 0
					case cmdYes:
						if pending != nil {
							r, s := *pending, *m.ask
							pending = nil
							if !Waiting(gate, r.N) { // it timed out: Claude was told nothing was done
								m.answered(false)
								break
							}
							m.answered(true)
							doStep(r, s)
						}
					case cmdNo:
						if pending != nil {
							_ = AnswerGate(gate, pending.N, GateAns{Text: "The user said no to this step: nothing was done. Do not try it again; ask the user what they want instead, or stop."}, nil)
							pending = nil
							m.answered(false)
						}
					}
				case sidebar.EvPaste:
					m.Paste(ev.Text)
				}
			}
			redraw = true
		}
		if redraw {
			draw()
		}
	}
}

// run runs a request's process, telling its output and its end.
func run(c *exec.Cmd, events chan<- event) {
	out, err := c.StdoutPipe()
	if err != nil {
		events <- event{ended: true, err: err}
		return
	}
	var errb bytes.Buffer
	c.Stderr = &limited{b: &errb, max: 8 << 10}
	if err := c.Start(); err != nil {
		events <- event{ended: true, err: err}
		return
	}
	buf := make([]byte, 32<<10)
	for {
		n, rerr := out.Read(buf)
		if n > 0 {
			events <- event{out: append([]byte(nil), buf[:n]...)}
		}
		if rerr != nil {
			break
		}
	}
	err = c.Wait()
	events <- event{ended: true, err: err, stderr: errb.String()}
}

// limited keeps the first max bytes written to it.
type limited struct {
	b   *bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.b.Len(); room > 0 {
		l.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(auto.Clean(s)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// planFile is a new request's plan file: private, empty.
func planFile() (string, error) {
	if err := paths.EnsureDir(Dir()); err != nil {
		return "", err
	}
	var r [8]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	f := filepath.Join(Dir(), "plan-"+hex.EncodeToString(r[:])+".jsonl")
	if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return f, nil
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
