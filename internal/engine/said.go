package engine

import "sync/atomic"

// said records that this process showed the user something: a message, a
// menu, a prompt or a popup (D124). A command that failed after saying so
// is not reported twice.
var said atomic.Bool

// Said reports whether this process showed the user anything.
func Said() bool { return said.Load() }

// noteSaid marks said when cmds show the user something; display-message
// -p is a query, not a message.
func noteSaid(cmds []Cmd) {
	for _, c := range cmds {
		if len(c) == 0 {
			continue
		}
		switch c[0] {
		case "display-menu", "command-prompt", "display-popup", "menu", "popup":
			said.Store(true)
		case "display-message", "display":
			query := false
			for _, a := range c[1:] {
				if a == "-p" {
					query = true
				}
			}
			if !query {
				said.Store(true)
			}
		}
	}
}
