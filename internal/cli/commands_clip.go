package cli

import (
	"context"
	"os"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

func init() {
	register(&command{
		Name:    "__clip",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runClip,
	})
}

// MaxClip is the most a copy puts on the system clipboard.
const MaxClip = 4 << 20

// runClip puts the newest paste buffer on the system clipboard (the
// pane-set-clipboard hook, D121): a terminal that ignores OSC 52 (macOS's
// Terminal) still gets what was selected. Under SSH the terminal at the
// other end is the one that matters, and OSC 52 reaches it.
func runClip(e *Env, _ []string) error {
	if os.Getenv("SSH_CONNECTION") != "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := engine.New(paths.EngineConf()).Run(ctx, engine.Cmd{"show-buffer"})
	if err != nil || out == "" || len(out) > MaxClip {
		return nil // no buffer, or too large: OSC 52 did what it could
	}
	_ = (&fileops.System{}).CopyText(ctx, out)
	return nil
}
