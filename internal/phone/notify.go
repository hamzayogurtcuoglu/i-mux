package phone

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/askbox"
)

// The notifier (D117): while a device has a push subscription, the agents
// are read every NotifyEvery; one that starts to need you is pushed to
// every subscribed device, once.

// cliNames are the CLIs' names when the engine does not say them.
var cliNames = map[string]string{"claude": "Claude", "antigravity": "Antigravity", "copilot": "Copilot", "codex": "Codex", "opencode": "OpenCode"}

// Notification is what a push carries, for the app's service worker.
type Notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Pane  string `json:"pane,omitempty"`
	Tag   string `json:"tag"`
	// Prompt is the permission prompt's hash, and Actions its Allow and
	// Deny, which the worker answers with; Answered what it says after
	// each (D137).
	Prompt   string            `json:"prompt,omitempty"`
	Actions  []NotifyAction    `json:"actions,omitempty"`
	Answered map[string]string `json:"answered,omitempty"`
}

// NotifyAction is a notification's button.
type NotifyAction struct {
	Action string `json:"action"`
	Title  string `json:"title"`
}

// DoneAfter is how long an agent works before its stop is pushed (D137).
const DoneAfter = 30 * time.Second

// seen is an agent's state at the last look, and since when.
type seen struct {
	state string
	since time.Time
}

