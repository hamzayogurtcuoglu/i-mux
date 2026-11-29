package phone

import (
	"context"
	"encoding/json"
	"errors"
	"time"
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
	var last map[string]string // pane → state; nil before the first look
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
// whose state became "blocked" since last.
func (s *Server) notifyOnce(ctx context.Context, last map[string]string) map[string]string {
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
	now := map[string]string{}
	for _, p := range ps {
		for _, a := range p.Agents {
			now[a.Pane] = a.State
			if last == nil || a.State != "blocked" || last[a.Pane] == "blocked" {
				continue
			}
			for _, d := range subs {
				s.push(ctx, d, s.notification(d, p, a))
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

func (s *Server) push(ctx context.Context, d Device, n Notification) {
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
