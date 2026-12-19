package cli

import (
	"fmt"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
	"github.com/hamzayogurtcuoglu/i-mux/internal/update"
	"github.com/hamzayogurtcuoglu/i-mux/internal/version"
)

func init() {
	register(&command{
		Name:    "version",
		Summary: "cmd.version",
		Run: func(e *Env, args []string) error {
			v, c, d := version.Info()
			if c == "" {
				c = "unknown"
			}
			if d == "" {
				d = "unknown"
			}
			fmt.Fprintf(e.Stdout, "imux %s (commit %s, built %s)\n", v, c, d)
			return nil
		},
	})
}

// setup runs once per process before dispatch.
func setup() {
	paths.TightenHome()
	update.CleanOld()
	i18n.Init("")
}

// isAgentArg reports whether s names an agent (`imux claude`).
func isAgentArg(s string) bool { return session.Known(s) }
