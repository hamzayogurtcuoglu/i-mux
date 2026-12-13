package peerview

import (
	"compress/flate"
	"io"
)

// inflater decodes a whole window's deflated output (D197): the parts of one
// deflate stream, each flushed by the other computer, so each one decodes
// whole when it comes. out gets the output in order, from a goroutine of
// its own; nothing after Close.
type inflater struct {
	pw   *io.PipeWriter
	done chan struct{}
}

func newInflater(out func([]byte)) *inflater {
	pr, pw := io.Pipe()
	in := &inflater{pw: pw, done: make(chan struct{})}
	go func() {
		defer close(in.done)
		zr := flate.NewReader(pr)
		buf := make([]byte, 32<<10)
		for {
			n, err := zr.Read(buf)
			if n > 0 {
				out(buf[:n])
			}
			if err != nil {
				// The stream is broken (or closed): its writer learns it.
				_ = pr.CloseWithError(errBadStream)
				return
			}
		}
	}()
	return in
}

// errBadStream is a deflate stream that did not decode.
var errBadStream = io.ErrUnexpectedEOF

// Write gives the stream its next part; an error once it did not decode.
func (in *inflater) Write(b []byte) error {
	_, err := in.pw.Write(b)
	return err
}

// Close ends the stream once what it was given is out.
func (in *inflater) Close() {
	_ = in.pw.Close()
	<-in.done
}
