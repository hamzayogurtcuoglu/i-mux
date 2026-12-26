package bus

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/session"
)

// MaxKeys is how many keys one `imux keys` presses at most (D199).
const MaxKeys = 8

// Errors of `imux keys` (D199).
var (
	ErrKeyNotAllowed = errors.New("key not allowed")
	ErrKeysByAgent   = errors.New("keys refused to an agent")
)

// KeyName is the engine's name for key k when `imux keys` may press it:
// 1 to 9, y, n, a, Enter and Escape (esc, enter in any case). The rest is
// refused: Ctrl-C ends an agent, arrows move a selection the caller cannot see.
func KeyName(k string) (string, bool) {
	switch strings.ToLower(k) {
	case "enter":
		return "Enter", true
	case "esc", "escape":
		return "Escape", true
	case "y", "n", "a":
		return strings.ToLower(k), true
	}
	if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
		return k, true
	}
	return "", false
}

// KeysReq is one `imux keys`.
type KeysReq struct {
	From      string          // the caller's pane; "" outside i-mux
	FromAgent session.AgentID // $IMUX_AGENT: an agent may not press keys
	Target    string
	Keys      []string
}

// Keys presses keys in another agent's pane as typed: no paste, no prefix,
// no Enter of its own (D199). Every key is checked before one is pressed.
func (b *Bus) Keys(ctx context.Context, req KeysReq) (string, error) {
	if req.FromAgent != "" {
		return "", fmt.Errorf("%w: %s", ErrKeysByAgent, i18n.T("keys.agent"))
	}
	if len(req.Keys) == 0 || len(req.Keys) > MaxKeys {
		return "", fmt.Errorf("%w: %s", ErrKeyNotAllowed, i18n.T("keys.count", MaxKeys))
	}
	names := make([]string, 0, len(req.Keys))
	for _, k := range req.Keys {
		n, ok := KeyName(k)
		if !ok {
			return "", fmt.Errorf("%w: %s", ErrKeyNotAllowed, i18n.T("keys.bad", k))
		}
		names = append(names, n)
	}
	p, err := b.Resolve(ctx, req.Target, req.From)
	if err != nil {
		return "", err
	}
	if p.ID == req.From {
		return "", fmt.Errorf("%w: %s", ErrSelf, i18n.T("bus.self"))
	}
	if err := b.commanders(ctx, p, req.From, req.FromAgent); err != nil {
		return "", err
	}
	cmds := make([]engine.Cmd, 0, len(names))
	for _, n := range names {
		cmds = append(cmds, engine.Cmd{"send-keys", "-t", p.ID, n})
	}
	if _, err := b.W.T.Run(ctx, cmds...); err != nil {
		return "", err
	}
	return p.ID, nil
}
