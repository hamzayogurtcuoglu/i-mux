package workspace

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/quickpick"
)

// ChooseWait is how long Choose waits for its popup to close: a plugin
// waits on the user's choice (D190).
var ChooseWait = time.Hour

// ErrPopupOpen says that a popup was open on the client: another does not
// open over it.
var ErrPopupOpen = errors.New("a popup is open on the client")

// Choose shows pick in a popup on pick.Client over pick.Pane and waits for
// it to close (imux choose, D190): the index chosen, -1 when none.
func (w *WS) Choose(ctx context.Context, pick *quickpick.Pick) (int, error) {
	id, err := quickpick.Save(pick)
	if err != nil {
		return -1, err
	}
	defer quickpick.Discard(id)
	cw, ch := w.clientSize(ctx, pick.Client)
	pw, ph := quickpick.Size(pick, cw, ch)
	pop := engine.Cmd{"display-popup", "-c", pick.Client}
	if pick.Pane != "" {
		pop = append(pop, "-t", pick.Pane)
	}
	pop = append(pop, "-E", "-w", strconv.Itoa(pw), "-h", strconv.Itoa(ph), "-x", "C", "-y", "C")
	pop = append(pop, engine.Program(w.Self, "__choose", id)...)
	// A status-line message would freeze the popup's drawing (popmenu.Popup).
	clear := engine.Cmd{"display-message", "-d", "1", "-c", pick.Client, ""}
	if _, err := w.T.Waiting(ChooseWait).Run(ctx, clear, pop); err != nil {
		return -1, err
	}
	i, ok := quickpick.Chosen(id)
	if !ok {
		return -1, ErrPopupOpen
	}
	return i, nil
}