// Notify reads the agents and pushes the ones that started to need you,
// until ctx ends.
func (s *Server) Notify(ctx context.Context) {
	if s.Vapid == nil {
		return
	}
	every := s.NotifyEvery
	if every <= 0 {
		every = 3 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	var last map[string]seen // pane → its state; nil before the first look
	for {
		last = s.notifyOnce(ctx, last)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// notifyOnce is one look: the states now, after pushing for every agent
// whose state became "blocked" since last, and every one that stopped after
// working at least DoneAfter (D137).
func (s *Server) notifyOnce(ctx context.Context, last map[string]seen) map[string]seen {
	ds, err := s.Store.Devices()
	if err != nil {
		return last
	}
	var subs []Device
	for _, d := range ds {
		if d.Push != nil {
			subs = append(subs, d)
		}
	}
	if len(subs) == 0 {
		return nil // start over when one subscribes: nothing old is news
	}
	ps, err := s.Engine.Projects(ctx)
	if err != nil {
		return last
	}
	var qs []askbox.Pending
	if as, ok := s.Engine.(Asker); ok {
		qs = as.Questions(ctx)
	}
	now := map[string]seen{}
	for _, p := range ps {
		for _, a := range p.Agents {
			to := subs
			if a.Commander { // not there for a guest (D229)
				to = slices.DeleteFunc(slices.Clone(subs), func(d Device) bool { return d.Guest })
			}
			if q := questionOf(qs, a); q != nil {
				// Its question, once, to the phones that may answer; they are
				// locked, so it says no more than that an agent needs them.
				now["?"+q.ID] = seen{}
				if _, known := last["?"+q.ID]; !known && last != nil {
					for _, d := range to {
						if d.Commands() {
							s.push(ctx, d, func(d Device) Notification { return s.notification(d, p, a) })
						}
					}
				}
			}
			at := s.now()
			if a.Since > 0 {
				at = time.Unix(a.Since, 0)
			}
			was, known := last[a.Pane]
			cur := seen{state: a.State, since: at}
			if known && was.state == a.State {
				cur.since = was.since
			}
			now[a.Pane] = cur
			if last == nil || !known || was.state == a.State {
				continue
			}
			switch {
			case a.State == "blocked":
				hash := ""
				if an, ok := s.Engine.(Answerer); ok {
					hash, _ = an.PromptHash(ctx, a.Pane)
				}
				for _, d := range to {
					s.push(ctx, d, func(d Device) Notification { return s.withActions(s.notification(d, p, a), d, hash) })
				}
			case was.state == "working" && a.State != "working" && at.Sub(was.since) >= DoneAfter:
				for _, d := range to {
					if !d.Push.NoDone {
						s.push(ctx, d, func(d Device) Notification { return s.finished(d, p, a) })
					}
				}
			}
		}
	}
	return now
}

func (s *Server) notification(d Device, p Project, a Agent) Notification {
	tr := d.Push.Lang == "tr"
	// A phone paired with several computers is told which one (D130).
	many := d.Push.Many && s.Computer != ""
	if d.Lock != nil {
		// A locked phone's lock screen says no more than this (the pane id,
		// not shown, opens the agent after the unlock).
		n := Notification{Title: "i-mux", Body: "An agent needs you", Pane: a.Pane, Tag: a.Pane}
		if tr {
			n.Body = "Bir agent seni bekliyor"
		}
		if many {
			n.Title += " · " + s.Computer
		}
		return n
	}
	name := a.Name
	if name == "" {
		name = s.cliName(a.CLI)
	}
	n := Notification{Title: name + " · " + p.Name, Body: "needs you", Pane: a.Pane, Tag: a.Pane}
	if tr {
		n.Body = "seni bekliyor"
	}
	if many {
		n.Body += " · " + s.Computer
	}
	return n
}

// withActions gives a permission prompt's notification its Allow and Deny
// (D137): never on a locked phone, nor on one that only watches.
func (s *Server) withActions(n Notification, d Device, hash string) Notification {
	if hash == "" || d.Lock != nil || d.ReadOnly {
		return n
	}
	tr := d.Push.Lang == "tr"
	allow, deny, allowed, denied := "Allow", "Deny", "Allowed", "Denied"
	if tr {
		allow, deny, allowed, denied = "İzin ver", "Reddet", "İzin verildi", "Reddedildi"
	}
	n.Prompt = hash
	n.Actions = []NotifyAction{{Action: "yes", Title: allow}, {Action: "no", Title: deny}}
	n.Answered = map[string]string{"yes": allowed, "no": denied}
	return n
}

// finished is the notification of an agent that stopped working (D137).
func (s *Server) finished(d Device, p Project, a Agent) Notification {
	tr := d.Push.Lang == "tr"
	many := d.Push.Many && s.Computer != ""
	if d.Lock != nil {
		n := Notification{Title: "i-mux", Body: "An agent finished", Pane: a.Pane, Tag: a.Pane}
		if tr {
			n.Body = "Bir agent işini bitirdi"
		}
		if many {
			n.Title += " · " + s.Computer
		}
		return n
	}
	name := a.Name
	if name == "" {
		name = s.cliName(a.CLI)
	}
	n := Notification{Title: name + " · " + p.Name, Body: "finished", Pane: a.Pane, Tag: a.Pane}
	if tr {
		n.Body = "işini bitirdi"
	}
	if many {
		n.Body += " · " + s.Computer
	}
	return n
}

func (s *Server) cliName(id string) string {
	if m, ok := s.Engine.(Manager); ok {
		for _, c := range m.Installed() {
			if c.ID == id {
				return c.Name
			}
		}
	}
	if n := cliNames[id]; n != "" {
		return n
	}
	return id
}

// push sends d what is written for it as it is now (D245): removed, or its
// notifications turned off, since the agents were looked at, it gets none.
func (s *Server) push(ctx context.Context, d Device, write func(Device) Notification) {
	switch cur, err := s.Store.Lookup(d.ID); {
	case err != nil: // not read this time: the device as it was (D164)
	case cur == nil || cur.Push == nil:
		return
	default:
		d = *cur
	}
	n := write(d)
	b, _ := json.Marshal(n)
	c := s.PushClient
	if c == nil {
		c = pushClient()
	}
	err := s.Vapid.Push(ctx, c, *d.Push, b, n.Tag, s.now())
	if errors.Is(err, ErrGone) {
		_ = s.Store.SetPush(d.ID, nil)
	}
}
