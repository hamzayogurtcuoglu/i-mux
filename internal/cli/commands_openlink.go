package cli

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/fileops"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/links"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

func init() {
	register(&command{
		Name:    "__open-link",
		Args:    "<pane> <x> <y> [client]",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runOpenLink,
	})
}

// linkAround is how many rows above and below the click are read: enough
// for a URL an agent broke over a few lines.
const linkAround = 3

// runOpenLink opens the link under a Ctrl+click (D206): column x of row y
// of pane, as the engine's mouse keys give them; the client's status line
// says what opens, or that there is no link there.
func runOpenLink(_ *Env, args []string) error {
	if len(args) < 3 {
		return errors.New("usage: imux __open-link <pane> <x> <y> [client]")
	}
	pane := args[0]
	x, err1 := strconv.Atoi(args[1])
	y, err2 := strconv.Atoi(args[2])
	if err1 != nil || err2 != nil || x < 0 || y < 0 {
		return errors.New("__open-link: bad position")
	}
	client := ""
	if len(args) > 3 {
		client = args[3]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	t := engine.New(paths.EngineConf())
	w, err := t.Run(ctx, engine.Cmd{"display-message", "-p", "-t", pane, "#{pane_width}"})
	if err != nil {
		return err
	}
	width, _ := strconv.Atoi(strings.TrimSpace(w))
	top := max(y-linkAround, 0)
	out, err := t.Run(ctx, engine.Cmd{"capture-pane", "-p", "-e", "-t", pane, "-S", strconv.Itoa(top), "-E", strconv.Itoa(y + linkAround)})
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	say := func(msg string) {
		c := engine.Cmd{"display-message"}
		if client != "" {
			c = append(c, "-c", client)
		}
		_, _ = t.Run(ctx, append(c, engine.EscapeMessage(msg)))
	}
	u, ok := links.At(lines, y-top, x, width)
	if !ok {
		say(i18n.T("link.none"))
		return nil
	}
	shown := u
	if r := []rune(shown); len(r) > 80 {
		shown = string(r[:79]) + "…"
	}
	say(i18n.T("link.opening", shown))
	if _, err := (&fileops.System{}).OpenPage(ctx, u, false); err != nil {
		say(i18n.T("link.failed", shown))
	}
	return nil
}
