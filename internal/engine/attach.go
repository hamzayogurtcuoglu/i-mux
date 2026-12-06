package engine

import (
	"context"
	"errors"
	"io"
)

// Stream is an attached client whose terminal is a stream (i-mux-core's
// E19, D168): it takes the terminal's input and sizes; its output goes to
// the writer it was attached with.
type Stream interface {
	// Input sends bytes as typed in its terminal (keys, pastes, mouse).
	Input(b []byte) error
	// Resize tells the engine its terminal's new size.
	Resize(cols, rows int) error
	// Close ends the client.
	Close() error
	// Done is closed when the client has ended.
	Done() <-chan struct{}
	// Wait waits for the end and gives the engine's reason.
	Wait() (string, error)
}

// EngineAttach attaches a stream client inside this process: i-mux-core's
// engine.Attach (its E19), which cmd/imux sets. name is the client's
// terminal name (#{client_name}); out takes its output. nil, as in test
// binaries: no stream clients.
var EngineAttach func(ctx context.Context, args []string, name string, cols, rows int, out io.Writer) (Stream, error)

// ErrNoAttach means this binary cannot attach a stream client.
var ErrNoAttach = errors.New("engine: no stream clients in this binary")

// AttachStream attaches a stream client to session at cols × rows, its
// output going to out (D168).
func (c *Client) AttachStream(ctx context.Context, session, name string, cols, rows int, out io.Writer) (Stream, error) {
	if EngineAttach == nil {
		return nil, ErrNoAttach
	}
	args := append(c.BaseArgs(), "-u", "attach-session", "-t", "="+session)
	return EngineAttach(ctx, args, name, cols, rows, out)
}
