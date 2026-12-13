package sidebar

import (
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/machine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/peer"
)

func remoteModel() Model {
	return Model{View: ViewRemote, Icons: IconsEmoji, Now: time.Unix(1_800_000_000, 0), Machines: []MachineView{{Name: "box", State: machine.State{Status: machine.StatusOK, Projects: []machine.Project{
		{Session: "web", Name: "web", Branch: "main", Panes: []machine.Pane{{ID: "%3", Agent: "claude", State: "blocked"}, {ID: "%4", Agent: "codex", State: "working"}}},
		{Session: "api", Name: "api"},
	}}}}}
}

// TestRemoteView (T79.1, T79.2, D155): the rail has one Remote, at the
// bottom above Limits; the view shows THIS COMPUTER, then OTHER COMPUTERS,
// a tree: the machine with its state, its projects, their agents; every
// row as wide as the sidebar; clicks fold the machine and open a project
// or an agent; a machine not connected is dimmed; machines are not in the
// Agents view.
func TestRemoteView(t *testing.T) {
	i18n.SetLocale("en")
	top, bottom := railItems(IconsEmoji)
	var views []string
	for _, it := range append(top, bottom...) {
		views = append(views, it.label)
	}
	if strings.Join(views, " ") != "rail.agents rail.files rail.search rail.git rail.schedule rail.env rail.mcp rail.plugins rail.remote rail.limits rail.settings rail.help" {
		t.Fatalf("rail %v", views)
	}
	if bottom[0].view != ViewRemote {
		t.Fatalf("Remote is not a view: %+v", bottom[0])
	}
	m := remoteModel()
	for _, w := range []int{32, 40, 60} {
		sc := Render(m, w, 0, NoItem)
		for i, l := range sc.Lines {
			if d := DisplayWidth(Plain(l.Text)); d != w {
				t.Errorf("w=%d row %d %q is %d wide", w, i, Plain(l.Text), d)
			}
		}
	}
	text := screenText(Render(m, 50, 0, NoItem))
	for _, want := range []string{"REMOTE", "THIS COMPUTER", "OTHER COMPUTERS", "▾ 💻 box", "● connected", "📁 web", "main", "📁 api", "Claude", "Codex"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	rows, _ := renderRemote(m, 40, 0)
	find := func(k ActionKind, section string) int {
		for i, l := range rows {
			for x := 0; x < 40; x++ {
				if a := l.ActionAt(x); a.Kind == k && (section == "" || a.Section == section) {
					return i
				}
			}
		}
		return -1
	}
	mrow := find(ActFold, "machine:box")
	if mrow < 0 {
		t.Fatal("no machine row")
	}
	acts := map[ActionKind]int{}
	for _, l := range rows[mrow:] {
		acts[l.ActionAt(30).Kind]++
	}
	if acts[ActFold] != 1 || acts[ActMachineOpen] != 4 || rows[find(ActFold, foldOther)].ActionAt(38).Kind != ActMachineAdd {
		t.Errorf("actions %v", acts)
	}
	if a := rows[mrow+3].Action; a.Kind != ActMachineOpen || a.Session != "web" || a.Pane != "%4" {
		t.Errorf("agent row %+v", a)
	}

	// Folded: the machine's row alone.
	m.Fold = map[string]bool{"machine:box": true}
	if text := screenText(Render(m, 50, 0, NoItem)); strings.Contains(text, "web") || !strings.Contains(text, "▸ 💻 box") {
		t.Errorf("folded:\n%s", text)
	}
	// OTHER COMPUTERS folded: no machine.
	m.Fold = map[string]bool{foldOther: true}
	if text := screenText(Render(m, 50, 0, NoItem)); strings.Contains(text, "box") || !strings.Contains(text, "▸ OTHER COMPUTERS") {
		t.Errorf("section folded:\n%s", text)
	}
	m.Fold = nil

	// The rail: one agent works there, one needs you.
	if n, blocked := remoteCounts(m); n != 1 || !blocked {
		t.Errorf("counts %d %v", n, blocked)
	}

	// Not in the Agents view.
	m.View = ViewAgents
	if text := screenText(Render(m, 50, 0, NoItem)); strings.Contains(text, "💻 box") {
		t.Errorf("a machine in the Agents view:\n%s", text)
	}

	// Offline: dimmed as it was last.
	m.View = ViewRemote
	m.Machines[0].State.Status = machine.StatusOffline
	rows, _ = renderRemote(m, 40, 0)
	mrow = find(ActFold, "machine:box")
	if !strings.Contains(Plain(rows[mrow].Text), "✕ offline") || !strings.HasPrefix(rows[mrow+1].Text, muted) {
		t.Errorf("offline %q", rows[mrow+1].Text)
	}
	if n, blocked := remoteCounts(m); n != 0 || blocked {
		t.Error("an offline machine counted")
	}

	// None: what the view is for, and Add a machine….
	m.Machines = nil
	text = screenText(Render(m, 50, 0, NoItem))
	if !strings.Contains(text, "Other computers") || !strings.Contains(text, "Add a computer…") {
		t.Errorf("empty:\n%s", text)
	}
}

// TestRemoteThisComputer (D155): THIS COMPUTER says Off and that nothing
// reaches it; on through a relay it says so and its state; the pill toggles
// access; each device has its icon, when it was seen and its menu; Connect
// a device… and Connection settings… open the dialog.
func TestRemoteThisComputer(t *testing.T) {
	i18n.SetLocale("en")
	m := remoteModel()
	m.Machines = nil
	text := screenText(Render(m, 48, 0, NoItem))
	for _, want := range []string{"▾ THIS COMPUTER", "○ Off", "CONNECTION", "○ Off: no device can reach it", "DEVICES", "No device connected", "Connect a device…", "Access settings…"} {
		if !strings.Contains(text, want) {
			t.Errorf("off: no %q in\n%s", want, text)
		}
	}
	m.Access = AccessView{On: true, Running: true, Via: "relay", Relay: "relay.example.net", State: "connected", Devices: []DeviceView{
		{ID: "d1", Name: "iPhone", Seen: m.Now.Add(-3 * time.Minute)},
		{ID: "d2", Name: "Windows · Edge", ReadOnly: true},
	}}
	rows, _ := renderRemote(m, 48, 0)
	text = screenText(Render(m, 60, 0, NoItem))
	for _, want := range []string{"● On", "CONNECTION", "Relay · relay.example.net", "● connected", "DEVICES  2", "📱 iPhone", "3m", "💻 Windows · Edge", "read only · never"} {
		if !strings.Contains(text, want) {
			t.Errorf("on: no %q in\n%s", want, text)
		}
	}
	got := map[ActionKind]string{}
	for _, l := range rows {
		for x := 0; x < 48; x++ {
			if a := l.ActionAt(x); a.Kind != ActNone {
				if _, ok := got[a.Kind]; !ok {
					got[a.Kind] = a.Path
				}
			}
		}
	}
	if got[ActDeviceMenu] != "d1" {
		t.Errorf("device menu %q", got[ActDeviceMenu])
	}
	for _, k := range []ActionKind{ActRemoteToggle, ActRemoteConnect, ActRemoteSettings} {
		if _, ok := got[k]; !ok {
			t.Errorf("no action %d", k)
		}
	}
	if rows[0].ActionAt(46).Kind != ActRemoteConnect {
		t.Errorf("title's +: %+v", rows[0].Cells)
	}
	// The headings and the reach row do nothing (D159).
	if rows[2].Action.Kind != ActNone || !strings.Contains(Plain(rows[2].Text), "CONNECTION") ||
		rows[3].Action.Kind != ActNone || !strings.Contains(Plain(rows[3].Text), "Relay · relay.example.net") ||
		rows[5].Action.Kind != ActNone || !strings.Contains(Plain(rows[5].Text), "DEVICES") {
		t.Errorf("headings: %q %q %q", Plain(rows[2].Text), Plain(rows[3].Text), Plain(rows[5].Text))
	}
	if rs, _ := renderRemote(m, 34, 0); !strings.Contains(Plain(rs[3].Text), " ● connected") {
		t.Errorf("no space before the state: %q", Plain(rs[3].Text))
	}
	for _, w := range []int{24, 32, 48} {
		rs, _ := renderRemote(m, w, 0)
		for i, l := range rs {
			if d := DisplayWidth(Plain(l.Text)); d != w {
				t.Errorf("w=%d row %d %q is %d wide", w, i, Plain(l.Text), d)
			}
		}
	}
	if rows[1].ActionAt(46).Kind != ActRemoteToggle || rows[1].ActionAt(2).Kind != ActFold {
		t.Errorf("title row: %+v", rows[1].Cells)
	}
	m.Access.Via, m.Access.State = "https", ""
	if text := screenText(Render(m, 48, 0, NoItem)); !strings.Contains(text, "Tailscale (https)") || !strings.Contains(text, "● ready") {
		t.Errorf("https:\n%s", text)
	}
	m.Fold = map[string]bool{foldThis: true}
	if text := screenText(Render(m, 48, 0, NoItem)); strings.Contains(text, "iPhone") || !strings.Contains(text, "▸ THIS COMPUTER") {
		t.Errorf("folded:\n%s", text)
	}
	if DeviceIcon("Pixel 8", IconsNerd) != "\uf10b" || DeviceIcon("MacBook", IconsNerd) != "\uf109" {
		t.Error("nerd device icons")
	}
}

// TestLinkedComputers (D161, D165): a linked computer is in the Agents
// view: its title with 🔗 and its state, its projects, its agents and
// terminals, whose actions carry the peer mark (its agents open in a tab,
// its project and items have menus); a disconnected one is its title alone;
// in Remote it is one row whose click is its menu, with no projects.
func TestLinkedComputers(t *testing.T) {
	i18n.SetLocale("en")
	m := remoteModel()
	m.View = ViewAgents
	m.Machines = append(m.Machines, MachineView{Name: "ahmet-pc", Peer: true, State: machine.State{Status: machine.StatusOK, Projects: []machine.Project{
		{Session: "shop-1", Name: "shop", NewIn: "%9", Panes: []machine.Pane{{ID: "%1", Agent: "claude", State: "blocked"}, {ID: "%5", Name: "zsh", State: "shell", Shell: true}}},
	}}})
	text := screenText(Render(m, 50, 0, NoItem))
	for _, want := range []string{"▾ 🔗 ahmet-pc", "● connected", "📁 shop", "Claude", "zsh"} {
		if !strings.Contains(text, want) {
			t.Errorf("Agents: no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "💻 box") {
		t.Errorf("an SSH machine in Agents:\n%s", text)
	}
	var head, project, agent, shell Action
	for _, l := range Render(m, 50, 0, NoItem).Lines {
		a := l.ActionAt(30)
		p := Plain(l.Text)
		switch {
		case strings.Contains(p, "🔗 ahmet-pc"):
			head = a
		case strings.Contains(p, "📁 shop"):
			project = a
		case a.Kind == ActMachineOpen && a.Pane == "%1":
			agent = a
		case a.Kind == ActMachineOpen && a.Pane == "%5":
			shell = a
		}
	}
	if head.Kind != ActFold || head.Status != peerMark || project.Kind != ActMachineOpen || project.Session != "shop-1" || project.Pane != "" ||
		agent.Status != peerMark || shell.Status != peerMark {
		t.Errorf("actions head %+v project %+v agent %+v shell %+v", head, project, agent, shell)
	}
	// Watching only: no + on its project. Allowed to act: a + at the
	// row's end is New agent… (D171); the rest of the row still opens it.
	plusAt := func() (Action, Action) {
		for _, l := range Render(m, 52, 0, NoItem).Lines {
			if strings.Contains(Plain(l.Text), "📁 shop") {
				return l.ActionAt(50), l.ActionAt(12)
			}
		}
		return Action{}, Action{}
	}
	if plus, _ := plusAt(); plus.Section == peerNewAgent {
		t.Errorf("a + while watching only: %+v", plus)
	}
	m.Machines[1].CanAct = true
	if plus, rest := plusAt(); plus.Kind != ActMachineMenu || plus.Section != peerNewAgent || plus.Session != "shop-1" || plus.Status != peerMark || rest.Kind != ActMachineOpen {
		t.Errorf("the project's + %+v, its row %+v", plus, rest)
	}
	m.Machines[1].CanAct = false
	// Disconnected: its title alone, dimmed.
	m.Machines[1].State.Status = peer.StatusOff
	if text := screenText(Render(m, 50, 0, NoItem)); !strings.Contains(text, "🔗 ahmet-pc") || !strings.Contains(text, "○ disconnected") || strings.Contains(text, "📁 shop") {
		t.Errorf("off:\n%s", text)
	}
	m.Machines[1].State.Status = peer.StatusRefused
	if text := screenText(Render(m, 50, 0, NoItem)); !strings.Contains(text, "✕ refused") {
		t.Errorf("refused:\n%s", text)
	}
	// Remote: one row, its menu; no projects; the SSH machine's tree stays.
	m.View = ViewRemote
	m.Machines[1].State.Status = machine.StatusOK
	rows, _ := renderRemote(m, 50, 0)
	var row Action
	for _, l := range rows {
		if strings.Contains(Plain(l.Text), "🔗 ahmet-pc") {
			row = l.Action
		}
		if strings.Contains(Plain(l.Text), "📁 shop") {
			t.Errorf("a linked computer's project in Remote: %q", Plain(l.Text))
		}
	}
	if row.Kind != ActMachineMenu || row.Status != peerMark || row.Path != "ahmet-pc" {
		t.Errorf("Remote row %+v", row)
	}
	if text := screenText(Render(m, 50, 0, NoItem)); !strings.Contains(text, "📁 web") {
		t.Errorf("the SSH machine's tree in Remote:\n%s", text)
	}
}
